package gates

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// CP 4.11 (M4): exec_oracle.
//
// A manifest exec_oracle compares a candidate executable with a reference
// executable over a corpus of case directories (argv, stdin, input files) by
// normalized stdout, normalized stderr and process exit status. Timing is
// never compared (that is L4-bench, M5).
const (
	execOracleGateName = "L0-exec-oracle"
	execOracleTool     = "tartarus-exec-oracle"

	// execOracleTimeout bounds one executable run (reference or candidate).
	execOracleTimeout = 30 * time.Second
	// execOracleGateTimeout caps the total time spent across all corpus cases.
	execOracleGateTimeout = 5 * time.Minute
	// execOracleMaxOutput caps each captured stream at 4 MiB per run.
	execOracleMaxOutput = 4 << 20
)

// execOracleRun is one bounded execution of a reference or candidate command.
type execOracleRun struct {
	ExitCode        int
	Stdout          string
	Stderr          string
	StdoutTruncated bool
	StderrTruncated bool
	TimedOut        bool
	// StartErr is set only when the process could not be started at all; a
	// non-zero exit (including death by signal) is ExitCode, never StartErr.
	StartErr error
}

// RunExecOracle compares a candidate executable with a reference executable
// over the corpus declared in m.ExecOracle (CP 4.11). It returns ran=false when
// the slice does not declare exec_oracle, so a caller never sees a phantom gate.
//
// Both executables run inside a private temporary tree: each corpus case is
// copied twice, once for the reference and once for the candidate, so a run can
// never see the other side's writes. A shared buildDir is exported through
// $TARTARUS_BUILD_DIR so a smart command can cache compiled binaries across
// cases.
func RunExecOracle(ctx context.Context, sliceDir string, m *contract.Manifest) (gateOutput, bool) {
	if m == nil || m.ExecOracle == nil {
		return gateOutput{}, false
	}
	return settled(execOracleGateName, sliceDir, m, func() gateOutput { return runExecOracleCases(ctx, sliceDir, m.ExecOracle) }), true
}

func runExecOracleCases(ctx context.Context, sliceDir string, cfg *contract.ExecOracle) gateOutput {

	start := time.Now()
	gate := diag.GateResult{Name: execOracleGateName, Status: statusRan}

	// runFail builds a failing gate plus a T-L0-EXEC-ORACLE-RUN diagnostic: the
	// corpus or a command could not be executed at all (timeout, start failure,
	// unusable case directory). That is never a behavioural difference.
	runFail := func(file string, format string, args ...any) gateOutput {
		gate.Status = diag.StatusFail
		gate.Summary = "exec_oracle could not run: " + fmt.Sprintf(format, args...)
		gate.DurationMs = time.Since(start).Milliseconds()
		return gateOutput{
			Gate: gate,
			Diags: []diag.Diagnostic{{
				Gate:     execOracleGateName,
				Tool:     execOracleTool,
				RuleID:   "T-L0-EXEC-ORACLE-RUN",
				Severity: "error",
				File:     filepath.ToSlash(file),
				Message:  fmt.Sprintf(format, args...),
				Hint:     "Every corpus case is a direct child directory of corpus_dir holding a regular args file; reference_cmd and candidate_cmd must start and finish within the exec_oracle timeout.",
			}},
		}
	}

	if strings.TrimSpace(cfg.ReferenceCmd) == "" || strings.TrimSpace(cfg.CandidateCmd) == "" {
		return runFail(cfg.CorpusDir, "exec_oracle needs both reference_cmd and candidate_cmd")
	}

	cases, err := execOracleCaseDirs(sliceDir, cfg.CorpusDir)
	if err != nil {
		return runFail(cfg.CorpusDir, "exec_oracle corpus is unusable: %v", err)
	}

	workRoot, err := os.MkdirTemp("", "tartarus-exec-oracle-*")
	if err != nil {
		return runFail(cfg.CorpusDir, "create exec_oracle work tree: %v", err)
	}
	defer os.RemoveAll(workRoot)

	// One shared build dir: commands may cache compiled binaries under
	// $TARTARUS_BUILD_DIR instead of rebuilding per case.
	buildDir := filepath.Join(workRoot, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return runFail(cfg.CorpusDir, "create exec_oracle build dir: %v", err)
	}

	corpusRoot := filepath.Join(sliceDir, filepath.Clean(filepath.FromSlash(cfg.CorpusDir)))
	gateCtx, gateCancel := context.WithTimeout(ctx, execOracleGateTimeout)
	defer gateCancel()

	var diags []diag.Diagnostic
	var seen []string
	spoke := false // some case had an answer to compare
	matched, failed := 0, 0
	recordRunErr := func(file, format string, args ...any) {
		failed++
		diags = append(diags, diag.Diagnostic{
			Gate:     execOracleGateName,
			Tool:     execOracleTool,
			RuleID:   "T-L0-EXEC-ORACLE-RUN",
			Severity: "error",
			File:     filepath.ToSlash(file),
			Message:  fmt.Sprintf(format, args...),
			Hint:     "Every corpus case is a direct child directory of corpus_dir holding a regular args file; reference_cmd and candidate_cmd must start, stay within the 4 MiB stream cap, and finish within the exec_oracle timeout.",
		})
	}

	for _, caseName := range cases {
		casePath := filepath.Join(corpusRoot, caseName)
		argsFile := filepath.Join(casePath, "args")
		diagFile := filepath.ToSlash(filepath.Join(cfg.CorpusDir, caseName, "args"))

		// argv: tokenized with the pure-Go POSIX tokenizer used for compdb
		// commands; an empty or whitespace-only args file means "no arguments".
		raw, rerr := os.ReadFile(argsFile)
		if rerr != nil {
			recordRunErr(diagFile, "exec_oracle case %q: read args: %v", caseName, rerr)
			continue
		}
		args, terr := splitShellCommand(string(raw))
		if terr != nil {
			recordRunErr(diagFile, "exec_oracle case %q: unparsable args file: %v", caseName, terr)
			continue
		}

		// Optional stdin, never a symlink (a symlink would escape the case).
		var stdinBytes []byte
		stdinPath := filepath.Join(casePath, "stdin")
		if fi, serr := os.Lstat(stdinPath); serr == nil {
			stdinDiagFile := filepath.ToSlash(filepath.Join(cfg.CorpusDir, caseName, "stdin"))
			if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
				recordRunErr(stdinDiagFile, "exec_oracle case %q: stdin is not a regular file", caseName)
				continue
			}
			data, rerr := os.ReadFile(stdinPath)
			if rerr != nil {
				recordRunErr(stdinDiagFile, "exec_oracle case %q: read stdin: %v", caseName, rerr)
				continue
			}
			stdinBytes = data
		}

		// Isolated trees: everything except args/stdin is copied into both so
		// the two sides start from byte-identical inputs.
		refDir := filepath.Join(workRoot, "ref-"+caseName)
		candDir := filepath.Join(workRoot, "cand-"+caseName)
		skip := map[string]bool{"args": true, "stdin": true}
		copyOK := true
		for _, dst := range []string{refDir, candDir} {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				recordRunErr(diagFile, "exec_oracle case %q: create run dir: %v", caseName, err)
				copyOK = false
				break
			}
			if cerr := copyExecOracleCaseFiles(casePath, dst, skip); cerr != nil {
				recordRunErr(diagFile, "exec_oracle case %q: %v", caseName, cerr)
				copyOK = false
				break
			}
		}
		if !copyOK {
			continue
		}

		refRun := runExecOracleCmd(gateCtx, cfg.ReferenceCmd, args, stdinBytes, refDir, sliceDir, buildDir, caseName)
		candRun := runExecOracleCmd(gateCtx, cfg.CandidateCmd, args, stdinBytes, candDir, sliceDir, buildDir, caseName)
		runErr := false
		for _, rr := range []struct {
			side string
			run  execOracleRun
		}{{"reference", refRun}, {"candidate", candRun}} {
			if rr.run.TimedOut {
				recordRunErr(diagFile, "exec_oracle case %q: %s command timed out after %s", caseName, rr.side, execOracleTimeout)
				runErr = true
				break
			}
			if rr.run.StartErr != nil {
				recordRunErr(diagFile, "exec_oracle case %q: %s command could not run: %v", caseName, rr.side, rr.run.StartErr)
				runErr = true
				break
			}
			if why := neverAnswered(rr.run.ExitCode); why != "" {
				recordRunErr(diagFile, "exec_oracle case %q: %s command %s", caseName, rr.side, why)
				runErr = true
				break
			}
			if rr.run.StdoutTruncated || rr.run.StderrTruncated {
				recordRunErr(diagFile, "exec_oracle case %q: %s command output exceeded %d byte limit (refusing to compare truncated streams)", caseName, rr.side, execOracleMaxOutput)
				runErr = true
				break
			}
		}
		if runErr {
			continue
		}

		refOut := normalizeExecOracleOutput(refRun.Stdout, cfg.Normalize, refDir, buildDir, sliceDir)
		candOut := normalizeExecOracleOutput(candRun.Stdout, cfg.Normalize, candDir, buildDir, sliceDir)
		refErr := normalizeExecOracleOutput(refRun.Stderr, cfg.Normalize, refDir, buildDir, sliceDir)
		candErr := normalizeExecOracleOutput(candRun.Stderr, cfg.Normalize, candDir, buildDir, sliceDir)

		// Compare status, stdout and stderr. Never timing.
		caseOK := true
		record := func(stream, message string) {
			caseOK = false
			diags = append(diags, diag.Diagnostic{
				Gate:     execOracleGateName,
				Tool:     execOracleTool,
				RuleID:   "T-L0-EXEC-ORACLE-DIFF",
				Severity: "error",
				File:     diagFile,
				Message:  fmt.Sprintf("exec_oracle case %q %s: %s", caseName, stream, message),
				Hint:     "Make the candidate reproduce the reference behaviour for this input, or change the corpus and re-lock the corpus hash (the corpus is locked so the oracle cannot be edited silently).",
			})
		}

		if refRun.ExitCode != candRun.ExitCode {
			record("exit status",
				fmt.Sprintf("reference exited %d, candidate exited %d", refRun.ExitCode, candRun.ExitCode))
		}
		if refOut != candOut {
			record("stdout", formatExecOracleStreamDiff(refOut, candOut))
		}
		if refErr != candErr {
			record("stderr", formatExecOracleStreamDiff(refErr, candErr))
		}
		spoke = spoke || refRun.ExitCode != 0 || strings.TrimSpace(refOut+refErr) != ""
		seen = append(seen, "case "+caseName)
		if caseOK {
			matched++
		} else {
			failed++
		}
	}

	gate.DurationMs = time.Since(start).Milliseconds()
	if failed == 0 && !spoke {
		return runFail(cfg.CorpusDir, "neither command printed anything or ended with another status than 0 in any of the %d cases, so nothing was compared", len(cases))
	}
	if failed > 0 {
		gate.Status = diag.StatusFail
		gate.Summary = fmt.Sprintf("%d of %d corpus cases differ from the reference (stdout, stderr, exit status)", failed, len(cases))
	} else {
		gate.Summary = fmt.Sprintf("%d corpus cases match the reference (stdout, stderr, exit status; normalize=%s)",
			matched, execOracleNormalizeLabel(cfg.Normalize))
	}
	return gateOutput{Gate: gate, Diags: diags, seen: seen}
}

// neverAnswered says why a status is no answer of the command (CP 9.13i): two
// commands that were killed, or that the shell could not start, end alike.
func neverAnswered(status int) string {
	switch {
	case status < 0:
		return "was killed by a signal"
	case status > 128 && status <= 128+64: // as the shell reports it
		return fmt.Sprintf("was killed by signal %d (status %d)", status-128, status)
	case status == 126 || status == 127:
		return fmt.Sprintf("could not be started (status %d)", status)
	}
	return ""
}

// execOracleCaseDirs lists the direct child case directories of corpus_dir,
// sorted by name. Re-validates corpus_dir containment and rejects symlinks,
// dot-prefixed entries, and stray root files even if manifest validation was bypassed.
func execOracleCaseDirs(sliceDir, corpusDir string) ([]string, error) {
	trimmed := strings.TrimSpace(corpusDir)
	if trimmed == "" {
		return nil, fmt.Errorf("exec_oracle.corpus_dir is empty")
	}
	if filepath.IsAbs(trimmed) {
		return nil, fmt.Errorf("exec_oracle.corpus_dir %q must be relative", corpusDir)
	}
	clean := filepath.Clean(filepath.FromSlash(trimmed))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return nil, fmt.Errorf("exec_oracle.corpus_dir %q escapes the slice directory", corpusDir)
	}
	root := filepath.Join(sliceDir, clean)
	rootInfo, lerr := os.Lstat(root)
	if lerr != nil {
		return nil, fmt.Errorf("read corpus %s: %w", corpusDir, lerr)
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 || !rootInfo.IsDir() {
		return nil, fmt.Errorf("corpus %s must be a real directory (symlinks rejected)", corpusDir)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read corpus %s: %w", corpusDir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Name() == "." || e.Name() == ".." || strings.HasPrefix(e.Name(), ".") {
			return nil, fmt.Errorf("corpus entry %s is not allowed", e.Name())
		}
		full := filepath.Join(root, e.Name())
		fi, lerr := os.Lstat(full)
		if lerr != nil {
			return nil, fmt.Errorf("stat %s: %w", e.Name(), lerr)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("corpus entry %s is a symlink", e.Name())
		}
		if !fi.IsDir() {
			return nil, fmt.Errorf("corpus entry %s is not a case directory", e.Name())
		}
		argsPath := filepath.Join(full, "args")
		afi, aerr := os.Lstat(argsPath)
		if aerr != nil {
			return nil, fmt.Errorf("case %s: missing args file", e.Name())
		}
		if afi.Mode()&os.ModeSymlink != 0 || !afi.Mode().IsRegular() {
			return nil, fmt.Errorf("case %s: args is not a regular file", e.Name())
		}
		names = append(names, e.Name())
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("corpus %s declares no case directories", corpusDir)
	}
	sort.Strings(names)
	return names, nil
}

// copyExecOracleCaseFiles copies every file and subdirectory of a corpus case
// into dst, skipping the control files named in skip. Symlinks are rejected: a
// case may only feed data that lives inside the corpus.
func copyExecOracleCaseFiles(caseDir, dst string, skip map[string]bool) error {
	return filepath.WalkDir(caseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(caseDir, path)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil
		}
		if skip[filepath.ToSlash(rel)] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("case file %s is a symlink", filepath.ToSlash(rel))
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("case file %s is not a regular file", filepath.ToSlash(rel))
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		if merr := os.MkdirAll(filepath.Dir(target), 0o755); merr != nil {
			return merr
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

// execOracleEnv builds a minimal allowlisted environment for reference and
// candidate executions so unrelated host/container variables are never leaked.
func execOracleEnv(sliceDir, buildDir, runDir, caseName string) []string {
	allow := []string{"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL", "TZ", "CC", "CXX"}
	env := make([]string, 0, len(allow)+4)
	for _, k := range allow {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return append(env,
		"TARTARUS_SLICE_DIR="+sliceDir,
		"TARTARUS_BUILD_DIR="+buildDir,
		"TARTARUS_CASE_DIR="+runDir,
		"TARTARUS_CASE_NAME="+caseName,
	)
}

// runExecOracleCmd runs one side of one case: `sh -c '<cmd> "$@"' -- <args...>`,
// or `sh -c '<cmd>' -- <args...>` when the command already references "$@" or
// "${@}". The run is bounded by execOracleTimeout with process-group cleanup
// and each stream is capped at execOracleMaxOutput bytes.
func runExecOracleCmd(ctx context.Context, cmdStr string, args []string, stdinBytes []byte, runDir, sliceDir, buildDir, caseName string) execOracleRun {
	cctx, cancel := context.WithTimeout(ctx, execOracleTimeout)
	defer cancel()

	shellCmd := cmdStr
	if !strings.Contains(cmdStr, "$@") && !strings.Contains(cmdStr, "${@}") {
		shellCmd = cmdStr + ` "$@"`
	}
	shellArgs := make([]string, 0, 3+len(args))
	shellArgs = append(shellArgs, "-c", shellCmd, "--")
	shellArgs = append(shellArgs, args...)

	cmd := exec.CommandContext(cctx, "sh", shellArgs...)
	configureExecOracleProc(cmd)
	cmd.Dir = runDir
	if stdinBytes == nil {
		cmd.Stdin = bytes.NewReader(nil)
	} else {
		cmd.Stdin = bytes.NewReader(stdinBytes)
	}
	outW := newExecOracleWriter(execOracleMaxOutput)
	errW := newExecOracleWriter(execOracleMaxOutput)
	cmd.Stdout = outW
	cmd.Stderr = errW
	cmd.Env = execOracleEnv(sliceDir, buildDir, runDir, caseName)

	err := cmd.Run()
	res := execOracleRun{
		Stdout:          outW.String(),
		Stderr:          errW.String(),
		StdoutTruncated: outW.Truncated(),
		StderrTruncated: errW.Truncated(),
	}
	if errors.Is(cctx.Err(), context.DeadlineExceeded) || errors.Is(err, exec.ErrWaitDelay) {
		markCacheInterruption(ctx)
		res.TimedOut = true
		res.ExitCode = -1
		return res
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.ExitCode = ee.ExitCode()
		} else {
			res.ExitCode = -1
			res.StartErr = err
		}
	}
	return res
}

// execOracleWriter keeps at most limit bytes and silently drops the rest, so a
// runaway program can never exhaust Tartarus's own memory.
type execOracleWriter struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func newExecOracleWriter(limit int) *execOracleWriter {
	return &execOracleWriter{limit: limit}
}

func (w *execOracleWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if rem := w.limit - w.buf.Len(); rem > 0 {
		if len(p) <= rem {
			w.buf.Write(p)
		} else {
			w.buf.Write(p[:rem])
			w.truncated = true
		}
	} else if len(p) > 0 {
		w.truncated = true
	}
	return len(p), nil
}

func (w *execOracleWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func (w *execOracleWriter) Truncated() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.truncated
}

// ANSI control sequences removed by the strip_ansi normalization step.
var (
	execOracleCSIRe     = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")
	execOracleOSCRe     = regexp.MustCompile("\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)")
	execOracleCSITailRe = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*$")
	execOracleOSCTailRe = regexp.MustCompile("\x1b\\][^\x07\x1b]*$")
	execOracleESCRe     = regexp.MustCompile("\x1b[@-_]")
	execOracleTmpRe     = regexp.MustCompile(`/tmp/tartarus-[^\s:'",;)\]]+`)
)

// normalizeExecOracleOutput applies the manifest's normalize steps, in the
// order they are declared, to one captured stream.
func normalizeExecOracleOutput(s string, steps []string, runDir, buildDir, sliceDir string) string {
	out := s
	for _, step := range steps {
		switch strings.TrimSpace(step) {
		case "strip_ansi":
			out = stripExecOracleANSI(out)
		case "sort_lines":
			out = sortExecOracleLines(out)
		case "mask_paths":
			out = maskExecOraclePaths(out, runDir, buildDir, sliceDir)
		}
	}
	return out
}

// stripExecOracleANSI removes ANSI CSI and OSC sequences (including trailing
// unterminated sequences) so a coloured banner is not a behavioural difference.
func stripExecOracleANSI(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}
	out := execOracleCSIRe.ReplaceAllString(s, "")
	out = execOracleOSCRe.ReplaceAllString(out, "")
	out = execOracleCSITailRe.ReplaceAllString(out, "")
	out = execOracleOSCTailRe.ReplaceAllString(out, "")
	return execOracleESCRe.ReplaceAllString(out, "")
}

// sortExecOracleLines sorts lines but preserves whether the stream ended with a
// newline, so "a\nb\n" and "a\nb" stay distinguishable.
func sortExecOracleLines(s string) string {
	if s == "" {
		return s
	}
	trailing := strings.HasSuffix(s, "\n")
	body := strings.TrimSuffix(s, "\n")
	lines := strings.Split(body, "\n")
	sort.Strings(lines)
	out := strings.Join(lines, "\n")
	if trailing {
		out += "\n"
	}
	return out
}

// maskExecOraclePaths replaces cleaned and realpath forms of the per-run work
// dir, shared build dir, work root, and slice dir with stable placeholders
// (longest path first so nested paths win), plus remaining Tartarus temp paths.
func maskExecOraclePaths(s, runDir, buildDir, sliceDir string) string {
	type repl struct{ path, placeholder string }
	seen := make(map[string]bool)
	var list []repl
	add := func(p, ph string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if clean != "" && clean != "." && clean != string(os.PathSeparator) && !seen[clean] {
			seen[clean] = true
			list = append(list, repl{clean, ph})
		}
		if real, err := filepath.EvalSymlinks(clean); err == nil && real != "" && !seen[real] {
			seen[real] = true
			list = append(list, repl{real, ph})
		}
	}
	add(buildDir, "<BUILD>")
	add(runDir, "<WORK>")
	if runDir != "" {
		add(filepath.Dir(filepath.Clean(runDir)), "<TMP>")
	}
	add(sliceDir, "<SLICE>")
	sort.SliceStable(list, func(i, j int) bool {
		return len(list[i].path) > len(list[j].path)
	})
	out := s
	for _, r := range list {
		out = strings.ReplaceAll(out, r.path, r.placeholder)
	}
	if tmpDir := strings.TrimRight(os.TempDir(), "/"); tmpDir != "" && tmpDir != "/tmp" {
		if re, err := regexp.Compile(regexp.QuoteMeta(tmpDir) + `/tartarus-[^\s:'",;)\]]+`); err == nil {
			out = re.ReplaceAllString(out, "<TMP>")
		}
	}
	return execOracleTmpRe.ReplaceAllString(out, "<TMP>")
}

// formatExecOracleStreamDiff renders a human-readable first-difference message,
// handling trailing-newline-only discrepancies clearly.
func formatExecOracleStreamDiff(ref, cand string) string {
	if strings.TrimSuffix(ref, "\n") == strings.TrimSuffix(cand, "\n") {
		if strings.HasSuffix(ref, "\n") {
			return "trailing newline differs (reference ends with newline, candidate does not)"
		}
		return "trailing newline differs (reference does not end with newline, candidate does)"
	}
	return fmt.Sprintf("first differing line %d (%s)",
		firstDiffLine(ref, cand), describeExecOracleDiff(ref, cand))
}

// firstDiffLine returns the 1-indexed line of the first difference between two
// streams, 0 when they are equal, and len(shorter)+1 when one is a prefix of the
// other.
func firstDiffLine(ref, cand string) int {
	if ref == cand {
		return 0
	}
	rl := strings.Split(ref, "\n")
	cl := strings.Split(cand, "\n")
	n := len(rl)
	if len(cl) < n {
		n = len(cl)
	}
	for i := 0; i < n; i++ {
		if rl[i] != cl[i] {
			return i + 1
		}
	}
	return n + 1
}

// describeExecOracleDiff renders the first differing line of each side, capped
// so a diagnostic stays readable.
func describeExecOracleDiff(ref, cand string) string {
	line := firstDiffLine(ref, cand)
	return fmt.Sprintf("reference %s, candidate %s",
		execOracleQuoteLine(ref, line), execOracleQuoteLine(cand, line))
}

func execOracleQuoteLine(s string, line int) string {
	lines := strings.Split(s, "\n")
	if line <= 0 || line > len(lines) {
		return "<no line>"
	}
	v := lines[line-1]
	if len(v) > 80 {
		v = v[:80] + "..."
	}
	return fmt.Sprintf("%q", v)
}

func execOracleNormalizeLabel(steps []string) string {
	kept := make([]string, 0, len(steps))
	for _, s := range steps {
		if t := strings.TrimSpace(s); t != "" {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		return "none"
	}
	return strings.Join(kept, ",")
}
