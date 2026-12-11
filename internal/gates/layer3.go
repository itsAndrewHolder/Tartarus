package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

var leon3ExitRe = regexp.MustCompile(`T_LEON3_EXIT:(-?\d+)`)
var leon3TrapRe = regexp.MustCompile(`T_LEON3_TRAP:([A-Za-z0-9_]+)`)

// RunLayer3SPARC executes the dual 32-bit big-endian SPARC V8 gate:
//   - freestanding: bare-metal LEON3 (qemu-system-sparc -M leon3_generic)
//   - hosted: qemu-sparc32plus user-mode against 32-bit SPARC glibc
func RunLayer3SPARC(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun) (gateOutput, []TraceResult) {
	if m.Triage == "foreign_quarantine" {
		gateName := "L3-sparc-user"
		if m.Env == "freestanding" {
			gateName = "L3-sparc-leon3"
		}
		return gateOutput{
			Gate: diag.GateResult{
				Name:    gateName,
				Status:  diag.StatusSkipped,
				Summary: "skipped (foreign_quarantine thin shell)",
			},
		}, []TraceResult{{Gate: gateName, Arch: "sparc32", Skipped: true}}
	}
	sparcLane := lanes.LaneSPARCUser
	if m.Env == "freestanding" {
		sparcLane = lanes.LaneLeon3Bare
	}
	if hasAsm(m) && len(laneAsmPaths(sliceDir, m, sparcLane)) == 0 {
		gateName := "L3-sparc-user"
		if m.Env == "freestanding" {
			gateName = "L3-sparc-leon3"
		}
		o, tr := asmSkip(gateName, "sparc", "sparc32")
		return o, []TraceResult{tr}
	}
	// CP 7.13b: one build and run per test program the lane selects.
	gateName := "L3-sparc-user"
	run := runSPARCUser
	if m.Env == "freestanding" {
		gateName, run = "L3-sparc-leon3", runSPARCLeon3
	}
	progs := testPrograms(sliceDir, m, sparcLane)
	outs := make([]gateOutput, len(progs))
	var traces []TraceResult
	for i, p := range progs {
		sz := sizes
		if i > 0 {
			sz = nil // one size row per lane: the first program's
		}
		out, tr := run(ctx, sliceDir, m, sz, p, progSuffix(i))
		outs[i] = out
		traces = append(traces, labelTraces(p, tr)...)
	}
	return mergeProgramOutputs(gateName, progs, outs), traces
}

// assembleSPARC (CP 3.4) assembles the assembly lane links (its `.sparc.S`
// files) with the SPARC V8 driver into objects under tmpDir. A failure is
// reported as T-L3-SPARC-ASM.
func assembleSPARC(ctx context.Context, sliceDir, tmpDir, gateName, archName, lane string, m *contract.Manifest) ([]string, *gateOutput, TraceResult) {
	var objs []string
	for i, src := range laneAsmPaths(sliceDir, m, lane) {
		obj := filepath.Join(tmpDir, fmt.Sprintf("asm%d.o", i))
		res := runCmd(ctx, CompileTimeout, nil, sliceDir, "sparc64-linux-gnu-gcc",
			"-m32", "-mcpu=v8", "-fno-pie", "-c", src, "-o", obj)
		if res.ExitCode != 0 {
			return nil, &gateOutput{
				Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: res.Duration.Milliseconds(), Summary: "assembly failed"},
				Diags: []diag.Diagnostic{{
					Gate: gateName, Tool: "sparc64-linux-gnu-gcc", RuleID: "T-L3-SPARC-ASM",
					Severity: "error", File: filepath.Base(src), Message: strings.TrimSpace(res.Stderr),
				}},
			}, TraceResult{Gate: gateName, Arch: archName}
		}
		objs = append(objs, obj)
	}
	return objs, nil, TraceResult{}
}

func runSPARCLeon3(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun, prog testProgram, suffix string) (gateOutput, TraceResult) {
	const gateName = "L3-sparc-leon3"
	const archName = "sparc32-leon3"

	tmpDir, err := os.MkdirTemp("", "tartarus-l3-leon3-*")
	if err != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, Summary: err.Error()},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "tartarus-runner", RuleID: "T-L3-SETUP",
				Severity: "error", Message: err.Error(),
			}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}
	defer os.RemoveAll(tmpDir)

	elfPath := filepath.Join(tmpDir, "leon3.elf")
	crt0 := filepath.Join(archDir(), "leon3", "crt0.S")
	rtC := filepath.Join(archDir(), "leon3", "leon3_runtime.c")
	ldScript := filepath.Join(archDir(), "leon3", "leon3.ld")

	args := []string{
		"-m32", "-mcpu=v8", "-O2", "-ffreestanding", "-nostdlib",
		"-I" + laneIncludeDir(lanes.LaneLeon3Bare),
		"-I" + includeDir(),
		"-I" + sliceDir,
		"-T", ldScript,
		crt0,
	}
	// Compile C sources cleanly with strict C89 flags via separate step or unified gcc call.
	// Assemble crt0.S into crt0.o first so -std=c89 -pedantic-errors -Werror applies cleanly to C files.
	crt0Obj := filepath.Join(tmpDir, "crt0.o")
	asmRes := runCmd(ctx, CompileTimeout, nil, sliceDir, "sparc64-linux-gnu-gcc",
		"-m32", "-mcpu=v8", "-fno-pie", "-c", crt0, "-o", crt0Obj)
	if asmRes.ExitCode != 0 {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: asmRes.Duration.Milliseconds(), Summary: "crt0.S assembly failed"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "sparc64-linux-gnu-gcc", RuleID: "T-L3-SPARC-ASM",
				Severity: "error", Message: strings.TrimSpace(asmRes.Stderr),
			}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	args = append(leon3CFlags(),
		"-I"+laneIncludeDir(lanes.LaneLeon3Bare),
		"-I"+includeDir(),
		"-I"+sliceDir,
	)
	args = append(args, depIncludeArgs(m)...)
	// CP 6.10c: t_rt_write and t_rt_trap are C in leon3_runtime.c, and the
	// cycle counter is C (arch/leon3/cycles.c); crt0.S is the lane's only
	// assembly. The shared assert printer is plain C.
	args = append(args, "-T", ldScript, crt0Obj)
	args = append(args, cycleSourcePaths(lanes.LaneLeon3Bare)...)
	args = append(args, rtC, runtimeAssertSourcePath())
	args = append(args, f64RuntimeFor(sliceSourcePaths(sliceDir, m, lanes.LaneLeon3Bare), prog.tests, depSourcePaths(m, lanes.LaneLeon3Bare))...)
	// CP 7.12: t_rt_halt only when a selected source calls it (t_os uart).
	args = append(args, rtHaltRuntimeFor("leon3", sliceSourcePaths(sliceDir, m, lanes.LaneLeon3Bare), prog.tests, depSourcePaths(m, lanes.LaneLeon3Bare))...)
	args = append(args, syncBackendInputs(m, lanes.LaneLeon3Bare)...)
	args = append(args, sliceSourcePaths(sliceDir, m, lanes.LaneLeon3Bare)...)
	args = append(args, prog.tests...)
	args = append(args, depSourcePaths(m, lanes.LaneLeon3Bare)...)
	args = append(args, rtMathSourcePath(m)...)
	asmObjs, asmFail, asmTr := assembleSPARC(ctx, sliceDir, tmpDir, gateName, archName, lanes.LaneLeon3Bare, m)
	if asmFail != nil {
		return *asmFail, asmTr
	}
	args = append(args, asmObjs...)
	args = append(args, "-lgcc", "-o", elfPath)
	var mapPath string
	if sizes != nil && sizes.budget != nil && len(sizes.budget.Regions) != 0 {
		mapPath = filepath.Join(tmpDir, "leon3.map")
		args = append(args, "-Wl,-Map,"+mapPath)
	}

	compRes := runCmd(ctx, CompileTimeout, nil, sliceDir, "sparc64-linux-gnu-gcc", args...)
	if compRes.ExitCode != 0 {
		ds := diag.ParseCompilerDiagnostics(gateName, "sparc64-linux-gnu-gcc", compRes.Stderr)
		if len(ds) == 0 {
			ds = []diag.Diagnostic{{
				Gate: gateName, Tool: "sparc64-linux-gnu-gcc", RuleID: "T-L3-SPARC-COMPILE",
				Severity: "error", Message: strings.TrimSpace(compRes.Stderr),
			}}
		}
		return gateOutput{
			Gate:  diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: compRes.Duration.Milliseconds(), Summary: "compile failed"},
			Diags: ds,
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	sizes.elf(lanes.LaneLeon3Bare, elfPath, mapPath)

	qRes := runCmd(ctx, ArchTimeout, nil, tmpDir, "qemu-system-sparc",
		"-M", "leon3_generic",
		"-m", "64M",
		"-nographic",
		"-no-reboot",
		"-kernel", elfPath,
	)
	totalMs := compRes.Duration.Milliseconds() + qRes.Duration.Milliseconds()
	serial := strings.ReplaceAll(qRes.Stdout, "\r\n", "\n")

	if qRes.TimedOut {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "LEON3 timeout"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "qemu-system-sparc", RuleID: "T-L3-SPARC-TIMEOUT",
				Severity: "error", Message: fmt.Sprintf("LEON3 execution timed out after %s.", ArchTimeout),
			}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	if tm := leon3TrapRe.FindStringSubmatch(serial); tm != nil {
		line := extractLineContaining(serial, "T_LEON3_TRAP:")
		// CP 2.3 (D4): map the trap PC to file:line and add an excerpt.
		return gateOutput{
			Gate:  diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "SPARC trap " + tm[1]},
			Diags: []diag.Diagnostic{leon3TrapDiagnostic(ctx, gateName, elfPath, line)},
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	if f, l, expr, ok := ParseAssertMarker(serial, m.AssertSites); ok {
		aFile, aLine, line := diag.CleanSlicePath(f), l, assertMessage(expr)
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "assertion failed"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "qemu-system-sparc", RuleID: "T-L3-SPARC-ASSERT",
				Severity: "error", Message: line,
				File: aFile, Line: aLine,
			}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	em := leon3ExitRe.FindStringSubmatch(serial)
	if em == nil {
		detail := strings.TrimSpace(serial + "\n" + qRes.Stderr)
		if len(detail) > 1500 {
			detail = detail[len(detail)-1500:]
		}
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "LEON3 failed to emit exit marker"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "qemu-system-sparc", RuleID: "T-L3-SPARC-BOOT",
				Severity: "error", Message: "LEON3 kernel did not reach T_LEON3_EXIT: " + detail,
				FaultClass: emulatorFaultClass(qRes),
			}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	rc, _ := strconv.Atoi(em[1])
	diffLines := ExtractDiffLines(serial)
	trace := TraceResult{
		Gate:      gateName,
		Arch:      archName,
		Ran:       true,
		ExitCode:  rc,
		DiffLines: diffLines,
	}

	if testExitMismatch(prog, rc) {
		return gateOutput{
			Gate:     diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("exited %d, test_exit expects %d", rc, prog.exit)},
			Diags:    []diag.Diagnostic{testExitDiagnostic(gateName, "qemu-system-sparc", prog, rc, "")},
			RunClass: diag.FaultTestFailure,
		}, trace
	}
	if rc != prog.exit {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("exited %d", rc)},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "qemu-system-sparc", RuleID: "T-L3-SPARC-RUNTIME",
				Severity: "error", Message: fmt.Sprintf("LEON3 test returned non-zero code %d.", rc),
			}},
		}, trace
	}

	return gateOutput{
		Gate: diag.GateResult{
			Name:       gateName,
			Status:     diag.StatusPass,
			DurationMs: totalMs,
			Summary:    "bare-metal LEON3 trap-checked",
		},
	}, trace
}

func runSPARCUser(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun, prog testProgram, suffix string) (gateOutput, TraceResult) {
	const gateName = "L3-sparc-user"
	const archName = "sparc32-glibc"

	tmpDir, err := os.MkdirTemp("", "tartarus-l3-user-*")
	if err != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, Summary: err.Error()},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "tartarus-runner", RuleID: "T-L3-SETUP",
				Severity: "error", Message: err.Error(),
			}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}
	defer os.RemoveAll(tmpDir)

	binPath := filepath.Join(tmpDir, "sparc32_test"+suffix)
	incArgs := cIncludeRuntimeArgs(sliceDir, m, lanes.LaneSPARCUser)
	args := sparcUserCFlags()
	args = append(args, incArgs...)
	args = append(args, sliceSourcePaths(sliceDir, m, lanes.LaneSPARCUser)...)
	args = append(args, prog.tests...)
	args = append(args, depSourcePaths(m, lanes.LaneSPARCUser)...)
	args = append(args, rtMathSourcePath(m)...)
	asmObjs, asmFail, asmTr := assembleSPARC(ctx, sliceDir, tmpDir, gateName, archName, lanes.LaneSPARCUser, m)
	if asmFail != nil {
		return *asmFail, asmTr
	}
	args = append(args, asmObjs...)
	args = append(args, hostedRuntimeInputs(m, "sparc")...)
	args = append(args, f64RuntimeFor(sliceSourcePaths(sliceDir, m, lanes.LaneSPARCUser), prog.tests, depSourcePaths(m, lanes.LaneSPARCUser))...)
	args = append(args, "-o", binPath)

	compRes := runCmd(ctx, CompileTimeout, nil, sliceDir, "sparc64-linux-gnu-gcc", args...)
	if compRes.ExitCode != 0 {
		ds := diag.ParseCompilerDiagnostics(gateName, "sparc64-linux-gnu-gcc", compRes.Stderr)
		if len(ds) == 0 {
			ds = []diag.Diagnostic{{
				Gate: gateName, Tool: "sparc64-linux-gnu-gcc", RuleID: "T-L3-SPARC-COMPILE",
				Severity: "error", Message: strings.TrimSpace(compRes.Stderr),
			}}
		}
		return gateOutput{
			Gate:  diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: compRes.Duration.Milliseconds(), Summary: "compile failed"},
			Diags: ds,
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	sizes.elf(lanes.LaneSPARCUser, binPath, "")

	rRes := runCmd(ctx, ArchTimeout, nil, tmpDir, "qemu-sparc32plus", "-L", DefaultSPARC32Sysroot, binPath)
	totalMs := compRes.Duration.Milliseconds() + rRes.Duration.Milliseconds()
	if rRes.TimedOut {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "timeout"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "qemu-sparc32plus", RuleID: "T-L3-SPARC-TIMEOUT",
				Severity: "error", Message: fmt.Sprintf("qemu-sparc32plus execution timed out after %s.", ArchTimeout),
			}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	trace := TraceResult{
		Gate:      gateName,
		Arch:      archName,
		Ran:       true,
		ExitCode:  rRes.ExitCode,
		DiffLines: ExtractDiffLines(rRes.Stdout),
	}
	if runFaultClass(rRes, false) == "" && testExitMismatch(prog, rRes.ExitCode) {
		return gateOutput{
			Gate:     diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("exited %d, test_exit expects %d", rRes.ExitCode, prog.exit)},
			Diags:    []diag.Diagnostic{testExitDiagnostic(gateName, "qemu-sparc32plus", prog, rRes.ExitCode, rRes.Stderr+"\n"+rRes.Stdout)},
			RunClass: diag.FaultTestFailure,
		}, trace
	}
	if rRes.ExitCode != prog.exit {
		detail := strings.TrimSpace(rRes.Stderr + "\n" + rRes.Stdout)
		if detail == "" {
			detail = fmt.Sprintf("qemu-sparc32plus exited %d", rRes.ExitCode)
		}
		d := diag.Diagnostic{
			Gate: gateName, Tool: "qemu-sparc32plus", RuleID: "T-L3-SPARC-RUNTIME",
			Severity: "error", Message: detail,
			// qemu-user re-raises a guest's fatal signal on itself, so the
			// decoded signal is the guest's.
			FaultClass: runFaultClass(rRes, false),
		}
		// CP 2.2: the hosted runtime prints the guest assert marker; locate it.
		if f, l, expr, ok := ParseAssertMarker(rRes.Stderr+"\n"+rRes.Stdout, m.AssertSites); ok {
			d.File, d.Line, d.Message = diag.CleanSlicePath(f), l, assertMessage(expr)
		}
		return gateOutput{
			Gate:  diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("exited %d", rRes.ExitCode)},
			Diags: []diag.Diagnostic{d},
		}, trace
	}

	return gateOutput{
		Gate: diag.GateResult{
			Name:       gateName,
			Status:     diag.StatusPass,
			DurationMs: totalMs,
			Summary:    "qemu-sparc32plus glibc",
		},
	}, trace
}

// leon3CFlags are the C flags of the bare-metal LEON3 build (L3-sparc-leon3),
// before include paths; fpContractOff is the CP 6.10 float policy.
func leon3CFlags() []string {
	return []string{
		"-m32", "-mcpu=v8", "-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
		"-O2", "-g", fpContractOff, "-ffreestanding", "-fno-pie", "-no-pie", "-static", "-nostdlib",
	}
}

// sparcUserCFlags are the C flags of the 32-bit SPARC glibc build
// (L3-sparc-user), before include paths; fpContractOff is the CP 6.10 policy.
func sparcUserCFlags() []string {
	return []string{
		"-m32", "-mcpu=v8", "-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-O2", fpContractOff,
	}
}
