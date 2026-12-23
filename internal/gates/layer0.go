package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// tier0ExternCMessage is the exact L0 and L1 diagnostic for a Tier 0 header
// that still carries extern "C" (CP 5.11, Q44).
const tier0ExternCMessage = `Tier 0 headers carry no extern "C"; use the generated .hpp`

var externCRe = regexp.MustCompile(`extern\s*"C"`)

// tier0HeaderExternC reports a Tier 0 slice header that contains extern "C"
// outside comments. Brownfield slices and foreign quarantine shells are
// exempt from Q44.
func tier0HeaderExternC(sliceDir string, m *contract.Manifest) *diag.Diagnostic {
	if m.EffectiveCompliance() != contract.CompliancePortable ||
		m.Mode == contract.ModeBrownfield || m.Triage == "foreign_quarantine" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(m.Header)))
	if err != nil {
		return nil // the C89 probe reports a missing header
	}
	code := lineCommentRe.ReplaceAllString(blockCommentRe.ReplaceAllStringFunc(string(raw), func(c string) string {
		return strings.Repeat("\n", strings.Count(c, "\n"))
	}), "")
	loc := externCRe.FindStringIndex(code)
	if loc == nil {
		return nil
	}
	return &diag.Diagnostic{
		Gate: "L0-polyglot-header", Tool: "tartarus", RuleID: "T-L0-HEADER-POLYGLOT",
		Severity: "error", File: m.Header, Line: strings.Count(code[:loc[0]], "\n") + 1, Column: 1,
		Message: tier0ExternCMessage,
		Hint:    "Delete the #ifdef __cplusplus extern \"C\" block; C++ consumers include the <slice>.hpp that tartarus export generates.",
	}
}

var (
	blockCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	lineCommentRe  = regexp.MustCompile(`//[^\n]*`)
	returnRe       = regexp.MustCompile(`\breturn\b([^;]*);`)
	bareNameRe     = regexp.MustCompile(`^[A-Za-z_]\w*$`)
)

// builtProgram (CP 7.13b) is a test program L0 compiled, and its binary.
type builtProgram struct {
	prog testProgram
	bin  string
}

func runContractBase(ctx context.Context, sliceDir, tmpDir string, m *contract.Manifest) (diag.Report, []builtProgram, bool) {
	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseContract,
		Slice:       m.Name,
		Gates:       make([]diag.GateResult, 0, 3),
		Diagnostics: make([]diag.Diagnostic, 0),
	}

	// 1. Polyglot header check (C89 + C++17, or C++ own standard for C++ tiers per U5)
	startPoly := time.Now()
	probeC := filepath.Join(tmpDir, "probe_c89.c")
	probeCpp := filepath.Join(tmpDir, "probe_cpp17.cpp")
	probeBody := fmt.Sprintf("#include %q\nint t_probe_dummy(void) { return 0; }\n", m.Header)
	_ = os.WriteFile(probeC, []byte(probeBody), 0644)
	_ = os.WriteFile(probeCpp, []byte(probeBody), 0644)

	incArgs := cIncludeRuntimeArgsForLane(sliceDir, m, "x86_64-gcc")
	isCxx := contract.IsCxxTier(m.EffectiveCompliance())
	var cRes, cppRes cmdResult
	var polySummary string
	var polyExternC *diag.Diagnostic
	if isCxx {
		// CP 4.6b (U5): a C++ slice's public header is a C++ API; skip the C89 probe
		// and compile the header in the slice's own C++ standard.
		cppArgs := append(cStdArgs(m), "-Wall", "-Wextra", "-Werror", "-fsyntax-only")
		cppArgs = append(cppArgs, incArgs...)
		cppArgs = append(cppArgs, probeCpp)
		cppRes = runCmd(ctx, CompileTimeout, nil, sliceDir, "clang++-20", cppArgs...)
		polySummary = fmt.Sprintf("clang++-20 %s (C89 probe skipped: a C++ slice's public header is a C++ API)", stdFlagLabel(m))
	} else {
		cArgs := append(cStdArgs(m), "-Wall", "-Wextra", "-Werror", "-fsyntax-only")
		cArgs = append(cArgs, incArgs...)
		cArgs = append(cArgs, probeC)
		cRes = runCmd(ctx, CompileTimeout, nil, sliceDir, "clang-20", cArgs...)

		// CP 4.2 (U1/U8/U9/U10): C++17 consumption is a Tier 0/1 promise; skip the
		// C++ probe for tiers ranked 2 or above while still running the C probe.
		skipCppProbe := false
		if rank, ok := contract.TierRank(m.EffectiveCompliance()); ok && rank >= contract.RankStrictC {
			skipCppProbe = true
		}
		if tier0ExternC := tier0HeaderExternC(sliceDir, m); tier0ExternC != nil {
			cppRes = cmdResult{ExitCode: 1}
			skipCppProbe = true
			polyExternC = tier0ExternC
		}
		if !skipCppProbe {
			// CP 5.11: a C slice's C++ consumers include the export-generated
			// <slice>.hpp, which owns extern "C"; the probe uses the same emitter.
			hppName := m.Name + ".hpp"
			_ = os.WriteFile(filepath.Join(tmpDir, hppName), []byte(export.CppConsumerHeader("", m.Name,
				filepath.ToSlash(filepath.Clean(m.Header)), "", []string{"stddef.h", "limits.h"}, "")), 0644)
			_ = os.WriteFile(probeCpp, []byte(fmt.Sprintf("#include %q\nint t_probe_dummy(void) { return 0; }\n", hppName)), 0644)
			cppArgs := append([]string{"-std=c++17", "-Wall", "-Wextra", "-Werror", "-fsyntax-only"}, incArgs...)
			cppArgs = append(cppArgs, probeCpp)
			cppRes = runCmd(ctx, CompileTimeout, nil, sliceDir, "clang++-20", cppArgs...)
		}

		polySummary = stdFlagLabel(m)
		if polyExternC != nil {
			polySummary += " (Tier 0 header carries extern \"C\")"
		} else if skipCppProbe {
			polySummary += " (C++ probe skipped: C++ consumption is a Tier 0 promise)"
		}
	}
	polyGate := diag.GateResult{
		Name:       "L0-polyglot-header",
		Status:     diag.StatusPass,
		DurationMs: time.Since(startPoly).Milliseconds(),
		Summary:    polySummary,
	}
	if cRes.ExitCode != 0 || cppRes.ExitCode != 0 {
		polyGate.Status = diag.StatusFail
		rep.Status = diag.StatusFail
		if cRes.ExitCode != 0 {
			ds := diag.ParseCompilerDiagnostics("L0-polyglot-header", "clang", cRes.Stderr)
			if len(ds) == 0 {
				ds = []diag.Diagnostic{{
					Gate: "L0-polyglot-header", Tool: "clang", RuleID: "T-L0-HEADER-C89",
					Severity: "error", File: m.Header, Message: strings.TrimSpace(cRes.Stderr),
				}}
			}
			rep.Diagnostics = append(rep.Diagnostics, ds...)
		}
		if polyExternC != nil {
			rep.Diagnostics = append(rep.Diagnostics, *polyExternC)
		} else if cppRes.ExitCode != 0 {
			ds := diag.ParseCompilerDiagnostics("L0-polyglot-header", "clang++", cppRes.Stderr)
			if len(ds) == 0 {
				ds = []diag.Diagnostic{{
					Gate: "L0-polyglot-header", Tool: "clang++", RuleID: "T-L0-HEADER-POLYGLOT",
					Severity: "error", File: m.Header, Message: strings.TrimSpace(cppRes.Stderr),
				}}
			}
			rep.Diagnostics = append(rep.Diagnostics, ds...)
		}
	}
	rep.Gates = append(rep.Gates, polyGate)

	// 2. Compile tests + sources under contract dialect (strict C89 unless foreign_quarantine).
	// CP 7.13b: one binary per test program the x86_64-gcc lane selects.
	startComp := time.Now()
	extraC89 := append(depSourcePaths(m, lanes.LaneX8664GCC), rtMathSourcePath(m)...)
	extraC89 = append(extraC89, syncBackendInputs(m, "x86_64-gcc")...)
	progs := testPrograms(sliceDir, m, lanes.LaneX8664GCC)
	var built []builtProgram
	var compDiags []diag.Diagnostic
	for i, prog := range progs {
		suffix := progSuffix(i)
		binPath := filepath.Join(tmpDir, "contract_test_bin"+suffix)
		var compRes cmdResult
		compTool := "gcc"
		if m.Triage == "foreign_quarantine" {
			objDir := filepath.Join(tmpDir, "q_objs"+suffix)
			compRes, compTool = compileAndLinkDialect(
				ctx, sliceDir, objDir, binPath,
				"gcc", m.EffectiveForeignDialect(), "c89",
				[]string{"-Wall", "-Wextra", "-Werror"},
				incArgs,
				sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC),
				prog.tests,
				extraC89,
			)
		} else if isCxx {
			objDir := filepath.Join(tmpDir, "cxx_objs"+suffix)
			dialect := m.EffectiveSourceDialect()
			compRes, compTool = compileAndLinkDialect(
				ctx, sliceDir, objDir, binPath,
				"gcc", dialect, dialect,
				[]string{fpContractOff, "-Wall", "-Wextra", "-Werror"},
				incArgs,
				sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC),
				prog.tests,
				extraC89,
			)
		} else {
			compArgs := append(cStdArgs(m), fpContractOff, "-Wall", "-Wextra", "-Werror")
			compArgs = append(compArgs, incArgs...)
			compArgs = append(compArgs, sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC)...)
			compArgs = append(compArgs, prog.tests...)
			compArgs = append(compArgs, extraC89...)
			// CP 3.4: the host gcc assembles the slice's x86_64 `.S` in the same link.
			compArgs = append(compArgs, withoutPath(laneAsmPaths(sliceDir, m, lanes.LaneX8664GCC), runtimeAsmPath("linux", "x86_64"))...)
			compArgs = append(compArgs, hostedRuntimeInputs(nil, "x86_64")...)
			compArgs = append(compArgs, f64RuntimeFor(sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC), prog.tests, extraC89)...)
			compArgs = append(compArgs, "-o", binPath)
			compRes = runCmd(ctx, CompileTimeout, nil, sliceDir, "gcc", compArgs...)
		}
		if compRes.ExitCode != 0 {
			ds := diag.ParseCompilerDiagnostics("L0-contract-compile", compTool, compRes.Stderr)
			if len(ds) == 0 {
				ds = []diag.Diagnostic{{
					Gate: "L0-contract-compile", Tool: compTool, RuleID: "T-L0-COMPILE",
					Severity: "error", Message: strings.TrimSpace(compRes.Stderr),
				}}
			}
			if len(progs) > 1 {
				for k := range ds {
					ds[k].Message = "[" + progName(prog, i) + "] " + ds[k].Message
				}
			}
			compDiags = append(compDiags, ds...)
			continue
		}
		built = append(built, builtProgram{prog: prog, bin: binPath})
	}
	compGate := diag.GateResult{
		Name:       "L0-contract-compile",
		Status:     diag.StatusPass,
		DurationMs: time.Since(startComp).Milliseconds(),
	}
	if len(progs) == 0 {
		compGate.Summary = "no test program selected on x86_64-gcc"
	}
	if len(compDiags) > 0 {
		compGate.Status = diag.StatusFail
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, compDiags...)
		annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
		rep.Gates = append(rep.Gates, compGate)
		diag.SortAndDedupe(&rep)
		return rep, built, false
	}
	rep.Gates = append(rep.Gates, compGate)
	return rep, built, true
}

func runBrownfieldContractGate(ctx context.Context, sliceDir, tmpDir, binPath string, m *contract.Manifest, rep *diag.Report) {
	incArgs := cIncludeRuntimeArgsForLane(sliceDir, m, "x86_64-gcc")
	if m.LegacyOracle != nil {
		startOracle := time.Now()
		oracleBin := filepath.Join(tmpDir, "legacy_oracle_bin")
		oracleObjDir := filepath.Join(tmpDir, "oracle_objs")
		oracleIncArgs := append(append([]string{}, incArgs...), sliceOracleIncludeArgs(sliceDir, m)...)
		extraC89 := append(depSourcePaths(m, lanes.LaneX8664GCC), rtMathSourcePath(m)...)
		extraC89 = append(extraC89, syncBackendInputs(m, "x86_64-gcc")...)
		oComp, oTool := compileAndLinkDialect(
			ctx, sliceDir, oracleObjDir, oracleBin,
			"gcc", m.EffectiveOracleDialect(), "c89",
			[]string{"-Wall", "-Wextra"},
			oracleIncArgs,
			sliceOracleSourcePaths(sliceDir, m),
			sliceTestPaths(sliceDir, m),
			extraC89,
		)
		oracleGate := diag.GateResult{
			Name:       "L0-brownfield-oracle",
			Status:     diag.StatusPass,
			DurationMs: time.Since(startOracle).Milliseconds(),
		}
		if oComp.ExitCode != 0 {
			oracleGate.Status = diag.StatusFail
			oracleGate.Summary = "legacy oracle compile failed"
			rep.Status = diag.StatusFail
			ds := diag.ParseCompilerDiagnostics("L0-brownfield-oracle", oTool, oComp.Stderr)
			if len(ds) == 0 {
				ds = []diag.Diagnostic{{
					Gate: "L0-brownfield-oracle", Tool: oTool, RuleID: "T-L0-ORACLE-COMPILE",
					Severity: "error", Message: strings.TrimSpace(oComp.Stderr),
				}}
			}
			rep.Diagnostics = append(rep.Diagnostics, ds...)
		} else {
			oRun := runCmd(ctx, TestRunTimeout, nil, tmpDir, oracleBin)
			oracleGate.DurationMs = time.Since(startOracle).Milliseconds()
			if oRun.TimedOut || oRun.ExitCode != 0 {
				oracleGate.Status = diag.StatusFail
				oracleGate.Summary = fmt.Sprintf("oracle exited %d", oRun.ExitCode)
				rep.Status = diag.StatusFail
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					Gate:     "L0-brownfield-oracle",
					Tool:     "tartarus-oracle",
					RuleID:   "T-L0-ORACLE-FAIL",
					Severity: "error",
					Message:  fmt.Sprintf("Legacy characterization oracle failed (exit=%d timeout=%v): %s", oRun.ExitCode, oRun.TimedOut, strings.TrimSpace(oRun.Stderr+"\n"+oRun.Stdout)),
					Hint:     "Fix characterization tests or legacy_oracle build config so the legacy oracle passes before rewriting.",
				})
			} else {
				diffs := ExtractDiffLines(oRun.Stdout)
				rep.OracleDiffLines = diffs
				oracleGate.Summary = fmt.Sprintf("oracle exited 0 (%d T_DIFF events locked)", len(diffs))
				if why := silentBaseline(m, diffs); why != "" {
					oracleGate.Status, rep.Status = diag.StatusFail, diag.StatusFail
					rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
						Gate: "L0-brownfield-oracle", Tool: "tartarus-oracle", RuleID: "T-L0-ORACLE-FAIL", Severity: "error",
						Message: "The legacy characterization oracle ran, but " + why + ".",
						Hint:    silentBaselineHint,
					})
				}
			}
		}
		rep.Gates = append(rep.Gates, oracleGate)
		return
	}

	baseRes := runCmd(ctx, TestRunTimeout, nil, tmpDir, binPath)
	baseGate := diag.GateResult{
		Name:       "L0-brownfield-baseline-tests",
		Status:     diag.StatusPass,
		DurationMs: baseRes.Duration.Milliseconds(),
	}
	if baseRes.TimedOut || baseRes.ExitCode != 0 {
		baseGate.Status = diag.StatusFail
		baseGate.Summary = fmt.Sprintf("baseline tests failed (exit %d)", baseRes.ExitCode)
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "L0-brownfield-baseline-tests",
			Tool:     "tartarus-runner",
			RuleID:   "T-L0-BASELINE-TEST-FAIL",
			Severity: "error",
			Message:  fmt.Sprintf("Brownfield characterization tests failed against baseline code (exit=%d timeout=%v): %s", baseRes.ExitCode, baseRes.TimedOut, strings.TrimSpace(baseRes.Stderr+"\n"+baseRes.Stdout)),
			Hint:     "Ensure existing brownfield characterization tests pass before locking the contract.",
		})
	} else {
		diffs := ExtractDiffLines(baseRes.Stdout)
		rep.OracleDiffLines = diffs
		baseGate.Summary = fmt.Sprintf("baseline exited 0 (%d T_DIFF events captured)", len(diffs))
		if why := silentBaseline(m, diffs); why != "" {
			baseGate.Status, rep.Status = diag.StatusFail, diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: "L0-brownfield-baseline-tests", Tool: "tartarus-runner", RuleID: "T-L0-BASELINE-TEST-FAIL", Severity: "error",
				Message: "The characterization tests passed against the baseline code, but " + why + ".",
				Hint:    silentBaselineHint,
			})
		}
	}
	rep.Gates = append(rep.Gates, baseGate)
}

const silentBaselineHint = "Emit the results that the rewrite must keep with t_emit_u32, t_emit_i32 or t_emit_f64_bits in the tests."

var nonVacuousAssertRe = regexp.MustCompile(`\b(?:t_assert|t_hot_assert)\s*\(`)

func testFileLooksNonVacuous(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	stripped := blockCommentRe.ReplaceAllString(string(data), " ")
	stripped = lineCommentRe.ReplaceAllString(stripped, "")
	if nonVacuousAssertRe.MatchString(stripped) {
		return true, nil
	}
	return slices.ContainsFunc(returnRe.FindAllStringSubmatch(stripped, -1), func(m []string) bool {
		return mayReturnNonZero(stripped, m[1])
	}), nil
}

// mayReturnNonZero (CP 9.13h) reports whether "return expr;" can report a
// failure. Zero in any spelling cannot, and neither can a variable of the file
// that only ever holds zero; every other expression may.
func mayReturnNonZero(src, expr string) bool {
	expr = strings.TrimSpace(expr)
	for strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") {
		expr = strings.TrimSpace(expr[1 : len(expr)-1])
	}
	switch {
	case expr == "", expr == "EXIT_SUCCESS", zeroRe.MatchString(expr):
		return false
	case !anyNameRe.MatchString(charRe.ReplaceAllString(expr, "0")):
		return expr[0] == '-' || expr[0] >= '1' && expr[0] <= '9' // "0 + 0" and "!1" are zero, too
	case !bareNameRe.MatchString(expr):
		return true
	}
	name := regexp.QuoteMeta(expr)
	set := regexp.MustCompile(`\b`+name+`\s*=([^=][^;,]*)`).FindAllStringSubmatch(src, -1)
	if slices.ContainsFunc(set, func(m []string) bool { return !zeroRe.MatchString(strings.Trim(m[1], " \t\r\n()")) }) {
		return true
	}
	// Changed without a plain "=": counted, or handed out by address.
	if regexp.MustCompile(`(?:\+\+|--|&)\s*` + name + `\b|\b` + name + `\s*(?:\+\+|--|(?:[-+*/%&|^]|<<|>>)=)`).MatchString(src) {
		return true
	}
	return len(set) == 0 // never set here: a macro or a constant, as EXIT_FAILURE
}

var (
	zeroRe    = regexp.MustCompile(`^0[xX]?0*[uUlL]*$`)
	anyNameRe = regexp.MustCompile(`\b[A-Za-z_]`)
	charRe    = regexp.MustCompile(`'(?:\\.[0-9a-fA-F]*|[^'\\])'`)
)

// silentBaseline (CP 9.13h) says why a legacy run that printed no T_DIFF event
// is no baseline: the rewrite would be compared with nothing. A quarantine
// shell has no comparison at all (RunVerify), so its silence loses none.
func silentBaseline(m *contract.Manifest, events []string) string {
	if len(events) > 0 || m.Triage == "foreign_quarantine" {
		return ""
	}
	return "it printed no T_DIFF event, so the rewrite would be compared with nothing"
}

// RunContract executes Layer 0B checks inside the sandbox:
//  1. Polyglot C89 + C++17 compilation of the locked header.
//  2. Strict C89 compilation of tests + sources + tartarus runtime.
//  3. Greenfield Red-Phase Check: test binary MUST fail against the stub.
func RunContract(ctx context.Context, sliceDir string, m *contract.Manifest) diag.Report {
	tmpDir, err := os.MkdirTemp("", "tartarus-l0-*")
	if err != nil {
		return diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-setup", Tool: "tartarus-runner", RuleID: "T-L0-INTERNAL",
				Severity: "error", Message: err.Error(),
			}},
		}
	}
	defer os.RemoveAll(tmpDir)

	rep, built, compiled := runContractBase(ctx, sliceDir, tmpDir, m)
	if !compiled {
		return rep
	}

	if m.Mode == "greenfield" {
		// CP 7.13b: per test program, the stub run must not end with the
		// program's expected status (0 unless test_exit says otherwise).
		progs := make([]testProgram, len(built))
		outs := make([]gateOutput, len(built))
		for i, b := range built {
			progs[i], outs[i] = b.prog, redPhaseProgram(ctx, tmpDir, b)
		}
		red := mergeProgramOutputs("L0-red-phase", progs, outs)
		if red.Gate.Status == diag.StatusFail {
			rep.Status = diag.StatusFail
		}
		rep.Diagnostics = append(rep.Diagnostics, red.Diags...)
		rep.Gates = append(rep.Gates, red.Gate)
	} else if m.Mode == "brownfield" {
		runBrownfieldContractGate(ctx, sliceDir, tmpDir, firstBin(built), m, &rep)
	}

	annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
	diag.SortAndDedupe(&rep)
	return rep
}

// RunAmend verifies a contract amendment without clobbering existing implementation files:
//   - Always enforces L0-polyglot-header and L0-contract-compile.
//   - For greenfield slices, validates that every amended test file has non-vacuous
//     assertions or non-zero failure return paths and terminates cleanly.
//   - For brownfield slices, re-runs L0-brownfield-oracle or baseline tests.
func RunAmend(ctx context.Context, sliceDir string, m *contract.Manifest) diag.Report {
	tmpDir, err := os.MkdirTemp("", "tartarus-l0-amend-*")
	if err != nil {
		return diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-setup", Tool: "tartarus-runner", RuleID: "T-L0-INTERNAL",
				Severity: "error", Message: err.Error(),
			}},
		}
	}
	defer os.RemoveAll(tmpDir)

	rep, built, compiled := runContractBase(ctx, sliceDir, tmpDir, m)
	if !compiled {
		return rep
	}

	if m.Mode == "greenfield" {
		startAmend := time.Now()
		amendGate := diag.GateResult{
			Name:    "L0-amend-nonvacuous",
			Status:  diag.StatusPass,
			Summary: "amended tests compiled and non-vacuous (zero-clobber)",
		}
		for _, tf := range m.Tests {
			ok, rerr := testFileLooksNonVacuous(filepath.Join(sliceDir, filepath.Clean(tf)))
			if rerr != nil {
				amendGate.Status = diag.StatusFail
				amendGate.Summary = rerr.Error()
				rep.Status = diag.StatusFail
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					Gate: "L0-amend-nonvacuous", Tool: "tartarus-runner", RuleID: "T-L0-AMEND-READ",
					Severity: "error", File: tf, Message: rerr.Error(),
				})
				break
			}
			if !ok {
				amendGate.Status = diag.StatusFail
				amendGate.Summary = fmt.Sprintf("vacuous test file %s", tf)
				rep.Status = diag.StatusFail
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					Gate:     "L0-amend-nonvacuous",
					Tool:     "tartarus-runner",
					RuleID:   "T-L0-AMEND-VACUOUS",
					Severity: "error",
					File:     tf,
					Message:  fmt.Sprintf("Amended test file %s appears vacuous (no assertions or non-zero failure return detected).", tf),
					Hint:     "Add explicit t_assert checks or non-zero failure return branches to the test file.",
				})
			}
		}
		// CP 7.13b: every test program must terminate.
		for i, b := range built {
			if amendGate.Status != diag.StatusPass {
				break
			}
			runRes := runCmd(ctx, TestRunTimeout, nil, tmpDir, b.bin)
			if runRes.neverRan() {
				amendGate.Status = diag.StatusFail
				amendGate.Summary = progName(b.prog, i) + ": amended test did not start"
				rep.Status = diag.StatusFail
				rep.Diagnostics = append(rep.Diagnostics, neverRanDiag("L0-amend-nonvacuous", progName(b.prog, i), runRes))
				continue
			}
			if runRes.TimedOut {
				amendGate.Status = diag.StatusFail
				amendGate.Summary = "amended test timed out"
				msg := "Amended test binary timed out instead of terminating."
				if len(built) > 1 {
					amendGate.Summary = progName(b.prog, i) + ": amended test timed out"
					msg = "[" + progName(b.prog, i) + "] " + msg
				}
				rep.Status = diag.StatusFail
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					Gate:     "L0-amend-nonvacuous",
					Tool:     "tartarus-runner",
					RuleID:   "T-L0-AMEND-TIMEOUT",
					Severity: "error",
					Message:  msg,
					Hint:     "Ensure bounded execution inside test cases.",
				})
			}
		}
		amendGate.DurationMs = time.Since(startAmend).Milliseconds()
		rep.Gates = append(rep.Gates, amendGate)
	} else if m.Mode == "brownfield" {
		runBrownfieldContractGate(ctx, sliceDir, tmpDir, firstBin(built), m, &rep)
	}

	annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
	diag.SortAndDedupe(&rep)
	return rep
}

// VerifyLockIntegrityWithCore cross-checks .tartarus-lock.json using the verified C89
// tartarus-core binary (t_lock + t_json + t_sha256) when present in the container.
func VerifyLockIntegrityWithCore(ctx context.Context, sliceDir string) (gateOutput, bool) {
	const gateName = "L0-core-lock-verify"
	if !hasCoreBin() {
		return gateOutput{}, false
	}
	lockPath := filepath.Join(sliceDir, contract.LockFilename)
	if _, err := os.Stat(lockPath); err != nil {
		return gateOutput{}, false
	}

	res := runCmd(ctx, 10*time.Second, nil, sliceDir, coreBinPath(), "lock-verify", lockPath)
	raw := strings.TrimSpace(res.Stdout)
	if raw == "" {
		return gateOutput{
			Gate: diag.GateResult{
				Name:       gateName,
				Status:     diag.StatusFail,
				DurationMs: res.Duration.Milliseconds(),
				Summary:    "empty tartarus-core output",
			},
			Diags: []diag.Diagnostic{{
				Gate:     gateName,
				Tool:     "tartarus-core",
				RuleID:   "T-L0-CORE-LOCK-VERIFY",
				Severity: "error",
				File:     contract.LockFilename,
				Message:  strings.TrimSpace(res.Stderr),
			}},
		}, true
	}

	var parsed struct {
		Valid          bool   `json:"valid"`
		Status         int    `json:"status"`
		Kind           string `json:"kind"`
		TestCount      uint32 `json:"test_count"`
		FormalCount    uint32 `json:"formal_count"`
		DepCount       uint32 `json:"dep_count"`
		ComputedDigest string `json:"computed_digest"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return gateOutput{
			Gate: diag.GateResult{
				Name:       gateName,
				Status:     diag.StatusFail,
				DurationMs: res.Duration.Milliseconds(),
				Summary:    "invalid JSON",
			},
			Diags: []diag.Diagnostic{{
				Gate:     gateName,
				Tool:     "tartarus-core",
				RuleID:   "T-L0-CORE-LOCK-VERIFY",
				Severity: "error",
				File:     contract.LockFilename,
				Message:  fmt.Sprintf("parse tartarus-core lock-verify output: %v", err),
			}},
		}, true
	}

	if parsed.Valid && res.ExitCode == 0 {
		return gateOutput{
			Gate: diag.GateResult{
				Name:       gateName,
				Status:     diag.StatusPass,
				DurationMs: res.Duration.Milliseconds(),
				Summary:    fmt.Sprintf("verified by tartarus-core (tests=%d deps=%d)", parsed.TestCount, parsed.DepCount),
			},
		}, true
	}

	return gateOutput{
		Gate: diag.GateResult{
			Name:       gateName,
			Status:     diag.StatusFail,
			DurationMs: res.Duration.Milliseconds(),
			Summary:    fmt.Sprintf("failed (%s)", parsed.Kind),
		},
		Diags: []diag.Diagnostic{{
			Gate:     gateName,
			Tool:     "tartarus-core",
			RuleID:   "T-L0-CORE-LOCK-VERIFY",
			Severity: "error",
			File:     contract.LockFilename,
			Message:  fmt.Sprintf("tartarus-core lock-verify rejected %s (kind=%s, status=%d, computed=%s).", contract.LockFilename, parsed.Kind, parsed.Status, parsed.ComputedDigest),
			Hint:     "Re-lock the contract with 'tartarus check --phase contract' or 'tartarus amend'.",
		}},
	}, true
}

// firstBin is the binary of the one test program a brownfield slice has
// (CP 7.13b: brownfield slices keep every test in one program).
func firstBin(built []builtProgram) string {
	if len(built) == 0 {
		return ""
	}
	return built[0].bin
}

// neverRanDiag reports a test program that the system could not start.
func neverRanDiag(gate, program string, res cmdResult) diag.Diagnostic {
	return diag.Diagnostic{Gate: gate, Tool: "tartarus-runner", RuleID: "T-L0-INTERNAL", Severity: "error",
		Message: fmt.Sprintf("Test program %s was built but could not be started: %v", program, res.Err)}
}

// redPhaseProgram runs one test program against the stub (CP 7.13b). It
// passes when the run ends, without timing out, with a status other than
// the program's expected one; a program that must exit 0 keeps the
// pre-7.13b messages.
func redPhaseProgram(ctx context.Context, tmpDir string, b builtProgram) gateOutput {
	redRes := runCmd(ctx, TestRunTimeout, nil, tmpDir, b.bin)
	redGate := diag.GateResult{
		Name:       "L0-red-phase",
		Status:     diag.StatusPass,
		DurationMs: redRes.Duration.Milliseconds(),
		Summary:    fmt.Sprintf("stub test exited %d (red-phase verified)", redRes.ExitCode),
	}
	switch {
	case redRes.neverRan():
		redGate.Status = diag.StatusFail
		redGate.Summary = "stub test did not start"
		return gateOutput{Gate: redGate, Diags: []diag.Diagnostic{neverRanDiag("L0-red-phase", testFileName(b.prog), redRes)}}
	case redRes.TimedOut:
		redGate.Status = diag.StatusFail
		redGate.Summary = "stub test timed out"
		return gateOutput{Gate: redGate, Diags: []diag.Diagnostic{{
			Gate:     "L0-red-phase",
			Tool:     "tartarus-runner",
			RuleID:   "T-L0-RED-PHASE-TIMEOUT",
			Severity: "error",
			Message:  "Stub test binary timed out instead of failing cleanly.",
			Hint:     "Ensure the stub returns explicit error codes without infinite loops.",
		}}}
	case redRes.ExitCode == b.prog.exit && b.prog.exit == 0:
		redGate.Status = diag.StatusFail
		redGate.Summary = "stub test exited 0 (vacuous tests)"
		return gateOutput{Gate: redGate, Diags: []diag.Diagnostic{{
			Gate:     "L0-red-phase",
			Tool:     "tartarus-runner",
			RuleID:   "T-L0-RED-PHASE-FAIL",
			Severity: "error",
			Message:  "Tests passed (exit code 0) against the unimplemented stub; tests are vacuous or stub is already implemented.",
			Hint:     "Write assertions in tests that fail until the real slice implementation is written.",
		}}}
	case redRes.ExitCode == b.prog.exit:
		redGate.Status = diag.StatusFail
		redGate.Summary = fmt.Sprintf("stub test exited %d, its expected status (vacuous tests)", redRes.ExitCode)
		return gateOutput{Gate: redGate, Diags: []diag.Diagnostic{{
			Gate:     "L0-red-phase",
			Tool:     "tartarus-runner",
			RuleID:   "T-L0-RED-PHASE-FAIL",
			Severity: "error",
			Message:  fmt.Sprintf("Test program %s ended with its expected status %d against the unimplemented stub; it is vacuous or the stub is already implemented.", testFileName(b.prog), b.prog.exit),
			Hint:     "Check the slice's results before the program ends, and end with another status when a check fails.",
		}}}
	}
	return gateOutput{Gate: redGate}
}
