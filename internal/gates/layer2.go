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
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// RunLayer2DOS compiles the slice using Open Watcom v2 (16-bit large model first,
// with mechanical fallback to 32-bit DOS32A ONLY on >64KB segment/object overflow
// or explicit 64-bit integer usage), then boots headless FreeDOS 1.4 in QEMU
// with COM1 capture and JPL Rule 10 canary guards.
//
// CP 6.12a: after a passing 16-bit run the same tests also run in 32-bit DOS
// (wcc386 + DOS/32A) inside the same gate, so both DOS lanes execute; a slice
// that already fell back to 32-bit runs once. One trace per executed mode.
func RunLayer2DOS(ctx context.Context, sliceDir string, m *contract.Manifest) (gateOutput, []TraceResult) {
	return runLayer2DOSBoth(ctx, sliceDir, m, nil)
}

// dosBothSummary is the L2-dos summary when a slice ran in both modes.
const dosBothSummary = "16-bit real mode + 32-bit DOS/32A"

// dos16StackBytes is the 16-bit DOS stack size passed to wlink
// (option stack=8192) and read by T-L1-STACK-CALLGRAPH (CP 9.10, A4).
const dos16StackBytes = 8192

// dosSkippedForConcurrentHosted reports the L2-dos skip rule shared between
// runLayer2DOS and applicableLaneStackBounds (CP 9.10, A4).
func dosSkippedForConcurrentHosted(m *contract.Manifest) bool {
	return m.Env == "hosted" && m.Concurrency == "concurrent"
}

func runLayer2DOSBoth(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun) (gateOutput, []TraceResult) {
	// CP 7.13b: each test program the DOS lanes select runs in both modes.
	progs := sizes.programs(testPrograms(sliceDir, m, lanes.LaneDOS16))
	outs := make([]gateOutput, len(progs))
	var traces []TraceResult
	for i, p := range progs {
		sz := sizes
		if i > 0 {
			sz = nil // one DOS size row per slice: the first program's
		}
		out, trs := runLayer2DOSProgram(ctx, sliceDir, m, sz, p)
		outs[i] = out
		traces = append(traces, labelTraces(p, trs...)...)
	}
	return mergeProgramOutputs("L2-dos", progs, outs), traces
}

// runLayer2DOSProgram runs one test program 16-bit first and, when that
// passes, 32-bit too (CP 6.12a).
func runLayer2DOSProgram(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun, prog testProgram) (gateOutput, []TraceResult) {
	out16, tr16 := runLayer2DOS(ctx, sliceDir, m, dosModeAuto, sizes, prog)
	if out16.Gate.Status != diag.StatusPass || tr16.Arch != lanes.LaneDOS16 {
		return out16, []TraceResult{tr16}
	}
	// The 32-bit run records no sizes on purpose: L4-size keeps one DOS row per
	// slice (the mode the 16-bit-first rule picked), so size_budget is not
	// applied to a second DOS binary (a v0.4.1 decision, STATE.md CP 6.12a).
	out32, tr32 := runLayer2DOS(ctx, sliceDir, m, dosModeSecond32, nil, prog)
	traces := []TraceResult{tr16, tr32}
	if out32.Gate.Status != diag.StatusPass {
		out32.Gate.DurationMs += out16.Gate.DurationMs
		for i := range out32.Diags {
			d := &out32.Diags[i]
			if !strings.HasPrefix(d.Message, "[dos32] ") {
				d.Message = "[dos32] " + d.Message
			}
			if d.Provenance == nil {
				d.Provenance = &diag.ProvenanceEntry{Toolchain: "wcc386", ToolchainSource: "pinned_image"}
			}
			d.Provenance.Lane = lanes.LaneDOS32
		}
		return out32, traces
	}
	out16.Gate.Summary = dosBothSummary
	out16.Gate.DurationMs += out32.Gate.DurationMs
	return out16, traces
}

// DOS lane modes: auto is the gate's behaviour (16-bit, falling back to
// 32-bit on the listed link/size errors); the strict modes build exactly one
// mode with no fallback (CP 2.10 probes each mode on its own).
const (
	dosModeAuto = iota
	dosModeOnly16
	dosModeOnly32
	// dosModeSecond32 is dosModeOnly32 run after a passing 16-bit build
	// (CP 6.12a); it differs only in its label.
	dosModeSecond32
)

func runLayer2DOS(ctx context.Context, sliceDir string, m *contract.Manifest, mode int, sizes *sizeRun, prog testProgram) (gateOutput, TraceResult) {
	force32 := mode == dosModeOnly32 || mode == dosModeSecond32
	if m.Triage == "foreign_quarantine" {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    "L2-dos",
				Status:  diag.StatusSkipped,
				Summary: "skipped (foreign_quarantine thin shell)",
			},
		}, TraceResult{Gate: "L2-dos", Arch: "dos", Skipped: true}
	}
	if hasAsm(m) && len(laneAsmPaths(sliceDir, m, lanes.LaneDOS16)) == 0 && !hasLaneCBackend(m, lanes.LaneDOS16) {
		// CP 3.4: Open Watcom cannot assemble GNU `.S`; DOS needs a `.asm`
		// variant or a C backend selected on asm_arch=dos (CP 9.5, A1).
		return asmSkip("L2-dos", "dos", "dos")
	}
	if dosSkippedForConcurrentHosted(m) {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    "L2-dos",
				Status:  diag.StatusSkipped,
				Summary: "skipped (concurrent hosted slice requires POSIX threads)",
			},
		}, TraceResult{Gate: "L2-dos", Arch: "dos", Skipped: true}
	}

	tmpDir, err := mkdirTempFixed("tartarus-l2")
	if err != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, Summary: err.Error()},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "tartarus-runner", RuleID: "T-L2-SETUP",
				Severity: "error", Message: err.Error(),
			}},
		}, TraceResult{Gate: "L2-dos", Arch: "dos"}
	}
	defer os.RemoveAll(tmpDir)

	modeLabel := "16-bit real mode"
	exePath := filepath.Join(tmpDir, "TEST.EXE")

	compErr := compileAndLinkDOS(ctx, sliceDir, tmpDir, m, exePath, force32, prog.tests)
	if compErr != nil && mode == dosModeOnly16 {
		return gateOutput{
			Gate:  diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: compErr.DurationMs, Summary: "16-bit DOS compile/link failed"},
			Diags: []diag.Diagnostic{compErr.Diag},
		}, TraceResult{Gate: "L2-dos", Arch: "dos16"}
	}
	if compErr != nil && force32 {
		return gateOutput{
			Gate:  diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: compErr.DurationMs, Summary: "32-bit DOS compile/link failed"},
			Diags: []diag.Diagnostic{compErr.Diag},
		}, TraceResult{Gate: "L2-dos", Arch: "dos32"}
	}
	if mode == dosModeOnly32 {
		modeLabel = "32-bit extended fallback"
	}
	if mode == dosModeSecond32 {
		modeLabel = "32-bit DOS/32A"
	}
	if compErr != nil {
		if is16BitOverflowOr64BitErr(compErr.Message) {
			// Mechanical fallback to 32-bit extended DOS ONLY on >64KB / 64-bit limit
			fallbackErr := compileAndLinkDOS(ctx, sliceDir, tmpDir, m, exePath, true, prog.tests)
			if fallbackErr != nil {
				return gateOutput{
					Gate:  diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: fallbackErr.DurationMs, Summary: "32-bit DOS compile/link failed"},
					Diags: []diag.Diagnostic{fallbackErr.Diag},
				}, TraceResult{Gate: "L2-dos", Arch: "dos32"}
			}
			modeLabel = "32-bit extended fallback"
		} else {
			return gateOutput{
				Gate:  diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: compErr.DurationMs, Summary: "16-bit DOS compile/link failed"},
				Diags: []diag.Diagnostic{compErr.Diag},
			}, TraceResult{Gate: "L2-dos", Arch: "dos16"}
		}
	}

	archTag := "dos16"
	if force32 || modeLabel == "32-bit extended fallback" {
		archTag = "dos32"
	}

	var own []string
	for i := range ownSourcePaths(sliceDir, m, archTag) {
		own = append(own, filepath.Join(tmpDir, dosOwnObject(i)))
	}
	sizes.dos(archTag, dosMapPath(tmpDir), own)
	if sizes.measureOnly() {
		return measuredOnly("L2-dos", 0), TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	// Prepare writable FreeDOS boot floppy copy in /tmp
	imgPath := filepath.Join(tmpDir, "fd.img")
	baseImg, err := os.ReadFile(DefaultDOSImage)
	if err != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, Summary: "missing FreeDOS image"},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "qemu-system-i386", RuleID: "T-L2-IMAGE",
				Severity: "error", Message: err.Error(),
			}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}
	if err := os.WriteFile(imgPath, baseImg, 0644); err != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, Summary: err.Error()},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "qemu-system-i386", RuleID: "T-L2-IMAGE",
				Severity: "error", Message: err.Error(),
			}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	runPath := filepath.Join(tmpDir, "RUN.EXE")
	token, err := stampExitToken(exePath, runPath, dosExitMark)
	if err != nil {
		rule, summary := "T-L2-SETUP", "no exit token"
		if errors.Is(err, errForgedExit) {
			rule, summary = "T-L2-DOS-RUNTIME", "forged exit marker"
		}
		return gateOutput{
			Gate:  diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, Summary: modeLabel + " " + summary},
			Diags: []diag.Diagnostic{{Gate: "L2-dos", Tool: "tartarus-runner", RuleID: rule, Severity: "error", Message: err.Error()}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	autoBat := filepath.Join(tmpDir, "FDAUTO.BAT")
	_ = os.WriteFile(autoBat, []byte("@ECHO OFF\r\nA:\\TEST.EXE\r\nA:\\HALT.COM\r\n"), 0644)

	if mres := runCmd(ctx, 10*time.Second, nil, tmpDir, "mcopy", "-o", "-i", imgPath, runPath, "::/TEST.EXE"); mres.ExitCode != 0 {
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, Summary: "mcopy TEST.EXE failed"},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "mtools", RuleID: "T-L2-FLOPPY",
				Severity: "error", Message: strings.TrimSpace(mres.Stderr),
			}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}
	if mres := runCmd(ctx, 10*time.Second, nil, tmpDir, "mcopy", "-o", "-i", imgPath, autoBat, "::/FDAUTO.BAT"); mres.ExitCode != 0 {
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, Summary: "mcopy FDAUTO.BAT failed"},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "mtools", RuleID: "T-L2-FLOPPY",
				Severity: "error", Message: strings.TrimSpace(mres.Stderr),
			}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	// CP 8.21e: keyed by the program (before its token), the FreeDOS image,
	// the batch file and mcopy, which build the floppy (its bytes hold copy
	// times).
	qres := runExec(ctx, execSpec{
		gate: "L2-dos", step: "l2-dos:" + archTag, timeout: ArchTimeout, dir: tmpDir, bin: "qemu-system-i386",
		args: []string{"-M", "pc", "-m", "32", "-display", "none", "-no-reboot",
			"-device", "isa-debug-exit,iobase=0xf4,iosize=0x04", "-serial", "stdio",
			"-drive", "file=" + imgPath + ",format=raw,if=floppy"},
		roots:   []proofRoot{{"work", tmpDir}},
		exit:    token,
		derived: map[string][]string{imgPath: {DefaultDOSImage, exePath, autoBat, "mcopy"}},
	})
	totalMs := qres.Duration.Milliseconds()
	serial := strings.ReplaceAll(qres.Stdout, "\r\n", "\n")

	if strings.Contains(serial, "T_DOS_FAULT:") {
		// CP 2.4 (D4): locate the fault through the wlink map + OMF line records.
		return gateOutput{
			Gate:  diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: totalMs, Summary: modeLabel + " CPU fault"},
			Diags: []diag.Diagnostic{dosFaultDiagnostic(ctx, serial, dosMapPath(tmpDir))},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	if qres.TimedOut {
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: totalMs, Summary: "FreeDOS QEMU timeout"},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "qemu-system-i386", RuleID: "T-L2-DOS-TIMEOUT",
				Severity: "error", Message: dos32Unlocated(archTag) + fmt.Sprintf("DOS execution timed out after %s (%s).", ArchTimeout, modeLabel),
			}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	if strings.Contains(serial, "T_DOS_CANARY_CORRUPT") {
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: totalMs, Summary: modeLabel + " canary corruption"},
			Diags: []diag.Diagnostic{{
				Gate:     "L2-dos",
				Tool:     "qemu-system-i386",
				RuleID:   "T-L2-DOS-CANARY",
				Severity: "error",
				Message:  "JPL Rule 10 canary sentinel corruption detected in FreeDOS execution (" + modeLabel + ").",
				Hint:     "Check bounded buffer writes, array indices, and stack frame integrity.",
			}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	if f, l, expr, ok := ParseAssertMarker(serial, m.AssertSites); ok {
		aFile, aLine, line := diag.CleanSlicePath(f), l, assertMessage(expr)
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: totalMs, Summary: modeLabel + " assertion failed"},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "qemu-system-i386", RuleID: "T-L2-DOS-ASSERT",
				Severity: "error", Message: line,
				File: aFile, Line: aLine,
			}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	rc, ended := token.status(serial)
	if !ended || qres.broken() {
		detail := strings.TrimSpace(token.readable(serial) + "\n" + qres.Stderr)
		if len(detail) > 1500 {
			detail = detail[len(detail)-1500:]
		}
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: totalMs, Summary: modeLabel + " did not reach runtime exit"},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "qemu-system-i386", RuleID: "T-L2-DOS-CRASH",
				Severity: "error", Message: dos32Unlocated(archTag) + "DOS binary did not emit T_DOS_EXIT marker: " + detail,
				Hint:       "Check for 16-bit DOS stack overflow (move large local buffers to static storage) or wild pointer writes.",
				FaultClass: emulatorFaultClass(qres),
			}},
		}, TraceResult{Gate: "L2-dos", Arch: archTag}
	}

	diffLines := ExtractDiffLines(serial)
	trace := TraceResult{
		Gate:        "L2-dos",
		Arch:        archTag,
		Ran:         true,
		ExitCode:    rc,
		DiffLines:   diffLines,
		PagingState: parsePagingState(serial),
	}

	if testExitMismatch(prog, rc) {
		return gateOutput{
			Gate:     diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("%s exited %d, test_exit expects %d", modeLabel, rc, prog.exit)},
			Diags:    []diag.Diagnostic{testExitDiagnostic("L2-dos", "qemu-system-i386", prog, rc, "")},
			RunClass: diag.FaultTestFailure,
		}, trace
	}
	if rc != prog.exit {
		return gateOutput{
			Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("%s exited %d", modeLabel, rc)},
			Diags: []diag.Diagnostic{{
				Gate: "L2-dos", Tool: "qemu-system-i386", RuleID: "T-L2-DOS-RUNTIME",
				Severity: "error", Message: fmt.Sprintf("FreeDOS test returned non-zero code %d (%s).", rc, modeLabel),
			}},
		}, trace
	}
	// CP 8.21a: judge the t_os_halt handle-leak report on DOS too.
	if d := handleLeakDiagnostic("L2-dos", "qemu-system-i386", testFileName(prog), serial, prog.openAtHalt); d != nil {
		return gateOutput{
			Gate:     diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, DurationMs: totalMs, Summary: "t_os handles left open at halt"},
			Diags:    []diag.Diagnostic{*d},
			RunClass: diag.FaultTestFailure,
		}, trace
	}

	return gateOutput{
		Gate: diag.GateResult{
			Name:       "L2-dos",
			Status:     diag.StatusPass,
			DurationMs: totalMs,
			Summary:    modeLabel,
		},
	}, trace
}

type dosCompileErr struct {
	DurationMs int64
	Message    string
	Diag       diag.Diagnostic
}

func compileAndLinkDOS(ctx context.Context, sliceDir, tmpDir string, m *contract.Manifest, exeOut string, use32 bool, tests []string) *dosCompileErr {
	cc := "wcc"
	sysName := "dos"
	// -d1 adds OMF line records only (codegen is byte-identical, checked
	// with wdis); CP 2.4 reads them back with dmpobj to locate a fault.
	baseFlags := []string{"-ml", "-za", "-wx", "-we", "-zq", "-bt=dos", "-d1"}
	// CP 6.10c: the runtime reaches the hardware only through the declared
	// port kit (arch/dos/t_rt_port.c since CP 8.21c), so it compiles with
	// -za (no Watcom extensions); only the 16-bit fault handler file keeps
	// them (__interrupt), with faultFlags.
	rtFlags := []string{"-ml", "-za", "-wx", "-zq", "-bt=dos", "-d1"}
	faultFlags := []string{"-ml", "-wx", "-zq", "-bt=dos", "-d1"}
	faultRT := "t_dos_fault16.c"
	if use32 {
		cc = "wcc386"
		sysName = "dos32a"
		// No -d1: the 32-bit lane has no fault handler, so no line lookup.
		baseFlags = []string{"-za", "-wx", "-we", "-zq", "-bt=dos"}
		rtFlags = []string{"-za", "-wx", "-zq", "-bt=dos"}
		faultFlags = rtFlags
		faultRT = "t_dos_fault32.c"
	}

	dosLane := lanes.LaneDOS16
	if use32 {
		dosLane = lanes.LaneDOS32
	}
	incArgs := []string{"-i=/opt/watcom/h", "-i=" + laneIncludeDir(dosLane), "-i=" + includeDir(), "-i=" + sliceDir}
	for _, d := range m.ResolvedDeps {
		incArgs = append(incArgs, "-i="+d.Dir)
	}
	var objs []string
	var totalMs int64

	compileOne := func(srcPath, objName string, extra []string, flags []string) *dosCompileErr {
		objPath := filepath.Join(tmpDir, objName)
		args := make([]string, 0, len(flags)+len(incArgs)+len(extra)+3)
		args = append(args, flags...)
		args = append(args, incArgs...)
		args = append(args, extra...)
		args = append(args, "-fo="+objPath, srcPath)

		res := runCmd(ctx, CompileTimeout, nil, tmpDir, cc, args...)
		totalMs += res.Duration.Milliseconds()
		if res.ExitCode != 0 {
			combined := strings.TrimSpace(res.Stdout + "\n" + res.Stderr)
			return &dosCompileErr{
				DurationMs: totalMs,
				Message:    combined,
				Diag: diag.Diagnostic{
					Gate: "L2-dos", Tool: cc, RuleID: "T-L2-DOS-COMPILE",
					Severity: "error", File: filepath.Base(srcPath), Message: combined,
				},
			}
		}
		objs = append(objs, objPath)
		return nil
	}

	for i, s := range sliceSourcePaths(sliceDir, m, dosLane) {
		if err := compileOne(s, dosOwnObject(i), nil, baseFlags); err != nil {
			return err
		}
	}
	for i, t := range tests {
		if err := compileOne(t, fmt.Sprintf("t%d.obj", i), []string{"-dmain=t_dos_user_main"}, baseFlags); err != nil {
			return err
		}
	}
	for i, ds := range depSourcePaths(m, dosLane) {
		if err := compileOne(ds, fmt.Sprintf("dep%d.obj", i), nil, baseFlags); err != nil {
			return err
		}
	}
	for i, rtMath := range rtMathSourcePath(m) {
		if err := compileOne(rtMath, fmt.Sprintf("rtmath%d.obj", i), nil, baseFlags); err != nil {
			return err
		}
	}
	dosRT := filepath.Join(archDir(), "dos", "tartarus_dos_runtime.c")
	if err := compileOne(dosRT, "dosrt.obj", nil, rtFlags); err != nil {
		return err
	}
	// CP 5.12: the registry's sync backend, for a slice that uses t_mutex_t.
	for i, src := range syncBackendInputs(m, dosLane) {
		if err := compileOne(src, fmt.Sprintf("sync%d.obj", i), nil, rtFlags); err != nil {
			return err
		}
	}
	// CP 3.5: the shared assert printer, compiled like the runtime.
	if err := compileOne(runtimeAssertSourcePath(), "rtassert.obj", nil, rtFlags); err != nil {
		return err
	}
	// CP 6.10: t_emit_f64_bits only when the slice calls it, so a program
	// without doubles never links the x87 emulator.
	f64Callers := append(sliceSourcePaths(sliceDir, m, dosLane), tests...)
	if f64RuntimeNeeded(append(f64Callers, depSourcePaths(m, dosLane)...)) {
		if err := compileOne(runtimeF64SourcePath(), "rtf64.obj", nil, rtFlags); err != nil {
			return err
		}
	}
	// CP 7.12: t_rt_halt only when a selected source calls it (t_os uart).
	for i, src := range rtHaltRuntimeFor("dos", f64Callers, depSourcePaths(m, dosLane)) {
		if err := compileOne(src, fmt.Sprintf("rthalt%d.obj", i), nil, rtFlags); err != nil {
			return err
		}
	}
	// CP 2.4: the lane picks the fault handler file (no #if in the runtime).
	if err := compileOne(filepath.Join(archDir(), "dos", faultRT), "dosflt.obj", nil, faultFlags); err != nil {
		return err
	}
	// CP 8.21c: the port kit in C (formerly assembly), one file for
	// both lanes.
	if err := compileOne(dosPortKitSourcePath(), "dosport.obj", nil, dosPortKitFlags(rtFlags)); err != nil {
		return err
	}
	// CP 9.5 (A1): DOS interrupt-masking port kit, linked only when called.
	for i, src := range dosIrqRuntimeFor(f64Callers, depSourcePaths(m, dosLane)) {
		if err := compileOne(src, fmt.Sprintf("dosirq%d.obj", i), nil, dosPortKitFlags(rtFlags)); err != nil {
			return err
		}
	}
	// CP 6.10c: the registry's cycle sources (C only since CP 8.21c); the
	// 16-bit lane reaches the device objects as far data.
	cycleAsm, cycleC := splitAsmC(cycleSourcePaths(dosLane))
	for i, src := range cycleC {
		if err := compileOne(src, fmt.Sprintf("cycles%d.obj", i), nil, dosCycleFlags(rtFlags, use32)); err != nil {
			return err
		}
	}
	// CP 8.21c: the lane's device object (internal/devmap) places the BIOS
	// tick word that cycles.c reads.
	devObj, derr := writeDeviceObject(tmpDir, dosLane)
	if derr != nil {
		return &dosCompileErr{
			DurationMs: totalMs,
			Message:    derr.Error(),
			Diag: diag.Diagnostic{
				Gate: "L2-dos", Tool: "devmap", RuleID: "T-L2-DOS-COMPILE",
				Severity: "error", Message: derr.Error(),
			},
		}
	}
	if devObj != "" {
		objs = append(objs, devObj)
	}
	// CP 3.4: isolated `.asm` sources (a slice's, and any cycle assembly a
	// lane registers) are assembled with Open Watcom wasm.
	asmFlags := []string{"-ml", "-zq", "-we", "-bt=dos"}
	if use32 {
		asmFlags = []string{"-zq", "-we", "-bt=dos"}
	}
	asmSrcs := append(cycleAsm, laneAsmPaths(sliceDir, m, dosLane)...)
	ownSrcs := ownSourcePaths(sliceDir, m, dosLane)
	for i, src := range asmSrcs {
		objPath := filepath.Join(tmpDir, fmt.Sprintf("asm%d.obj", i))
		if k := slices.Index(ownSrcs, src); k >= 0 {
			objPath = filepath.Join(tmpDir, dosOwnObject(k))
		}
		args := append([]string{}, asmFlags...)
		args = append(args, "-fo="+objPath, src)
		res := runCmd(ctx, CompileTimeout, nil, tmpDir, "wasm", args...)
		totalMs += res.Duration.Milliseconds()
		if res.ExitCode != 0 {
			combined := strings.TrimSpace(res.Stdout + "\n" + res.Stderr)
			return &dosCompileErr{
				DurationMs: totalMs,
				Message:    combined,
				Diag: diag.Diagnostic{
					Gate: "L2-dos", Tool: "wasm", RuleID: "T-L2-DOS-COMPILE",
					Severity: "error", File: filepath.Base(src), Message: combined,
				},
			}
		}
		objs = append(objs, objPath)
	}

	linkArgs := []string{"system", sysName, "option", "quiet", "option", "map=" + dosMapPath(tmpDir)}
	if use32 {
		linkArgs = append(linkArgs, "option", "stub=/opt/watcom/binw/dos32a.exe")
	} else {
		linkArgs = append(linkArgs, "option", fmt.Sprintf("stack=%d", dos16StackBytes))
	}
	linkArgs = append(linkArgs, "name", exeOut)
	for _, o := range objs {
		linkArgs = append(linkArgs, "file", o)
	}
	lres := runCmd(ctx, CompileTimeout, nil, tmpDir, "wlink", linkArgs...)
	totalMs += lres.Duration.Milliseconds()
	if lres.ExitCode != 0 {
		combined := strings.TrimSpace(lres.Stdout + "\n" + lres.Stderr)
		rule := "T-L2-DOS-LINK"
		if !use32 && len(dosUndefinedNon64(combined)) > 0 {
			rule = "T-L2-DOS16-LINK"
		}
		return &dosCompileErr{
			DurationMs: totalMs,
			Message:    combined,
			Diag: diag.Diagnostic{
				Gate: "L2-dos", Tool: "wlink", RuleID: rule,
				Severity: "error", Message: combined,
			},
		}
	}
	return nil
}

// dosUndefRe matches a wlink undefined-reference error and its symbol.
var dosUndefRe = regexp.MustCompile(`(?i)E2028:\s*(\S+) is an undefined reference`)

// watcom64HelperPrefixes are Open Watcom's 16-bit 64-bit integer runtime
// helpers: arithmetic/shift/compare (__I8*, __U8*) and the conversions from
// float, double and long double (__FSI8, __FSU8, __FDI8, __FDU8, __LDI8),
// read from the image's clibl.lib and math libraries (CP 2.10a).
var watcom64HelperPrefixes = []string{"__I8", "__U8", "__FSI8", "__FSU8", "__FDI8", "__FDU8", "__LDI8"}

func isWatcom64Helper(upper string) bool {
	for _, p := range watcom64HelperPrefixes {
		if strings.HasPrefix(upper, p) {
			return true
		}
	}
	return false
}

// dosUndefinedNon64 returns the undefined symbols in a wlink log that are not
// Watcom's 64-bit integer helpers (see watcom64HelperPrefixes).
func dosUndefinedNon64(msg string) []string {
	var out []string
	for _, m := range dosUndefRe.FindAllStringSubmatch(msg, -1) {
		up := strings.ToUpper(strings.Trim(m[1], "\"'`"))
		if !isWatcom64Helper(up) {
			out = append(out, m[1])
		}
	}
	return out
}

// is16BitOverflowOr64BitErr decides the 16->32-bit fallback. The stored
// Layer 2 rule (grill-me 2026-12-04, CP 2.10a): fall back only on size or
// segment overflow, or on undefined references to Watcom's 64-bit integer
// helpers. Any other undefined reference is a real failure and never falls
// back (it used to, which hid the missing 16-bit math library).
func is16BitOverflowOr64BitErr(msg string) bool {
	if len(dosUndefinedNon64(msg)) > 0 {
		return false
	}
	if dosUndefRe.MatchString(msg) {
		return true // only __I8*/__U8* helpers are missing: 64-bit integer use
	}
	lower := strings.ToLower(msg)
	needles := []string{
		"exceeds 64k",
		"is 64k",
		"too large",
		"dgroup",
		"segment",
		"64-bit",
		"e1098",
		"e3033",
		"e1054",
		"offset exceeds",
		"object size",
	}
	for _, n := range needles {
		if strings.Contains(lower, n) {
			return true
		}
	}
	return false
}

func extractLineContaining(text, substr string) string {
	for _, ln := range strings.Split(text, "\n") {
		if strings.Contains(ln, substr) {
			return strings.TrimSpace(ln)
		}
	}
	return substr
}

// dosOwnObject names the object of source i of ownSourcePaths.
func dosOwnObject(i int) string { return fmt.Sprintf("s%d.obj", i) }

// dosMapPath is where compileAndLinkDOS asks wlink for the map (CP 2.4).
func dosMapPath(tmpDir string) string {
	return filepath.Join(tmpDir, "TEST.MAP")
}

// dos32Unlocated prefixes a 32-bit DOS crash or timeout: DOS/32A runs in
// protected mode and the runtime installs no fault handler there, so the
// fault is not located and Tartarus says so instead of guessing (CP 2.4).
func dos32Unlocated(archTag string) string {
	if archTag == "dos32" {
		return "unlocated (no fault handler in 32-bit mode): "
	}
	return ""
}
