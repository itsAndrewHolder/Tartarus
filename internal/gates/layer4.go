package gates

import (
	"context"
	"debug/elf"
	"debug/pe"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

const MinLineCoveragePercent = 85.0

type buildProfile struct {
	Gate        string
	Arch        string
	Compiler    string
	RuleID      string
	CompileArgs []string
	RunEnv      []string
	Sanitizer   string
	RecordTrace bool
	// AsmInputs (CP 3.4) are the slice's x86_64 `.S` files, assembled with
	// Compiler -c into per-gate objects and linked with the C inputs.
	AsmInputs []string
	Sizes     *sizeRun
	// OwnSources (CP 9.13g) are the slice's own sources among the inputs.
	OwnSources []string
	// Program (CP 7.13b) is the test program this build runs and judges
	// (the zero value: a program that must exit 0); BinSuffix names its
	// build products ("" for the first program).
	Program   testProgram
	BinSuffix string
	// Probe (CP 9.13i) is a program that has to fail: what it prints is no
	// proof of how it failed, so the sanitizer's exit code or the signal of an
	// assertion has to be there too.
	Probe bool
}

// RunLayer4 executes all 64-bit Linux compiler, sanitizer, musl, and Windows LLP64 gates in parallel,
// returning gate results, diagnostics, and execution traces for Differential Execution.
func RunLayer4(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun) ([]diag.GateResult, []diag.Diagnostic, []TraceResult) {
	return runLayer4(ctx, sliceDir, m, sizes, nil)
}

// layer4Job is one Layer 4 gate. No job reads what another builds: they share
// only tmpDir, under names of their own.
type layer4Job struct {
	gate string
	run  func() (gateOutput, []TraceResult)
}

func untraced(run func() gateOutput) func() (gateOutput, []TraceResult) {
	return func() (gateOutput, []TraceResult) { return run(), nil }
}

// runLayer4 is RunLayer4 for the gates want names (CP 9.13b).
func runLayer4(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun, want gateFilter) ([]diag.GateResult, []diag.Diagnostic, []TraceResult) {
	if m.Triage == "foreign_quarantine" {
		return runQuarantineLayer4(ctx, sliceDir, m, sizes, want)
	}
	tmpDir, err := mkdirTempFixed("tartarus-l4")
	if err != nil {
		res := []diag.GateResult{{
			Name: "L4-setup", Status: diag.StatusFail, Summary: err.Error(),
		}}
		ds := []diag.Diagnostic{{
			Gate: "L4-setup", Tool: "tartarus-runner", RuleID: "T-L4-SETUP",
			Severity: "error", Message: err.Error(),
		}}
		return res, ds, nil
	}
	defer os.RemoveAll(tmpDir)

	incArgs := cIncludeRuntimeArgsForLane(sliceDir, m, "x86_64-gcc")
	// Every layer4Profiles lane (gcc, clang, musl) is x86_64 LP64 and selects
	// the same sources (and test programs) as x86_64-gcc
	// (TestL4ProfilesShareSources). CP 7.13b: one link per test program.
	progs := sizes.programs(testPrograms(sliceDir, m, lanes.LaneX8664GCC))
	l4Srcs := sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC)
	l4Deps := depSourcePaths(m, lanes.LaneX8664GCC)
	inputsFor := func(p testProgram) []string {
		in := make([]string, 0, len(l4Srcs)+len(p.tests)+len(l4Deps)+4)
		in = append(in, l4Srcs...)
		in = append(in, p.tests...)
		in = append(in, l4Deps...)
		in = append(in, rtMathSourcePath(m)...)
		in = append(in, runtimeSourcePath(), runtimeAssertSourcePath())
		in = append(in, f64RuntimeFor(l4Srcs, p.tests, l4Deps)...)
		in = append(in, syncBackendInputs(m, lanes.LaneX8664GCC)...)
		return in
	}

	planners := lanePlanners(sliceDir, m, sdkPresent())
	profiles := layer4ProfilesFor(m)
	asmX86 := laneAsmPaths(sliceDir, m, lanes.LaneX8664GCC)
	for i := range profiles {
		profiles[i].AsmInputs = asmX86
		profiles[i].Sizes = sizes
		profiles[i].RecordTrace = profiles[i].RecordTrace || framedSlice(m)
		profiles[i].OwnSources = ownSourcePaths(sliceDir, m, lanes.LaneX8664GCC)
	}

	if m.Concurrency == "concurrent" {
		profiles = append(profiles, buildProfile{
			Gate:        "L4-tsan",
			Compiler:    driverForCompliance("clang", m.EffectiveCompliance()),
			RuleID:      "T-L4-TSAN",
			CompileArgs: tsanArgsFor(m),
			RunEnv: []string{
				"TSAN_OPTIONS=halt_on_error=1:second_deadlock_stack=1",
			},
			Sanitizer: "tsan",
			AsmInputs: asmX86,
		})
	}

	var jobs []layer4Job
	for _, p := range profiles {
		jobs = append(jobs, layer4Job{p.Gate, func() (gateOutput, []TraceResult) {
			// The sources agree across profiles, but pthread_t is a pointer
			// on musl and an unsigned long on glibc. Use each lane's ABI.
			gateLanes := lanes.ForGate(p.Gate, false)
			if len(gateLanes) != 1 || gateLanes[0] == lanes.LaneAnalysis {
				panic("layer4 profile gate " + p.Gate + " did not resolve to a single execution lane")
			}
			profileArgs := cIncludeRuntimeArgsForLane(sliceDir, m, gateLanes[0])
			outs := make([]gateOutput, len(progs))
			var trs []TraceResult
			for j, prog := range progs {
				q := p
				q.Program, q.BinSuffix = prog, progSuffix(j)
				if j > 0 {
					q.Sizes = nil // one size row per lane: the first program's
				}
				out, tr := runProfile(ctx, sliceDir, tmpDir, profileArgs, inputsFor(prog), q, m.AssertSites)
				outs[j] = out.ran(programItem(sliceDir, prog))
				trs = append(trs, labelTraces(prog, tr)...)
			}
			return mergeProgramOutputs(p.Gate, progs, outs), trs
		}})
	}
	jobs = append(jobs,
		layer4Job{lanes.GateWinLLP64, untraced(func() gateOutput {
			return runWindowsLLP64Gate(ctx, sliceDir, tmpDir, m, sizes)
		})},
		layer4Job{"L4-coverage", untraced(func() gateOutput {
			return runCoverageGate(ctx, sliceDir, tmpDir, m, incArgs, progs, func(p testProgram) []string {
				return append(inputsFor(p), uniquePaths(append(append([]string{runtimeAsmPath("linux", "x86_64")}, cycleSourcePaths(lanes.LaneX8664GCC)...), asmX86...))...)
			})
		})})
	if len(m.NegativeProbes) > 0 {
		// CP 3.7: probes build with the slice sources but never its tests.
		var probeInputs []string
		probeInputs = append(probeInputs, sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC)...)
		probeInputs = append(probeInputs, depSourcePaths(m, lanes.LaneX8664GCC)...)
		probeInputs = append(probeInputs, rtMathSourcePath(m)...)
		probeInputs = append(probeInputs, runtimeSourcePath(), runtimeAssertSourcePath())
		probeInputs = append(probeInputs, f64RuntimeFor(sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC), depSourcePaths(m, lanes.LaneX8664GCC))...)
		probeInputs = append(probeInputs, syncBackendInputs(m, lanes.LaneX8664GCC)...)
		built := profiles
		if noAsmFor(sliceDir, m, lanes.LaneX8664GCC) {
			built = nil // no native build exists, so every probe fails as unable to run
		}
		jobs = append(jobs, layer4Job{NegProbeGate, untraced(func() gateOutput {
			return runNegativeProbes(ctx, sliceDir, tmpDir, incArgs, probeInputs, built, m)
		})})
	}
	if isGNUTier(m.EffectiveCompliance()) {
		jobs = append(jobs, layer4Job{"L4-gcc-analyzer", untraced(func() gateOutput {
			return runL4GCCAnalyzer(ctx, sliceDir, m, incArgs)
		})})
	}
	// CP 7.19: the L4-spill fault-injection lane (a skip unless paged).
	jobs = append(jobs, layer4Job{spillGate, untraced(func() gateOutput {
		return RunSpill(ctx, sliceDir, tmpDir, m)
	})})
	jobs = slices.DeleteFunc(jobs, func(j layer4Job) bool { return !want.wants(j.gate) })

	outputs := make([]gateOutput, len(jobs))
	traces := make([][]TraceResult, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// CP 9.13i: against its plan; what has none, the assembly for
			// another CPU alone among it, does not run (CP 3.4).
			outputs[i] = planners[j.gate]().concluded(j.gate, func() (out gateOutput) {
				out, traces[i] = j.run()
				return out
			})
		}()
	}
	wg.Wait()

	var gates []diag.GateResult
	var diags []diag.Diagnostic
	if want.wants(asmCheckGate) {
		// The short object-only check comes after the compiler profiles so its
		// tool invocations do not queue behind them on the sandbox CPU quota.
		outputs = append(outputs, planners[asmCheckGate]().concluded(asmCheckGate, func() gateOutput {
			return runAsmCheck(ctx, sliceDir, tmpDir, m)
		}))
	}
	for _, o := range outputs {
		gates = append(gates, o.Gate)
		diags = append(diags, o.Diags...)
	}
	var collectedTraces []TraceResult
	for _, trs := range traces {
		for _, tr := range trs {
			if tr.Ran {
				collectedTraces = append(collectedTraces, tr)
			}
		}
	}
	return gates, diags, collectedTraces
}

func stripStdFlags(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if strings.HasPrefix(a, "-std=") || a == "-pedantic-errors" {
			continue
		}
		out = append(out, a)
	}
	return out
}

func isCxxCompiler(bin string) bool {
	return bin == "g++" || bin == "clang++-20"
}

func cCompanionCompiler(cxxBin string) string {
	if strings.HasPrefix(cxxBin, "clang") {
		return "clang-20"
	}
	return "gcc"
}

func runProfile(ctx context.Context, sliceDir, tmpDir string, incArgs, cInputs []string, p buildProfile, table ...*sites.Table) (gateOutput, TraceResult) {
	binPath := filepath.Join(tmpDir, p.Gate+p.BinSuffix)

	// CP 3.4: assemble each x86_64 `.S` with the lane compiler, then link it.
	// CP 3.5: the runtime's own `.S` (t_rt_write, t_rt_trap) comes first.
	var asmMs int64
	var asmObjs, ownAsm []string
	asmCompiler := p.Compiler
	if isCxxCompiler(asmCompiler) {
		asmCompiler = cCompanionCompiler(asmCompiler)
	}
	// CP 7.13c: a sanitizer build links each selected OS-call thunk under its
	// _raw name behind the generated hook wrapper (thunksan.go); every other
	// profile links the thunk as assembled.
	var wrappedThunks, unwrappedThunks []string
	fixedAsm := uniquePaths(append([]string{runtimeAsmPath("linux", "x86_64")}, cycleSourcePaths(lanes.LaneX8664GCC)...))
	// CP 8.21b: the CPU file is always linked as the lane runtime; it goes
	// behind the hooks when the build also links a generated binding
	// (core/t_os/t_os_sys_<stem>_sys.c), the C that calls the system-call
	// entries.
	wrapRuntime := linksSysBinding(cInputs)
	for i, src := range append(fixedAsm, withoutPath(p.AsmInputs, runtimeAsmPath("linux", "x86_64"))...) {
		obj := filepath.Join(tmpDir, fmt.Sprintf("%s%s-asm%d.o", p.Gate, p.BinSuffix, i))
		ares := runCmd(ctx, CompileTimeout, nil, sliceDir, asmCompiler, "-c", src, "-o", obj)
		asmMs += ares.Duration.Milliseconds()
		if ares.ExitCode != 0 {
			return gateOutput{
				Gate: diag.GateResult{Name: p.Gate, Status: diag.StatusFail, DurationMs: asmMs, Summary: "assemble failed"},
				Diags: []diag.Diagnostic{{
					Gate: p.Gate, Tool: asmCompiler, RuleID: p.RuleID + "-COMPILE",
					Severity: "error", File: filepath.Base(src), Message: ares.words(ares.Stderr),
				}},
				RunClass: buildFaultClass(ares),
			}, TraceResult{Gate: p.Gate, Arch: p.Arch}
		}
		asmObjs = append(asmObjs, obj)
		if slices.Contains(p.OwnSources, src) {
			ownAsm = append(ownAsm, obj)
		}
		if aw, isAtomic := atomicSanWrap(src); isAtomic && p.Sanitizer != "" {
			if thunkHookSanitizers[p.Sanitizer] {
				wobj, wres, failed := wrapAtomicObject(ctx, sliceDir, obj, aw, p.Sanitizer, asmCompiler, p.CompileArgs, incArgs)
				asmMs += wres.Duration.Milliseconds()
				if failed != "" {
					return gateOutput{
						Gate: diag.GateResult{Name: p.Gate, Status: diag.StatusFail, DurationMs: asmMs, Summary: "sanitizer wrapper of atomic assembly failed"},
						Diags: []diag.Diagnostic{{
							Gate: p.Gate, Tool: asmCompiler, RuleID: p.RuleID + "-COMPILE",
							Severity: "error", File: filepath.Base(src), Message: failed + ": " + strings.TrimSpace(wres.Stderr),
						}},
						RunClass: buildFaultClass(wres),
					}, TraceResult{Gate: p.Gate, Arch: p.Arch}
				}
				asmObjs = append(asmObjs, wobj)
			}
			continue
		}
		w, isThunk := thunkSanWrap(src)
		if !isThunk || p.Sanitizer == "" || !wrapRuntime {
			continue
		}
		if !thunkHookSanitizers[p.Sanitizer] {
			unwrappedThunks = append(unwrappedThunks, w.Decls...)
			continue
		}
		wobj, wres, failed := wrapThunkObject(ctx, sliceDir, obj, w, asmCompiler, p.CompileArgs, incArgs)
		asmMs += wres.Duration.Milliseconds()
		if failed != "" {
			return gateOutput{
				Gate: diag.GateResult{Name: p.Gate, Status: diag.StatusFail, DurationMs: asmMs, Summary: "sanitizer wrapper of an OS-call thunk failed"},
				Diags: []diag.Diagnostic{{
					Gate: p.Gate, Tool: asmCompiler, RuleID: p.RuleID + "-COMPILE",
					Severity: "error", File: filepath.Base(src), Message: failed + ": " + strings.TrimSpace(wres.Stderr),
				}},
				RunClass: buildFaultClass(wres),
			}, TraceResult{Gate: p.Gate, Arch: p.Arch}
		}
		asmObjs = append(asmObjs, wobj)
		wrappedThunks = append(wrappedThunks, w.Decls...)
	}
	thunkNote := thunkWrapNote(p.Sanitizer, wrappedThunks, unwrappedThunks)
	if p.Sanitizer == "tsan" && !isCxxCompiler(p.Compiler) && hasC11OrLaterStdFlag(p.CompileArgs) {
		bridgeObj, bMs, bOut := compileTsanC11Bridge(ctx, sliceDir, tmpDir, p)
		asmMs += bMs
		if bOut != nil {
			return *bOut, TraceResult{Gate: p.Gate, Arch: p.Arch}
		}
		asmObjs = append(asmObjs, bridgeObj)
	}

	var compRes cmdResult
	var own *ownLink
	if isCxxCompiler(p.Compiler) {
		cBin := cCompanionCompiler(p.Compiler)
		nonStd := stripStdFlags(p.CompileArgs)
		var objs []string
		objs = append(objs, asmObjs...)
		var totalDur time.Duration
		for i, src := range cInputs {
			obj := filepath.Join(tmpDir, fmt.Sprintf("%s%s-obj%d.o", p.Gate, p.BinSuffix, i))
			var args []string
			bin := p.Compiler
			if isCppPath(src) {
				args = append(append([]string{}, p.CompileArgs...), incArgs...)
			} else {
				bin = cBin
				args = append(cStdArgs(nil), nonStd...)
				args = append(args, incArgs...)
			}
			args = append(args, "-c", src, "-o", obj)
			res := runCmd(ctx, CompileTimeout, nil, sliceDir, bin, args...)
			totalDur += res.Duration
			if res.ExitCode != 0 {
				res.Duration = totalDur
				compRes = res
				break
			}
			objs = append(objs, obj)
		}
		if compRes.ExitCode == 0 {
			linkArgs := append(append([]string{}, nonStd...), objs...)
			for _, fl := range incArgs {
				if fl == "-pthread" || strings.HasPrefix(fl, "-l") {
					linkArgs = append(linkArgs, fl)
				}
			}
			linkArgs = append(linkArgs, gcSections, "-o", binPath)
			compRes = runCmd(ctx, CompileTimeout, nil, sliceDir, p.Compiler, linkArgs...)
			compRes.Duration += totalDur
		}
	} else {
		args := make([]string, 0, len(p.CompileArgs)+len(incArgs)+len(cInputs)+len(asmObjs)+2)
		args = append(args, p.CompileArgs...)
		args = append(args, incArgs...)
		args = append(args, cInputs...)
		args = append(args, asmObjs...)
		args = append(args, gcSections)
		if p.Sizes != nil {
			own = newOwnLink(binPath+".map", p.OwnSources, args)
			own.objects = ownAsm
			args = append(args, own.flag())
		}
		args = append(args, "-o", binPath)
		compRes = runCmd(ctx, CompileTimeout, nil, sliceDir, p.Compiler, args...)
	}
	if compRes.ExitCode != 0 {
		ds := buildDiags(p.Gate, p.Compiler, p.RuleID+"-COMPILE", compRes)
		return gateOutput{
			Gate: diag.GateResult{
				Name:       p.Gate,
				Status:     diag.StatusFail,
				DurationMs: compRes.Duration.Milliseconds(),
				Summary:    "compile failed",
			},
			Diags:    ds,
			RunClass: buildFaultClass(compRes),
		}, TraceResult{Gate: p.Gate, Arch: p.Arch}
	}

	measureNative(p.Sizes, p.Gate, binPath, own)
	if p.Sizes.measureOnly() {
		return measuredOnly(p.Gate, asmMs+compRes.Duration.Milliseconds()), TraceResult{Gate: p.Gate, Arch: p.Arch}
	}

	runEnv := p.RunEnv
	if p.Sanitizer != "" {
		runEnv = withSymbolizer(runEnv)
	}
	probeExit := 0
	if p.Probe {
		runEnv, probeExit = withProbeExit(runEnv, binPath)
	}
	runRes := runExec(ctx, execSpec{ // CP 8.21e: keyed by the linked program
		gate: p.Gate, step: "l4-run", timeout: TestRunTimeout, env: runEnv, dir: tmpDir, bin: binPath,
		roots: []proofRoot{{"work", tmpDir}, {"slice", sliceDir}},
	})
	totalMs := asmMs + compRes.Duration.Milliseconds() + runRes.Duration.Milliseconds()

	var tr TraceResult
	if p.RecordTrace && !runRes.TimedOut {
		tr = TraceResult{
			Gate:        p.Gate,
			Arch:        p.Arch,
			Ran:         runRes.endedItself(), // four lanes whose program could not be started agree too
			ExitCode:    runRes.ExitCode,
			DiffLines:   ExtractDiffLines(runRes.Stdout),
			PagingState: parsePagingState(runRes.Stdout),
		}
	}

	sanHit := false
	combinedOut := runRes.Stdout + "\n" + runRes.Stderr
	if p.Sanitizer == "tysan" && strings.Contains(combinedOut, "TypeSanitizer:") {
		sanHit = true
	}
	if strings.Contains(combinedOut, "ERROR: AddressSanitizer") ||
		strings.Contains(combinedOut, "ERROR: LeakSanitizer") ||
		strings.Contains(combinedOut, "runtime error:") ||
		strings.Contains(combinedOut, "WARNING: MemorySanitizer") ||
		strings.Contains(combinedOut, "WARNING: ThreadSanitizer") {
		sanHit = true
	}
	judged := runRes
	if p.Probe {
		sanHit = sanHit && runRes.ExitCode == probeExit
		if !runRes.Signaled {
			judged.Stdout, judged.Stderr = "", ""
		}
	}

	if runRes.TimedOut {
		return gateOutput{
			Gate: diag.GateResult{Name: p.Gate, Status: diag.StatusFail, DurationMs: totalMs, Summary: "timeout"},
			Diags: []diag.Diagnostic{{
				Gate: p.Gate, Tool: p.Compiler, RuleID: "T-L4-TIMEOUT",
				Severity: "error", Message: fmt.Sprintf("Test binary timed out after %s.", TestRunTimeout),
			}},
			RunClass: diag.FaultTimeout,
		}, tr
	}

	if runRes.ExitCode != p.Program.exit || sanHit {
		runClass := runFaultClass(judged, sanHit)
		if runClass == "" && testExitMismatch(p.Program, runRes.ExitCode) {
			// CP 7.13b: a clean run that missed its declared status.
			return gateOutput{
				Gate: diag.GateResult{
					Name:       p.Gate,
					Status:     diag.StatusFail,
					DurationMs: totalMs,
					Summary:    fmt.Sprintf("exited %d, test_exit expects %d", runRes.ExitCode, p.Program.exit),
				},
				Diags:    []diag.Diagnostic{testExitDiagnostic(p.Gate, p.Compiler, p.Program, runRes.ExitCode, runRes.Stdout+"\n"+runRes.Stderr)},
				RunClass: diag.FaultTestFailure,
			}, tr
		}
		if runClass == "" {
			runClass = diag.FaultTestFailure
		}
		return gateOutput{
			Gate: diag.GateResult{
				Name:       p.Gate,
				Status:     diag.StatusFail,
				DurationMs: totalMs,
				Summary:    joinNote(fmt.Sprintf("failed (exit %d)", runRes.ExitCode), thunkNote),
			},
			Diags: []diag.Diagnostic{withFaultClass(sanitizerDiagnostic(p.Gate, p.Compiler, p.RuleID,
				runRes.Stdout, runRes.Stderr, runRes.ExitCode, tmpDir, table...), runFaultClass(judged, sanHit))},
			RunClass: runClass,
		}, tr
	}

	// CP 8.21a: the exit matched and no sanitizer fired, so the t_os_halt
	// handle-leak report is the only witness left.
	if d := handleLeakDiagnostic(p.Gate, p.Compiler, testFileName(p.Program), combinedOut, p.Program.openAtHalt); d != nil {
		return gateOutput{
			Gate: diag.GateResult{
				Name:       p.Gate,
				Status:     diag.StatusFail,
				DurationMs: totalMs,
				Summary:    "t_os handles left open at halt",
			},
			Diags:    []diag.Diagnostic{*d},
			RunClass: diag.FaultTestFailure,
		}, tr
	}

	// CP 8.21b (Path A): the runtime CPU file's wrapping is reported even
	// when the slice has no assembly of its own.
	passSummary := thunkNote
	if len(p.AsmInputs) > 0 {
		passSummary = joinNote(fmt.Sprintf("assembled %d x86_64 .S file(s) with %s -c and linked", len(p.AsmInputs), p.Compiler), thunkNote)
	}
	return gateOutput{
		Gate: diag.GateResult{
			Name:       p.Gate,
			Status:     statusRan,
			DurationMs: totalMs,
			Summary:    passSummary,
		},
		lost: sanitizerMissing(p.Sanitizer, binPath),
	}, tr
}

// sanitizerRuntimes name a function of each sanitizer's runtime, which a
// program that was built with it holds.
var sanitizerRuntimes = map[string]string{
	"asan_ubsan": "__asan_init", "msan": "__msan_init", "tsan": "__tsan_init", "tysan": "__tysan_init",
}

// sanitizerHook is a function that a program defines to change what a sanitizer
// reports (CP 9.13i).
var sanitizerHook = regexp.MustCompile(`^__(?:a|l|m|t|ty|ub|h)san_(?:default_options|default_suppressions|is_turned_off)$`)

// sanitizerMissing says that a program without a finding was built without the
// sanitizer that would have found it (CP 9.13i). The runtime may be linked in or,
// as gcc has it, be a library that the program asks for.
func sanitizerMissing(sanitizer, bin string) []string {
	name := sanitizerRuntimes[sanitizer]
	if name == "" {
		return nil
	}
	why := "the program holds no runtime of the sanitizer (" + name + ")"
	f, err := elf.Open(bin)
	if err != nil {
		return []string{why + ": " + err.Error()}
	}
	defer f.Close()
	symbols, err := f.Symbols()
	if err != nil {
		return []string{why + ": " + err.Error()}
	}
	// A runtime inside the program brings such functions of its own, which are
	// weak; gcc's is a library, and then each one is the slice's.
	inside := slices.ContainsFunc(symbols, func(s elf.Symbol) bool { return s.Name == name && s.Section != elf.SHN_UNDEF })
	for _, s := range symbols {
		if s.Section != elf.SHN_UNDEF && (!inside || elf.ST_BIND(s.Info) == elf.STB_GLOBAL) && sanitizerHook.MatchString(s.Name) {
			return []string{"the program sets the sanitizer's own options with " + s.Name}
		}
	}
	if slices.ContainsFunc(symbols, func(s elf.Symbol) bool { return s.Name == name }) {
		return nil
	}
	return []string{why}
}

// hasC11OrLaterStdFlag reports whether compileArgs selects a C11/C17/C23 (or gnu11/gnu17) C standard.
func hasC11OrLaterStdFlag(compileArgs []string) bool {
	for _, a := range compileArgs {
		switch a {
		case "-std=c11", "-std=c17", "-std=c23", "-std=gnu11", "-std=gnu17":
			return true
		}
	}
	return false
}

// tsanC11ThreadsBridgeSource routes C11 <threads.h> calls through public
// pthread_* symbols under L4-tsan on glibc 2.41 + Clang 20: glibc's built-in
// thrd_create/mtx_*/cnd_* call internal __pthread_* symbols that bypass
// Clang 20's TSan pthread interceptors, leaving worker threads with a null
// ThreadState pointer (SEGV at 0x18) and hiding mutex/join happens-before edges.
const tsanC11ThreadsBridgeSource = `#define _POSIX_C_SOURCE 200809L
#include <errno.h>
#include <pthread.h>
#include <stdint.h>
#include <stdlib.h>
#include <threads.h>

_Static_assert(sizeof(thrd_t) == sizeof(pthread_t), "thrd_t size");
_Static_assert(sizeof(mtx_t) == sizeof(pthread_mutex_t), "mtx_t size");
_Static_assert(sizeof(cnd_t) == sizeof(pthread_cond_t), "cnd_t size");

struct t_tsan_thrd_box {
    thrd_start_t func;
    void *arg;
};

static void *t_tsan_thrd_trampoline(void *raw) {
    struct t_tsan_thrd_box box = *(struct t_tsan_thrd_box *)raw;
    free(raw);
    return (void *)(intptr_t)box.func(box.arg);
}

int thrd_create(thrd_t *thr, thrd_start_t func, void *arg) {
    struct t_tsan_thrd_box *box;
    int rc;
    if (!thr || !func) { return thrd_error; }
    box = (struct t_tsan_thrd_box *)malloc(sizeof(*box));
    if (!box) { return thrd_nomem; }
    box->func = func;
    box->arg = arg;
    rc = pthread_create((pthread_t *)thr, NULL, t_tsan_thrd_trampoline, box);
    if (rc != 0) { free(box); return thrd_error; }
    return thrd_success;
}

int thrd_join(thrd_t thr, int *res) {
    void *ret = NULL;
    if (pthread_join((pthread_t)thr, &ret) != 0) { return thrd_error; }
    if (res) { *res = (int)(intptr_t)ret; }
    return thrd_success;
}

int thrd_detach(thrd_t thr) {
    return pthread_detach((pthread_t)thr) == 0 ? thrd_success : thrd_error;
}

int mtx_init(mtx_t *mtx, int type) {
    pthread_mutexattr_t attr;
    int rc;
    if (pthread_mutexattr_init(&attr) != 0) { return thrd_error; }
    if ((type & mtx_recursive) != 0) {
        (void)pthread_mutexattr_settype(&attr, PTHREAD_MUTEX_RECURSIVE);
    }
    rc = pthread_mutex_init((pthread_mutex_t *)mtx, &attr);
    (void)pthread_mutexattr_destroy(&attr);
    return rc == 0 ? thrd_success : thrd_error;
}

void mtx_destroy(mtx_t *mtx) { (void)pthread_mutex_destroy((pthread_mutex_t *)mtx); }
int mtx_lock(mtx_t *mtx) { return pthread_mutex_lock((pthread_mutex_t *)mtx) == 0 ? thrd_success : thrd_error; }
int mtx_trylock(mtx_t *mtx) {
    int rc = pthread_mutex_trylock((pthread_mutex_t *)mtx);
    return rc == 0 ? thrd_success : (rc == EBUSY ? thrd_busy : thrd_error);
}
int mtx_timedlock(mtx_t *restrict mtx, const struct timespec *restrict ts) {
    int rc = pthread_mutex_timedlock((pthread_mutex_t *)mtx, ts);
    return rc == 0 ? thrd_success : (rc == ETIMEDOUT ? thrd_timedout : thrd_error);
}
int mtx_unlock(mtx_t *mtx) { return pthread_mutex_unlock((pthread_mutex_t *)mtx) == 0 ? thrd_success : thrd_error; }

int cnd_init(cnd_t *cond) { return pthread_cond_init((pthread_cond_t *)cond, NULL) == 0 ? thrd_success : thrd_error; }
void cnd_destroy(cnd_t *cond) { (void)pthread_cond_destroy((pthread_cond_t *)cond); }
int cnd_signal(cnd_t *cond) { return pthread_cond_signal((pthread_cond_t *)cond) == 0 ? thrd_success : thrd_error; }
int cnd_broadcast(cnd_t *cond) { return pthread_cond_broadcast((pthread_cond_t *)cond) == 0 ? thrd_success : thrd_error; }
int cnd_wait(cnd_t *cond, mtx_t *mtx) {
    return pthread_cond_wait((pthread_cond_t *)cond, (pthread_mutex_t *)mtx) == 0 ? thrd_success : thrd_error;
}
int cnd_timedwait(cnd_t *restrict cond, mtx_t *restrict mtx, const struct timespec *restrict ts) {
    int rc = pthread_cond_timedwait((pthread_cond_t *)cond, (pthread_mutex_t *)mtx, ts);
    return rc == 0 ? thrd_success : (rc == ETIMEDOUT ? thrd_timedout : thrd_error);
}
`

func compileTsanC11Bridge(ctx context.Context, sliceDir, tmpDir string, p buildProfile) (string, int64, *gateOutput) {
	srcPath := filepath.Join(tmpDir, fmt.Sprintf("%s%s-c11-bridge.c", p.Gate, p.BinSuffix))
	objPath := filepath.Join(tmpDir, fmt.Sprintf("%s%s-c11-bridge.o", p.Gate, p.BinSuffix))
	if err := os.WriteFile(srcPath, []byte(tsanC11ThreadsBridgeSource), 0o600); err != nil {
		out := gateOutput{
			Gate: diag.GateResult{Name: p.Gate, Status: diag.StatusFail, Summary: "write C11 TSan bridge failed"},
			Diags: []diag.Diagnostic{{
				Gate: p.Gate, Tool: p.Compiler, RuleID: p.RuleID + "-COMPILE",
				Severity: "error", Message: err.Error(),
			}},
		}
		return "", 0, &out
	}
	res := runCmd(ctx, CompileTimeout, nil, sliceDir, p.Compiler,
		"-std=c11", "-O1", "-g", tsanSanitizer, "-c", srcPath, "-o", objPath)
	if res.ExitCode != 0 {
		out := gateOutput{
			Gate:     diag.GateResult{Name: p.Gate, Status: diag.StatusFail, DurationMs: res.Duration.Milliseconds(), Summary: "C11 TSan bridge compile failed"},
			Diags:    buildDiags(p.Gate, p.Compiler, p.RuleID+"-COMPILE", res),
			RunClass: buildFaultClass(res),
		}
		return "", res.Duration.Milliseconds(), &out
	}
	return objPath, res.Duration.Milliseconds(), nil
}

// windowsHasNoSource says that all the slice builds for Windows is assembly.
func windowsHasNoSource(sliceDir string, m *contract.Manifest) bool {
	return hasAsm(m) && len(sliceSourcePaths(sliceDir, m, lanes.LaneWinLLP64MinGW)) == 0
}

// noWindowsAssembly names the assembly of the slice and its dependencies, for
// the gate's summary: a SysV `.S` is no Windows object (CP 3.4), and there is
// no Windows version of it before CP 12.8. The gate compiles and links
// nothing, so the C that calls it is checked all the same (CP 9.13h).
func noWindowsAssembly(sliceDir string, m *contract.Manifest) string {
	if !hasAsm(m) {
		return ""
	}
	names := []string{}
	for _, p := range laneAsmPaths(sliceDir, m, lanes.LaneX8664GCC) {
		names = append(names, filepath.Base(p))
	}
	if len(names) == 0 {
		names = append(names, "its assembly")
	}
	return "compiled only, not linked; no Windows version yet of " + strings.Join(names, ", ")
}

func runWindowsLLP64Gate(ctx context.Context, sliceDir, tmpDir string, m *contract.Manifest, sizes *sizeRun) gateOutput {
	const gateName = "L4-win-llp64"
	winTmp := filepath.Join(tmpDir, "win")
	_ = os.MkdirAll(winTmp, 0755)
	c11CompatDir := stageWinC11CompatHeaders(winTmp, m)

	var totalMs int64
	var diags []diag.Diagnostic
	var mingwObjs, msvcObjs []string
	var seen, lost []string
	// A compiler that says nothing shows that it read the file by the object it
	// wrote, or, where it checks the syntax only, by its list of what it read.
	wrote := func(lane, src, obj string) {
		f, err := pe.Open(obj)
		if err != nil {
			lost = append(lost, lane+" wrote no object for "+filepath.Base(src)+": "+err.Error())
			return
		}
		_ = f.Close()
		seen = append(seen, windowsItem(lane, sliceItem(sliceDir, src)))
	}

	// 1. Always run open-source x86_64-w64-mingw32-gcc (Windows LLP64 ABI: sizeof(long)==4, sizeof(void*)==8)
	mingwFiles := sliceSourcePaths(sliceDir, m, lanes.LaneWinLLP64MinGW)
	if m.Concurrency != "concurrent" {
		// CP 7.13b: compile-only, so every test the lane selects is one more
		// object; L4-size links the first of them (firstProgram).
		mingwFiles = append(mingwFiles, selectedTestPaths(sliceDir, m, lanes.LaneWinLLP64MinGW)...)
	}
	depIncs := depIncludeArgs(m)
	mingwBin := "x86_64-w64-mingw32-gcc"
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		mingwBin = "x86_64-w64-mingw32-g++"
	}
	for i, src := range mingwFiles {
		obj := filepath.Join(winTmp, fmt.Sprintf("mgw_%d.o", i))
		mgwArgs := append(cStdArgs(m), fpContractOff,
			"-Wall", "-Wextra", "-Werror",
			"-Wconversion", "-Wsign-conversion", "-Wpointer-to-int-cast", "-Wint-to-pointer-cast",
			"-I"+laneIncludeDir(lanes.LaneWinLLP64MinGW), "-I"+includeDir(), "-I"+sliceDir,
		)
		if c11CompatDir != "" {
			mgwArgs = append(mgwArgs, "-idirafter", c11CompatDir)
		}
		mgwArgs = append(mgwArgs, depIncs...)
		mgwArgs = append(mgwArgs, "-c", src, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, sliceDir, mingwBin, mgwArgs...)
		totalMs += res.Duration.Milliseconds()
		if res.ExitCode != 0 {
			ds := diag.ParseCompilerDiagnostics(gateName, "mingw-w64", res.Stderr)
			if len(ds) == 0 {
				ds = []diag.Diagnostic{{
					Gate: gateName, Tool: "mingw-w64", RuleID: "T-L4-WIN-LLP64",
					Severity: "error", File: filepath.Base(src), Message: res.words(res.Stderr),
				}}
			} else {
				for k := range ds {
					ds[k].RuleID = "T-L4-WIN-LLP64"
				}
			}
			diags = append(diags, ds...)
		} else {
			mingwObjs = append(mingwObjs, obj)
			wrote(lanes.LaneWinLLP64MinGW, src, obj)
		}
	}
	if len(mingwObjs) == len(mingwFiles) {
		own := len(sliceSourcePaths(sliceDir, m, lanes.LaneWinLLP64MinGW))
		sizes.coff(ctx, lanes.LaneWinLLP64MinGW, winTmp, firstProgram(mingwObjs, own, testPrograms(sliceDir, m, lanes.LaneWinLLP64MinGW)), own)
	}

	// 2. If host user configured MSVC SDK via `tartarus setup-msvc --accept-ms-eula`,
	//    upgrade to real clang-cl /W4 /WX /Za against Microsoft UCRT headers.
	sdkDir := msvcSDKDir()
	crtInc := filepath.Join(sdkDir, "crt", "include")
	ucrtInc := filepath.Join(sdkDir, "sdk", "include", "ucrt")
	umInc := filepath.Join(sdkDir, "sdk", "include", "um")
	sharedInc := filepath.Join(sdkDir, "sdk", "include", "shared")

	summary := "mingw-w64 + clang-msvc"
	if _, err := os.Stat(crtInc); err == nil {
		summary = "mingw-w64 + clang-cl UCRT"
		msvcFiles := sliceSourcePaths(sliceDir, m, lanes.LaneWinLLP64ClangCL)
		for i, src := range msvcFiles {
			obj := filepath.Join(winTmp, fmt.Sprintf("msvc_%d.obj", i))
			clArgs := append([]string{
				"-m64", "/W4", "/WX", "/TC", "/nologo", "/c",
				"-D_CRT_SECURE_NO_WARNINGS",
				"-D_UCRT_DISABLE_CLANG_WARNINGS=",
				"-D_UCRT_RESTORE_CLANG_WARNINGS=",
				"/clang:" + fpContractOff,
				"/clang:-fdiagnostics-format=clang", // findings with file, line and column
			}, clangClStdArgs(m)...)
			clArgs = append(clArgs,
				"/I"+laneIncludeDir(lanes.LaneWinLLP64ClangCL),
				"/I"+includeDir(),
				"/I"+sliceDir,
			)
			for _, d := range m.ResolvedDeps {
				clArgs = append(clArgs, "/I"+d.Dir)
			}
			clArgs = append(clArgs,
				"/imsvc", crtInc,
				"/imsvc", ucrtInc,
				"/imsvc", umInc,
				"/imsvc", sharedInc,
				"/Fo"+obj,
				"--",
				src,
			)
			res := runCmd(ctx, CompileTimeout, nil, sliceDir, "clang-cl-20", clArgs...)
			totalMs += res.Duration.Milliseconds()
			if res.ExitCode != 0 {
				combined := res.words(res.Stdout + "\n" + res.Stderr)
				ds := diag.ParseCompilerDiagnostics(gateName, "clang-cl", combined)
				if len(ds) == 0 {
					ds = []diag.Diagnostic{{
						Gate: gateName, Tool: "clang-cl", RuleID: "T-L4-WIN-LLP64",
						Severity: "error", File: filepath.Base(src), Message: combined,
					}}
				} else {
					for k := range ds {
						ds[k].RuleID = "T-L4-WIN-LLP64"
					}
				}
				diags = append(diags, ds...)
			} else {
				msvcObjs = append(msvcObjs, obj)
				wrote(lanes.LaneWinLLP64ClangCL, src, obj)
			}
		}
		if len(msvcObjs) == len(msvcFiles) {
			sizes.coff(ctx, lanes.LaneWinLLP64ClangCL, winTmp, msvcObjs, len(msvcObjs))
		}
	} else {
		// Default public MIT image: run Clang targeting x86_64-pc-windows-msvc using
		// mingw-w64 sysroot headers so MSVC AST / LLP64 warnings trigger cleanly.
		mingwDropped := 0
		for i, src := range sliceSourcePaths(sliceDir, m, lanes.LaneWinLLP64ClangCL) {
			list := filepath.Join(winTmp, fmt.Sprintf("msvc_%d.d", i))
			args := append([]string{"-MD", "-MF", list}, winMSVCSyntaxArgs(m, sliceDir, depIncs, c11CompatDir, src)...)
			res := runCmd(ctx, CompileTimeout, nil, sliceDir, "clang-20", args...)
			totalMs += res.Duration.Milliseconds()
			if res.ExitCode != 0 {
				ds, dropped := winMSVCDiagnostics(gateName, filepath.Base(src), res.Stderr)
				mingwDropped += dropped
				diags = append(diags, ds...)
			}
			if names, err := dependencies(list); res.broken() || err != nil || !slices.Contains(names, src) {
				lost = append(lost, "clang-msvc "+res.how()+" and does not show that it read "+filepath.Base(src))
			} else {
				seen = append(seen, windowsItem(lanes.LaneWinLLP64ClangCL, sliceItem(sliceDir, src)))
			}
		}
		summary = winMSVCSummary(summary, mingwDropped)
	}

	summary = joinNote(summary, noWindowsAssembly(sliceDir, m))

	if len(diags) > 0 {
		return gateOutput{
			Gate: diag.GateResult{
				Name:       gateName,
				Status:     diag.StatusFail,
				DurationMs: totalMs,
				Summary:    summary,
			},
			Diags: diags,
		}
	}
	return gateOutput{
		Gate: diag.GateResult{
			Name:       gateName,
			Status:     statusRan,
			DurationMs: totalMs,
			Summary:    summary,
		},
		seen: seen, lost: lost,
	}
}

// winMSVCErrorLimit replaces clang's default limit of 20 errors on the
// clang-msvc syntax check (CP 8.11c): mingw header errors (five from
// process.h) must not use up the limit before the slice's own errors are
// printed. When the limit is reached clang prints an unlocated "fatal error:
// too many errors emitted", which fails the gate.
const winMSVCErrorLimit = "-ferror-limit=200"

// winMSVCSyntaxArgs is the clang-20 command line of the default public
// image's LLP64 syntax check: the MSVC target with the mingw-w64 headers
// standing in for the MSVC SDK.
func winMSVCSyntaxArgs(m *contract.Manifest, sliceDir string, depIncs []string, c11CompatDir, src string) []string {
	args := append([]string{"--target=x86_64-pc-windows-msvc"}, cStdArgs(m)...)
	args = append(args, fpContractOff,
		"-Wall", "-Wextra", "-Werror",
		"-Wconversion", "-Wsign-conversion", "-Wpointer-to-int-cast", "-Wint-to-pointer-cast",
		"-I"+laneIncludeDir(lanes.LaneWinLLP64MinGW), "-I"+includeDir(), "-I"+sliceDir,
	)
	args = append(args, depIncs...)
	args = append(args, "-isystem", "/usr/x86_64-w64-mingw32/include")
	if c11CompatDir != "" {
		args = append(args, "-idirafter", c11CompatDir)
	}
	return append(args, winMSVCErrorLimit, "-fsyntax-only", src)
}

// winC11CompatThreadsHeader supplies compile-only ISO C11 7.26 declarations
// for Windows LLP64 mingw-w64 / clang-msvc syntax checks (Debian's mingw-w64
// sysroot does not ship C11 threads declarations). Staged only for C11+ slices
// and searched via -idirafter so any native header always wins.
const winC11CompatThreadsHeader = `#ifndef TARTARUS_WIN_C11_COMPAT_THREADS_H
#define TARTARUS_WIN_C11_COMPAT_THREADS_H

#include <time.h>

#ifndef __cplusplus
#ifndef thread_local
#define thread_local _Thread_local
#endif
#endif

#define ONCE_FLAG_INIT { 0 }
#define TSS_DTOR_ITERATIONS 4

typedef struct {
    int _state;
} once_flag;

typedef unsigned long long thrd_t;
typedef struct {
    void *_opaque[8];
} mtx_t;
typedef struct {
    void *_opaque[8];
} cnd_t;
typedef unsigned int tss_t;

typedef int (*thrd_start_t)(void *);
typedef void (*tss_dtor_t)(void *);

enum {
    mtx_plain = 0,
    mtx_recursive = 1,
    mtx_timed = 2
};

enum {
    thrd_success = 0,
    thrd_busy = 1,
    thrd_error = 2,
    thrd_nomem = 3,
    thrd_timedout = 4
};

void call_once(once_flag *flag, void (*func)(void));

int cnd_broadcast(cnd_t *cond);
void cnd_destroy(cnd_t *cond);
int cnd_init(cnd_t *cond);
int cnd_signal(cnd_t *cond);
int cnd_timedwait(cnd_t *restrict cond, mtx_t *restrict mtx,
                  const struct timespec *restrict ts);
int cnd_wait(cnd_t *cond, mtx_t *mtx);

void mtx_destroy(mtx_t *mtx);
int mtx_init(mtx_t *mtx, int type);
int mtx_lock(mtx_t *mtx);
int mtx_timedlock(mtx_t *restrict mtx, const struct timespec *restrict ts);
int mtx_trylock(mtx_t *mtx);
int mtx_unlock(mtx_t *mtx);

int thrd_create(thrd_t *thr, thrd_start_t func, void *arg);
thrd_t thrd_current(void);
int thrd_detach(thrd_t thr);
int thrd_equal(thrd_t thr0, thrd_t thr1);
_Noreturn void thrd_exit(int res);
int thrd_join(thrd_t thr, int *res);
int thrd_sleep(const struct timespec *duration, struct timespec *remaining);
void thrd_yield(void);

int tss_create(tss_t *key, tss_dtor_t dtor);
void tss_delete(tss_t key);
void *tss_get(tss_t key);
int tss_set(tss_t key, void *val);

#endif /* TARTARUS_WIN_C11_COMPAT_THREADS_H */
`

func stageWinC11CompatHeaders(winTmp string, m *contract.Manifest) string {
	if !hasC11OrLaterStdFlag(cStdArgs(m)) {
		return ""
	}
	dir := filepath.Join(winTmp, "c11compat")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	if err := os.WriteFile(filepath.Join(dir, "threads.h"), []byte(winC11CompatThreadsHeader), 0o600); err != nil {
		return ""
	}
	return dir
}

// winMSVCSummary names the mingw header diagnostics dropped, so a drop is
// never silent.
func winMSVCSummary(base string, dropped int) string {
	if dropped == 0 {
		return base
	}
	return fmt.Sprintf("%s; %d mingw header diagnostic(s) dropped", base, dropped)
}

// winUnlocatedErrorRe matches a compiler or driver error printed without a
// file location ("clang-20: error: ...", "fatal error: too many errors
// emitted"), never a source excerpt that happens to contain "error:".
var winUnlocatedErrorRe = regexp.MustCompile(`^(?:[^\s:]+: )?(?:fatal )?error:`)

// winMSVCDiagnostics turns a failed clang-msvc syntax check on the default
// public image into the gate's diagnostics (CP 8.11c, Andrew 2026-12-14,
// ledger L-017). That path stands the mingw-w64 headers in for the MSVC SDK,
// and some of them do not parse under the MSVC target (process.h, reached
// from unistd.h), so a diagnostic located in a mingw header is dropped and
// counted. Everything else is kept: every diagnostic located elsewhere, a
// fatal error or a path with a ".." component wherever it is located, and
// every error printed with no location. Until CP 8.11c the whole failure was
// dropped whenever stderr mentioned the mingw include directory, which hid
// the slice's own errors printed beside it. A failure that leaves nothing
// kept and drops nothing is reported whole.
func winMSVCDiagnostics(gateName, srcBase, stderr string) ([]diag.Diagnostic, int) {
	var kept []diag.Diagnostic
	dropped := 0
	for _, raw := range strings.Split(stderr, "\n") {
		line := strings.TrimSpace(raw)
		ds := diag.ParseCompilerDiagnostics(gateName, "clang-msvc", line)
		if len(ds) == 0 {
			if winUnlocatedErrorRe.MatchString(line) {
				kept = append(kept, diag.Diagnostic{
					Gate: gateName, Tool: "clang-msvc", Severity: "error", File: srcBase, Message: line,
				})
			}
			continue
		}
		if strings.HasPrefix(line, "/usr/x86_64-w64-mingw32/include/") &&
			!strings.Contains(line, "/../") && !strings.Contains(line, "fatal error:") {
			dropped += len(ds)
			continue
		}
		kept = append(kept, ds...)
	}
	if len(kept) == 0 && dropped == 0 {
		kept = []diag.Diagnostic{{
			Gate: gateName, Tool: "clang-msvc", Severity: "error", File: srcBase, Message: strings.TrimSpace(stderr),
		}}
	}
	for k := range kept {
		kept[k].RuleID = "T-L4-WIN-LLP64"
	}
	return kept, dropped
}

func runQuarantineLayer4(ctx context.Context, sliceDir string, m *contract.Manifest, sizes *sizeRun, want gateFilter) ([]diag.GateResult, []diag.Diagnostic, []TraceResult) {
	tmpDir, err := mkdirTempFixed("tartarus-l4q")
	if err != nil {
		res := []diag.GateResult{{
			Name: "L4-setup", Status: diag.StatusFail, Summary: err.Error(),
		}}
		ds := []diag.Diagnostic{{
			Gate: "L4-setup", Tool: "tartarus-runner", RuleID: "T-L4-SETUP",
			Severity: "error", Message: err.Error(),
		}}
		return res, ds, nil
	}
	defer os.RemoveAll(tmpDir)

	planners := lanePlanners(sliceDir, m, sdkPresent())
	incArgs := cIncludeRuntimeArgs(sliceDir, m, lanes.LaneX8664GCC)
	srcs := sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC)
	tests := sliceTestPaths(sliceDir, m)
	extraC89 := append(depSourcePaths(m, lanes.LaneX8664GCC), rtMathSourcePath(m)...)
	extraC89 = append(extraC89, syncBackendInputs(m, lanes.LaneX8664GCC)...)
	dialect := m.EffectiveForeignDialect()
	// One program holds every test; a single test names it.
	quarantineProgram := "tests"
	if len(tests) == 1 {
		quarantineProgram = filepath.Base(tests[0])
	}

	type qProfile struct {
		Gate      string
		Family    string
		Flags     []string
		RunEnv    []string
		RuleID    string
		Sanitizer string
	}
	profs := []qProfile{
		{Gate: "L4-gcc-O0", Family: "gcc", RuleID: "T-L4-GCC-O0", Flags: []string{fpContractOff, "-Wall", "-Wextra", "-Werror", "-O0", "-g"}},
		{Gate: "L4-gcc-O2", Family: "gcc", RuleID: "T-L4-GCC-O2", Flags: []string{fpContractOff, "-Wall", "-Wextra", "-Werror", "-O2"}},
		{Gate: "L4-clang-O0", Family: "clang", RuleID: "T-L4-CLANG-O0", Flags: []string{fpContractOff, "-Wall", "-Wextra", "-Werror", "-O0", "-g"}},
		{Gate: "L4-clang-O2", Family: "clang", RuleID: "T-L4-CLANG-O2", Flags: []string{fpContractOff, "-Wall", "-Wextra", "-Werror", "-O2"}},
		{
			Gate:      "L4-asan-ubsan",
			Family:    "clang",
			RuleID:    "T-L4-ASAN-UBSAN",
			Sanitizer: "asan_ubsan",
			Flags: []string{
				fpContractOff, "-O1", "-g", "-fno-omit-frame-pointer",
				asanUBSanFlagFor(m),
				"-fno-sanitize-recover=all",
			},
			RunEnv: []string{
				"ASAN_OPTIONS=detect_leaks=1:strict_string_checks=1:detect_stack_use_after_return=1:exitcode=1",
				"UBSAN_OPTIONS=print_stacktrace=1:halt_on_error=1",
			},
		},
	}
	if m.Concurrency == "concurrent" {
		profs = append(profs, qProfile{
			Gate:      "L4-tsan",
			Family:    "clang",
			RuleID:    "T-L4-TSAN",
			Sanitizer: "tsan",
			Flags:     []string{fpContractOff, "-O1", "-g", "-fno-omit-frame-pointer", tsanSanitizer},
			RunEnv:    []string{"TSAN_OPTIONS=halt_on_error=1:second_deadlock_stack=1"},
		})
	}

	profs = slices.DeleteFunc(profs, func(p qProfile) bool { return !want.wants(p.Gate) })
	outputs := make([]gateOutput, len(profs))
	var wg sync.WaitGroup
	wg.Add(len(profs))
	for i, pf := range profs {
		go func(idx int, p qProfile) {
			defer wg.Done()
			binPath := filepath.Join(tmpDir, p.Gate)
			objDir := filepath.Join(tmpDir, "obj_"+p.Gate)
			compRes, compTool := compileAndLinkDialect(
				ctx, sliceDir, objDir, binPath,
				p.Family, dialect, "c89", p.Flags, incArgs, srcs, tests, extraC89,
			)
			if compRes.ExitCode != 0 {
				ds := diag.ParseCompilerDiagnostics(p.Gate, compTool, compRes.Stderr)
				if len(ds) == 0 {
					ds = []diag.Diagnostic{{
						Gate: p.Gate, Tool: compTool, RuleID: p.RuleID + "-COMPILE",
						Severity: "error", Message: compRes.words(compRes.Stderr),
					}}
				}
				outputs[idx] = gateOutput{
					Gate: diag.GateResult{
						Name: p.Gate, Status: diag.StatusFail,
						DurationMs: compRes.Duration.Milliseconds(), Summary: "compile failed",
					},
					Diags: ds,
				}
				return
			}

			measureNative(sizes, p.Gate, binPath, nil)

			runEnv := p.RunEnv
			if p.Sanitizer != "" {
				runEnv = withSymbolizer(runEnv)
			}
			runRes := runExec(ctx, execSpec{ // CP 8.21e: keyed by the linked program
				gate: p.Gate, step: "l4-run", timeout: TestRunTimeout, env: runEnv, dir: tmpDir, bin: binPath,
				roots: []proofRoot{{"work", tmpDir}, {"slice", sliceDir}},
			})
			totalMs := compRes.Duration.Milliseconds() + runRes.Duration.Milliseconds()
			combinedOut := runRes.Stdout + "\n" + runRes.Stderr
			sanHit := strings.Contains(combinedOut, "ERROR: AddressSanitizer") ||
				strings.Contains(combinedOut, "ERROR: LeakSanitizer") ||
				strings.Contains(combinedOut, "runtime error:") ||
				strings.Contains(combinedOut, "WARNING: ThreadSanitizer")

			if runRes.TimedOut {
				outputs[idx] = gateOutput{
					Gate: diag.GateResult{Name: p.Gate, Status: diag.StatusFail, DurationMs: totalMs, Summary: "timeout"},
					Diags: []diag.Diagnostic{{
						Gate: p.Gate, Tool: compTool, RuleID: "T-L4-TIMEOUT",
						Severity: "error", Message: fmt.Sprintf("Test binary timed out after %s.", TestRunTimeout),
					}},
				}
				return
			}
			if runRes.ExitCode != 0 || sanHit {
				outputs[idx] = gateOutput{
					Gate: diag.GateResult{
						Name: p.Gate, Status: diag.StatusFail,
						DurationMs: totalMs, Summary: fmt.Sprintf("failed (exit %d)", runRes.ExitCode),
					},
					Diags: []diag.Diagnostic{withFaultClass(sanitizerDiagnostic(p.Gate, compTool, p.RuleID,
						runRes.Stdout, runRes.Stderr, runRes.ExitCode, tmpDir, m.AssertSites), runFaultClass(runRes, sanHit))},
				}
				return
			}
			// CP 8.21a: exit 0 and no sanitizer hit; judge the t_os_halt
			// handle-leak report. A quarantine slice runs its tests as one
			// program and cannot declare open_at_halt (schema v2 only).
			if d := handleLeakDiagnostic(p.Gate, compTool, quarantineProgram, combinedOut, 0); d != nil {
				outputs[idx] = gateOutput{
					Gate:     diag.GateResult{Name: p.Gate, Status: diag.StatusFail, DurationMs: totalMs, Summary: "t_os handles left open at halt"},
					Diags:    []diag.Diagnostic{*d},
					RunClass: diag.FaultTestFailure,
				}
				return
			}
			outputs[idx] = gateOutput{
				Gate: diag.GateResult{
					Name: p.Gate, Status: statusRan, DurationMs: totalMs, Summary: dialect,
				},
				lost: sanitizerMissing(p.Sanitizer, binPath),
			}.ran(planners[p.Gate]().items...) // its one program
		}(i, pf)
	}
	wg.Wait()

	for gate, plan := range planners { // what a thin shell leaves out
		if p := plan(); p.idle && strings.HasPrefix(gate, "L4-") && gate != diffGate && gate != sizeGate {
			outputs = append(outputs, gateOutput{Gate: diag.GateResult{Name: gate}})
		}
	}
	gates := make([]diag.GateResult, 0, len(outputs))
	var diags []diag.Diagnostic
	for _, o := range outputs {
		o = planners[o.Gate.Name]().concluded(o.Gate.Name, func() gateOutput { return o })
		gates = append(gates, o.Gate)
		diags = append(diags, o.Diags...)
	}
	return gates, diags, nil
}

type covMetrics struct {
	FunctionsCovered int
	FunctionsCount   int
	LinesCovered     int
	LinesCount       int
	LinesPercent     float64
	LowFiles         []string
	Files            []string
}

type llvmCovExport struct {
	Data []struct {
		Files []struct {
			Filename string `json:"filename"`
			Summary  struct {
				Lines struct {
					Count   int     `json:"count"`
					Covered int     `json:"covered"`
					Percent float64 `json:"percent"`
				} `json:"lines"`
			} `json:"summary"`
		} `json:"files"`
		Functions []struct {
			Name      string   `json:"name"`
			Count     int      `json:"count"`
			Filenames []string `json:"filenames"`
		} `json:"functions"`
		Totals struct {
			Functions struct {
				Count   int     `json:"count"`
				Covered int     `json:"covered"`
				Percent float64 `json:"percent"`
			} `json:"functions"`
			Lines struct {
				Count   int     `json:"count"`
				Covered int     `json:"covered"`
				Percent float64 `json:"percent"`
			} `json:"lines"`
		} `json:"totals"`
	} `json:"data"`
}

func evaluateLLVMCovSummary(gateName string, summaryJSON []byte, sources ...string) (covMetrics, []diag.Diagnostic, error) {
	var parsed llvmCovExport
	if err := json.Unmarshal(summaryJSON, &parsed); err != nil {
		return covMetrics{}, nil, fmt.Errorf("parse llvm-cov summary JSON: %w", err)
	}
	if len(parsed.Data) == 0 {
		return covMetrics{}, nil, fmt.Errorf("llvm-cov summary JSON contains no data entries")
	}

	d := parsed.Data[0]
	metrics := covMetrics{
		FunctionsCovered: d.Totals.Functions.Covered,
		FunctionsCount:   d.Totals.Functions.Count,
		LinesCovered:     d.Totals.Lines.Covered,
		LinesCount:       d.Totals.Lines.Count,
		LinesPercent:     d.Totals.Lines.Percent,
	}
	// CP 9.13i: the lines of a header do not make up for those of a source.
	own, ownCovered := 0, 0
	for _, f := range d.Files {
		metrics.Files = append(metrics.Files, f.Filename)
		if slices.Contains(sources, f.Filename) {
			own, ownCovered = own+f.Summary.Lines.Count, ownCovered+f.Summary.Lines.Covered
		}
		if f.Summary.Lines.Count > 0 && f.Summary.Lines.Percent < MinLineCoveragePercent {
			metrics.LowFiles = append(metrics.LowFiles, fmt.Sprintf("%s (%.1f%%)", filepath.Base(f.Filename), f.Summary.Lines.Percent))
		}
	}

	if metrics.FunctionsCount == 0 || metrics.LinesCount == 0 {
		return metrics, []diag.Diagnostic{{
			Gate:     gateName,
			Tool:     "llvm-cov",
			RuleID:   "T-L4-COVERAGE-EMPTY",
			Severity: "error",
			Message:  "Coverage export reported zero functions or executable lines for slice production sources.",
			Hint:     "Ensure slice production .c files are compiled with -fprofile-instr-generate -fcoverage-mapping and exercised by tests.",
		}}, nil
	}

	var diags []diag.Diagnostic
	if metrics.FunctionsCovered < metrics.FunctionsCount {
		diags = append(diags, diag.Diagnostic{
			Gate:     gateName,
			Tool:     "llvm-cov",
			RuleID:   "T-L4-COVERAGE-FN",
			Severity: "error",
			Message:  fmt.Sprintf("Function coverage %d/%d (%.1f%%) is below required 100.0%%.", metrics.FunctionsCovered, metrics.FunctionsCount, d.Totals.Functions.Percent),
			Hint:     "Add unit tests covering every production function in the slice (including internal helpers and error paths).",
		})
	}
	if own > 0 && 100*float64(ownCovered)/float64(own) < metrics.LinesPercent {
		metrics.LinesCovered, metrics.LinesCount, metrics.LinesPercent = ownCovered, own, 100*float64(ownCovered)/float64(own)
	}
	if metrics.LinesPercent < MinLineCoveragePercent {
		msg := fmt.Sprintf("Line coverage %d/%d (%.1f%%) is below required %.1f%%.", metrics.LinesCovered, metrics.LinesCount, metrics.LinesPercent, MinLineCoveragePercent)
		if len(metrics.LowFiles) > 0 {
			msg += " Low-coverage files: " + strings.Join(metrics.LowFiles, ", ") + "."
		}
		diags = append(diags, diag.Diagnostic{
			Gate:     gateName,
			Tool:     "llvm-cov",
			RuleID:   "T-L4-COVERAGE-LINE",
			Severity: "error",
			Message:  msg,
			Hint:     fmt.Sprintf("Exercise uncovered branches and error paths in tests until line coverage reaches >= %.1f%%.", MinLineCoveragePercent),
		})
	}
	return metrics, diags, nil
}

// functionKey is the name of a function without the file that llvm-cov puts
// before a static one.
func functionKey(name string) string { return name[strings.LastIndexByte(name, ':')+1:] }

func extractUncoveredFunctions(fullJSON []byte, counted []string) []string {
	var parsed llvmCovExport
	if err := json.Unmarshal(fullJSON, &parsed); err != nil || len(parsed.Data) == 0 {
		return nil
	}
	// A static function of a header has a record for each file that includes it.
	called := map[string]bool{}
	for _, fn := range parsed.Data[0].Functions {
		called[functionKey(fn.Name)] = called[functionKey(fn.Name)] || fn.Count > 0
	}
	var out []string
	for _, fn := range parsed.Data[0].Functions {
		// llvm-cov lists the functions of every file, whichever it was asked for.
		foreign := len(fn.Filenames) > 0 && !slices.Contains(counted, fn.Filenames[0])
		if fn.Name != "" && !foreign && !called[functionKey(fn.Name)] && !slices.Contains(out, fn.Name) {
			out = append(out, fn.Name)
		}
	}
	return out
}

// coverageProgram (CP 7.13b) builds and runs one test program with
// coverage instrumentation. It returns the binary, the build and run time,
// and ok; on failure the gateOutput says why.
func coverageProgram(ctx context.Context, sliceDir, covTmp string, m *contract.Manifest, incArgs, cInputs []string, p testProgram, suffix string) (string, gateOutput, int64, bool) {
	const gateName = "L4-coverage"
	binPath := filepath.Join(covTmp, "cov_bin"+suffix)
	profrawPattern := filepath.Join(covTmp, "prog"+suffix+".%c.profraw")

	var compRes cmdResult
	covCompiler := "clang-20"
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		covCompiler = "clang++-20"
		var objs []string
		var totalDur time.Duration
		for i, src := range cInputs {
			obj := filepath.Join(covTmp, fmt.Sprintf("cov%s_%d.o", suffix, i))
			var args []string
			bin := "clang-20"
			if isCppPath(src) {
				bin = "clang++-20"
				args = append(cStdArgs(m), fpContractOff, "-O0", "-g", "-fprofile-instr-generate", "-fcoverage-mapping", "-mllvm", "-runtime-counter-relocation")
				args = append(args, incArgs...)
			} else if strings.HasSuffix(src, ".S") {
				args = []string{"-c"}
			} else {
				args = append(cStdArgs(nil), fpContractOff, "-O0", "-g", "-fprofile-instr-generate", "-fcoverage-mapping", "-mllvm", "-runtime-counter-relocation")
				args = append(args, incArgs...)
			}
			if !strings.HasSuffix(src, ".S") {
				args = append(args, "-c")
			}
			args = append(args, src, "-o", obj)
			res := runCmd(ctx, CompileTimeout, nil, sliceDir, bin, args...)
			totalDur += res.Duration
			if res.ExitCode != 0 {
				res.Duration = totalDur
				compRes = res
				break
			}
			objs = append(objs, obj)
		}
		if compRes.ExitCode == 0 {
			linkArgs := append([]string{"-O0", "-g", "-fprofile-instr-generate", "-fcoverage-mapping"}, objs...)
			for _, fl := range incArgs {
				if fl == "-pthread" || strings.HasPrefix(fl, "-l") {
					linkArgs = append(linkArgs, fl)
				}
			}
			linkArgs = append(linkArgs, "-o", binPath)
			compRes = runCmd(ctx, CompileTimeout, nil, sliceDir, "clang++-20", linkArgs...)
			compRes.Duration += totalDur
		}
	} else {
		compArgs := append(cStdArgs(m), fpContractOff, "-O0", "-g", "-fprofile-instr-generate", "-fcoverage-mapping", "-mllvm", "-runtime-counter-relocation")
		compArgs = append(compArgs, incArgs...)
		compArgs = append(compArgs, cInputs...)
		compArgs = append(compArgs, "-o", binPath)
		compRes = runCmd(ctx, CompileTimeout, nil, sliceDir, "clang-20", compArgs...)
	}
	totalMs := compRes.Duration.Milliseconds()
	if compRes.ExitCode != 0 {
		ds := buildDiags(gateName, covCompiler, "T-L4-COVERAGE-COMPILE", compRes)
		return binPath, gateOutput{
			Gate:  diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "compile failed"},
			Diags: ds,
		}, totalMs, false
	}

	// Continuous mode (%c, with -runtime-counter-relocation above): the
	// counters live in the mapped profile file, so a program that ends
	// with _exit still counts.
	runRes := runCmd(ctx, TestRunTimeout, []string{"LLVM_PROFILE_FILE=" + profrawPattern}, covTmp, binPath)
	totalMs += runRes.Duration.Milliseconds()
	if runRes.TimedOut {
		return binPath, gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "timeout"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "clang-20", RuleID: "T-L4-TIMEOUT",
				Severity: "error", Message: fmt.Sprintf("Coverage test binary timed out after %s.", TestRunTimeout),
			}},
		}, totalMs, false
	}
	if runRes.ExitCode != p.exit {
		if runFaultClass(runRes, false) == "" && testExitMismatch(p, runRes.ExitCode) {
			return binPath, gateOutput{
				Gate:     diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("exited %d, test_exit expects %d", runRes.ExitCode, p.exit)},
				Diags:    []diag.Diagnostic{testExitDiagnostic(gateName, "clang-20", p, runRes.ExitCode, runRes.Stdout+"\n"+runRes.Stderr)},
				RunClass: diag.FaultTestFailure,
			}, totalMs, false
		}
		d := diag.Diagnostic{
			Gate: gateName, Tool: "clang-20", RuleID: "T-L4-COVERAGE-RUN",
			Severity: "error", Message: fmt.Sprintf("Coverage test binary exited with code %d%s.", runRes.ExitCode, signalSuffix(runRes)),
			FaultClass: runFaultClass(runRes, false),
		}
		if f, l, expr, ok := ParseAssertMarker(runRes.Stdout+"\n"+runRes.Stderr, m.AssertSites); ok {
			d.File, d.Line, d.Message = diag.CleanSlicePath(strings.TrimPrefix(f, covTmp+"/")), l, assertMessage(expr)
		}
		return binPath, gateOutput{
			Gate:  diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: fmt.Sprintf("failed (exit %d%s)", runRes.ExitCode, signalSuffix(runRes))},
			Diags: []diag.Diagnostic{d},
		}, totalMs, false
	}

	// CP 8.21a: the exit matched; judge the t_os_halt handle-leak report.
	if d := handleLeakDiagnostic(gateName, covCompiler, testFileName(p), runRes.Stdout+"\n"+runRes.Stderr, p.openAtHalt); d != nil {
		return binPath, gateOutput{
			Gate:     diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "t_os handles left open at halt"},
			Diags:    []diag.Diagnostic{*d},
			RunClass: diag.FaultTestFailure,
		}, totalMs, false
	}

	return binPath, gateOutput{}, totalMs, true
}

func runCoverageGate(ctx context.Context, sliceDir, tmpDir string, m *contract.Manifest, incArgs []string, progs []testProgram, inputsFor func(testProgram) []string) gateOutput {
	const gateName = "L4-coverage"
	covTmp := filepath.Join(tmpDir, "cov")
	_ = os.MkdirAll(covTmp, 0755)
	profdataPath := filepath.Join(covTmp, "default.profdata")
	// CP 7.13b: one instrumented binary per test program; their counts are
	// merged, and llvm-cov reads every binary at once (a function linked
	// into several programs is one function).
	var bins, seen, lost []string
	var totalMs int64
	for i, p := range progs {
		bin, fail, ms, ok := coverageProgram(ctx, sliceDir, covTmp, m, incArgs, inputsFor(p), p, progSuffix(i))
		totalMs += ms
		if !ok {
			fail.Gate.DurationMs = totalMs
			if len(progs) > 1 {
				for k := range fail.Diags {
					fail.Diags[k].Message = "[" + progName(p, i) + "] " + fail.Diags[k].Message
				}
				fail.Gate.Summary = progName(p, i) + ": " + fail.Gate.Summary
			}
			return fail
		}
		bins = append(bins, bin)
		// CP 9.13i: the counts of a program that wrote none are missing.
		counts, _ := filepath.Glob(filepath.Join(covTmp, "prog"+progSuffix(i)+".*profraw"))
		if len(counts) == 1 {
			seen = append(seen, programItem(sliceDir, p))
		} else {
			lost = append(lost, fmt.Sprintf("%s left %d files of counts", progName(p, i), len(counts)))
		}
	}
	profraws, _ := filepath.Glob(filepath.Join(covTmp, "prog*.profraw"))
	sort.Strings(profraws)
	objectArgs := []string{bins[0]}
	for _, b := range bins[1:] {
		objectArgs = append(objectArgs, "-object", b)
	}

	mergeArgs := append([]string{"merge", "-sparse"}, profraws...)
	mergeRes := runCmd(ctx, CompileTimeout, nil, covTmp, "llvm-profdata-20", append(mergeArgs, "-o", profdataPath)...)
	totalMs += mergeRes.Duration.Milliseconds()
	if mergeRes.ExitCode != 0 {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "profdata merge failed"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "llvm-profdata", RuleID: "T-L4-COVERAGE-PROFDATA",
				Severity: "error", Message: mergeRes.words(mergeRes.Stderr),
			}},
		}
	}

	prodSrcs := sliceSourcePaths(sliceDir, m, lanes.LaneX8664Clang)
	// CP 9.13i: code in a header of the slice is the slice's code.
	counted := slices.Clone(prodSrcs)
	for _, header := range includedFiles(sliceDir, m, prodSrcs) {
		counted = append(counted, filepath.Join(sliceDir, header))
	}
	covArgs := append([]string{"export", "--summary-only", "-instr-profile=" + profdataPath}, objectArgs...)
	covArgs = append(covArgs, counted...)
	covRes := runCmd(ctx, CompileTimeout, nil, sliceDir, "llvm-cov-20", covArgs...)
	totalMs += covRes.Duration.Milliseconds()
	if covRes.ExitCode != 0 {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "llvm-cov export failed"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "llvm-cov", RuleID: "T-L4-COVERAGE-EXPORT",
				Severity: "error", Message: covRes.words(covRes.Stderr),
			}},
		}
	}

	metrics, diags, err := evaluateLLVMCovSummary(gateName, []byte(covRes.Stdout), prodSrcs...)
	if err != nil {
		return gateOutput{
			Gate: diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: totalMs, Summary: "coverage parse failed"},
			Diags: []diag.Diagnostic{{
				Gate: gateName, Tool: "llvm-cov", RuleID: "T-L4-COVERAGE-PARSE",
				Severity: "error", Message: err.Error(),
			}},
		}
	}

	if metrics.FunctionsCovered < metrics.FunctionsCount {
		fullArgs := append([]string{"export", "-instr-profile=" + profdataPath}, objectArgs...)
		fullArgs = append(fullArgs, counted...)
		fullRes := runCmd(ctx, CompileTimeout, nil, sliceDir, "llvm-cov-20", fullArgs...)
		totalMs += fullRes.Duration.Milliseconds()
		if fullRes.ExitCode == 0 {
			if uncov := extractUncoveredFunctions([]byte(fullRes.Stdout), counted); len(uncov) > 0 {
				for idx := range diags {
					if diags[idx].RuleID == "T-L4-COVERAGE-FN" {
						diags[idx].Message += " Uncovered functions: " + strings.Join(uncov, ", ") + "."
					}
				}
			}
		}
	}

	if len(diags) > 0 {
		return gateOutput{
			Gate: diag.GateResult{
				Name:       gateName,
				Status:     diag.StatusFail,
				DurationMs: totalMs,
				Summary:    fmt.Sprintf("functions %d/%d, lines %.1f%%", metrics.FunctionsCovered, metrics.FunctionsCount, metrics.LinesPercent),
			},
			Diags: diags,
		}
	}
	for _, src := range prodSrcs {
		item := "source " + sliceItem(sliceDir, src)
		if slices.ContainsFunc(metrics.Files, func(f string) bool { return sliceItem(sliceDir, f) == sliceItem(sliceDir, src) }) || definesNoFunction(ctx, sliceDir, covTmp, m, incArgs, src) {
			seen = append(seen, item)
		} else {
			lost = append(lost, "llvm-cov says nothing about "+filepath.Base(src))
		}
	}
	return gateOutput{
		seen: seen, lost: lost,
		Gate: diag.GateResult{
			Name:       gateName,
			Status:     statusRan,
			DurationMs: totalMs,
			Summary:    fmt.Sprintf("functions %d/%d (100.0%%), lines %d/%d (%.1f%%)%s", metrics.FunctionsCovered, metrics.FunctionsCount, metrics.LinesCovered, metrics.LinesCount, metrics.LinesPercent, uncounted(sliceDir, m, prodSrcs)),
		},
	}
}

// uncounted names the C of other lanes, which the program that is counted does
// not hold (CP 9.13i).
func uncounted(sliceDir string, m *contract.Manifest, counted []string) string {
	var other []string
	for _, src := range m.Sources {
		if isAsmPath(src) || slices.Contains(counted, filepath.Join(sliceDir, filepath.Clean(src))) {
			continue
		}
		other = append(other, src)
	}
	if len(other) == 0 {
		return ""
	}
	return "; not counted, since only other lanes build them: " + strings.Join(other, ", ")
}

// definesNoFunction reports that a source has no code to count (a table of
// constants): llvm-cov leaves such a file out.
func definesNoFunction(ctx context.Context, sliceDir, covTmp string, m *contract.Manifest, incArgs []string, src string) bool {
	obj := filepath.Join(covTmp, "no-function.o")
	std := cStdArgs(nil)
	bin := "clang-20"
	if isCppPath(src) || contract.IsCxxTier(m.EffectiveCompliance()) {
		bin = "clang++-20"
	}
	if isCppPath(src) || !contract.IsCxxTier(m.EffectiveCompliance()) {
		std = cStdArgs(m)
	}
	args := append(append(std, incArgs...), "-c", src, "-o", obj)
	if res := runCmd(ctx, CompileTimeout, nil, sliceDir, bin, args...); res.ExitCode != 0 {
		return false
	}
	defer os.Remove(obj)
	f, err := elf.Open(obj)
	if err != nil {
		return false
	}
	defer f.Close()
	symbols, err := f.Symbols()
	return err == nil && !slices.ContainsFunc(symbols, func(s elf.Symbol) bool { return elf.ST_TYPE(s.Info) == elf.STT_FUNC })
}

// layer4Profiles is the fixed L4 lane table (sanitizer and libc lanes); the
// concurrent-only L4-tsan lane is added by RunLayer4. CP 2.10's
// implementation-defined profile probe reuses these exact flags.
// runL4GCCAnalyzer runs GCC -fanalyzer with -Werror=analyzer-* for Tier 3 GNU slices (CP 4.5).
func runL4GCCAnalyzer(ctx context.Context, sliceDir string, m *contract.Manifest, incArgs []string) gateOutput {
	files := append(sliceSourcePaths(sliceDir, m, lanes.LaneX8664GCC), sliceTestPaths(sliceDir, m)...)
	baseArgs := append(cStdArgs(m), fpContractOff,
		"-fanalyzer",
		"-Werror=analyzer-double-free",
		"-Werror=analyzer-use-after-free",
		"-Werror=analyzer-null-dereference",
		"-Werror=analyzer-malloc-leak",
		"-S", "-o", "/dev/null",
	)
	baseArgs = append(baseArgs, incArgs...)

	driver := driverForCompliance("gcc", m.EffectiveCompliance())
	var totalMs int64
	var allDiags []diag.Diagnostic
	var seen, lost []string
	failed := false
	dir, err := os.MkdirTemp("", "tartarus-analyzer-*")
	if err != nil {
		return gateOutput{Gate: diag.GateResult{Name: "L4-gcc-analyzer", Status: diag.StatusFail, Summary: err.Error()}}
	}
	defer os.RemoveAll(dir)
	for i, f := range files {
		list := filepath.Join(dir, fmt.Sprintf("%d.d", i))
		args := append(append([]string{}, baseArgs...), "-MD", "-MF", list, f)
		res := runCmd(ctx, CompileTimeout, nil, sliceDir, driver, args...)
		totalMs += res.Duration.Milliseconds()
		// CP 9.13h: GCC exits 0 for a warning outside the four -Werror kinds,
		// so its findings are read whatever the exit code says.
		ds := slices.DeleteFunc(diag.ParseCompilerDiagnostics("L4-gcc-analyzer", driver, res.Stderr), func(d diag.Diagnostic) bool {
			return res.ExitCode == 0 && !strings.Contains(d.Message, "analyzer-")
		})
		for i := range ds {
			ds[i].RuleID, ds[i].Severity = "T-L4-GCC-ANALYZER", "error"
		}
		if res.ExitCode != 0 && (len(ds) == 0 || buildFaultClass(res) != diag.FaultCompile) {
			d := diag.Diagnostic{
				Gate: "L4-gcc-analyzer", Tool: driver, RuleID: "T-L4-GCC-ANALYZER",
				Severity: "error", Message: strings.TrimSpace(driver + " " + res.how() + ". " + res.Stderr),
			}
			if c := buildFaultClass(res); c != diag.FaultCompile {
				d.FaultClass = c
			}
			ds = append(ds, d)
		}
		failed = failed || len(ds) > 0
		allDiags = append(allDiags, ds...)
		if names, err := dependencies(list); err != nil || !slices.Contains(names, f) {
			lost = append(lost, driver+" "+res.how()+" and does not show that it read "+filepath.Base(f))
		} else {
			seen = append(seen, sliceItem(sliceDir, f))
		}
	}
	g := diag.GateResult{
		Name:       "L4-gcc-analyzer",
		Status:     statusRan,
		DurationMs: totalMs,
		Summary:    stdFlagLabel(m) + " -fanalyzer",
	}
	if failed {
		g.Status = diag.StatusFail
	}
	return gateOutput{Gate: g, Diags: allDiags, seen: seen, lost: lost}
}

const tsanSanitizer = "-fsanitize=thread"

func tsanArgsFor(m *contract.Manifest) []string {
	tsanArgs := append(cStdArgs(m), fpContractOff, "-O1", "-g", "-fno-omit-frame-pointer", tsanSanitizer)
	return append(tsanArgs, "-pthread")
}

// asanUBSanFlagFor returns the clang -fsanitize=... argument for L4-asan-ubsan
// (CP 8.10, Dir 4.15). Clang's -fsanitize=undefined already includes
// float-cast-overflow, while float-divide-by-zero must be enabled explicitly.
// It is the same for every slice (CP 8.11b): core/t_f64's division has a
// finite, nonzero divisor precondition, and its special-value vectors go
// through t_f64_div_checked, which never divides natively by zero.
func asanUBSanFlagFor(_ *contract.Manifest) string {
	const base = "-fsanitize=address,undefined,unsigned-integer-overflow"
	return base + ",float-divide-by-zero"
}

func layer4Profiles() []buildProfile {
	return layer4ProfilesFor(nil)
}

func layer4ProfilesFor(m *contract.Manifest) []buildProfile {
	std := cStdArgs(m)
	comp := ""
	if m != nil {
		comp = m.EffectiveCompliance()
	}
	gccBin := driverForCompliance("gcc", comp)
	clangBin := driverForCompliance("clang", comp)
	withStd := func(rest ...string) []string {
		out := make([]string, 0, len(std)+len(rest)+1)
		out = append(out, std...)
		out = append(out, fpContractOff)
		return append(out, rest...)
	}
	return []buildProfile{
		{
			Gate:        "L4-gcc-O0",
			Arch:        "linux-x86_64-gcc-O0",
			Compiler:    gccBin,
			RuleID:      "T-L4-GCC-O0",
			RecordTrace: true,
			CompileArgs: withStd("-Wall", "-Wextra", "-Werror", "-O0", "-g"),
		},
		{
			Gate:        "L4-gcc-O2",
			Arch:        "linux-x86_64-gcc",
			Compiler:    gccBin,
			RuleID:      "T-L4-GCC-O2",
			RecordTrace: true,
			CompileArgs: withStd("-Wall", "-Wextra", "-Werror", "-O2", "-fstrict-aliasing", "-Wstrict-aliasing=2"),
		},
		{
			Gate:        "L4-clang-O0",
			Arch:        "linux-x86_64-clang-O0",
			Compiler:    clangBin,
			RuleID:      "T-L4-CLANG-O0",
			RecordTrace: true,
			CompileArgs: withStd("-Wall", "-Wextra", "-Werror", "-O0", "-g"),
		},
		{
			Gate:        "L4-clang-O2",
			Arch:        "linux-x86_64-clang",
			Compiler:    clangBin,
			RuleID:      "T-L4-CLANG-O2",
			RecordTrace: true,
			CompileArgs: withStd("-Wall", "-Wextra", "-Werror", "-O2", "-fstrict-aliasing"),
		},
		{
			Gate:     "L4-asan-ubsan",
			Compiler: clangBin,
			RuleID:   "T-L4-ASAN-UBSAN",
			CompileArgs: withStd(
				"-O1", "-g", "-fno-omit-frame-pointer",
				asanUBSanFlagFor(m),
				"-fno-sanitize-recover=all",
			),
			RunEnv: []string{
				"ASAN_OPTIONS=detect_leaks=1:strict_string_checks=1:detect_stack_use_after_return=1:exitcode=1",
				"UBSAN_OPTIONS=print_stacktrace=1:halt_on_error=1",
			},
			Sanitizer: "asan_ubsan",
		},
		{
			Gate:     "L4-msan",
			Compiler: clangBin,
			RuleID:   "T-L4-MSAN",
			CompileArgs: withStd(
				"-O1", "-g", "-fno-omit-frame-pointer",
				"-fsanitize=memory", "-fsanitize-memory-track-origins=2",
			),
			RunEnv: []string{
				"MSAN_OPTIONS=halt_on_error=1:print_stacktrace=1",
			},
			Sanitizer: "msan",
		},
		{
			Gate:     "L4-tysan",
			Compiler: clangBin,
			RuleID:   "T-L4-TYSAN",
			CompileArgs: withStd(
				"-O1", "-g", "-fno-omit-frame-pointer",
				"-fsanitize=type",
			),
			RunEnv: []string{
				"TYSAN_OPTIONS=halt_on_error=1:print_stacktrace=1",
			},
			Sanitizer: "tysan",
		},
		{
			Gate:        "L4-musl",
			Compiler:    "musl-gcc",
			RuleID:      "T-L4-MUSL",
			CompileArgs: withStd("-Wall", "-Wextra", "-Werror", "-O2"),
		},
	}
}
