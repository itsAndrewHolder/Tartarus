package gates

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

var leon3TrapRe = regexp.MustCompile(`T_LEON3_TRAP:([A-Za-z0-9_]+)`)

// sparc32Gate is the 32-bit SPARC lane a slice has: the bare-metal LEON3 for
// a freestanding slice, the hosted user-mode lane for every other.
func sparc32Gate(m *contract.Manifest) string {
	if m.Env == "freestanding" {
		return "L3-sparc-leon3"
	}
	return "L3-sparc-user"
}

// RunLayer3SPARC executes the dual 32-bit big-endian SPARC V8 gate:
//   - freestanding: bare-metal LEON3 (qemu-system-sparc -M leon3_generic)
//   - hosted: qemu-sparc32plus user-mode against 32-bit SPARC glibc
func RunLayer3SPARC(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun) (gateOutput, []TraceResult) {
	gateName := sparc32Gate(m)
	if m.Triage == "foreign_quarantine" {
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
		o, tr := asmSkip(gateName, "sparc", "sparc32")
		return o, []TraceResult{tr}
	}
	// CP 7.13b: one build and run per test program the lane selects.
	run := runSPARCUser
	if m.Env == "freestanding" {
		run = runSPARCLeon3
	}
	progs := sizes.programs(testPrograms(sliceDir, m, sparcLane))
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
// files, or `.sparc64.S` on the 64-bit lane) with the SPARC driver and the
// lane's machine flags into objects under tmpDir. A failure is reported as
// T-L3-SPARC-ASM.
func assembleSPARC(ctx context.Context, sliceDir, tmpDir, gateName, archName, lane, cpu string, machine []string, m *contract.Manifest) (objs, own []string, fail *gateOutput, tr TraceResult) {
	ownSrcs := ownSourcePaths(sliceDir, m, lane)
	// CP 8.21b: a Linux SPARC lane assembles its own CPU's file here, with
	// -fno-pie like every SPARC tree source, never as a C-driver input of
	// the (position-independent) link: the 32-bit file addresses its flag
	// table and environ absolutely, which the assembler would otherwise
	// turn into GOT offsets. LEON3 (cpu "") links neither file.
	asmSrcs := withoutPath(withoutPath(laneAsmPaths(sliceDir, m, lane), runtimeAsmPath("linux", "sparc")), runtimeAsmPath("linux", "sparc64"))
	if cpu != "" {
		asmSrcs = append([]string{runtimeAsmPath("linux", cpu)}, asmSrcs...)
	}
	for i, src := range asmSrcs {
		obj := filepath.Join(tmpDir, fmt.Sprintf("asm%d.o", i))
		args := append(slices.Clone(machine), "-fno-pie", "-c", src, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, sliceDir, "sparc64-linux-gnu-gcc", args...)
		if res.ExitCode != 0 {
			return nil, nil, &gateOutput{
				Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: res.Duration.Milliseconds(), Summary: "assembly failed"},
				Diags: []diag.Diagnostic{{
					Gate: gateName, Tool: "sparc64-linux-gnu-gcc", RuleID: "T-L3-SPARC-ASM",
					Severity: "error", File: filepath.Base(src), Message: strings.TrimSpace(res.Stderr),
				}},
			}, TraceResult{Gate: gateName, Arch: archName}
		}
		objs = append(objs, obj)
		if slices.Contains(ownSrcs, src) {
			own = append(own, obj)
		}
	}
	return objs, own, nil, TraceResult{}
}

func runSPARCLeon3(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun, prog testProgram, suffix string) (gateOutput, TraceResult) {
	const gateName = "L3-sparc-leon3"
	const archName = "sparc32-leon3"

	tmpDir, err := mkdirTempFixed("tartarus-l3-leon3")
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
	asmObjs, ownAsm, asmFail, asmTr := assembleSPARC(ctx, sliceDir, tmpDir, gateName, archName, lanes.LaneLeon3Bare, "", []string{"-m32", "-mcpu=v8"}, m)
	if asmFail != nil {
		return *asmFail, asmTr
	}
	args = append(args, asmObjs...)
	args = append(args, "-lgcc", "-o", elfPath)
	var regionMap string
	own := newOwnLink(elfPath+".map", ownSourcePaths(sliceDir, m, lanes.LaneLeon3Bare), args)
	own.objects = ownAsm
	if sizes != nil {
		args = append(args, own.flag())
		if sizes.budget != nil && len(sizes.budget.Regions) != 0 {
			regionMap = own.mapPath
		}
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

	sizes.elf(lanes.LaneLeon3Bare, elfPath, regionMap, own)
	if sizes.measureOnly() {
		return measuredOnly(gateName, compRes.Duration.Milliseconds()), TraceResult{Gate: gateName, Arch: archName}
	}

	runPath := filepath.Join(tmpDir, "run.elf")
	token, err := stampExitToken(elfPath, runPath, leon3ExitMark)
	if err != nil {
		rule, summary := "T-L3-SETUP", "no exit token"
		if errors.Is(err, errForgedExit) {
			rule, summary = "T-L3-SPARC-RUNTIME", "forged exit marker"
		}
		return gateOutput{
			Gate:  diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: compRes.Duration.Milliseconds(), Summary: summary},
			Diags: []diag.Diagnostic{{Gate: gateName, Tool: "tartarus-runner", RuleID: rule, Severity: "error", Message: err.Error()}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	qRes := runExec(ctx, execSpec{ // CP 8.21e: keyed by the linked program (before its token)
		gate: gateName, step: "l3-leon3", timeout: ArchTimeout, dir: tmpDir, bin: "qemu-system-sparc",
		args:   []string{"-M", "leon3_generic", "-m", "64M", "-nographic", "-no-reboot", "-kernel", runPath},
		roots:  []proofRoot{{"work", tmpDir}, {"slice", sliceDir}},
		exit:   token,
		pinned: map[string]string{runPath: token.program},
	})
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

	rc, ended := token.status(serial)
	if !ended || qRes.broken() {
		detail := strings.TrimSpace(token.readable(serial) + "\n" + qRes.Stderr)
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

	diffLines := ExtractDiffLines(serial)
	trace := TraceResult{
		Gate:        gateName,
		Arch:        archName,
		Ran:         true,
		ExitCode:    rc,
		DiffLines:   diffLines,
		PagingState: parsePagingState(serial),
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

	// CP 8.21a: the exit matched; judge the t_os_halt handle-leak report
	// from the serial console (serial lines may end in \r).
	if d := handleLeakDiagnostic(gateName, "qemu-system-sparc", testFileName(prog), serial+"\n"+qRes.Stderr, prog.openAtHalt); d != nil {
		return gateOutput{
			Gate:     diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "t_os handles left open at halt"},
			Diags:    []diag.Diagnostic{*d},
			RunClass: diag.FaultTestFailure,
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

// sparcUserTarget is one hosted SPARC user-mode gate: the registry lane it
// builds for, the compiler flags that select its ABI, and the QEMU user-mode
// emulator and C library tree its programs run on.
type sparcUserTarget struct {
	gate     string   // verify gate name
	arch     string   // trace arch of a run
	skipArch string   // trace arch of a skipped gate
	lane     string   // registry lane
	asmArch  string   // assembly token (the lane's asm_arch)
	machine  []string // compiler flags that select the ABI
	cflags   func() []string
	emulator string
	sysroot  string
	bin      string // program file stem
}

// sparcUser32 is L3-sparc-user: 32-bit SPARC V8 glibc under qemu-sparc32plus.
var sparcUser32 = sparcUserTarget{
	gate: "L3-sparc-user", arch: "sparc32-glibc", skipArch: "sparc32", lane: lanes.LaneSPARCUser, asmArch: "sparc",
	machine: []string{"-m32", "-mcpu=v8"}, cflags: sparcUserCFlags,
	emulator: "qemu-sparc32plus", sysroot: DefaultSPARC32Sysroot, bin: "sparc32_test",
}

// sparc64UserGate (CP 7.13e) is the hosted 64-bit SPARC gate.
const sparc64UserGate = "L3-sparc64-user"

// sparc64FreestandingReason is why L3-sparc64-user skips a freestanding
// slice: the lane is a hosted one (glibc under QEMU's user mode).
const sparc64FreestandingReason = "skipped (hosted lane: a freestanding slice has no 64-bit SPARC lane; L3-sparc-leon3 runs it on 32-bit SPARC)"

// sparcUser64 is L3-sparc64-user (CP 7.13e): 64-bit SPARC V9 glibc under
// qemu-sparc64, the first lane that is both LP64 and big-endian.
var sparcUser64 = sparcUserTarget{
	gate: sparc64UserGate, arch: "sparc64-glibc", skipArch: "sparc64", lane: lanes.LaneSPARC64User, asmArch: "sparc64",
	machine: []string{"-m64"}, cflags: sparc64UserCFlags,
	emulator: "qemu-sparc64", sysroot: DefaultSPARC64Sysroot, bin: "sparc64_test",
}

// RunLayer3SPARC64 (CP 7.13e) runs a hosted slice's test programs on the
// 64-bit big-endian SPARC lane, the way RunLayer3SPARC runs them on the
// 32-bit one. A freestanding slice skips with the reason: its SPARC lane
// is the bare-metal LEON3.
func RunLayer3SPARC64(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun) (gateOutput, []TraceResult) {
	t := sparcUser64
	skip := func(summary string) (gateOutput, []TraceResult) {
		return gateOutput{Gate: diag.GateResult{Name: t.gate, Status: diag.StatusSkipped, Summary: summary}},
			[]TraceResult{{Gate: t.gate, Arch: t.skipArch, Skipped: true}}
	}
	if m.Triage == "foreign_quarantine" {
		return skip("skipped (foreign_quarantine thin shell)")
	}
	if m.Env == "freestanding" {
		return skip(sparc64FreestandingReason)
	}
	if hasAsm(m) && len(laneAsmPaths(sliceDir, m, t.lane)) == 0 {
		o, tr := asmSkip(t.gate, t.asmArch, t.skipArch)
		return o, []TraceResult{tr}
	}
	progs := sizes.programs(testPrograms(sliceDir, m, t.lane))
	outs := make([]gateOutput, len(progs))
	var traces []TraceResult
	for i, p := range progs {
		sz := sizes
		if i > 0 {
			sz = nil // one size row per lane: the first program's
		}
		out, tr := runSPARCUserOn(ctx, t, sliceDir, m, sz, p, progSuffix(i))
		outs[i] = out
		traces = append(traces, labelTraces(p, tr)...)
	}
	return mergeProgramOutputs(t.gate, progs, outs), traces
}

func runSPARCUser(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun, prog testProgram, suffix string) (gateOutput, TraceResult) {
	return runSPARCUserOn(ctx, sparcUser32, sliceDir, m, sizes, prog, suffix)
}

// runSPARC64User builds and runs one test program on L3-sparc64-user.
func runSPARC64User(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun, prog testProgram, suffix string) (gateOutput, TraceResult) {
	return runSPARCUserOn(ctx, sparcUser64, sliceDir, m, sizes, prog, suffix)
}

// runSPARCUserOn builds one test program for a hosted SPARC target and runs
// it under the target's user-mode emulator.
func runSPARCUserOn(ctx context.Context, t sparcUserTarget, sliceDir string, m *contract.Manifest, sizes *sizeRun, prog testProgram, suffix string) (gateOutput, TraceResult) {
	gateName, archName := t.gate, t.arch

	tmpDir, err := mkdirTempFixed("tartarus-l3-user")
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

	binPath := filepath.Join(tmpDir, t.bin+suffix)
	incArgs := cIncludeRuntimeArgsForLane(sliceDir, m, t.lane)
	args := t.cflags()
	args = append(args, incArgs...)
	args = append(args, sliceSourcePaths(sliceDir, m, t.lane)...)
	args = append(args, prog.tests...)
	args = append(args, depSourcePaths(m, t.lane)...)
	args = append(args, rtMathSourcePath(m)...)
	asmObjs, ownAsm, asmFail, asmTr := assembleSPARC(ctx, sliceDir, tmpDir, gateName, archName, t.lane, t.asmArch, t.machine, m)
	if asmFail != nil {
		return *asmFail, asmTr
	}
	args = append(args, asmObjs...)
	args = append(args, withoutPath(hostedRuntimeInputs(m, t.asmArch), runtimeAsmPath("linux", t.asmArch))...)
	args = append(args, f64RuntimeFor(sliceSourcePaths(sliceDir, m, t.lane), prog.tests, depSourcePaths(m, t.lane))...)
	args = append(args, gcSections, "-o", binPath)
	own := newOwnLink(binPath+".map", ownSourcePaths(sliceDir, m, t.lane), args)
	own.objects = ownAsm
	if sizes != nil {
		args = append(args, own.flag())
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

	sizes.elf(t.lane, binPath, "", own)
	if sizes.measureOnly() {
		return measuredOnly(gateName, compRes.Duration.Milliseconds()), TraceResult{Gate: gateName, Arch: archName}
	}

	rRes := runExec(ctx, execSpec{ // CP 8.21e: keyed by the linked program
		gate: gateName, step: "l3-user", timeout: ArchTimeout, dir: tmpDir, bin: t.emulator,
		args:  []string{"-L", t.sysroot, binPath},
		roots: []proofRoot{{"work", tmpDir}, {"slice", sliceDir}},
	})
	totalMs := compRes.Duration.Milliseconds() + rRes.Duration.Milliseconds()
	if rRes.TimedOut {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "timeout"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: t.emulator, RuleID: "T-L3-SPARC-TIMEOUT",
				Severity: "error", Message: fmt.Sprintf("%s execution timed out after %s.", t.emulator, ArchTimeout),
			}},
		}, TraceResult{Gate: gateName, Arch: archName}
	}

	trace := TraceResult{
		Gate:        gateName,
		Arch:        archName,
		Ran:         true,
		ExitCode:    rRes.ExitCode,
		DiffLines:   ExtractDiffLines(rRes.Stdout),
		PagingState: parsePagingState(rRes.Stdout),
	}
	if runFaultClass(rRes, false) == "" && testExitMismatch(prog, rRes.ExitCode) {
		return gateOutput{
			Gate:     diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("exited %d, test_exit expects %d", rRes.ExitCode, prog.exit)},
			Diags:    []diag.Diagnostic{testExitDiagnostic(gateName, t.emulator, prog, rRes.ExitCode, rRes.Stderr+"\n"+rRes.Stdout)},
			RunClass: diag.FaultTestFailure,
		}, trace
	}
	if rRes.ExitCode != prog.exit {
		detail := strings.TrimSpace(rRes.Stderr + "\n" + rRes.Stdout)
		if detail == "" {
			detail = fmt.Sprintf("%s exited %d", t.emulator, rRes.ExitCode)
		}
		d := diag.Diagnostic{
			Gate: gateName, Tool: t.emulator, RuleID: "T-L3-SPARC-RUNTIME",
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

	// CP 8.21a: the exit matched; judge the t_os_halt handle-leak report.
	if d := handleLeakDiagnostic(gateName, t.emulator, testFileName(prog), rRes.Stdout+"\n"+rRes.Stderr, prog.openAtHalt); d != nil {
		return gateOutput{
			Gate:     diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "t_os handles left open at halt"},
			Diags:    []diag.Diagnostic{*d},
			RunClass: diag.FaultTestFailure,
		}, trace
	}

	return gateOutput{
		Gate: diag.GateResult{
			Name:       gateName,
			Status:     diag.StatusPass,
			DurationMs: totalMs,
			Summary:    t.emulator + " glibc",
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

// sparc64UserCFlags are the C flags of the 64-bit SPARC glibc build
// (L3-sparc64-user, CP 7.13e), before include paths: the same strict C89
// set as sparcUserCFlags with the 64-bit ABI.
func sparc64UserCFlags() []string {
	return []string{
		"-m64", "-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-O2", fpContractOff,
	}
}
