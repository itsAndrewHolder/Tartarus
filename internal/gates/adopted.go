package gates

import (
	"context"
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// AdoptedBaselineFilename is the baseline file written by `tartarus adopt`
// and consumed by CP 4.10's shrink-only adopted ratchet.
const AdoptedBaselineFilename = contract.AdoptedBaselineFilename

const (
	adoptCommandTimeout = 120 * time.Second
	adoptFuzzTimeout    = 30 * time.Second
	adoptBaselineSchema = contract.AdoptedBaselineSchema
)

// AdoptOptions configures an in-sandbox adopted-mode verification run (CP 4.9).
type AdoptOptions struct {
	HostDir     string           // optional host path for rebasing absolute compdb paths
	FuzzHarness string           // relative harness path inside projectDir; empty = fuzzing disabled
	Baseline    *AdoptedBaseline // optional pre-loaded baseline for diffing
}

// AdoptedBaseline is contract.AdoptedBaseline: the per-rule finding counts,
// oracle exit code, and LSan leak count written to .tartarus-adopted.json
// (CP 4.9, consumed by CP 4.10).
type AdoptedBaseline = contract.AdoptedBaseline

// AdoptUnit describes one language-split unit in an adopted project:
//   - kind="adopted_c": adopted C translation units (no tier, no MISRA claim)
//   - kind="slice":     sibling cxx*_strict / gnu++*_linux slice verified by 4.6b (real findings, claim="none")
//   - kind="passenger": pre-C++17 or unsupported C++ TU, compiled and linked as-is, never linted, no tier
type AdoptUnit struct {
	Name        string            `json:"name"`
	Kind        string            `json:"kind"`
	Language    string            `json:"language"`
	Tier        string            `json:"tier,omitempty"`
	Claim       string            `json:"claim,omitempty"`
	ClaimReason string            `json:"claim_reason,omitempty"`
	Std         string            `json:"std,omitempty"`
	Sources     []string          `json:"sources"`
	Reason      string            `json:"reason,omitempty"`
	SliceDir    string            `json:"slice_dir,omitempty"`
	Status      string            `json:"status"`
	Gates       []diag.GateResult `json:"gates,omitempty"`
	Diagnostics []diag.Diagnostic `json:"diagnostics,omitempty"`
}

// AdoptFuzzDiff compares an opt-in fuzz run against the recorded baseline.
type AdoptFuzzDiff struct {
	HasBaseline     bool `json:"has_baseline"`
	PreviousCrashes int  `json:"previous_crashes"`
	CurrentCrashes  int  `json:"current_crashes"`
	DeltaCrashes    int  `json:"delta_crashes"`
	Regressed       bool `json:"regressed"`
}

// AdoptFuzzReport records opt-in adopted fuzzing (Q8: off by default).
type AdoptFuzzReport struct {
	Enabled      bool           `json:"enabled"`
	Harness      string         `json:"harness,omitempty"`
	Runs         int            `json:"runs,omitempty"`
	Crashes      int            `json:"crashes"`
	ExitCode     int            `json:"exit_code"`
	BaselineDiff *AdoptFuzzDiff `json:"baseline_diff,omitempty"`
	Summary      string         `json:"summary,omitempty"`
}

// AdoptReport is the structured JSON payload returned by `tartarus adopt --json`.
type AdoptReport struct {
	ReportSchema  int                         `json:"report_schema"`
	Status        string                      `json:"status"`
	Phase         string                      `json:"phase"`
	Project       string                      `json:"project"`
	Dir           string                      `json:"dir"`
	Claim         string                      `json:"claim"`
	ClaimReason   string                      `json:"claim_reason"`
	OracleExit    int                         `json:"oracle_exit"`
	LeakCount     int                         `json:"leak_count"`
	RuleCounts    map[string]int              `json:"rule_counts"`
	BaselinePath  string                      `json:"baseline_path,omitempty"`
	Ratchet       *diag.RatchetSummary        `json:"ratchet,omitempty"`
	RatchetDeltas []contract.AdoptedRuleDelta `json:"ratchet_deltas,omitempty"`
	Units         []AdoptUnit                 `json:"units"`
	Fuzz          *AdoptFuzzReport            `json:"fuzz"`
	Gates         []diag.GateResult           `json:"gates"`
	Diagnostics   []diag.Diagnostic           `json:"diagnostics"`
	Summary       *diag.Summary               `json:"summary,omitempty"`
	Error         string                      `json:"error,omitempty"`
}

// Baseline extracts the persistable .tartarus-adopted.json snapshot from r.
func (r AdoptReport) Baseline() AdoptedBaseline {
	rc := make(map[string]int, len(r.RuleCounts))
	for k, v := range r.RuleCounts {
		if v > 0 {
			rc[k] = v
		}
	}
	var cxxSlices, passengers []string
	for _, u := range r.Units {
		switch u.Kind {
		case "slice":
			cxxSlices = append(cxxSlices, fmt.Sprintf("%s:%s", u.Name, u.Tier))
		case "passenger":
			passengers = append(passengers, u.Name)
		}
	}
	sort.Strings(cxxSlices)
	sort.Strings(passengers)
	b := AdoptedBaseline{
		SchemaVersion: adoptBaselineSchema,
		Project:       r.Project,
		OracleExit:    r.OracleExit,
		LeakCount:     r.LeakCount,
		RuleCounts:    rc,
		CxxSlices:     cxxSlices,
		Passengers:    passengers,
	}
	if r.Fuzz != nil && r.Fuzz.Enabled {
		b.FuzzHarness = r.Fuzz.Harness
		b.FuzzCrashes = r.Fuzz.Crashes
	}
	return b
}

// FormatHuman renders an AdoptReport for terminal output.
func (r AdoptReport) FormatHuman() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tartarus [adopt] project=%s status=%s\n", r.Project, strings.ToUpper(r.Status))
	fmt.Fprintf(&b, "  claim: %s (%s)\n", r.Claim, r.ClaimReason)
	fmt.Fprintf(&b, "  oracle_exit: %d  leak_count: %d\n", r.OracleExit, r.LeakCount)
	if r.BaselinePath != "" {
		fmt.Fprintf(&b, "  baseline: %s\n", r.BaselinePath)
	}
	if r.Ratchet != nil {
		hasRegression := r.Status != diag.StatusPass
		for _, d := range r.RatchetDeltas {
			if d.Delta > 0 {
				hasRegression = true
				break
			}
		}
		switch {
		case hasRegression:
			fmt.Fprintf(&b, "  ratchet: %d adopted finding(s) — regression(s) recorded, baseline NOT updated\n", r.Ratchet.BaselineAfter)
		case r.Ratchet.DebtCleared && r.Ratchet.ShrunkBy > 0:
			fmt.Fprintf(&b, "  ratchet: %d -> 0 adopted finding(s) — debt cleared\n", r.Ratchet.BaselineBefore)
		case r.Ratchet.ShrunkBy > 0:
			fmt.Fprintf(&b, "  ratchet: %d -> %d adopted finding(s) (shrunk by %d)\n",
				r.Ratchet.BaselineBefore, r.Ratchet.BaselineAfter, r.Ratchet.ShrunkBy)
		default:
			fmt.Fprintf(&b, "  ratchet: %d adopted finding(s), unchanged (shrink-only)\n", r.Ratchet.BaselineAfter)
		}
	}
	if len(r.RatchetDeltas) > 0 {
		b.WriteString("  ratchet deltas:\n")
		for _, d := range r.RatchetDeltas {
			kind := "improved"
			if d.Delta > 0 {
				kind = "regressed"
			}
			fmt.Fprintf(&b, "    %-28s %d -> %d (%+d) %s\n", d.RuleID, d.Before, d.After, d.Delta, kind)
		}
	}
	if r.Error != "" {
		fmt.Fprintf(&b, "  error: %s\n", r.Error)
	}
	if len(r.Units) > 0 {
		b.WriteString("\nUnits:\n")
		for _, u := range r.Units {
			switch u.Kind {
			case "slice":
				fmt.Fprintf(&b, "  [slice] %s (%s, claim=%s): %d source(s), %d finding(s)\n",
					u.Name, u.Tier, u.Claim, len(u.Sources), len(u.Diagnostics))
			case "passenger":
				fmt.Fprintf(&b, "  [passenger] %s (unlinted, no tier): %s — %s\n",
					u.Name, strings.Join(u.Sources, ", "), u.Reason)
			default:
				fmt.Fprintf(&b, "  [%s] %s (%s, claim=%s): %d source(s)\n",
					u.Kind, u.Name, u.Language, u.Claim, len(u.Sources))
			}
		}
	}
	if r.Fuzz != nil {
		if !r.Fuzz.Enabled {
			b.WriteString("\nFuzz: disabled (pass --fuzz <harness> to run)\n")
		} else {
			fmt.Fprintf(&b, "\nFuzz: enabled harness=%s runs=%d crashes=%d exit=%d\n",
				r.Fuzz.Harness, r.Fuzz.Runs, r.Fuzz.Crashes, r.Fuzz.ExitCode)
			if r.Fuzz.BaselineDiff != nil {
				fmt.Fprintf(&b, "  baseline_diff: has_baseline=%v prev=%d cur=%d delta=%+d regressed=%v\n",
					r.Fuzz.BaselineDiff.HasBaseline, r.Fuzz.BaselineDiff.PreviousCrashes,
					r.Fuzz.BaselineDiff.CurrentCrashes, r.Fuzz.BaselineDiff.DeltaCrashes,
					r.Fuzz.BaselineDiff.Regressed)
			}
		}
	}
	if len(r.Gates) > 0 {
		b.WriteString("\nGates:\n")
		for _, g := range r.Gates {
			fmt.Fprintf(&b, "  %-24s %-7s %s\n", g.Name, strings.ToUpper(g.Status), g.Summary)
		}
	}
	if len(r.Diagnostics) > 0 {
		b.WriteString("\nDiagnostics:\n")
		for _, d := range r.Diagnostics {
			loc := d.File
			if d.Line > 0 {
				loc = fmt.Sprintf("%s:%d", loc, d.Line)
			}
			if loc != "" {
				fmt.Fprintf(&b, "  [%s] %s (%s): %s\n", d.RuleID, loc, d.Gate, d.Message)
			} else {
				fmt.Fprintf(&b, "  [%s] (%s): %s\n", d.RuleID, d.Gate, d.Message)
			}
		}
	}
	return b.String()
}

// LoadAdoptedBaseline reads .tartarus-adopted.json from projectDir.
// Returns (nil, nil) if the baseline file does not exist yet.
func LoadAdoptedBaseline(projectDir string) (*AdoptedBaseline, error) {
	return contract.LoadAdoptedBaseline(projectDir)
}

// WriteAdoptedBaseline atomically writes .tartarus-adopted.json inside projectDir.
func WriteAdoptedBaseline(projectDir string, b AdoptedBaseline) (string, error) {
	return contract.WriteAdoptedBaseline(projectDir, b)
}

var (
	lsanSummaryRe  = regexp.MustCompile(`SUMMARY:\s*(?:AddressSanitizer|LeakSanitizer):[^\n]*leaked in\s+(\d+)\s+allocation`)
	lsanBlockRe    = regexp.MustCompile(`(?m)^(?:Direct|Indirect) leak of \d+ byte`)
	mainDefRe      = regexp.MustCompile(`(?m)\bmain\s*\(`)
	fuzzEntryRe    = regexp.MustCompile(`\bLLVMFuzzerTestOneInput\b`)
	libFuzzerRunRe = regexp.MustCompile(`Done\s+(\d+)\s+runs`)
)

// ParseLSanLeakCount extracts the number of leaked allocations from LSan/ASan output.
func ParseLSanLeakCount(out string) int {
	// CP 9.13h: a test command may run several processes, and each prints its
	// own report. A report that was cut before its summary counts as one leak.
	reports, total := 0, 0
	for _, m := range lsanSummaryRe.FindAllStringSubmatch(out, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			reports++
			total += n
		}
	}
	if total > 0 {
		return total + max(0, strings.Count(out, "ERROR: LeakSanitizer")-reports)
	}
	if blocks := lsanBlockRe.FindAllString(out, -1); len(blocks) > 0 {
		return len(blocks)
	}
	if strings.Contains(out, "ERROR: LeakSanitizer") {
		return 1
	}
	return 0
}

type adoptTU struct {
	entry     CompdbEntry
	lang      string // "c" or "c++"
	absFile   string // inside workDir
	relFile   string // relative to workDir, slash-normalized
	absDir    string // entry directory inside workDir
	flags     compdbFlags
	linkFlags []string
}

// RunAdopt runs adopted-mode whole-project verification inside the sandbox (CP 4.9).
// It copies projectDir into a writable temp dir under /tmp so /workspace/src stays :ro,
// builds from compile_commands.json (and optional build_cmd), runs test_cmd as oracle,
// rebuilds C TUs with ASan/UBSan/LSan + -fanalyzer, splits C++ TUs into sibling
// cxx*_strict slices vs unlinted pre-C++17 passengers, and runs opt-in fuzzing only
// when opts.FuzzHarness is non-empty.
func RunAdopt(ctx context.Context, projectDir string, opts AdoptOptions) AdoptReport {
	rep := AdoptReport{
		ReportSchema: diag.ReportSchemaVersion,
		Status:       diag.StatusFail,
		Phase:        diag.PhaseAdopt,
		Dir:          projectDir,
		Claim:        "none",
		ClaimReason:  "adopted projects carry no compliance tier or MISRA claim",
		OracleExit:   -1,
		RuleCounts:   map[string]int{},
		Units:        []AdoptUnit{},
		Fuzz:         &AdoptFuzzReport{Enabled: false},
		Gates:        []diag.GateResult{},
		Diagnostics:  []diag.Diagnostic{},
	}

	m, err := contract.LoadManifestInSandbox(projectDir)
	if err != nil {
		return adoptFail(rep, "adopt-manifest", "T-ADOPT-MANIFEST", contract.ManifestFilename, err.Error())
	}
	rep.Project = m.Name
	if m.Mode != contract.ModeAdopted || m.Adopted == nil {
		return adoptFail(rep, "adopt-manifest", "T-ADOPT-MANIFEST", contract.ManifestFilename,
			fmt.Sprintf("manifest mode is %q; tartarus adopt requires mode='adopted' with an adopted config block", m.Mode))
	}

	baseline := opts.Baseline
	if baseline == nil {
		if loaded, lerr := LoadAdoptedBaseline(projectDir); lerr == nil && loaded != nil {
			baseline = loaded
		}
	}

	workDir, err := os.MkdirTemp("", "tartarus-adopt-work-*")
	if err != nil {
		return adoptFail(rep, "adopt-setup", "T-ADOPT-BUILD", "", fmt.Sprintf("create sandbox workdir: %v", err))
	}
	defer os.RemoveAll(workDir)

	if err := copyDirTree(projectDir, workDir); err != nil {
		return adoptFail(rep, "adopt-setup", "T-ADOPT-BUILD", "", fmt.Sprintf("copy project into sandbox workdir: %v", err))
	}

	baseEnv := mergeAdoptEnv(os.Environ(), m.Adopted.Env)

	// Optional upstream build_cmd (inside sandbox workDir, never host).
	if strings.TrimSpace(m.Adopted.BuildCmd) != "" {
		bStart := time.Now()
		res := runCmd(ctx, adoptCommandTimeout, baseEnv, workDir, "sh", "-c", m.Adopted.BuildCmd)
		dur := time.Since(bStart).Milliseconds()
		if res.ExitCode != 0 {
			msg := trimAdoptOutput(res.Stdout, res.Stderr)
			rep.Gates = append(rep.Gates, diag.GateResult{
				Name: "adopt-build-cmd", Status: diag.StatusFail, DurationMs: dur,
				Summary: fmt.Sprintf("build_cmd exited %d", res.ExitCode),
			})
			rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-build-cmd", "sh", "T-ADOPT-BUILD", "", msg))
			return finalizeAdoptReport(rep)
		}
		rep.shown(diag.GateResult{Name: "adopt-build-cmd", DurationMs: dur, Summary: "build_cmd succeeded inside sandbox"},
			[]string{"build_cmd"}, []string{"build_cmd"}, nil)
	}

	// Parse compile_commands.json inside workDir (rejecting path traversal).
	compdbRel := strings.TrimSpace(m.Adopted.Compdb)
	if compdbRel == "" {
		compdbRel = "compile_commands.json"
	}
	cleanCompdb := filepath.Clean(compdbRel)
	if filepath.IsAbs(cleanCompdb) || cleanCompdb == ".." || strings.HasPrefix(cleanCompdb, ".."+string(filepath.Separator)) {
		return adoptFail(rep, "adopt-compdb", "T-L0-COMPDB", compdbRel,
			fmt.Sprintf("adopted.compdb %q must be a relative path inside the project directory", compdbRel))
	}
	compdbPath := filepath.Join(workDir, cleanCompdb)
	compdbData, err := os.ReadFile(compdbPath)
	if err != nil {
		return adoptFail(rep, "adopt-compdb", "T-L0-COMPDB", compdbRel, fmt.Sprintf("read %s: %v", compdbRel, err))
	}
	entries, err := ParseCompdb(compdbData)
	if err != nil {
		return adoptFail(rep, "adopt-compdb", "T-L0-COMPDB", compdbRel, err.Error())
	}

	tus, err := resolveAdoptTUs(entries, filepath.Dir(compdbPath), workDir, opts.HostDir)
	if err != nil {
		return adoptFail(rep, "adopt-compdb", "T-L0-COMPDB", compdbRel, err.Error())
	}

	var cTUs, cxxTUs []adoptTU
	for _, tu := range tus {
		if tu.lang == "c++" {
			cxxTUs = append(cxxTUs, tu)
		} else {
			cTUs = append(cTUs, tu)
		}
	}

	// Classify C++ TUs up front so passengers are tracked cleanly during build.
	type cxxClassification struct {
		tu          adoptTU
		isPassenger bool
		tier        string
		reason      string
	}
	cxxClasses := make([]cxxClassification, 0, len(cxxTUs))
	for _, tu := range cxxTUs {
		tier, isPass, reason := classifyAdoptedCxxTU(ctx, workDir, baseEnv, tu)
		cxxClasses = append(cxxClasses, cxxClassification{
			tu:          tu,
			isPassenger: isPass,
			tier:        tier,
			reason:      reason,
		})
	}

	// Stage 1: Build every TU from compdb inside workDir and link target binary if build_cmd was omitted.
	buildStart := time.Now()
	targetBinRel := inferTargetBinaryRel(m.Adopted.TestCmd)
	passengerStatus := map[string]bool{}
	passengerErrMsg := map[string]string{}
	var objs, built, unbuilt []string
	var linkFlags []string
	buildOK := true
	want := make([]string, len(tus))
	for i, tu := range tus {
		want[i] = tu.relFile
	}
	// made holds a compiler that reports no error to the file it had to write.
	made := func(item, path string, built, unbuilt *[]string) {
		if f, err := elf.Open(path); err != nil {
			*unbuilt = append(*unbuilt, "no error, but nothing was built from "+item+": "+err.Error())
		} else {
			_ = f.Close()
			*built = append(*built, item)
		}
	}

	objDir := filepath.Join(workDir, ".tartarus-adopt-obj")
	if err := os.MkdirAll(objDir, 0o755); err != nil {
		return adoptFail(rep, "adopt-build", "T-ADOPT-BUILD", "", err.Error())
	}

	for i, tu := range tus {
		obj := filepath.Join(objDir, fmt.Sprintf("tu_%03d.o", i))
		driver := "gcc"
		if tu.lang == "c++" {
			driver = "g++"
		}
		args := buildCompileArgs(tu, workDir, opts.HostDir, nil)
		args = append(args, "-c", tu.absFile, "-o", obj)
		res := runCmd(ctx, CompileTimeout, baseEnv, tu.absDir, driver, args...)
		if res.ExitCode != 0 {
			buildOK = false
			rule := "T-ADOPT-BUILD"
			for _, cc := range cxxClasses {
				if cc.tu.relFile == tu.relFile && cc.isPassenger {
					rule = "T-ADOPT-PASSENGER"
					passengerStatus[tu.relFile] = false
					passengerErrMsg[tu.relFile] = trimAdoptOutput(res.Stdout, res.Stderr)
					break
				}
			}
			rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-build", driver, rule, tu.relFile,
				fmt.Sprintf("compile %s failed (exit %d): %s", tu.relFile, res.ExitCode, trimAdoptOutput(res.Stdout, res.Stderr))))
			continue
		}
		passengerStatus[tu.relFile] = true
		objs = append(objs, obj)
		made(tu.relFile, obj, &built, &unbuilt)
		for _, lf := range tu.linkFlags {
			linkFlags = adoptAppendUnique(linkFlags, lf)
		}
	}

	buildWant := slices.Clone(want)
	if buildOK && strings.TrimSpace(m.Adopted.BuildCmd) == "" {
		linkDriver := "gcc"
		if len(cxxTUs) > 0 {
			linkDriver = "g++"
		}
		targetAbs := filepath.Join(workDir, targetBinRel)
		if isExistingNonELFFile(targetAbs) {
			buildOK = false
			rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-build", linkDriver, "T-ADOPT-BUILD", targetBinRel,
				fmt.Sprintf("refusing to overwrite existing non-ELF file %q inferred from test_cmd; specify adopted.build_cmd explicitly", targetBinRel)))
		} else {
			_ = os.MkdirAll(filepath.Dir(targetAbs), 0o755)
			lArgs := append([]string{}, objs...)
			lArgs = append(lArgs, "-o", targetAbs)
			lArgs = append(lArgs, linkFlags...)
			lRes := runCmd(ctx, CompileTimeout, baseEnv, workDir, linkDriver, lArgs...)
			if lRes.ExitCode != 0 {
				buildOK = false
				rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-build", linkDriver, "T-ADOPT-BUILD", "",
					fmt.Sprintf("link %s failed (exit %d): %s", targetBinRel, lRes.ExitCode, trimAdoptOutput(lRes.Stdout, lRes.Stderr))))
			}
			buildWant = append(buildWant, "program "+targetBinRel)
			made("program "+targetBinRel, targetAbs, &built, &unbuilt)
		}
	}

	buildGateStatus := statusRan
	buildGateSummary := fmt.Sprintf("built %d TU(s) from %s inside sandbox", len(tus), compdbRel)
	if !buildOK {
		buildGateStatus = diag.StatusFail
		buildGateSummary = "compdb build failed inside sandbox"
	}
	if !rep.shown(diag.GateResult{
		Name: "adopt-build", Status: buildGateStatus, DurationMs: time.Since(buildStart).Milliseconds(),
		Summary: buildGateSummary,
	}, buildWant, built, unbuilt) {
		return finalizeAdoptReport(rep)
	}

	// Stage 2: Run upstream test_cmd as oracle inside workDir.
	oracleStart := time.Now()
	oracleRes := runCmd(ctx, adoptCommandTimeout, baseEnv, workDir, "sh", "-c", m.Adopted.TestCmd)
	rep.OracleExit = oracleRes.ExitCode
	oracleStatus := statusRan
	oracleSummary := fmt.Sprintf("test_cmd exited 0")
	if oracleRes.ExitCode != 0 {
		oracleStatus = diag.StatusFail
		oracleSummary = fmt.Sprintf("test_cmd exited %d", oracleRes.ExitCode)
		rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-oracle", "sh", "T-ADOPT-ORACLE", "",
			fmt.Sprintf("test_cmd %q exited %d: %s", m.Adopted.TestCmd, oracleRes.ExitCode, trimAdoptOutput(oracleRes.Stdout, oracleRes.Stderr))))
	}
	rep.shown(diag.GateResult{
		Name: "adopt-oracle", Status: oracleStatus, DurationMs: time.Since(oracleStart).Milliseconds(),
		Summary: oracleSummary,
	}, []string{"test_cmd"}, []string{"test_cmd"}, nil)

	// Stage 3: Rebuild C TUs with ASan/UBSan/LSan, link with C++ TUs, and run test_cmd.
	sanStart := time.Now()
	sanOK := true
	var sanSeen, sanLost []string
	sanWorkDir, serr := os.MkdirTemp("", "tartarus-adopt-san-*")
	sanProof, perr := os.MkdirTemp("", "tartarus-adopt-ran-*")
	if perr == nil {
		defer os.RemoveAll(sanProof)
	}
	if serr = errors.Join(serr, perr); serr != nil {
		sanOK = false
		rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-sanitizers", "gcc", "T-ADOPT-BUILD", "", serr.Error()))
	} else {
		defer os.RemoveAll(sanWorkDir)
		if cerr := copyDirTree(workDir, sanWorkDir); cerr != nil {
			sanOK = false
			rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-sanitizers", "gcc", "T-ADOPT-BUILD", "", cerr.Error()))
		} else {
			sanObjDir := filepath.Join(sanWorkDir, ".tartarus-adopt-san-obj")
			_ = os.MkdirAll(sanObjDir, 0o755)
			var sanObjs []string
			sanExtraC := []string{"-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined", "-fno-sanitize-recover=all"}
			sanExtraCxx := []string{"-O1", "-g"}
			for i, tu := range tus {
				sanFile := rebaseIntoDir(tu.absFile, workDir, sanWorkDir)
				sanDir := rebaseIntoDir(tu.absDir, workDir, sanWorkDir)
				obj := filepath.Join(sanObjDir, fmt.Sprintf("san_%03d.o", i))
				driver := "gcc"
				extra := sanExtraC
				if tu.lang == "c++" {
					driver = "g++"
					extra = sanExtraCxx
				}
				args := buildCompileArgs(tu, sanWorkDir, opts.HostDir, extra)
				args = append(args, "-c", sanFile, "-o", obj)
				res := runCmd(ctx, CompileTimeout, baseEnv, sanDir, driver, args...)
				if res.ExitCode != 0 {
					sanOK = false
					rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-sanitizers", driver, "T-ADOPT-BUILD", tu.relFile,
						fmt.Sprintf("sanitizer compile %s failed (exit %d): %s", tu.relFile, res.ExitCode, trimAdoptOutput(res.Stdout, res.Stderr))))
					continue
				}
				sanObjs = append(sanObjs, obj)
				made(tu.relFile, obj, &sanSeen, &sanLost)
			}
			if sanOK {
				linkDriver := "gcc"
				if len(cxxTUs) > 0 {
					linkDriver = "g++"
				}
				sanTarget := filepath.Join(sanWorkDir, targetBinRel)
				if isExistingNonELFFile(sanTarget) {
					sanOK = false
					rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-sanitizers", linkDriver, "T-ADOPT-BUILD", targetBinRel,
						fmt.Sprintf("refusing to overwrite existing non-ELF file %q during sanitizer link; specify adopted.build_cmd", targetBinRel)))
				} else {
					_ = os.MkdirAll(filepath.Dir(sanTarget), 0o755)
					lArgs := []string{"-fsanitize=address,undefined"}
					lArgs = append(lArgs, sanObjs...)
					if mark, err := sanitizedRunMark(ctx, baseEnv, sanProof); err != nil {
						sanLost = append(sanLost, err.Error())
					} else {
						lArgs = append(lArgs, mark)
					}
					lArgs = append(lArgs, "-o", sanTarget)
					lArgs = append(lArgs, linkFlags...)
					lRes := runCmd(ctx, CompileTimeout, baseEnv, sanWorkDir, linkDriver, lArgs...)
					if lRes.ExitCode != 0 {
						sanOK = false
						rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-sanitizers", linkDriver, "T-ADOPT-BUILD", "",
							fmt.Sprintf("sanitizer link failed (exit %d): %s", lRes.ExitCode, trimAdoptOutput(lRes.Stdout, lRes.Stderr))))
					}
					if missing := sanitizerMissing("asan_ubsan", sanTarget); missing != nil {
						sanLost = append(sanLost, missing...)
					} else {
						sanSeen = append(sanSeen, "program "+targetBinRel)
					}
				}
			}
			if sanOK {
				// CP 9.13i: test_cmd may throw the program's output and status away.
				report := ":log_path=" + filepath.Join(sanProof, "report")
				sanEnv := withSymbolizer(setGateEnv(baseEnv, map[string]string{
					"ASAN_OPTIONS":  "detect_leaks=1:strict_string_checks=1:detect_stack_use_after_return=1:exitcode=1" + report,
					"UBSAN_OPTIONS": "print_stacktrace=1:halt_on_error=1",
					"LSAN_OPTIONS":  "exitcode=1:report_objects=0" + report,
				}))
				sRes := runCmd(ctx, adoptCommandTimeout, sanEnv, sanWorkDir, "sh", "-c", m.Adopted.TestCmd)
				reports, _ := filepath.Glob(filepath.Join(sanProof, "report.*"))
				for _, path := range reports {
					text, err := os.ReadFile(path)
					if err != nil {
						sanLost = append(sanLost, err.Error())
					}
					if said := string(text); strings.TrimSpace(said) != "" && !strings.Contains(said, "ERROR: ") && !strings.Contains(said, "runtime error:") {
						sanLost = append(sanLost, "a sanitizer could not judge the program: "+firstLine(strings.TrimSpace(said)))
					}
					sRes.Stderr = string(text) + "\n" + sRes.Stderr
				}
				if _, err := os.Stat(filepath.Join(sanProof, "ran")); err != nil {
					sanOK = false
					d := adoptDiag("adopt-sanitizers", "tartarus", "T-ADOPT-ORACLE", "",
						fmt.Sprintf("test_cmd %q did not run the program %q as it was built with the sanitizers, so they judged nothing", m.Adopted.TestCmd, targetBinRel))
					d.Hint = "Start test_cmd with the path of the program, such as \"./test_kv\", and do not let it build the program again."
					rep.Diagnostics = append(rep.Diagnostics, d)
				}
				combined := sRes.Stdout + "\n" + sRes.Stderr
				rep.LeakCount = ParseLSanLeakCount(combined)
				hasASan := strings.Contains(combined, "ERROR: AddressSanitizer")
				hasUBSan := strings.Contains(combined, "runtime error:")
				hasLSan := rep.LeakCount > 0 || strings.Contains(combined, "ERROR: LeakSanitizer")
				if hasLSan {
					sanOK = false
					d := sanitizerDiagnostic("adopt-sanitizers", "lsan", "T-ADOPT-LSAN", sRes.Stdout, sRes.Stderr, sRes.ExitCode, sanWorkDir)
					d.File = cleanAdoptRelPath(d.File, sanWorkDir)
					rep.Diagnostics = append(rep.Diagnostics, d)
					rep.RuleCounts[d.RuleID]++
				}
				if hasASan {
					sanOK = false
					d := sanitizerDiagnostic("adopt-sanitizers", "asan", "T-ADOPT-ASAN", sRes.Stdout, sRes.Stderr, sRes.ExitCode, sanWorkDir)
					d.File = cleanAdoptRelPath(d.File, sanWorkDir)
					rep.Diagnostics = append(rep.Diagnostics, d)
					rep.RuleCounts[d.RuleID]++
				}
				if hasUBSan {
					sanOK = false
					d := sanitizerDiagnostic("adopt-sanitizers", "ubsan", "T-ADOPT-UBSAN", sRes.Stdout, sRes.Stderr, sRes.ExitCode, sanWorkDir)
					d.File = cleanAdoptRelPath(d.File, sanWorkDir)
					rep.Diagnostics = append(rep.Diagnostics, d)
					rep.RuleCounts[d.RuleID]++
				}
				if sRes.ExitCode != 0 && !hasLSan && !hasASan && !hasUBSan {
					sanOK = false
					rep.Diagnostics = append(rep.Diagnostics, adoptDiag("adopt-sanitizers", "asan", "T-ADOPT-ORACLE", "",
						fmt.Sprintf("sanitized test_cmd exited %d: %s", sRes.ExitCode, trimAdoptOutput(sRes.Stdout, sRes.Stderr))))
				}
			}
		}
	}
	sanStatus := statusRan
	sanSummary := fmt.Sprintf("ASan/UBSan/LSan passed (leak_count=%d)", rep.LeakCount)
	if !sanOK {
		sanStatus = diag.StatusFail
		sanSummary = fmt.Sprintf("sanitizer check failed (leak_count=%d)", rep.LeakCount)
	}
	sanOK = rep.shown(diag.GateResult{
		Name: "adopt-sanitizers", Status: sanStatus, DurationMs: time.Since(sanStart).Milliseconds(),
		Summary: sanSummary,
	}, append(slices.Clone(want), "program "+targetBinRel), sanSeen, sanLost)

	// Stage 4: GCC -fanalyzer on C TUs (findings recorded in rule_counts for CP 4.10 ratchet).
	anStart := time.Now()
	analyzerCount, analyzerBroken := 0, 0
	var anWant, anSeen, anLost []string
	for i, tu := range cTUs {
		list := filepath.Join(objDir, fmt.Sprintf("analyzer_%03d.d", i))
		anWant = append(anWant, tu.relFile)
		args := buildCompileArgs(tu, workDir, opts.HostDir, append(slices.Clone(gccAnalyzerArgs), "-MD", "-MF", list))
		args = append(args, tu.absFile)
		res := runCmd(ctx, CompileTimeout, baseEnv, tu.absDir, "gcc", args...)
		if res.ExitCode != 0 { // killed, out of time, or the file does not compile here
			analyzerBroken++
			d := adoptDiag("adopt-gcc-analyzer", "gcc", "T-ADOPT-BUILD", tu.relFile,
				fmt.Sprintf("gcc -fanalyzer %s, so this file was not analyzed: %s", res.how(), trimAdoptOutput(res.Stdout, res.Stderr)))
			if c := buildFaultClass(res); c != diag.FaultCompile {
				d.FaultClass = c
			}
			rep.Diagnostics = append(rep.Diagnostics, d)
		} else if names, err := dependencies(list); err != nil || !slices.Contains(names, tu.absFile) {
			anLost = append(anLost, "gcc -fanalyzer ended without an error and does not show that it read "+tu.relFile)
		} else {
			anSeen = append(anSeen, tu.relFile)
		}
		parsed := diag.ParseCompilerDiagnostics("adopt-gcc-analyzer", "gcc", res.Stderr)
		for _, d := range parsed {
			if !strings.Contains(strings.ToLower(d.Message), "analyzer") && !strings.Contains(strings.ToUpper(d.RuleID), "ANALYZER") {
				continue
			}
			d.RuleID = "T-L4-GCC-ANALYZER"
			d.File = cleanAdoptRelPath(d.File, workDir)
			rep.Diagnostics = append(rep.Diagnostics, d)
			rep.RuleCounts[d.RuleID]++
			analyzerCount++
		}
	}
	anGate := diag.GateResult{
		Name: "adopt-gcc-analyzer", Status: statusRan, DurationMs: time.Since(anStart).Milliseconds(),
		Summary: fmt.Sprintf("analyzed %d C TU(s), %d analyzer finding(s) recorded", len(cTUs)-analyzerBroken, analyzerCount),
	}
	if analyzerBroken > 0 {
		anGate.Status = diag.StatusFail
		anGate.Summary += fmt.Sprintf(", %d not analyzed", analyzerBroken)
	}
	analyzerOK := rep.shown(anGate, anWant, anSeen, anLost)
	// CP 9.13: informational Dir 5.3 thread-creation inventory over adopted C TUs
	// (never blocks verification or enters the shrink-only ratchet baseline).
	reportAdoptedThreadCreation(&rep, cTUs)

	// Record adopted C unit (no tier, no MISRA claim).
	if len(cTUs) > 0 {
		cSources := make([]string, 0, len(cTUs))
		for _, tu := range cTUs {
			cSources = append(cSources, tu.relFile)
		}
		sort.Strings(cSources)
		cStatus := diag.StatusPass
		if rep.OracleExit != 0 || !sanOK {
			cStatus = diag.StatusFail
		}
		rep.Units = append(rep.Units, AdoptUnit{
			Name:        m.Name + "_c",
			Kind:        "adopted_c",
			Language:    "c",
			Claim:       "none",
			ClaimReason: "adopted C code carries no compliance tier or MISRA claim",
			Sources:     cSources,
			Status:      cStatus,
		})
	}

	// Stage 5: Split C++ TUs per U3 into sibling cxx*_strict slices vs unlinted passengers.
	sliceGroups := map[string][]adoptTU{}
	var groupKeys []string
	var passengers []cxxClassification
	for _, cc := range cxxClasses {
		if cc.isPassenger {
			passengers = append(passengers, cc)
			continue
		}
		relDir := toSlash(filepath.Dir(cc.tu.relFile))
		gk := relDir + "|" + cc.tier
		if _, ok := sliceGroups[gk]; !ok {
			groupKeys = append(groupKeys, gk)
		}
		sliceGroups[gk] = append(sliceGroups[gk], cc.tu)
	}
	sort.Strings(groupKeys)

	usedSliceNames := map[string]int{}
	for _, gk := range groupKeys {
		parts := strings.SplitN(gk, "|", 2)
		tier := parts[1]
		group := sliceGroups[gk]
		sort.Slice(group, func(i, j int) bool { return group[i].relFile < group[j].relFile })

		baseName := deriveCxxSliceName(m.Name, group)
		usedSliceNames[baseName]++
		sliceName := baseName
		if usedSliceNames[baseName] > 1 {
			sliceName = fmt.Sprintf("%s_%d", baseName, usedSliceNames[baseName])
		}

		unit := verifyAdoptedCxxSlice(ctx, workDir, opts.HostDir, m.Name, sliceName, tier, group)
		for _, d := range unit.Diagnostics {
			if d.RuleID != "" {
				rep.RuleCounts[d.RuleID]++
			}
		}
		rep.Units = append(rep.Units, unit)
	}

	sort.Slice(passengers, func(i, j int) bool { return passengers[i].tu.relFile < passengers[j].tu.relFile })
	passengersOK := true
	usedPassengerNames := map[string]int{}
	for _, p := range passengers {
		stem := strings.TrimSuffix(filepath.Base(p.tu.relFile), filepath.Ext(p.tu.relFile))
		baseName := sanitizeSliceName(stem)
		usedPassengerNames[baseName]++
		pName := baseName
		if usedPassengerNames[baseName] > 1 {
			pName = fmt.Sprintf("%s_%d", baseName, usedPassengerNames[baseName])
		}
		pStatus := diag.StatusPass
		if ok, exists := passengerStatus[p.tu.relFile]; exists && !ok {
			pStatus = diag.StatusFail
			passengersOK = false
		}
		reason := p.reason
		if errMsg := passengerErrMsg[p.tu.relFile]; errMsg != "" {
			reason = reason + "; compile failed: " + errMsg
		}
		rep.Units = append(rep.Units, AdoptUnit{
			Name:     pName,
			Kind:     "passenger",
			Language: "c++",
			Std:      p.tu.flags.Std,
			Sources:  []string{p.tu.relFile},
			Reason:   reason,
			Status:   pStatus,
		})
	}

	// Stage 6: Opt-in adopted fuzzing (Q8: off by default; runs ONLY when opts.FuzzHarness != "").
	fuzzOK := true
	if strings.TrimSpace(opts.FuzzHarness) != "" {
		fRep, fGate, fDiags, ok := runAdoptedFuzz(ctx, workDir, opts.HostDir, baseEnv, tus, opts.FuzzHarness, baseline)
		rep.Fuzz = fRep
		rep.Gates = append(rep.Gates, fGate)
		rep.Diagnostics = append(rep.Diagnostics, fDiags...)
		for _, d := range fDiags {
			if d.RuleID != "" {
				rep.RuleCounts[d.RuleID]++
			}
		}
		fuzzOK = ok
	}

	if rep.OracleExit == 0 && sanOK && rep.LeakCount == 0 && passengersOK && fuzzOK && analyzerOK {
		rep.Status = diag.StatusPass
	} else {
		rep.Status = diag.StatusFail
	}
	return finalizeAdoptReport(rep)
}

// RunCpp17ConsumerCheck verifies that an export-generated <slice>.hpp compiles
// cleanly as C++17 when included directly in a C++17 consumer TU (NOT wrapped
// in extern "C") using g++ -std=c++17 -fsyntax-only inside the sandbox (CP 4.9, U3).
func RunCpp17ConsumerCheck(ctx context.Context, bundleDir, hppFile string) (diag.GateResult, []diag.Diagnostic) {
	start := time.Now()
	cleanHpp := filepath.Clean(hppFile)
	if cleanHpp == "" || cleanHpp == "." || filepath.IsAbs(cleanHpp) || strings.HasPrefix(cleanHpp, "..") || strings.ContainsAny(cleanHpp, "\r\n\"") {
		d := adoptDiag("adopt-cpp17-consumer", "g++", "T-ADOPT-CPP17-CONSUMER", hppFile,
			fmt.Sprintf("invalid header filename %q", hppFile))
		return diag.GateResult{
			Name: "adopt-cpp17-consumer", Status: diag.StatusFail,
			DurationMs: time.Since(start).Milliseconds(), Summary: d.Message,
		}, []diag.Diagnostic{d}
	}
	hppFull := filepath.Join(bundleDir, cleanHpp)
	if _, err := os.Stat(hppFull); err != nil {
		d := adoptDiag("adopt-cpp17-consumer", "g++", "T-ADOPT-CPP17-CONSUMER", cleanHpp,
			fmt.Sprintf("exported header %s not found: %v", cleanHpp, err))
		return diag.GateResult{
			Name: "adopt-cpp17-consumer", Status: diag.StatusFail,
			DurationMs: time.Since(start).Milliseconds(), Summary: d.Message,
		}, []diag.Diagnostic{d}
	}
	if realBundle, berr := filepath.EvalSymlinks(bundleDir); berr == nil {
		if realHpp, herr := filepath.EvalSymlinks(hppFull); herr == nil && !isUnder(realBundle, realHpp) {
			d := adoptDiag("adopt-cpp17-consumer", "g++", "T-ADOPT-CPP17-CONSUMER", cleanHpp,
				fmt.Sprintf("exported header %s escapes bundle directory", cleanHpp))
			return diag.GateResult{
				Name: "adopt-cpp17-consumer", Status: diag.StatusFail,
				DurationMs: time.Since(start).Milliseconds(), Summary: d.Message,
			}, []diag.Diagnostic{d}
		}
	}

	tmpDir, err := os.MkdirTemp("", "tartarus-cpp17-consumer-*")
	if err != nil {
		d := adoptDiag("adopt-cpp17-consumer", "g++", "T-ADOPT-CPP17-CONSUMER", cleanHpp, err.Error())
		return diag.GateResult{
			Name: "adopt-cpp17-consumer", Status: diag.StatusFail,
			DurationMs: time.Since(start).Milliseconds(), Summary: d.Message,
		}, []diag.Diagnostic{d}
	}
	defer os.RemoveAll(tmpDir)

	// Direct #include without extern "C": <slice>.hpp carries its own guards.
	consumerSrc := fmt.Sprintf("#include %q\nint main(void) { return 0; }\n", toSlash(cleanHpp))
	consumerPath := filepath.Join(tmpDir, "consumer.cpp")
	if err := os.WriteFile(consumerPath, []byte(consumerSrc), 0o644); err != nil {
		d := adoptDiag("adopt-cpp17-consumer", "g++", "T-ADOPT-CPP17-CONSUMER", cleanHpp, err.Error())
		return diag.GateResult{
			Name: "adopt-cpp17-consumer", Status: diag.StatusFail,
			DurationMs: time.Since(start).Milliseconds(), Summary: d.Message,
		}, []diag.Diagnostic{d}
	}

	res := runCmd(ctx, CompileTimeout, os.Environ(), tmpDir, "g++",
		"-std=c++17", "-Wall", "-Wextra", "-Werror", "-pedantic-errors",
		"-I"+bundleDir, "-fsyntax-only", "-MD", "-MF", consumerPath+".d", consumerPath)
	dur := time.Since(start).Milliseconds()
	if res.ExitCode != 0 {
		msg := trimAdoptOutput(res.Stdout, res.Stderr)
		d := adoptDiag("adopt-cpp17-consumer", "g++", "T-ADOPT-CPP17-CONSUMER", cleanHpp,
			fmt.Sprintf("g++ -std=c++17 -fsyntax-only failed for %s: %s", cleanHpp, msg))
		return diag.GateResult{
			Name: "adopt-cpp17-consumer", Status: diag.StatusFail, DurationMs: dur,
			Summary: fmt.Sprintf("C++17 consumer check failed for %s", cleanHpp),
		}, []diag.Diagnostic{d}
	}
	var read []string
	if names, err := dependencies(consumerPath + ".d"); err == nil {
		for _, name := range names {
			read = append(read, sliceItem(bundleDir, name))
		}
	}
	header := toSlash(cleanHpp)
	return Shown(diag.GateResult{
		Name: "adopt-cpp17-consumer", DurationMs: dur,
		Summary: fmt.Sprintf("g++ -std=c++17 -fsyntax-only passed for direct include of %s", cleanHpp),
	}, []string{header}, slices.DeleteFunc(read, func(f string) bool { return f != header }), "")
}

func classifyAdoptedCxxTU(ctx context.Context, workDir string, env []string, tu adoptTU) (tier string, isPassenger bool, reason string) {
	stdLower := strings.ToLower(strings.TrimSpace(tu.flags.Std))
	if tu.flags.ExplicitStd {
		if t, ok := adoptedCxxTierForStd(stdLower); ok {
			return t, false, ""
		}
		// Pre-C++17 or unsupported explicit -std: probe under -std=c++17 for concrete error detail.
		probeErr := probeCxx17Syntax(ctx, workDir, env, tu)
		if probeErr != "" {
			return "", true, fmt.Sprintf("pre-C++17 (-std=%s) does not compile as C++17: %s", stdLower, probeErr)
		}
		return "", true, fmt.Sprintf("explicit pre-C++17 standard (-std=%s); kept as link-and-run passenger", stdLower)
	}
	// No explicit -std: probe whether g++ -std=c++17 accepts the TU.
	probeErr := probeCxx17Syntax(ctx, workDir, env, tu)
	if probeErr != "" {
		return "", true, fmt.Sprintf("does not compile as C++17: %s", probeErr)
	}
	return contract.ComplianceCxx17Strict, false, ""
}

func adoptedCxxTierForStd(stdLower string) (string, bool) {
	if mapped, ok := cxxStdMap[stdLower]; ok {
		return mapped.Compliance, true
	}
	switch stdLower {
	case "c++26", "c++2c":
		return contract.ComplianceCxx23Strict, true
	case "gnu++26", "gnu++2c":
		return contract.ComplianceGnuxx23Linux, true
	default:
		return "", false
	}
}

func probeCxx17Syntax(ctx context.Context, workDir string, env []string, tu adoptTU) string {
	var args []string
	args = append(args, "-std=c++17", "-fsyntax-only")
	args = append(args, compdbIncludeAndDefineArgs(tu, workDir, "")...)
	args = append(args, tu.absFile)
	res := runCmd(ctx, CompileTimeout, env, tu.absDir, "g++", args...)
	if res.ExitCode == 0 {
		return ""
	}
	for _, line := range strings.Split(res.Stderr+"\n"+res.Stdout, "\n") {
		t := strings.TrimSpace(line)
		if strings.Contains(t, "error:") {
			return strings.ReplaceAll(t, workDir+string(filepath.Separator), "")
		}
	}
	return strings.ReplaceAll(trimAdoptOutput(res.Stdout, res.Stderr), workDir+string(filepath.Separator), "")
}

func verifyAdoptedCxxSlice(ctx context.Context, workDir, hostDir, projectName, sliceName, tier string, group []adoptTU) AdoptUnit {
	sources := make([]string, 0, len(group))
	std := ""
	for _, tu := range group {
		sources = append(sources, tu.relFile)
		if std == "" && tu.flags.Std != "" {
			std = tu.flags.Std
		}
	}
	unit := AdoptUnit{
		Name:        sliceName,
		Kind:        "slice",
		Language:    "c++",
		Tier:        tier,
		Claim:       "none",
		ClaimReason: "MISRA C:2025 does not cover C++",
		Std:         std,
		Sources:     sources,
		Status:      diag.StatusFail,
	}

	sliceDir, err := os.MkdirTemp("", "tartarus-adopt-cxxslice-*")
	if err != nil {
		unit.Diagnostics = []diag.Diagnostic{adoptDiag("adopt-cxx-slice", "tartarus-runner", "T-ADOPT-BUILD", "", err.Error())}
		return unit
	}
	defer os.RemoveAll(sliceDir)

	// Copy project headers so #include directives resolve inside the sibling slice.
	_ = copyHeadersTree(workDir, sliceDir)

	var sliceSources []string
	var sliceTests []string
	var incDirs []string
	var defines []string
	for _, tu := range group {
		dst := filepath.Join(sliceDir, filepath.FromSlash(tu.relFile))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		if err := copySingleFile(tu.absFile, dst); err != nil {
			unit.Diagnostics = []diag.Diagnostic{adoptDiag("adopt-cxx-slice", "tartarus-runner", "T-ADOPT-BUILD", tu.relFile, err.Error())}
			return unit
		}
		if tuHasMain(tu.absFile) {
			sliceTests = append(sliceTests, tu.relFile)
		} else {
			sliceSources = append(sliceSources, tu.relFile)
		}
		for _, id := range tu.flags.IncludeDirs {
			relInc := resolveRelIncludeDir(id, tu.absDir, workDir, hostDir)
			if relInc != "" && relInc != "." {
				incDirs = adoptAppendUnique(incDirs, relInc)
			}
		}
		for _, def := range tu.flags.Defines {
			defines = adoptAppendUnique(defines, def)
		}
	}

	// Pick or synthesize header for the sibling C++ slice.
	headerRel := findSiblingCxxHeader(sliceDir, sliceName, sliceSources)
	if headerRel == "" {
		headerRel = sliceName + ".hpp"
		guard := "TARTARUS_ADOPTED_" + strings.ToUpper(sanitizeSliceName(sliceName)) + "_HPP"
		hdrBody := fmt.Sprintf("#ifndef %s\n#define %s\n#endif\n", guard, guard)
		_ = os.WriteFile(filepath.Join(sliceDir, headerRel), []byte(hdrBody), 0o644)
	}

	// Avoid defining main() twice when the only TU(s) in the group define main():
	// keep main-bearing TU(s) in Tests and provide a tiny helper source in Sources.
	if len(sliceSources) == 0 && len(sliceTests) > 0 {
		helperRel := sliceName + "_adopt_unit.cpp"
		helperBody := fmt.Sprintf("#include %q\nint tartarus_adopted_cxx_unit_%s(void) { return 0; }\n", headerRel, sanitizeSliceName(sliceName))
		_ = os.WriteFile(filepath.Join(sliceDir, helperRel), []byte(helperBody), 0o644)
		sliceSources = []string{helperRel}
	}
	if len(sliceTests) == 0 {
		testRel := "test_" + sliceName + ".cpp"
		testBody := fmt.Sprintf("#include %q\nint main(void) { return 0; }\n", headerRel)
		_ = os.WriteFile(filepath.Join(sliceDir, testRel), []byte(testBody), 0o644)
		sliceTests = []string{testRel}
	}

	sm := &contract.Manifest{
		SchemaVersion:      contract.ManifestSchemaV2,
		Name:               sliceName,
		Mode:               contract.ModeBrownfield,
		Triage:             "extract_core",
		Purpose:            fmt.Sprintf("Adopted sibling C++ slice from %s", projectName),
		Env:                "hosted",
		Concurrency:        "pure",
		Memory:             contract.MemoryStatic,
		Compliance:         tier,
		ComplianceReason:   fmt.Sprintf("Adopted C++ translation unit(s) from %s verified at %s", projectName, tier),
		IncludeDirs:        incDirs,
		Defines:            defines,
		Header:             headerRel,
		Sources:            sliceSources,
		Tests:              sliceTests,
		UnverifiedBoundary: "Adopted sibling C++ slice; no MISRA claim",
		MaxRetries:         contract.DefaultMaxRetries,
		MaxAmendments:      contract.DefaultMaxAmendments,
	}

	sRep := RunVerifyInvocationsWith(ctx, sliceDir, sm, nil, VerifyOptions{adopted: true}).Report
	unit.Status = sRep.Status
	unit.Gates = sRep.Gates
	unit.Diagnostics = sRep.Diagnostics
	if sRep.Claim != "" {
		unit.Claim = sRep.Claim
	}
	if sRep.ClaimReason != "" {
		unit.ClaimReason = sRep.ClaimReason
	}
	return unit
}

func runAdoptedFuzz(ctx context.Context, workDir, hostDir string, baseEnv []string, tus []adoptTU, harnessRel string, baseline *AdoptedBaseline) (*AdoptFuzzReport, diag.GateResult, []diag.Diagnostic, bool) {
	start := time.Now()
	cleanRel := filepath.Clean(harnessRel)
	normHarness := toSlash(cleanRel)
	fRep := &AdoptFuzzReport{
		Enabled: true,
		Harness: normHarness,
	}
	diff := &AdoptFuzzDiff{}
	if baseline != nil && baseline.FuzzHarness != "" && toSlash(filepath.Clean(baseline.FuzzHarness)) == normHarness {
		diff.HasBaseline = true
		diff.PreviousCrashes = baseline.FuzzCrashes
	}
	fRep.BaselineDiff = diff

	if filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, "..") {
		d := adoptDiag("adopt-fuzz", "clang-20", "T-ADOPT-FUZZ", harnessRel, "fuzz harness path must be relative inside project directory")
		fRep.ExitCode = 2
		fRep.Summary = d.Message
		return fRep, diag.GateResult{Name: "adopt-fuzz", Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: d.Message}, []diag.Diagnostic{d}, false
	}

	harnessFiles, herr := resolveFuzzHarnessFiles(workDir, cleanRel)
	if herr != nil {
		d := adoptDiag("adopt-fuzz", "clang-20", "T-ADOPT-FUZZ", cleanRel, herr.Error())
		fRep.ExitCode = 2
		fRep.Summary = herr.Error()
		return fRep, diag.GateResult{Name: "adopt-fuzz", Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: herr.Error()}, []diag.Diagnostic{d}, false
	}

	usesLibFuzzer := false
	hasCxx := false
	for _, hf := range harnessFiles {
		if lang, ok := detectLanguage(hf); ok && lang == "c++" {
			hasCxx = true
		}
		if b, err := os.ReadFile(hf); err == nil && fuzzEntryRe.Match(b) {
			usesLibFuzzer = true
		}
	}

	fuzzDir, err := os.MkdirTemp("", "tartarus-adopt-fuzz-*")
	if err != nil {
		d := adoptDiag("adopt-fuzz", "clang-20", "T-ADOPT-FUZZ", cleanRel, err.Error())
		fRep.ExitCode = 1
		return fRep, diag.GateResult{Name: "adopt-fuzz", Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: err.Error()}, []diag.Diagnostic{d}, false
	}
	defer os.RemoveAll(fuzzDir)

	// Compile non-main project library TUs with sanitizer instrumentation.
	var objs []string
	var linkFlags []string
	var incFlags []string
	for i, tu := range tus {
		if tuHasMain(tu.absFile) {
			continue
		}
		if tu.lang == "c++" {
			hasCxx = true
		}
		driver := "clang-20"
		if tu.lang == "c++" {
			driver = "clang++-20"
		}
		extra := []string{"-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined"}
		if usesLibFuzzer {
			extra = append(extra, "-fsanitize=fuzzer-no-link")
		}
		obj := filepath.Join(fuzzDir, fmt.Sprintf("lib_%03d.o", i))
		args := buildCompileArgs(tu, workDir, hostDir, extra)
		args = append(args, "-c", tu.absFile, "-o", obj)
		res := runCmd(ctx, CompileTimeout, baseEnv, tu.absDir, driver, args...)
		if res.ExitCode != 0 {
			msg := trimAdoptOutput(res.Stdout, res.Stderr)
			d := adoptDiag("adopt-fuzz", driver, "T-ADOPT-FUZZ", tu.relFile,
				fmt.Sprintf("fuzz library compile %s failed (exit %d): %s", tu.relFile, res.ExitCode, msg))
			fRep.ExitCode = res.ExitCode
			fRep.Summary = d.Message
			return fRep, diag.GateResult{Name: "adopt-fuzz", Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "fuzz library compile failed"}, []diag.Diagnostic{d}, false
		}
		objs = append(objs, obj)
		for _, lf := range tu.linkFlags {
			linkFlags = adoptAppendUnique(linkFlags, lf)
		}
		for _, inf := range compdbIncludeAndDefineArgs(tu, workDir, hostDir) {
			incFlags = adoptAppendUnique(incFlags, inf)
		}
	}

	// Build fuzz binary.
	fuzzBin := filepath.Join(fuzzDir, "fuzz_bin")
	driver := "clang-20"
	if hasCxx {
		driver = "clang++-20"
	}
	bArgs := []string{"-O1", "-g", "-fno-omit-frame-pointer", "-I" + workDir}
	if usesLibFuzzer {
		bArgs = append(bArgs, "-fsanitize=fuzzer,address,undefined")
	} else {
		bArgs = append(bArgs, "-fsanitize=address,undefined")
	}
	bArgs = append(bArgs, incFlags...)
	bArgs = append(bArgs, harnessFiles...)
	bArgs = append(bArgs, objs...)
	bArgs = append(bArgs, "-o", fuzzBin)
	bArgs = append(bArgs, linkFlags...)

	bRes := runCmd(ctx, CompileTimeout, baseEnv, workDir, driver, bArgs...)
	if bRes.ExitCode != 0 {
		msg := trimAdoptOutput(bRes.Stdout, bRes.Stderr)
		d := adoptDiag("adopt-fuzz", driver, "T-ADOPT-FUZZ", cleanRel,
			fmt.Sprintf("fuzz harness build failed (exit %d): %s", bRes.ExitCode, msg))
		fRep.ExitCode = bRes.ExitCode
		fRep.Summary = d.Message
		return fRep, diag.GateResult{Name: "adopt-fuzz", Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "fuzz harness build failed"}, []diag.Diagnostic{d}, false
	}

	// Run fuzz binary bounded inside fuzzDir (so any crash artifact stays in /tmp).
	fuzzEnv := withSymbolizer(setGateEnv(baseEnv, map[string]string{
		"ASAN_OPTIONS":  "detect_leaks=1:exitcode=1",
		"UBSAN_OPTIONS": "print_stacktrace=1:halt_on_error=1",
		"LSAN_OPTIONS":  "exitcode=1:report_objects=0",
	}))
	var runArgs []string
	if usesLibFuzzer {
		runArgs = []string{"-runs=200", "-max_total_time=15", "-timeout=5", "-artifact_prefix=" + fuzzDir + "/"}
	}
	rRes := runCmd(ctx, adoptFuzzTimeout, fuzzEnv, fuzzDir, fuzzBin, runArgs...)
	combined := rRes.Stdout + "\n" + rRes.Stderr
	fRep.ExitCode = rRes.ExitCode
	if m := libFuzzerRunRe.FindStringSubmatch(combined); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil {
			fRep.Runs = n
		}
	} else if !usesLibFuzzer && rRes.ExitCode == 0 {
		fRep.Runs = 1
	}

	if usesLibFuzzer {
		for _, pat := range []string{"crash-*", "oom-*", "timeout-*"} {
			if arts, _ := filepath.Glob(filepath.Join(fuzzDir, pat)); len(arts) > 0 {
				fRep.Crashes += len(arts)
			}
		}
		if fRep.Crashes == 0 && rRes.ExitCode != 0 {
			fRep.Crashes = 1
		}
	} else if rRes.ExitCode != 0 {
		fRep.Crashes = 1
	}
	diff.CurrentCrashes = fRep.Crashes
	diff.DeltaCrashes = diff.CurrentCrashes - diff.PreviousCrashes
	if diff.HasBaseline {
		diff.Regressed = diff.CurrentCrashes > diff.PreviousCrashes
	} else {
		diff.Regressed = diff.CurrentCrashes > 0
	}

	dur := time.Since(start).Milliseconds()
	if rRes.ExitCode != 0 || diff.Regressed {
		msg := trimAdoptOutput(rRes.Stdout, rRes.Stderr)
		d := adoptDiag("adopt-fuzz", driver, "T-ADOPT-FUZZ", cleanRel,
			fmt.Sprintf("fuzz harness failed (exit %d, crashes=%d, delta=%+d): %s", rRes.ExitCode, fRep.Crashes, diff.DeltaCrashes, msg))
		fRep.Summary = fmt.Sprintf("fuzz failed: crashes=%d delta=%+d", fRep.Crashes, diff.DeltaCrashes)
		return fRep, diag.GateResult{Name: "adopt-fuzz", Status: diag.StatusFail, DurationMs: dur, Summary: fRep.Summary}, []diag.Diagnostic{d}, false
	}

	fRep.Summary = fmt.Sprintf("fuzz passed: %d runs, 0 crashes (delta=%+d)", fRep.Runs, diff.DeltaCrashes)
	// CP 9.13i: a library fuzzer counts its runs, and another harness holds the
	// sanitizer that would have stopped it.
	var ran []string
	item := "harness " + normHarness
	if fRep.Runs > 0 && sanitizerMissing("asan_ubsan", fuzzBin) == nil {
		ran = []string{item}
	}
	gate, diags := Shown(diag.GateResult{Name: "adopt-fuzz", DurationMs: dur, Summary: fRep.Summary}, []string{item}, ran, "")
	return fRep, gate, diags, gate.Status == diag.StatusPass
}

func resolveFuzzHarnessFiles(workDir, cleanRel string) ([]string, error) {
	cand := filepath.Join(workDir, cleanRel)
	info, err := os.Stat(cand)
	if err != nil {
		// Allow passing stem without .c/.cpp extension.
		for _, ext := range []string{".c", ".cpp", ".cc", ".cxx"} {
			if st, serr := os.Stat(cand + ext); serr == nil && !st.IsDir() {
				return []string{cand + ext}, nil
			}
		}
		return nil, fmt.Errorf("fuzz harness %q not found inside project", cleanRel)
	}
	if !info.IsDir() {
		if _, ok := detectLanguage(cand); !ok {
			return nil, fmt.Errorf("fuzz harness %q is not a C/C++ source file", cleanRel)
		}
		return []string{cand}, nil
	}
	entries, err := os.ReadDir(cand)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		full := filepath.Join(cand, e.Name())
		if _, ok := detectLanguage(full); ok {
			files = append(files, full)
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("fuzz harness directory %q contains no C/C++ source files", cleanRel)
	}
	return files, nil
}

func resolveAdoptTUs(entries []CompdbEntry, compdbDir, workDir, hostDir string) ([]adoptTU, error) {
	var out []adoptTU
	for idx, e := range entries {
		args, err := compdbEntryArgs(e)
		if err != nil {
			return nil, fmt.Errorf("compile_commands.json[%d]: %w", idx, err)
		}
		absDir := rebaseCompdbPath(e.Directory, compdbDir, workDir, hostDir)
		absFile := e.File
		if !filepath.IsAbs(absFile) {
			absFile = filepath.Clean(filepath.Join(absDir, absFile))
		} else {
			absFile = rebaseCompdbPath(absFile, absDir, workDir, hostDir)
		}
		if !isUnder(workDir, absFile) {
			return nil, fmt.Errorf("compile_commands.json[%d]: file %q resolves outside project directory", idx, e.File)
		}
		if _, err := os.Stat(absFile); err != nil {
			return nil, fmt.Errorf("compile_commands.json[%d]: source %q not found: %w", idx, e.File, err)
		}
		lang, ok := detectLanguage(absFile)
		if !ok {
			continue
		}
		rel, err := filepath.Rel(workDir, absFile)
		if err != nil {
			rel = filepath.Base(absFile)
		}
		flags := extractCompdbFlags(args, lang)
		out = append(out, adoptTU{
			entry:     e,
			lang:      lang,
			absFile:   absFile,
			relFile:   toSlash(rel),
			absDir:    absDir,
			flags:     flags,
			linkFlags: extractLinkFlags(args),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no C/C++ translation units found", ErrCompdbInvalid)
	}
	return out, nil
}

func rebaseCompdbPath(p, baseDir, workDir, hostDir string) string {
	p = strings.TrimSpace(p)
	if p == "" || p == "." {
		return baseDir
	}
	if !filepath.IsAbs(p) {
		return filepath.Clean(filepath.Join(baseDir, p))
	}
	clean := filepath.Clean(p)
	if isUnder("/workspace/src", clean) {
		if rel, err := filepath.Rel("/workspace/src", clean); err == nil {
			return filepath.Clean(filepath.Join(workDir, rel))
		}
	}
	if hostDir != "" {
		cleanHost := filepath.Clean(hostDir)
		if isUnder(cleanHost, clean) {
			if rel, err := filepath.Rel(cleanHost, clean); err == nil {
				return filepath.Clean(filepath.Join(workDir, rel))
			}
		}
	}
	return clean
}

func rebaseIntoDir(p, oldRoot, newRoot string) string {
	if rel, err := filepath.Rel(oldRoot, p); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.Join(newRoot, rel)
	}
	return p
}

func buildCompileArgs(tu adoptTU, workDir, hostDir string, extra []string) []string {
	var args []string
	if tu.flags.ExplicitStd && tu.flags.Std != "" {
		args = append(args, "-std="+tu.flags.Std)
	}
	args = append(args, compdbIncludeAndDefineArgs(tu, workDir, hostDir)...)
	args = append(args, extra...)
	return args
}

func compdbIncludeAndDefineArgs(tu adoptTU, workDir, hostDir string) []string {
	var args []string
	seenInc := map[string]bool{}
	for _, id := range tu.flags.IncludeDirs {
		resolved := id
		if !filepath.IsAbs(id) {
			resolved = filepath.Clean(filepath.Join(tu.absDir, id))
		} else {
			resolved = rebaseCompdbPath(id, tu.absDir, workDir, hostDir)
		}
		if !seenInc[resolved] {
			seenInc[resolved] = true
			args = append(args, "-I"+resolved)
		}
	}
	if !seenInc[workDir] {
		args = append(args, "-I"+workDir)
	}
	for _, def := range tu.flags.Defines {
		args = append(args, "-D"+def)
	}
	for _, undef := range tu.flags.Undefines {
		args = append(args, "-U"+undef)
	}
	for _, inc := range tu.flags.ForcedIncludes {
		resolved := inc
		if !filepath.IsAbs(inc) {
			resolved = filepath.Clean(filepath.Join(tu.absDir, inc))
		}
		args = append(args, "-include", resolved)
	}
	return args
}

func extractLinkFlags(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-pthread" || a == "-lm" || (strings.HasPrefix(a, "-l") && len(a) > 2) {
			out = adoptAppendUnique(out, a)
		} else if a == "-l" && i+1 < len(args) {
			out = adoptAppendUnique(out, "-l"+args[i+1])
			i++
		}
	}
	return out
}

func adoptAppendUnique(list []string, item string) []string {
	for _, s := range list {
		if s == item {
			return list
		}
	}
	return append(list, item)
}

var assignmentRe = regexp.MustCompile(`^[A-Za-z_]\w*=`)

// inferTargetBinaryRel is the program that test_cmd starts: its first word,
// after any NAME=value and `cd <folder> &&`.
func inferTargetBinaryRel(testCmd string) string {
	toks, err := splitShellCommand(testCmd)
	if err != nil {
		return "a.out"
	}
	dir := ""
	for len(toks) > 0 && assignmentRe.MatchString(toks[0]) {
		toks = toks[1:]
	}
	if len(toks) > 3 && toks[0] == "cd" && toks[2] == "&&" && !filepath.IsAbs(toks[1]) {
		dir, toks = toks[1], toks[3:]
	}
	if len(toks) > 0 {
		first := strings.TrimSuffix(toks[0], ";")
		if strings.HasPrefix(first, "./") || (strings.Contains(first, "/") && !filepath.IsAbs(first)) {
			if clean := filepath.Join(dir, first); clean != "." && !strings.HasPrefix(clean, "..") {
				return clean
			}
		}
	}
	return "a.out"
}

func deriveCxxSliceName(projectName string, group []adoptTU) string {
	if len(group) == 1 {
		stem := strings.TrimSuffix(filepath.Base(group[0].relFile), filepath.Ext(group[0].relFile))
		return sanitizeSliceName(stem)
	}
	relDir := toSlash(filepath.Dir(group[0].relFile))
	if relDir == "." || relDir == "" {
		return sanitizeSliceName(projectName + "_cxx")
	}
	return sanitizeSliceName(relDir + "_cxx")
}

func findSiblingCxxHeader(sliceDir, sliceName string, sources []string) string {
	var candidates []string
	for _, s := range sources {
		base := strings.TrimSuffix(s, filepath.Ext(s))
		for _, ext := range []string{".hpp", ".hh", ".h"} {
			candidates = append(candidates, base+ext)
		}
	}
	for _, ext := range []string{".hpp", ".hh", ".h"} {
		candidates = append(candidates, sliceName+ext)
	}
	for _, c := range candidates {
		if info, err := os.Stat(filepath.Join(sliceDir, filepath.FromSlash(c))); err == nil && !info.IsDir() {
			return toSlash(c)
		}
	}
	return ""
}

func resolveRelIncludeDir(id, tuDir, workDir, hostDir string) string {
	resolved := id
	if !filepath.IsAbs(id) {
		resolved = filepath.Clean(filepath.Join(tuDir, id))
	} else {
		resolved = rebaseCompdbPath(id, tuDir, workDir, hostDir)
	}
	if !isUnder(workDir, resolved) {
		return ""
	}
	rel, err := filepath.Rel(workDir, resolved)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return toSlash(rel)
}

func isExistingNonELFFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [4]byte
	n, _ := io.ReadFull(f, hdr[:])
	return n < 4 || hdr[0] != 0x7f || hdr[1] != 'E' || hdr[2] != 'L' || hdr[3] != 'F'
}

func tuHasMain(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return mainDefRe.Match(b)
}

// sanitizedRunMark builds an object that leaves the file "ran" in dir when the
// program that holds it starts (CP 9.13i): a test_cmd that builds the program
// anew, or runs none, says nothing about the sanitizers. It also gives UBSan the
// file for its reports: beside ASan, GCC's UBSan reads no log_path.
func sanitizedRunMark(ctx context.Context, env []string, dir string) (string, error) {
	src, obj := filepath.Join(dir, "mark.c"), filepath.Join(dir, "mark.o")
	text := fmt.Sprintf(`#include <dlfcn.h>
#include <stdio.h>
static void __attribute__((constructor)) mark(void)
{
    void *lib = dlopen("libubsan.so.1", RTLD_NOW | RTLD_NOLOAD);
    void (*report)(const char *) = lib ? (void (*)(const char *))dlsym(lib, "__sanitizer_set_report_path") : NULL;
    FILE *f;
    if (lib && !report) { return; }
    if (report) { report(%q); }
    f = fopen(%q, "a");
    if (f) { fclose(f); }
}
`, filepath.Join(dir, "report.ubsan"), filepath.Join(dir, "ran"))
	if err := os.WriteFile(src, []byte(text), 0o600); err != nil {
		return "", err
	}
	if res := runCmd(ctx, CompileTimeout, env, dir, "gcc", "-c", src, "-o", obj); res.ExitCode != 0 {
		return "", fmt.Errorf("gcc %s on the mark that shows that the program ran: %s", res.how(), trimAdoptOutput(res.Stdout, res.Stderr))
	}
	return obj, nil
}

func mergeAdoptEnv(base []string, extra map[string]string) []string {
	envMap := make(map[string]string, len(base)+len(extra))
	for _, kv := range base {
		if k, v, ok := strings.Cut(kv, "="); ok {
			envMap[k] = v
		}
	}
	for k, v := range extra {
		switch strings.ToUpper(k) {
		case "ASAN_OPTIONS", "UBSAN_OPTIONS", "LSAN_OPTIONS", "LD_PRELOAD", "LD_AUDIT":
			continue // gate-owned; never overridable from the project manifest
		}
		envMap[k] = v
	}
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+envMap[k])
	}
	return out
}

// setGateEnv sets gate-owned environment variables, replacing any existing entry
// so duplicate keys never let an earlier value shadow the gate's setting.
func setGateEnv(base []string, overrides map[string]string) []string {
	envMap := make(map[string]string, len(base)+len(overrides))
	for _, kv := range base {
		if k, v, ok := strings.Cut(kv, "="); ok {
			envMap[k] = v
		}
	}
	for k, v := range overrides {
		envMap[k] = v
	}
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+envMap[k])
	}
	return out
}

func copyDirTree(src, dst string) error {
	realSrc, err := filepath.EvalSymlinks(src)
	if err != nil {
		realSrc = src
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if d.Name() == AdoptedBaselineFilename {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, serr := filepath.EvalSymlinks(path)
			if serr != nil {
				return fmt.Errorf("dangling symlink %s: %w", rel, serr)
			}
			if !isUnder(realSrc, target) {
				return fmt.Errorf("symlink %s escapes project directory", rel)
			}
			tinfo, serr := os.Stat(target)
			if serr != nil {
				return serr
			}
			if tinfo.IsDir() {
				if err := os.MkdirAll(filepath.Join(dst, rel), 0o755); err != nil {
					return err
				}
				return copyDirTree(target, filepath.Join(dst, rel))
			}
			return copySingleFile(target, filepath.Join(dst, rel))
		}
		return copySingleFile(path, filepath.Join(dst, rel))
	})
}

func copyHeadersTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil || rel == "." {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || strings.HasPrefix(d.Name(), ".tartarus-adopt") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".h", ".hpp", ".hh", ".hxx":
			target := filepath.Join(dst, rel)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			return copySingleFile(path, target)
		}
		return nil
	})
}

func copySingleFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func cleanAdoptRelPath(p, root string) string {
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) && isUnder(root, p) {
		if rel, err := filepath.Rel(root, p); err == nil {
			return toSlash(rel)
		}
	}
	return diag.CleanSlicePath(p)
}

func trimAdoptOutput(stdout, stderr string) string {
	s := strings.TrimSpace(stderr)
	if s == "" {
		s = strings.TrimSpace(stdout)
	}
	if len(s) > 1500 {
		s = s[:1500] + "…"
	}
	if s == "" {
		return "(no output)"
	}
	return s
}

func adoptDiag(gate, tool, ruleID, file, message string) diag.Diagnostic {
	d := diag.Diagnostic{
		Gate:     gate,
		Tool:     tool,
		RuleID:   ruleID,
		Severity: "error",
		File:     file,
		Message:  message,
	}
	if doc, ok := diag.LookupRule(ruleID); ok {
		d.FaultClass = doc.FaultClass
		d.Hint = doc.Hint
	}
	return d
}

func adoptFail(rep AdoptReport, gate, ruleID, file, msg string) AdoptReport {
	rep.Status = diag.StatusFail
	rep.Error = msg
	rep.Gates = append(rep.Gates, diag.GateResult{Name: gate, Status: diag.StatusFail, Summary: msg})
	rep.Diagnostics = append(rep.Diagnostics, adoptDiag(gate, "tartarus-runner", ruleID, file, msg))
	return finalizeAdoptReport(rep)
}

// shown adds a stage: want is what it has to look at, seen what it did, and
// lost why something is missing. It says whether the stage passed (CP 9.13i).
func (r *AdoptReport) shown(g diag.GateResult, want, seen, lost []string) bool {
	if g.Status == "" {
		g.Status = statusRan
	}
	out := planOf(want, "the project has no C file").concluded(g.Name, func() gateOutput { return gateOutput{Gate: g, seen: seen, lost: lost} })
	r.Gates = append(r.Gates, out.Gate)
	r.Diagnostics = append(r.Diagnostics, out.Diags...)
	return out.Gate.Status == diag.StatusPass
}

func finalizeAdoptReport(rep AdoptReport) AdoptReport {
	if rep.Units == nil {
		rep.Units = []AdoptUnit{}
	}
	if rep.Gates == nil {
		rep.Gates = []diag.GateResult{}
	}
	if rep.Diagnostics == nil {
		rep.Diagnostics = []diag.Diagnostic{}
	}
	if rep.RuleCounts == nil {
		rep.RuleCounts = map[string]int{}
	}
	if rep.Fuzz == nil {
		rep.Fuzz = &AdoptFuzzReport{Enabled: false}
	}
	tmp := diag.Report{
		Status:      rep.Status,
		Phase:       rep.Phase,
		Gates:       rep.Gates,
		Diagnostics: rep.Diagnostics,
	}
	diag.EnrichHints(&tmp)
	diag.Stamp(&tmp)
	tmp.ApplyBudget(0)
	rep.Diagnostics = tmp.Diagnostics
	rep.Summary = tmp.Summary
	return rep
}
