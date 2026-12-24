package gates

import (
	"context"
	"debug/pe"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// RunDoctor checks all Milestone 1 & Milestone 2 tools, emulators, formal verifiers,
// and runs live fault-injection probes inside the sandboxed container environment.
func RunDoctor(ctx context.Context) diag.Report {
	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseDoctor,
		Gates:       make([]diag.GateResult, 0, 20),
		Diagnostics: make([]diag.Diagnostic, 0),
	}

	// 1. Verify toolchain binaries
	type toolCheck struct {
		Name   string
		Bin    string
		Args   []string
		Allow1 bool // Watcom wcc -? exits 0 or 1 depending on version
	}
	tools := []toolCheck{
		{"doc-gcc", "gcc", []string{"--version"}, false},
		{"doc-clang", "clang-20", []string{"--version"}, false},
		{"doc-clang-tidy", "clang-tidy-20", []string{"--version"}, false},
		{"doc-cppcheck", "cppcheck", []string{"--version"}, false},
		{"doc-musl-gcc", "musl-gcc", []string{"--version"}, false},
		{"doc-tartarus-lint", "tartarus-lint", []string{"--help"}, false},
		{"doc-watcom-16", "wcc", []string{"-?"}, true},
		{"doc-watcom-32", "wcc386", []string{"-?"}, true},
		{"doc-sparc-gcc", "sparc64-linux-gnu-gcc", []string{"--version"}, false},
		{"doc-mingw-w64", "x86_64-w64-mingw32-gcc", []string{"--version"}, false},
		{"doc-cbmc-version", "cbmc", []string{"--version"}, false},
	}
	for _, tc := range tools {
		res := runCmd(ctx, 10*time.Second, nil, "", tc.Bin, tc.Args...)
		firstLine := strings.Split(strings.TrimSpace(res.Stdout+"\n"+res.Stderr), "\n")[0]
		g := diag.GateResult{Name: tc.Name, DurationMs: res.Duration.Milliseconds(), Summary: firstLine}
		said := res.Stdout + res.Stderr
		ok := res.ExitCode == 0 || (tc.Allow1 && (res.ExitCode == 1 || strings.Contains(said, "Open Watcom")))
		// CP 9.13i: a tool that says nothing about itself is not there.
		if ok = ok && toolBanner.MatchString(said); ok {
			g = probed(tc.Name, time.Now().Add(-res.Duration), firstLine)
		} else {
			g.Status = diag.StatusFail
			rep.Status = diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: tc.Name, Tool: tc.Bin, RuleID: "T-DOCTOR-TOOL", Severity: "error",
				Message: strings.TrimSpace(res.Stderr + " " + res.Stdout),
			})
		}
		rep.Gates = append(rep.Gates, g)
	}

	tmpDir, err := os.MkdirTemp("", "tartarus-doc-*")
	if err != nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: "doc-setup", Tool: "tartarus-runner", RuleID: "T-DOCTOR-TMP",
			Severity: "error", Message: err.Error(),
		})
		return rep
	}
	defer os.RemoveAll(tmpDir)

	// 2. Verify Cppcheck MISRA addon loads cleanly
	sampleC := filepath.Join(tmpDir, "ok.c")
	_ = os.WriteFile(sampleC, []byte("#include <stdlib.h>\nint t_doc_leak(void) { int *p = (int *)malloc(4U); return *p; }\n"), 0644)
	anRes := runCmd(ctx, 10*time.Second, nil, tmpDir, "gcc", append(slices.Clone(gccAnalyzerArgs), sampleC)...)
	anGate := probed("doc-gcc-analyzer", time.Now().Add(-anRes.Duration), "gcc -fanalyzer caught a use of unchecked memory")
	if anRes.ExitCode != 0 || !strings.Contains(anRes.Stderr, "[-Wanalyzer-") {
		anGate = diag.GateResult{Name: anGate.Name, Status: diag.StatusFail, DurationMs: anGate.DurationMs, Summary: "gcc -fanalyzer found nothing in a function that has a fault"}
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: anGate.Name, Tool: "gcc", RuleID: "T-DOCTOR-TOOL", Severity: "error",
			Message: strings.TrimSpace(anGate.Summary + "; it " + anRes.how() + ": " + anRes.Stderr),
		})
	}
	rep.Gates = append(rep.Gates, anGate)
	_ = os.WriteFile(sampleC, []byte("int ok_fn(int x) { return x + 1; }\n"), 0644)
	misraRes := runCmd(ctx, 10*time.Second, nil, tmpDir, "cppcheck", "--cppcheck-build-dir="+tmpDir, cppcheckStdFlag(nil), "--enable=style", "--addon=misra", "--xml", "--xml-version=2", sampleC)
	misraGate := diag.GateResult{Name: "doc-cppcheck-misra", DurationMs: misraRes.Duration.Milliseconds()}
	if misraRes.ExitCode == 0 && diag.NamesMisraFinding(misraRes.Stderr) {
		misraGate = probed(misraGate.Name, time.Now().Add(-misraRes.Duration), "misra addon active")
	} else {
		misraGate.Status = diag.StatusFail
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: "doc-cppcheck-misra", Tool: "cppcheck", RuleID: "T-DOCTOR-MISRA",
			Severity: "error", Message: misraRes.words(misraRes.Stderr),
		})
	}
	rep.Gates = append(rep.Gates, misraGate)

	// 3. Live Linux sanitizer probes
	type sanProbe struct {
		Gate           string
		Code           string
		Flags          []string
		Env            []string
		WantSubstr     string
		RequireNonZero bool
	}
	probes := []sanProbe{
		{
			Gate: "doc-asan-lsan",
			Code: `#include <stdlib.h>
static void * volatile g_sink = NULL;
int main(void) {
    g_sink = malloc(32U);
    if (g_sink != NULL) { ((char *)g_sink)[0] = 42; }
    g_sink = NULL;
    return 0;
}
`,
			Flags:          []string{"-O1", "-g", "-fsanitize=address,undefined"},
			Env:            []string{"ASAN_OPTIONS=detect_leaks=1:exitcode=1"},
			WantSubstr:     "LeakSanitizer",
			RequireNonZero: true,
		},
		{
			Gate: "doc-msan",
			Code: `#include <stdlib.h>
int main(void) {
    int * volatile p = (int *)malloc(2U * sizeof(int));
    p[0] = 42;
    if (p[1] > 0) { free(p); return 1; }
    free(p);
    return 0;
}
`,
			Flags:          []string{"-O1", "-g", "-fsanitize=memory"},
			Env:            []string{"MSAN_OPTIONS=halt_on_error=1"},
			WantSubstr:     "MemorySanitizer",
			RequireNonZero: true,
		},
		{
			Gate: "doc-tysan",
			Code: `static int read_as_int(void *vp) {
    int *ip = (int *)vp;
    return *ip;
}
int main(void) {
    float f = 1.5f;
    float * volatile fp = &f;
    return read_as_int(fp) == 0 ? 1 : 0;
}
`,
			Flags:          []string{"-O1", "-g", "-fsanitize=type"},
			Env:            []string{"TYSAN_OPTIONS=halt_on_error=1:print_stacktrace=1"},
			WantSubstr:     "TypeSanitizer",
			RequireNonZero: false,
		},
		{
			Gate: "doc-tsan",
			Code: `#define _POSIX_C_SOURCE 200112L
#include <pthread.h>
static int shared = 0;
static void *worker(void *arg) { (void)arg; shared = shared + 1; return NULL; }
int main(void) {
    pthread_t t1, t2;
    pthread_create(&t1, NULL, worker, NULL);
    pthread_create(&t2, NULL, worker, NULL);
    pthread_join(t1, NULL);
    pthread_join(t2, NULL);
    return 0;
}
`,
			Flags:          []string{"-O1", "-g", "-fsanitize=thread", "-pthread"},
			Env:            []string{"TSAN_OPTIONS=halt_on_error=1"},
			WantSubstr:     "ThreadSanitizer",
			RequireNonZero: true,
		},
	}

	for _, sp := range probes {
		srcFile := filepath.Join(tmpDir, sp.Gate+".c")
		binFile := filepath.Join(tmpDir, sp.Gate+".bin")
		_ = os.WriteFile(srcFile, []byte(sp.Code), 0644)

		defaultStd, _ := contract.StdFlag(nil)
		cargs := append(append([]string{defaultStd}, sp.Flags...), srcFile, "-o", binFile)
		cRes := runCmd(ctx, CompileTimeout, nil, tmpDir, "clang-20", cargs...)
		if cRes.ExitCode != 0 {
			rep.Status = diag.StatusFail
			rep.Gates = append(rep.Gates, diag.GateResult{
				Name: sp.Gate, Status: diag.StatusFail, DurationMs: cRes.Duration.Milliseconds(), Summary: "compile failed",
			})
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: sp.Gate, Tool: "clang-20", RuleID: "T-DOCTOR-SANITIZER-COMPILE",
				Severity: "error", Message: cRes.words(cRes.Stderr),
			})
			continue
		}

		rRes := runCmd(ctx, TestRunTimeout, sp.Env, tmpDir, binFile)
		combined := rRes.Stdout + "\n" + rRes.Stderr
		detected := strings.Contains(combined, sp.WantSubstr) && (!sp.RequireNonZero || rRes.ExitCode != 0)
		g := diag.GateResult{
			Name:       sp.Gate,
			DurationMs: cRes.Duration.Milliseconds() + rRes.Duration.Milliseconds(),
		}
		if detected {
			g = probed(g.Name, time.Now().Add(-cRes.Duration-rRes.Duration), fmt.Sprintf("%s runtime fault caught (exit %d)", sp.WantSubstr, rRes.ExitCode))
		} else {
			g.Status = diag.StatusFail
			rep.Status = diag.StatusFail
			g.Summary = fmt.Sprintf("expected %s detection, got exit %d", sp.WantSubstr, rRes.ExitCode)
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: sp.Gate, Tool: "clang-20", RuleID: "T-DOCTOR-SANITIZER-RUNTIME",
				Severity: "error", Message: rRes.words(combined),
			})
		}
		rep.Gates = append(rep.Gates, g)
	}

	// 4. Live FreeDOS QEMU 16-bit probe
	rep.Gates = append(rep.Gates, runDoctorDOS(ctx, tmpDir, &rep))

	// 5. Live LEON3 bare-metal QEMU probe (clean boot + unaligned trap)
	rep.Gates = append(rep.Gates, runDoctorLEON3(ctx, tmpDir, &rep))

	// 6. Live qemu-sparc user-mode probes: 32-bit, and 64-bit (CP 7.13e)
	rep.Gates = append(rep.Gates, runDoctorSPARCUser(ctx, tmpDir, &rep))
	rep.Gates = append(rep.Gates, runDoctorSPARC64User(ctx, tmpDir, &rep))

	// 7. Live CBMC probe (must detect t_assert failure)
	rep.Gates = append(rep.Gates, runDoctorCBMC(ctx, tmpDir, &rep))

	// 8. Live dogfooded tartarus-cscan + unified tartarus-core checks
	rep.Gates = append(rep.Gates, runDoctorCScan(ctx, tmpDir, &rep))
	rep.Gates = append(rep.Gates, runDoctorCore(ctx, tmpDir, &rep))

	// 8b. CP 7.12: the strict-C89 declaration probe of every posix lane.
	osGate, osDiags := runDoctorOSDecls(ctx)
	rep.Gates = append(rep.Gates, osGate)
	if osGate.Status != diag.StatusPass {
		rep.Diagnostics = append(rep.Diagnostics, osDiags...)
		rep.Status = diag.StatusFail
	}
	// 8c. CP 7.13: the OS-call thunks' system-call numbers.
	sysGate, sysDiags := runDoctorOSSyscalls(ctx)
	rep.Gates = append(rep.Gates, sysGate)
	if sysGate.Status != diag.StatusPass {
		rep.Diagnostics = append(rep.Diagnostics, sysDiags...)
		rep.Status = diag.StatusFail
	}

	// 8c2. CP 8.21: the real-kernel init's ABI numbers.
	kabiGate, kabiDiags := runDoctorKernelABI(ctx)
	rep.Gates = append(rep.Gates, kabiGate)
	if kabiGate.Status != diag.StatusPass {
		rep.Diagnostics = append(rep.Diagnostics, kabiDiags...)
		rep.Status = diag.StatusFail
	}

	// 8d. CP 7.13c: the sanitizer system-call hooks around the thunks.
	hookGate, hookDiags := runDoctorOSHooks(ctx)
	rep.Gates = append(rep.Gates, hookGate)
	if hookGate.Status != diag.StatusPass {
		rep.Diagnostics = append(rep.Diagnostics, hookDiags...)
		rep.Status = diag.StatusFail
	}

	// 8d2. CP 7.19: one page through the spill store on an anonymous
	// temporary file (the L4-spill lane's precondition).
	rep.Gates = append(rep.Gates, runDoctorSpill(ctx, tmpDir, &rep))

	// 8e. CP 7.13d: every real-kernel row boots its kernel and runs a
	// smoke program on it.
	for _, row := range lanes.KernelLanes() {
		rep.Gates = append(rep.Gates, runDoctorKernel(ctx, tmpDir, &rep, row))
	}

	// 9. Host MSVC SDK mount check
	rep.Gates = append(rep.Gates, runDoctorMSVC(ctx, tmpDir, &rep))

	diag.SortAndDedupe(&rep)
	return rep
}

// probed is the pass of a doctor's probe: its tool found the planted fault, or
// gave the answer that only the working tool gives (CP 9.13i).
func probed(name string, start time.Time, summary string) diag.GateResult {
	g, _ := Shown(diag.GateResult{Name: name, DurationMs: time.Since(start).Milliseconds(), Summary: summary}, []string{"probe"}, []string{"probe"}, "")
	return g
}

// toolBanner is what each tool says about itself: a version, or how to use it.
var toolBanner = regexp.MustCompile(`\d+\.\d+|\(GCC\) \d+|USAGE: tartarus-lint`)

func runDoctorDOS(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	const gateName = "doc-freedos-qemu"
	start := time.Now()
	baseImg, err := os.ReadFile(DefaultDOSImage)
	if err != nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: "qemu-system-i386", RuleID: "T-DOCTOR-DOS-IMG", Severity: "error", Message: err.Error(),
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds()}
	}
	// CP 8.21c: both DOS models, each in its own boot (the runtime's exit
	// stops QEMU), so the flat lane's port kit and timer are probed too.
	for _, model := range []doctorDOSModel{
		{name: "16-bit", lane: lanes.LaneDOS16, cc: "wcc", model: []string{"-ml"}, system: "dos", fault: "t_dos_fault16.c", faultZA: false},
		{name: "32-bit", lane: lanes.LaneDOS32, cc: "wcc386", system: "dos32a", fault: "t_dos_fault32.c", faultZA: true,
			link: []string{"option", "stub=/opt/watcom/binw/dos32a.exe"}},
	} {
		if res, ok := runDoctorDOSModel(ctx, filepath.Join(tmpDir, "dos"+model.lane[3:]), baseImg, model, gateName, rep); !ok {
			res.DurationMs = time.Since(start).Milliseconds()
			return res
		}
	}
	return probed(gateName, start, "16-bit and 32-bit Open Watcom + FreeDOS COM1 and timer ok")
}

// doctorDOSModel is one DOS memory model the FreeDOS probe builds.
type doctorDOSModel struct {
	name, lane, cc, system, fault string
	model, link                   []string
	faultZA                       bool // the fault file compiles with -za (no __interrupt)
}

// runDoctorDOSModel builds the probe with the lane runtime for one model,
// boots FreeDOS on it and checks the markers; ok is false with the failing
// result.
func runDoctorDOSModel(ctx context.Context, dosDir string, baseImg []byte, md doctorDOSModel, gateName string, rep *diag.Report) (diag.GateResult, bool) {
	_ = os.MkdirAll(dosDir, 0755)
	probeC := filepath.Join(dosDir, "probe.c")
	_ = os.WriteFile(probeC, []byte(`#include "tartarus.h"
#include "tartarus_cycles.h"
int main(void) {
    t_emit_u32("cycle_lo_1", t_cycles_lo());
    t_emit_u32("cycle_hi_1", t_cycles_hi());
    t_emit_u32("cycle_lo_2", t_cycles_lo());
    t_emit_u32("cycle_hi_2", t_cycles_hi());
    t_emit_u32("doc", 42UL);
    return 0;
}
`), 0644)
	inc := []string{"-i=/opt/watcom/h", "-i=" + laneIncludeDir(md.lane), "-i=" + includeDir()}
	rtFlags := append(append(slices.Clone(md.model), "-za", "-wx", "-zq", "-bt=dos"), inc...)
	faultFlags := append(slices.Clone(md.model), "-wx", "-zq", "-bt=dos")
	if md.faultZA {
		faultFlags = append(faultFlags, "-za")
	}
	faultFlags = append(faultFlags, inc...)
	exePath := filepath.Join(dosDir, "TEST.EXE")
	var msg strings.Builder
	failed := false
	var objs []string
	compile := func(obj string, flags []string, src string) {
		r := runCmd(ctx, CompileTimeout, nil, dosDir, md.cc, append(slices.Clone(flags), "-fo="+filepath.Join(dosDir, obj), src)...)
		msg.WriteString(r.Stdout + r.Stderr)
		failed = failed || r.ExitCode != 0
		objs = append(objs, filepath.Join(dosDir, obj))
	}
	compile("u.obj", append(slices.Clone(rtFlags), "-we", "-dmain=t_dos_user_main"), probeC)
	compile("rt.obj", rtFlags, filepath.Join(archDir(), "dos", "tartarus_dos_runtime.c"))
	// CP 2.4: the runtime installs a divide-fault handler from its own file.
	compile("flt.obj", faultFlags, filepath.Join(archDir(), "dos", md.fault))
	// CP 3.5: the shared assert printer, and the lane's t_rt_write and
	// t_rt_trap: the C port kit since CP 8.21c.
	compile("rtassert.obj", rtFlags, runtimeAssertSourcePath())
	compile("rtport.obj", dosPortKitFlags(rtFlags), dosPortKitSourcePath())
	// CP 6.10c: the registry's cycle sources (C only since CP 8.21c), with
	// the lane's device object (internal/devmap) for the BIOS tick word.
	_, cycC := splitAsmC(cycleSourcePaths(md.lane))
	for i, src := range cycC {
		compile(fmt.Sprintf("cycles%d.obj", i), dosCycleFlags(rtFlags, md.lane == lanes.LaneDOS32), src)
	}
	if devObj, err := writeDeviceObject(dosDir, md.lane); err != nil {
		msg.WriteString(err.Error())
		failed = true
	} else if devObj != "" {
		objs = append(objs, devObj)
	}
	if !failed {
		linkArgs := append([]string{"system", md.system, "option", "quiet"}, md.link...)
		linkArgs = append(linkArgs, "name", exePath)
		for _, o := range objs {
			linkArgs = append(linkArgs, "file", o)
		}
		r := runCmd(ctx, CompileTimeout, nil, dosDir, "wlink", linkArgs...)
		msg.WriteString(r.Stdout + r.Stderr)
		failed = r.ExitCode != 0
	}
	if failed {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: md.cc, RuleID: "T-DOCTOR-DOS-BUILD", Severity: "error",
			Message: md.name + ": " + strings.TrimSpace(msg.String()),
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, Summary: md.name + " compile failed"}, false
	}

	fdImg := filepath.Join(dosDir, "fd.img")
	_ = os.WriteFile(fdImg, baseImg, 0644)
	bat := filepath.Join(dosDir, "FDAUTO.BAT")
	_ = os.WriteFile(bat, []byte("@ECHO OFF\r\nA:\\TEST.EXE\r\nA:\\HALT.COM\r\n"), 0644)
	_ = runCmd(ctx, 10*time.Second, nil, dosDir, "mcopy", "-o", "-i", fdImg, exePath, "::/TEST.EXE")
	_ = runCmd(ctx, 10*time.Second, nil, dosDir, "mcopy", "-o", "-i", fdImg, bat, "::/FDAUTO.BAT")

	qres := runCmd(ctx, ArchTimeout, nil, dosDir, "qemu-system-i386",
		"-M", "pc", "-m", "32", "-display", "none", "-no-reboot",
		"-device", "isa-debug-exit,iobase=0xf4,iosize=0x04",
		"-serial", "stdio",
		"-drive", "file="+fdImg+",format=raw,if=floppy")
	serial := strings.ReplaceAll(qres.Stdout, "\r\n", "\n")
	if strings.Contains(serial, "T_DIFF:cycle_hi_2=0") && strings.Contains(serial, "T_DIFF:doc=42") && strings.Contains(serial, "T_DOS_EXIT:0") {
		return diag.GateResult{}, true
	}
	rep.Status = diag.StatusFail
	rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
		Gate: gateName, Tool: "qemu-system-i386", RuleID: "T-DOCTOR-DOS-RUN",
		Severity: "error", Message: md.name + ": " + strings.TrimSpace(serial+"\n"+qres.Stderr),
	})
	return diag.GateResult{Name: gateName, Status: diag.StatusFail, Summary: md.name + " FreeDOS boot/run failed"}, false
}

func runDoctorLEON3(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	const gateName = "doc-sparc-leon3"
	start := time.Now()
	ldir := filepath.Join(tmpDir, "leon3")
	_ = os.MkdirAll(ldir, 0755)

	crt0Obj := filepath.Join(ldir, "crt0.o")
	rAsm := runCmd(ctx, CompileTimeout, nil, ldir, "sparc64-linux-gnu-gcc",
		"-m32", "-mcpu=v8", "-fno-pie", "-c", filepath.Join(archDir(), "leon3", "crt0.S"), "-o", crt0Obj)
	if rAsm.ExitCode != 0 {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: "sparc64-linux-gnu-gcc", RuleID: "T-DOCTOR-LEON3-ASM", Severity: "error", Message: rAsm.Stderr,
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds()}
	}

	// CP 8.21c: doc_depth nests 20 calls (window overflow and underflow
	// traps both ways; the sum is 210 only if every spilled window comes
	// back intact), and doc_burn recurses until crt0's overflow handler
	// finds the stack limit (STACK_OVERFLOW). Both are probe code, not
	// Tier 0, so recursion is allowed here.
	helperC := filepath.Join(ldir, "u_helper.c")
	_ = os.WriteFile(helperC, []byte(`#include "tartarus.h"
t_u32 doc_read_u32(const void *p) {
    return *(const volatile t_u32 *)p;
}
t_u32 doc_depth(t_u32 n) {
    volatile t_u32 pad[8];
    pad[0] = n;
    if (n == 0U) {
        return 0U;
    }
    return doc_depth(n - 1U) + pad[0];
}
t_u32 doc_burn(t_u32 n) {
    volatile t_u32 pad[64];
    pad[0] = n;
    pad[63] = n + 1U;
    return doc_burn(n + 1U) + pad[0] + pad[63];
}
`), 0644)

	probeC := filepath.Join(ldir, "trap_probe.c")
	_ = os.WriteFile(probeC, []byte(`#include "tartarus.h"
#include "tartarus_cycles.h"
extern t_u32 doc_read_u32(const void *p);
extern t_u32 doc_depth(t_u32 n);
int main(void) {
    t_u8 buf[8];
    t_emit_u32("cycle_lo_1", t_cycles_lo());
    t_emit_u32("cycle_hi_1", t_cycles_hi());
    t_emit_u32("cycle_lo_2", t_cycles_lo());
    t_emit_u32("cycle_hi_2", t_cycles_hi());
    t_emit_u32("depth", doc_depth(20U));
    buf[1] = 1U;
    return (doc_read_u32((const void *)(buf + 1)) == 0U) ? 1 : 0;
}
`), 0644)
	stackC := filepath.Join(ldir, "stack_probe.c")
	_ = os.WriteFile(stackC, []byte(`#include "tartarus.h"
extern t_u32 doc_burn(t_u32 n);
int main(void) {
    t_emit_u32("burn", doc_burn(0U));
    return 0;
}
`), 0644)
	// CP 6.10c: crt0.S is the lane's only assembly; the runtime and cycle
	// counter are C.
	build := func(probe, elfPath string) cmdResult {
		leonArgs := []string{"-m32", "-mcpu=v8", cStdArgs(nil)[0], "-O2", fpContractOff, "-ffreestanding", "-fno-pie", "-no-pie", "-static", "-nostdlib",
			"-I" + laneIncludeDir(lanes.LaneLeon3Bare), "-I" + includeDir(), "-T", filepath.Join(archDir(), "leon3", "leon3.ld"), crt0Obj}
		leonArgs = append(leonArgs, cycleSourcePaths(lanes.LaneLeon3Bare)...)
		leonArgs = append(leonArgs, filepath.Join(archDir(), "leon3", "leon3_runtime.c"), runtimeAssertSourcePath(), helperC, probe, "-lgcc", "-o", elfPath)
		return runCmd(ctx, CompileTimeout, nil, ldir, "sparc64-linux-gnu-gcc", leonArgs...)
	}
	elfPath := filepath.Join(ldir, "trap_probe.elf")
	stackElf := filepath.Join(ldir, "stack_probe.elf")
	for _, b := range []struct{ src, elf string }{{probeC, elfPath}, {stackC, stackElf}} {
		if rComp := build(b.src, b.elf); rComp.ExitCode != 0 {
			rep.Status = diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: gateName, Tool: "sparc64-linux-gnu-gcc", RuleID: "T-DOCTOR-LEON3-BUILD", Severity: "error", Message: rComp.Stderr,
			})
			return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds()}
		}
	}

	run := func(elf string) cmdResult {
		return runCmd(ctx, ArchTimeout, nil, ldir, "qemu-system-sparc",
			"-M", "leon3_generic", "-m", "64M", "-nographic", "-no-reboot", "-kernel", elf)
	}
	qRes := run(elfPath)
	sRes := run(stackElf)
	if strings.Contains(qRes.Stdout, "T_DIFF:cycle_hi_2=0") && strings.Contains(qRes.Stdout, "T_DIFF:depth=210") &&
		strings.Contains(qRes.Stdout, "T_LEON3_TRAP:UNALIGNED_ACCESS") && strings.Contains(sRes.Stdout, "T_LEON3_TRAP:STACK_OVERFLOW") {
		return probed(gateName, start, "LEON3 trap table caught live UNALIGNED_ACCESS and STACK_OVERFLOW faults; register windows spill and fill")
	}
	rep.Status = diag.StatusFail
	rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
		Gate: gateName, Tool: "qemu-system-sparc", RuleID: "T-DOCTOR-LEON3-TRAP",
		Severity: "error", Message: strings.TrimSpace(qRes.Stdout + "\n" + qRes.Stderr + "\n" + sRes.Stdout + "\n" + sRes.Stderr),
	})
	return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "expected LEON3 traps"}
}

func runDoctorSPARCUser(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	return runDoctorSPARCUserOn(ctx, tmpDir, rep, sparcUser32, "doc-sparc-user", "sparcuser", 4,
		"T-DOCTOR-SPARC32-BUILD", "T-DOCTOR-SPARC32-RUN", "32-bit big-endian SPARC glibc runtime ok")
}

// runDoctorSPARC64User is doc-sparc64-user (CP 7.13e): the same live probe
// on the 64-bit SPARC lane, which must also be LP64.
func runDoctorSPARC64User(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	return runDoctorSPARCUserOn(ctx, tmpDir, rep, sparcUser64, "doc-sparc64-user", "sparc64user", 8,
		"T-DOCTOR-SPARC64-BUILD", "T-DOCTOR-SPARC64-RUN", "64-bit big-endian SPARC glibc runtime ok (LP64)")
}

// runDoctorSPARCUserOn builds a probe with the hosted SPARC target's
// compiler flags, lane headers and runtime assembly, runs it under the
// target's user-mode emulator and requires the first byte of 0x01020304 to
// be 1 (big-endian) and unsigned long to be longBytes bytes wide.
func runDoctorSPARCUserOn(ctx context.Context, tmpDir string, rep *diag.Report, t sparcUserTarget, gateName, sub string, longBytes int, buildRule, runRule, okSummary string) diag.GateResult {
	start := time.Now()
	udir := filepath.Join(tmpDir, sub)
	_ = os.MkdirAll(udir, 0755)
	cPath := filepath.Join(udir, "u.c")
	binPath := filepath.Join(udir, "u.bin")
	_ = os.WriteFile(cPath, []byte(`#include "tartarus.h"
int main(void) {
    t_u32 x = 0x01020304UL;
    t_u8 first = *((const t_u8 *)&x);
    t_emit_u32("msb", (t_u32)first);
    t_emit_u32("long_bytes", (t_u32)sizeof(unsigned long));
    return (first == 1U) ? 0 : 1;
}
`), 0644)

	args := append(slices.Clone(t.machine), cStdArgs(nil)[0], "-O2", fpContractOff, "-I"+laneIncludeDir(t.lane), "-I"+includeDir(),
		cPath, runtimeSourcePath(), runtimeAssertSourcePath(), runtimeAsmPath("linux", t.asmArch), "-o", binPath)
	rComp := runCmd(ctx, CompileTimeout, nil, udir, "sparc64-linux-gnu-gcc", args...)
	if rComp.ExitCode != 0 {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: "sparc64-linux-gnu-gcc", RuleID: buildRule, Severity: "error", Message: rComp.Stderr,
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds()}
	}
	rRun := runCmd(ctx, ArchTimeout, nil, udir, t.emulator, "-L", t.sysroot, binPath)
	if rRun.ExitCode == 0 && strings.Contains(rRun.Stdout, "T_DIFF:msb=1\n") &&
		strings.Contains(rRun.Stdout, fmt.Sprintf("T_DIFF:long_bytes=%d\n", longBytes)) {
		return probed(gateName, start, okSummary)
	}
	rep.Status = diag.StatusFail
	rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
		Gate: gateName, Tool: t.emulator, RuleID: runRule,
		Severity: "error", Message: rRun.words(rRun.Stdout + "\n" + rRun.Stderr),
	})
	return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds()}
}

func runDoctorCBMC(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	const gateName = "doc-cbmc"
	start := time.Now()
	cPath := filepath.Join(tmpDir, "cbmc_probe.c")
	_ = os.WriteFile(cPath, []byte(`#include "tartarus.h"
int main(void) {
    t_u32 x = t_nondet_u32();
    t_assert(x < 10U);
    return 0;
}
`), 0644)
	// CP 5.12: the probe sees the same private runtime copy as L5-cbmc.
	rtInputs, rtErr := cbmcRuntimeInputs(tmpDir)
	if rtErr != nil {
		rtInputs = []string{runtimeSourcePath()}
	}
	cbmcArgs := append([]string{}, cbmcStdArgs(nil)[0], "-I"+laneIncludeDir(lanes.LaneAnalysis), "-I"+includeDir(), cPath)
	res := runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", append(cbmcArgs, rtInputs...)...)
	combined := res.Stdout + "\n" + res.Stderr
	if res.ExitCode != 0 && strings.Contains(combined, "VERIFICATION FAILED") {
		return probed(gateName, start, "CBMC caught symbolic t_assert violation")
	}
	rep.Status = diag.StatusFail
	rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
		Gate: gateName, Tool: "cbmc", RuleID: "T-DOCTOR-CBMC", Severity: "error", Message: combined,
	})
	return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds()}
}

func runDoctorCScan(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	const gateName = "doc-tartarus-cscan"
	start := time.Now()
	probeC := filepath.Join(tmpDir, "cscan_probe.c")
	_ = os.WriteFile(probeC, []byte("#include <iconv.h>\nint wrap_fn(void) { return 0; }\n"), 0644)
	res := runCmd(ctx, 10*time.Second, nil, tmpDir, cscanBinPath(), probeC)
	if res.ExitCode == 0 && strings.Contains(res.Stdout, "\"triage\":\"foreign_quarantine\"") {
		return probed(gateName, start, "dogfooded C89 tartarus-cscan classifier active")
	}
	rep.Status = diag.StatusFail
	rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
		Gate: gateName, Tool: "tartarus-cscan", RuleID: "T-DOCTOR-CSCAN",
		Severity: "error", Message: res.words(res.Stdout + "\n" + res.Stderr),
	})
	return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds()}
}

func runDoctorMSVC(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	const gateName = "doc-msvc-sdk"
	start := time.Now()
	sdkDir := msvcSDKDir()
	crtInc := filepath.Join(sdkDir, "crt", "include")
	if _, err := os.Stat(crtInc); err != nil {
		return diag.GateResult{
			Name:       gateName,
			Status:     diag.StatusSkipped,
			DurationMs: time.Since(start).Milliseconds(),
			Summary:    "optional host MSVC SDK not mounted (run 'tartarus setup-msvc --accept-ms-eula')",
		}
	}
	cPath := filepath.Join(tmpDir, "msvc_probe.c")
	objPath := filepath.Join(tmpDir, "msvc_probe.obj")
	_ = os.WriteFile(cPath, []byte(`#include <stdio.h>
#include "tartarus.h"
int msvc_probe(t_u32 x) { return x > 0U ? 1 : 0; }
`), 0644)
	res := runCmd(ctx, CompileTimeout, nil, tmpDir, "clang-cl-20",
		"-m64", "/W4", "/WX", "/TC", "/nologo", "/c",
		"-D_CRT_SECURE_NO_WARNINGS",
		"/I"+laneIncludeDir(lanes.LaneWinLLP64ClangCL),
		"/I"+includeDir(),
		"/imsvc", crtInc,
		"/imsvc", filepath.Join(sdkDir, "sdk", "include", "ucrt"),
		"/imsvc", filepath.Join(sdkDir, "sdk", "include", "um"),
		"/imsvc", filepath.Join(sdkDir, "sdk", "include", "shared"),
		"/Fo"+objPath, "--", cPath)
	if _, err := pe.Open(objPath); res.ExitCode == 0 && err == nil {
		return probed(gateName, start, "clang-cl + host UCRT active")
	}
	rep.Status = diag.StatusFail
	rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
		Gate: gateName, Tool: "clang-cl", RuleID: "T-DOCTOR-MSVC",
		Severity: "error", Message: res.words(res.Stdout + "\n" + res.Stderr),
	})
	return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds()}
}

func runDoctorCore(ctx context.Context, tmpDir string, rep *diag.Report) diag.GateResult {
	const gateName = "doc-tartarus-core"
	start := time.Now()
	cdir := filepath.Join(tmpDir, "coreprobe")
	_ = os.MkdirAll(cdir, 0755)
	bin := coreBinPath()

	// 1. cscan
	probeC := filepath.Join(cdir, "cscan_probe.c")
	_ = os.WriteFile(probeC, []byte("#include <iconv.h>\nint wrap_fn(void) { return 0; }\n"), 0644)
	rScan := runCmd(ctx, 10*time.Second, nil, cdir, bin, "cscan", probeC)
	if rScan.ExitCode != 0 || !strings.Contains(rScan.Stdout, "\"triage\":\"foreign_quarantine\"") {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: "tartarus-core", RuleID: "T-DOCTOR-CORE",
			Severity: "error", Message: "cscan failed: " + strings.TrimSpace(rScan.Stdout+"\n"+rScan.Stderr),
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "cscan failed"}
	}

	// 2. sha256 ("abc" NIST vector)
	abcFile := filepath.Join(cdir, "abc.txt")
	_ = os.WriteFile(abcFile, []byte("abc"), 0644)
	rSha := runCmd(ctx, 10*time.Second, nil, cdir, bin, "sha256", abcFile)
	const wantABC = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if rSha.ExitCode != 0 || strings.TrimSpace(rSha.Stdout) != wantABC {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: "tartarus-core", RuleID: "T-DOCTOR-CORE",
			Severity: "error", Message: "sha256 mismatch: " + strings.TrimSpace(rSha.Stdout+"\n"+rSha.Stderr),
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "sha256 failed"}
	}

	// 3. diff (match + mismatch)
	refF := filepath.Join(cdir, "ref.txt")
	candOK := filepath.Join(cdir, "cand_ok.txt")
	candBad := filepath.Join(cdir, "cand_bad.txt")
	_ = os.WriteFile(refF, []byte("T_DIFF:x=1\n"), 0644)
	_ = os.WriteFile(candOK, []byte("T_DIFF:x=1\r\n"), 0644)
	_ = os.WriteFile(candBad, []byte("T_DIFF:x=2\n"), 0644)

	rDiffOK := runCmd(ctx, 10*time.Second, nil, cdir, bin, "diff", "0", refF, "0", candOK)
	rDiffBad := runCmd(ctx, 10*time.Second, nil, cdir, bin, "diff", "0", refF, "0", candBad)
	if rDiffOK.ExitCode != 0 || !strings.Contains(rDiffOK.Stdout, "\"match\":true") ||
		rDiffBad.ExitCode != 1 || !strings.Contains(rDiffBad.Stdout, "\"kind\":\"mismatch\"") {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: "tartarus-core", RuleID: "T-DOCTOR-CORE",
			Severity: "error", Message: fmt.Sprintf("diff probe failed: ok=%s bad=%s", rDiffOK.Stdout, rDiffBad.Stdout),
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "diff failed"}
	}

	// 4. lock-verify (valid + tampered)
	m := &contract.Manifest{
		SchemaVersion:      1,
		TartarusVersion:    version.Number,
		Name:               "doc_probe",
		Mode:               "greenfield",
		Triage:             "tartarus_core",
		Purpose:            "doctor lock-verify probe",
		Env:                "freestanding",
		Concurrency:        "pure",
		Memory:             "no_alloc",
		Header:             "p.h",
		Sources:            []string{"p.c"},
		Tests:              []string{"test_p.c"},
		UnverifiedBoundary: "none",
		MaxRetries:         10,
		MaxAmendments:      3,
	}
	_ = os.WriteFile(filepath.Join(cdir, "p.h"), []byte("/* hdr */\n"), 0644)
	_ = os.WriteFile(filepath.Join(cdir, "p.c"), []byte("/* src */\n"), 0644)
	_ = os.WriteFile(filepath.Join(cdir, "test_p.c"), []byte("int main(void){return 0;}\n"), 0644)
	lf, lerr := contract.ComputeLock(cdir, m)
	if lerr != nil || contract.WriteLock(cdir, lf) != nil {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: "tartarus-core", RuleID: "T-DOCTOR-CORE",
			Severity: "error", Message: fmt.Sprintf("build lock probe: %v", lerr),
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "lock build failed"}
	}
	lockPath := filepath.Join(cdir, contract.LockFilename)
	rLockOK := runCmd(ctx, 10*time.Second, nil, cdir, bin, "lock-verify", lockPath)

	lf.LockDigest = strings.Repeat("0", 64)
	_ = contract.WriteLock(cdir, lf)
	rLockBad := runCmd(ctx, 10*time.Second, nil, cdir, bin, "lock-verify", lockPath)

	if rLockOK.ExitCode != 0 || !strings.Contains(rLockOK.Stdout, "\"valid\":true") ||
		rLockBad.ExitCode != 1 || !strings.Contains(rLockBad.Stdout, "\"kind\":\"digest\"") {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: "tartarus-core", RuleID: "T-DOCTOR-CORE",
			Severity: "error", Message: fmt.Sprintf("lock-verify probe failed: ok=%s bad=%s", rLockOK.Stdout, rLockBad.Stdout),
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: "lock-verify failed"}
	}

	return probed(gateName, start, "unified C89 tartarus-core (cscan/diff/lock-verify/sha256) active")
}

// kernelSmokeExit is the status the doctor's smoke program ends with: a
// value no failing path of the boot produces by accident.
const kernelSmokeExit = 42

// runDoctorKernel is doc-kernel-<row> (CP 7.13d): it links a smoke program
// statically with the row's compiler and the hosted runtime, boots the
// row's kernel exactly as L3-kernel does and requires the init's exit
// marker and the program's T_DIFF line. It proves the kernel image, the
// emulator, the row's static C library and the init work together.
func runDoctorKernel(ctx context.Context, tmpDir string, rep *diag.Report, row lanes.Lane) diag.GateResult {
	gateName := "doc-kernel-" + row.Name
	start := time.Now()
	fail := func(summary, tool, msg string) diag.GateResult {
		rep.Status = diag.StatusFail
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gateName, Tool: tool, RuleID: "T-DOCTOR-KERNEL", Severity: "error", Message: msg,
		})
		return diag.GateResult{Name: gateName, Status: diag.StatusFail, DurationMs: time.Since(start).Milliseconds(), Summary: summary}
	}
	kdir := filepath.Join(tmpDir, "kernel-"+row.Name)
	if err := os.MkdirAll(kdir, 0o755); err != nil {
		return fail("setup failed", "tartarus-runner", err.Error())
	}
	smokeC := filepath.Join(kdir, "smoke.c")
	if err := os.WriteFile(smokeC, []byte(fmt.Sprintf(`#include "tartarus.h"
int main(void) {
    volatile double half = %d.0 / 4.0;
    double whole = half * 4.0;
    t_emit_u32("kernel_smoke", (t_u32)whole);
    return (whole == %d.0) ? %d : 1;
}
`, kernelSmokeExit, kernelSmokeExit, kernelSmokeExit)), 0o644); err != nil {
		return fail("setup failed", "tartarus-runner", err.Error())
	}
	bin := filepath.Join(kdir, "smoke")
	args := kernelCFlags(row)
	args = append(args, "-I"+laneIncludeDir(row.Name), "-I"+includeDir(), smokeC,
		runtimeSourcePath(), runtimeAssertSourcePath(), runtimeAsmPath("linux", row.AsmArch), "-o", bin)
	if res := runCmd(ctx, CompileTimeout, nil, kdir, row.Toolchain, args...); res.ExitCode != 0 {
		return fail("smoke program did not build", row.Toolchain, strings.TrimSpace(res.Stderr))
	}
	guest := kernelGuestDir + "/smoke"
	run := bootKernel(ctx, row, kdir, []kernelProgram{{guest: guest, bin: bin}})
	if run.setup != nil {
		return fail("boot setup failed", run.setup.Tool, run.setup.Message)
	}
	results, booted := parseKernelOutput(run.output, run.token, []string{guest})
	want := fmt.Sprintf("T_DIFF:kernel_smoke=%d", kernelSmokeExit)
	if !booted || len(results) != 1 || results[0].failed || results[0].signal != 0 || results[0].exit != kernelSmokeExit ||
		!slices.Contains(ExtractDiffLines(results[0].output), want) {
		return fail("kernel boot or smoke program failed", row.Emulator, fmt.Sprintf(
			"expected T_KERNEL_EXIT:%s:%d and %s on the output port within %s (timed out: %t, %s exited %d).%s",
			guest, kernelSmokeExit, want, kernelBootBudget(row), run.timedOut, row.Emulator, run.qemu.ExitCode, kernelPortsTail(row, run)))
	}
	// The booted kernel names itself (uname in init's boot marker): it must
	// be the release the registry pins, so a stale or foreign image fails.
	banner, _ := kernelBootBanner(run.output, run.token)
	if banner.release != row.Kernel.Release {
		return fail("wrong kernel release", row.Emulator, fmt.Sprintf(
			"the booted kernel reports release %q (%s); the %s row pins %q (image %s)",
			banner.release, banner.machine, row.Name, row.Kernel.Release, filepath.Join(kernelDir(), row.Kernel.Image)))
	}
	return probed(gateName, start, fmt.Sprintf("%s booted on %s %s and ran a static program (exit %d) in %.1f s",
		banner, row.Emulator, strings.Join(row.Kernel.Machine, " "), kernelSmokeExit, run.duration.Seconds()))
}
