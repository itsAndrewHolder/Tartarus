package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// RunContract executes Layer 0B checks inside the sandbox:
//  1. Polyglot C89 + C++17 compilation of the locked header.
//  2. Strict C89 compilation of tests + sources + tartarus runtime.
//  3. Greenfield Red-Phase Check: test binary MUST fail against the stub.
func RunContract(ctx context.Context, sliceDir string, m *contract.Manifest) diag.Report {
	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseContract,
		Slice:       m.Name,
		Gates:       make([]diag.GateResult, 0, 3),
		Diagnostics: make([]diag.Diagnostic, 0),
	}

	tmpDir, err := os.MkdirTemp("", "tartarus-l0-*")
	if err != nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: "L0-setup", Tool: "tartarus-runner", RuleID: "T-L0-INTERNAL",
			Severity: "error", Message: err.Error(),
		})
		return rep
	}
	defer os.RemoveAll(tmpDir)

	// 1. Polyglot header check (C89 + C++17)
	startPoly := time.Now()
	probeC := filepath.Join(tmpDir, "probe_c89.c")
	probeCpp := filepath.Join(tmpDir, "probe_cpp17.cpp")
	probeBody := fmt.Sprintf("#include %q\nint t_probe_dummy(void) { return 0; }\n", m.Header)
	_ = os.WriteFile(probeC, []byte(probeBody), 0644)
	_ = os.WriteFile(probeCpp, []byte(probeBody), 0644)

	incArgs := cIncludeRuntimeArgs(sliceDir, m)
	cArgs := append([]string{"-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-fsyntax-only"}, incArgs...)
	cArgs = append(cArgs, probeC)
	cRes := runCmd(ctx, CompileTimeout, nil, sliceDir, "clang-20", cArgs...)

	cppArgs := append([]string{"-std=c++17", "-Wall", "-Wextra", "-Werror", "-fsyntax-only"}, incArgs...)
	cppArgs = append(cppArgs, probeCpp)
	cppRes := runCmd(ctx, CompileTimeout, nil, sliceDir, "clang++-20", cppArgs...)

	polyGate := diag.GateResult{
		Name:       "L0-polyglot-header",
		Status:     diag.StatusPass,
		DurationMs: time.Since(startPoly).Milliseconds(),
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
		if cppRes.ExitCode != 0 {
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

	// 2. Compile tests + sources under contract dialect (strict C89 unless foreign_quarantine)
	startComp := time.Now()
	binPath := filepath.Join(tmpDir, "contract_test_bin")
	var compRes cmdResult
	compTool := "gcc"
	if m.Triage == "foreign_quarantine" {
		objDir := filepath.Join(tmpDir, "q_objs")
		compRes, compTool = compileAndLinkDialect(
			ctx, sliceDir, objDir, binPath,
			"gcc", m.EffectiveForeignDialect(),
			[]string{"-Wall", "-Wextra", "-Werror"},
			incArgs,
			sliceSourcePaths(sliceDir, m),
			sliceTestPaths(sliceDir, m),
		)
	} else {
		compArgs := []string{"-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror"}
		compArgs = append(compArgs, incArgs...)
		compArgs = append(compArgs, sliceSourcePaths(sliceDir, m)...)
		compArgs = append(compArgs, sliceTestPaths(sliceDir, m)...)
		compArgs = append(compArgs, runtimeSourcePath(), "-o", binPath)
		compRes = runCmd(ctx, CompileTimeout, nil, sliceDir, "gcc", compArgs...)
	}
	compGate := diag.GateResult{
		Name:       "L0-contract-compile",
		Status:     diag.StatusPass,
		DurationMs: time.Since(startComp).Milliseconds(),
	}
	if compRes.ExitCode != 0 {
		compGate.Status = diag.StatusFail
		rep.Status = diag.StatusFail
		ds := diag.ParseCompilerDiagnostics("L0-contract-compile", compTool, compRes.Stderr)
		if len(ds) == 0 {
			ds = []diag.Diagnostic{{
				Gate: "L0-contract-compile", Tool: compTool, RuleID: "T-L0-COMPILE",
				Severity: "error", Message: strings.TrimSpace(compRes.Stderr),
			}}
		}
		rep.Diagnostics = append(rep.Diagnostics, ds...)
		rep.Gates = append(rep.Gates, compGate)
		rep.SortAndDedupe()
		return rep
	}
	rep.Gates = append(rep.Gates, compGate)

	// 3. Mode-specific Layer 0B behavioral check:
	//    - greenfield: tests MUST fail against unimplemented stub (Red-Phase check)
	//    - brownfield + legacy_oracle: legacy implementation compiles & passes locked tests and freezes T_DIFF trace
	//    - brownfield without legacy_oracle: baseline tests pass in-place against existing code
	if m.Mode == "greenfield" {
		redRes := runCmd(ctx, TestRunTimeout, nil, tmpDir, binPath)
		redGate := diag.GateResult{
			Name:       "L0-red-phase",
			Status:     diag.StatusPass,
			DurationMs: redRes.Duration.Milliseconds(),
			Summary:    fmt.Sprintf("stub test exited %d (red-phase verified)", redRes.ExitCode),
		}
		if redRes.TimedOut {
			redGate.Status = diag.StatusFail
			redGate.Summary = "stub test timed out"
			rep.Status = diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate:     "L0-red-phase",
				Tool:     "tartarus-runner",
				RuleID:   "T-L0-RED-PHASE-TIMEOUT",
				Severity: "error",
				Message:  "Stub test binary timed out instead of failing cleanly.",
				Hint:     "Ensure the stub returns explicit error codes without infinite loops.",
			})
		} else if redRes.ExitCode == 0 {
			redGate.Status = diag.StatusFail
			redGate.Summary = "stub test exited 0 (vacuous tests)"
			rep.Status = diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate:     "L0-red-phase",
				Tool:     "tartarus-runner",
				RuleID:   "T-L0-RED-PHASE-FAIL",
				Severity: "error",
				Message:  "Tests passed (exit code 0) against the unimplemented stub; tests are vacuous or stub is already implemented.",
				Hint:     "Write assertions in tests that fail until the real slice implementation is written.",
			})
		}
		rep.Gates = append(rep.Gates, redGate)
	} else if m.Mode == "brownfield" && m.LegacyOracle != nil {
		startOracle := time.Now()
		oracleBin := filepath.Join(tmpDir, "legacy_oracle_bin")
		oracleObjDir := filepath.Join(tmpDir, "oracle_objs")
		oracleIncArgs := append(append([]string{}, incArgs...), sliceOracleIncludeArgs(sliceDir, m)...)
		oComp, oTool := compileAndLinkDialect(
			ctx, sliceDir, oracleObjDir, oracleBin,
			"gcc", m.EffectiveOracleDialect(),
			[]string{"-Wall", "-Wextra"},
			oracleIncArgs,
			sliceOracleSourcePaths(sliceDir, m),
			sliceTestPaths(sliceDir, m),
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
			}
		}
		rep.Gates = append(rep.Gates, oracleGate)
	} else if m.Mode == "brownfield" {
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
		}
		rep.Gates = append(rep.Gates, baseGate)
	}

	rep.SortAndDedupe()
	return rep
}
