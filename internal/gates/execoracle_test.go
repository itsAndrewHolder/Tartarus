package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// CP 4.11 (M4): exec_oracle gates and the unchanged legacy_oracle contract.
//
// Everything in this file must pass on a plain Linux host: no Docker, no
// toolchain under /opt/tartarus/include, and no compiler. The corpus commands
// are plain /bin/sh + coreutils, and the legacy-oracle assertions only hash and
// mutate files (they never build the oracle binary).

// TestLegacyOracleUnchanged is the CP 4.11 Verify gate: adding exec_oracle must
// leave the legacy_oracle lock protection exactly as it was.
func TestLegacyOracleUnchanged(t *testing.T) {
	src := filepath.Join("..", "..", "examples", "brownfield_legacy_crc")

	m, err := contract.LoadManifest(src)
	if err != nil {
		t.Fatalf("LoadManifest(%s): %v", src, err)
	}
	if m.Mode != "brownfield" {
		t.Fatalf("mode = %q, want brownfield", m.Mode)
	}
	if m.LegacyOracle == nil {
		t.Fatalf("example slice must declare legacy_oracle")
	}
	if m.ExecOracle != nil {
		t.Fatalf("brownfield_legacy_crc must not declare exec_oracle, got %+v", m.ExecOracle)
	}
	if got := m.EffectiveOracleDialect(); got != "gnu11" {
		t.Fatalf("EffectiveOracleDialect() = %q, want gnu11", got)
	}

	// Work on a private copy: the assertions below mutate a locked file and
	// write a lock, which must never touch the checked-in example.
	tmp := t.TempDir()
	copyExecOracleTestTree(t, src, tmp)
	m, err = contract.LoadManifest(tmp)
	if err != nil {
		t.Fatalf("LoadManifest(%s): %v", tmp, err)
	}

	diffLines := []string{"T_DIFF:crc:0x1234"}
	lf, err := contract.ComputeLockWithOracle(tmp, m, diffLines)
	if err != nil {
		t.Fatalf("ComputeLockWithOracle: %v", err)
	}
	if err := contract.WriteLock(tmp, lf); err != nil {
		t.Fatalf("WriteLock: %v", err)
	}

	if len(lf.OracleSourceHashes) != len(m.LegacyOracle.Sources) {
		t.Fatalf("lock pins %d legacy_oracle sources, want %d: %v",
			len(lf.OracleSourceHashes), len(m.LegacyOracle.Sources), lf.OracleSourceHashes)
	}
	if len(lf.OracleDiffLines) != 1 {
		t.Fatalf("OracleDiffLines = %v, want exactly one T_DIFF line", lf.OracleDiffLines)
	}
	if len(lf.ExecOracleCorpusHashes) != 0 {
		t.Fatalf("legacy-only slice must not pin exec_oracle corpus files, got %v", lf.ExecOracleCorpusHashes)
	}

	// A freshly locked legacy slice verifies clean.
	if err := contract.VerifyLock(tmp, m); err != nil {
		t.Fatalf("VerifyLock on a freshly locked slice: %v", err)
	}

	// Mutating the legacy oracle source must still be caught: exec_oracle added
	// nothing and removed nothing from legacy_oracle protection.
	if len(m.LegacyOracle.Sources) == 0 {
		t.Fatalf("legacy_oracle declares no sources")
	}
	oracleSrc := filepath.Join(tmp, filepath.FromSlash(m.LegacyOracle.Sources[0]))
	f, err := os.OpenFile(oracleSrc, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open legacy oracle source %s: %v", oracleSrc, err)
	}
	if _, err := f.WriteString("\n/* cp411 drift */\n"); err != nil {
		f.Close()
		t.Fatalf("mutate legacy oracle source: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close legacy oracle source: %v", err)
	}
	if err := contract.VerifyLock(tmp, m); err == nil {
		t.Fatalf("VerifyLock accepted a mutated legacy_oracle source")
	}

	// ExtractDiffLines keeps the locked T_DIFF lines byte-for-byte (trimmed).
	sample := "oracle booting\r\nnoise line\nT_DIFF:crc:0x1234\r\n  T_DIFF:crc:0xdeadbeef  \n"
	want := []string{"T_DIFF:crc:0x1234", "T_DIFF:crc:0xdeadbeef"}
	got := ExtractDiffLines(sample)
	if len(got) != len(want) {
		t.Fatalf("ExtractDiffLines = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ExtractDiffLines[%d] = %q, want %q (full: %v)", i, got[i], want[i], got)
		}
	}

	// A slice without exec_oracle never runs the exec oracle gate.
	out, ran := RunExecOracle(context.Background(), tmp, m)
	if ran {
		t.Fatalf("RunExecOracle ran on a legacy_oracle-only slice: %+v", out.Gate)
	}
	if len(out.Diags) != 0 {
		t.Fatalf("RunExecOracle produced diagnostics without running: %v", out.Diags)
	}
}

func TestExecOracleNormalizeAndDiff(t *testing.T) {
	const (
		runDir   = "/run/exec-oracle/ref-case"
		buildDir = "/run/exec-oracle/build"
		sliceDir = "/slice/some-example"
	)
	type normalizeCase struct {
		name  string
		in    string
		steps []string
		want  string
	}
	for _, tc := range []normalizeCase{
		{
			name:  "strip_ansi_csi_colors",
			in:    "\x1b[1;31merror:\x1b[0m bad thing\n",
			steps: []string{"strip_ansi"},
			want:  "error: bad thing\n",
		},
		{
			name:  "strip_ansi_osc_title",
			in:    "\x1b]0;tartarus window\x07result=42\n",
			steps: []string{"strip_ansi"},
			want:  "result=42\n",
		},
		{
			name:  "sort_lines_trailing_newline",
			in:    "b\na\nc\n",
			steps: []string{"sort_lines"},
			want:  "a\nb\nc\n",
		},
		{
			name:  "sort_lines_no_trailing_newline",
			in:    "b\na\nc",
			steps: []string{"sort_lines"},
			want:  "a\nb\nc",
		},
		{
			name:  "mask_paths_run_build_slice",
			in:    runDir + "/x " + buildDir + "/y " + sliceDir + "/z\n",
			steps: []string{"mask_paths"},
			want:  "<WORK>/x <BUILD>/y <SLICE>/z\n",
		},
		{
			name:  "mask_paths_tmp",
			in:    "/tmp/tartarus-exec-oracle-1234/cand-case/a.out\n",
			steps: []string{"mask_paths"},
			want:  "<TMP>\n",
		},
		{
			name:  "chained_strip_ansi_then_sort_lines",
			in:    "\x1b[32mb\x1b[0m\na\n",
			steps: []string{"strip_ansi", "sort_lines"},
			want:  "a\nb\n",
		},
		{
			name:  "chained_sort_lines_then_strip_ansi",
			in:    "\x1b[32mb\x1b[0m\na\n",
			steps: []string{"sort_lines", "strip_ansi"},
			want:  "b\na\n",
		},
		{
			name:  "chained_strip_ansi_and_mask_paths",
			in:    "\x1b[31m" + runDir + "/out\x1b[0m\n",
			steps: []string{"strip_ansi", "mask_paths"},
			want:  "<WORK>/out\n",
		},
		{
			name:  "no_steps_is_identity",
			in:    "\x1b[31mraw\x1b[0m b\na\n",
			steps: nil,
			want:  "\x1b[31mraw\x1b[0m b\na\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeExecOracleOutput(tc.in, tc.steps, runDir, buildDir, sliceDir)
			if got != tc.want {
				t.Fatalf("normalizeExecOracleOutput(%q, %v) = %q, want %q", tc.in, tc.steps, got, tc.want)
			}
		})
	}

	type diffCase struct {
		name string
		ref  string
		cand string
		want int
	}
	for _, tc := range []diffCase{
		{name: "equal", ref: "a\nb\n", cand: "a\nb\n", want: 0},
		{name: "equal_empty", ref: "", cand: "", want: 0},
		{name: "first_line_differs", ref: "a\nb\n", cand: "x\nb\n", want: 1},
		{name: "middle_line_differs", ref: "a\nb\nc\n", cand: "a\nX\nc\n", want: 2},
		{name: "extra_trailing_line_in_candidate", ref: "a\nb", cand: "a\nb\nc", want: 3},
		{name: "extra_trailing_line_in_reference", ref: "a\nb\nc", cand: "a\nb", want: 3},
		{name: "trailing_newline_only_differs", ref: "a\nb", cand: "a\nb\n", want: 3},
	} {
		t.Run("firstDiffLine_"+tc.name, func(t *testing.T) {
			if got := firstDiffLine(tc.ref, tc.cand); got != tc.want {
				t.Fatalf("firstDiffLine(%q, %q) = %d, want %d", tc.ref, tc.cand, got, tc.want)
			}
		})
	}
}

func TestExecOracleRunCases(t *testing.T) {
	ctx := context.Background()

	t.Run("nil_exec_oracle_does_not_run", func(t *testing.T) {
		out, ran := RunExecOracle(ctx, t.TempDir(), &contract.Manifest{})
		if ran {
			t.Fatalf("RunExecOracle ran without an exec_oracle declaration: %+v", out.Gate)
		}
		if len(out.Diags) != 0 {
			t.Fatalf("RunExecOracle produced diagnostics without running: %v", out.Diags)
		}
	})

	t.Run("nil_manifest_does_not_run", func(t *testing.T) {
		if _, ran := RunExecOracle(ctx, t.TempDir(), nil); ran {
			t.Fatalf("RunExecOracle ran on a nil manifest")
		}
	})

	t.Run("matching_corpus_passes", func(t *testing.T) {
		// Case 1: argv plus stdin (tee writes its argv file and echoes stdin).
		// Case 2: args file, an input file, an ANSI-coloured banner and the
		//          per-run working directory, so ["strip_ansi", "mask_paths"]
		//          is what makes the two sides agree.
		const (
			teeCmd    = `tee`
			bannerCmd = `printf '` + "\x1b[1;32m" + `OK` + "\x1b[0m" + ` %s\n' "payload-line"; pwd; true`
		)
		sliceDir := execOracleTestSlice(t, "corpus", []execOracleTestCase{
			{name: "case-a", args: "out.txt\n", stdin: "line-from-stdin\n"},
			{
				name:  "case-b",
				args:  "input.txt\n",
				files: map[string]string{"input.txt": "payload\n"},
			},
		})

		m := &contract.Manifest{ExecOracle: &contract.ExecOracle{
			ReferenceCmd: teeCmd,
			CandidateCmd: teeCmd,
			CorpusDir:    "corpus",
		}}
		out, ran := RunExecOracle(ctx, sliceDir, m)
		if !ran {
			t.Fatalf("RunExecOracle did not run on an exec_oracle slice")
		}
		if len(out.Diags) != 0 {
			t.Fatalf("matching corpus produced diagnostics: %v", out.Diags)
		}
		if out.Gate.Status != diag.StatusPass {
			t.Fatalf("gate status = %q, want pass (summary %q)", out.Gate.Status, out.Gate.Summary)
		}

		// Same again with normalizers, plus a command whose output embeds the
		// run dir and ANSI colour.
		m.ExecOracle = &contract.ExecOracle{
			ReferenceCmd: bannerCmd,
			CandidateCmd: bannerCmd,
			CorpusDir:    "corpus",
			Normalize:    []string{"strip_ansi", "mask_paths"},
		}
		out, ran = RunExecOracle(ctx, sliceDir, m)
		if !ran {
			t.Fatalf("RunExecOracle did not run on an exec_oracle slice")
		}
		if len(out.Diags) != 0 {
			t.Fatalf("normalized matching corpus produced diagnostics: %v", out.Diags)
		}
		if out.Gate.Status != diag.StatusPass {
			t.Fatalf("gate status = %q, want pass (summary %q)", out.Gate.Status, out.Gate.Summary)
		}
	})

	t.Run("differing_stdout_fails", func(t *testing.T) {
		sliceDir := execOracleTestSlice(t, "corpus", []execOracleTestCase{
			{name: "case-a", args: ""},
		})
		m := &contract.Manifest{ExecOracle: &contract.ExecOracle{
			ReferenceCmd: `printf 'a\nb\n'; true`,
			CandidateCmd: `printf 'a\nX\n'; true`,
			CorpusDir:    "corpus",
		}}
		out, ran := RunExecOracle(ctx, sliceDir, m)
		if !ran {
			t.Fatalf("RunExecOracle did not run on an exec_oracle slice")
		}
		if out.Gate.Status != diag.StatusFail {
			t.Fatalf("gate status = %q, want fail (summary %q)", out.Gate.Status, out.Gate.Summary)
		}
		d := requireExecOracleDiffDiag(t, out.Diags)
		if !strings.Contains(d.Message, "case-a") {
			t.Fatalf("diagnostic does not name the case: %q", d.Message)
		}
		if !strings.Contains(d.Message, "stdout") {
			t.Fatalf("diagnostic does not name stdout: %q", d.Message)
		}
		if !strings.Contains(d.Message, "first differing line 2") {
			t.Fatalf("diagnostic does not name the 1-indexed differing line: %q", d.Message)
		}
	})

	t.Run("differing_stderr_fails", func(t *testing.T) {
		sliceDir := execOracleTestSlice(t, "corpus", []execOracleTestCase{
			{name: "case-a", args: ""},
		})
		m := &contract.Manifest{ExecOracle: &contract.ExecOracle{
			ReferenceCmd: `printf 'ok\n'; true`,
			CandidateCmd: `printf 'ok\n'; printf 'warn\n' >&2; true`,
			CorpusDir:    "corpus",
		}}
		out, ran := RunExecOracle(ctx, sliceDir, m)
		if !ran {
			t.Fatalf("RunExecOracle did not run on an exec_oracle slice")
		}
		if out.Gate.Status != diag.StatusFail {
			t.Fatalf("gate status = %q, want fail (summary %q)", out.Gate.Status, out.Gate.Summary)
		}
		d := requireExecOracleDiffDiag(t, out.Diags)
		if !strings.Contains(d.Message, "stderr") {
			t.Fatalf("diagnostic does not name stderr: %q", d.Message)
		}
		if strings.Contains(d.Message, "stdout") {
			t.Fatalf("stdout differed but only stderr should: %q", d.Message)
		}
	})

	t.Run("differing_exit_status_fails", func(t *testing.T) {
		sliceDir := execOracleTestSlice(t, "corpus", []execOracleTestCase{
			{name: "case-a", args: ""},
		})
		m := &contract.Manifest{ExecOracle: &contract.ExecOracle{
			ReferenceCmd: `true`,
			CandidateCmd: `false`,
			CorpusDir:    "corpus",
		}}
		out, ran := RunExecOracle(ctx, sliceDir, m)
		if !ran {
			t.Fatalf("RunExecOracle did not run on an exec_oracle slice")
		}
		if out.Gate.Status != diag.StatusFail {
			t.Fatalf("gate status = %q, want fail (summary %q)", out.Gate.Status, out.Gate.Summary)
		}
		d := requireExecOracleDiffDiag(t, out.Diags)
		if !strings.Contains(d.Message, "exit status") {
			t.Fatalf("diagnostic does not name the exit status: %q", d.Message)
		}
		if !strings.Contains(d.Message, "reference exited 0, candidate exited 1") {
			t.Fatalf("diagnostic does not report both exit codes: %q", d.Message)
		}
	})
}

// execOracleTestCase describes one corpus case directory built on disk.
type execOracleTestCase struct {
	name  string
	args  string
	stdin string
	files map[string]string
}

// execOracleTestSlice builds a throwaway slice root holding corpusDir and the
// given case directories. Every case gets a regular args file, as the contract
// requires.
func execOracleTestSlice(t *testing.T, corpusDir string, cases []execOracleTestCase) string {
	t.Helper()
	root := t.TempDir()
	for _, c := range cases {
		dir := filepath.Join(root, corpusDir, c.name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create case dir %s: %v", dir, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "args"), []byte(c.args), 0o644); err != nil {
			t.Fatalf("write args for %s: %v", c.name, err)
		}
		if c.stdin != "" {
			if err := os.WriteFile(filepath.Join(dir, "stdin"), []byte(c.stdin), 0o644); err != nil {
				t.Fatalf("write stdin for %s: %v", c.name, err)
			}
		}
		for name, body := range c.files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatalf("write %s for %s: %v", name, c.name, err)
			}
		}
	}
	return root
}

// requireExecOracleDiffDiag returns the single T-L0-EXEC-ORACLE-DIFF diagnostic.
func requireExecOracleDiffDiag(t *testing.T, diags []diag.Diagnostic) diag.Diagnostic {
	t.Helper()
	var found []diag.Diagnostic
	for _, d := range diags {
		if d.RuleID == "T-L0-EXEC-ORACLE-DIFF" {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want exactly one T-L0-EXEC-ORACLE-DIFF diagnostic, got %d: %v", len(found), diags)
	}
	return found[0]
}

// copyExecOracleTestTree copies a slice tree into dst, skipping symlinks so the
// copy is always self-contained.
func copyExecOracleTestTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, path)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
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
			return nil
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
	if err != nil {
		t.Fatalf("copy slice tree %s -> %s: %v", src, dst, err)
	}
}

func TestExecOracleFixturesAndGateClassification(t *testing.T) {
	if got := Classify("L0-exec-oracle", contract.CompliancePortable).Mode; got != ModeRequired {
		t.Fatalf("Classify(L0-exec-oracle, portable) = %q, want %q", got, ModeRequired)
	}
	if got := Classify("L0-exec-oracle", "c99_strict").Mode; got != ModeRequired {
		t.Fatalf("Classify(L0-exec-oracle, c99_strict) = %q, want %q", got, ModeRequired)
	}
	for _, sub := range []string{"pass", "diff"} {
		dir := filepath.Join("..", "..", "testdata", "exec_oracle", sub)
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatalf("LoadManifest(%s): %v", dir, err)
		}
		if m.ExecOracle == nil || m.LegacyOracle != nil {
			t.Fatalf("%s: expected ExecOracle != nil and LegacyOracle == nil", dir)
		}
		if err := contract.VerifyLock(dir, m); err != nil {
			t.Fatalf("VerifyLock(%s): %v", dir, err)
		}
	}
	if got := formatExecOracleStreamDiff("a\nb\n", "a\nb"); !strings.Contains(got, "trailing newline differs") {
		t.Fatalf("formatExecOracleStreamDiff trailing newline = %q", got)
	}
}
