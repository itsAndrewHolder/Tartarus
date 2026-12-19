package gates

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// CP 7.13d: gate L3-kernel runs a slice's test programs on real Linux
// kernels, one row of the lane registry per kernel ABI per CPU family (risk
// review Q2: a new family is a registry row with a kernel record, never
// gate code; an OS function is a syscalls.tbl row and adds no gate). The
// kernels are built from one pinned kernel.org release into the image
// (docker/build-kernels.sh); QEMU's system emulation boots them with no
// KVM and no network. Per row and slice: every selected test program is
// linked statically with the row's compiler, the guest init
// (arch/kernel/t_kernel_init.c) and the programs go into a newc initramfs
// written here, and one boot runs them all. Init is process 1 and runs each
// program as a child; it reports on the row's output port: a second serial
// port where the machine has one, so kernel messages (first port) never mix
// with a program's output, else the console of a kernel booted silent.

const (
	kernelGate = "L3-kernel"
	// DefaultKernelDir is where the image keeps the kernel images.
	DefaultKernelDir = lanes.KernelDir
	// kernelGuestDir is where the initramfs holds the programs.
	kernelGuestDir = "/t"
	// kernelRunSignalExit is the exit status a trace records for a program
	// a signal killed: Go's convention for a signalled child, the value the
	// other lanes' traces hold for the same end.
	kernelRunSignalExit = -1
)

// kernelDir is the directory of the kernel images (TARTARUS_KERNEL_DIR
// overrides the image's).
func kernelDir() string {
	if v := os.Getenv("TARTARUS_KERNEL_DIR"); v != "" {
		return v
	}
	return DefaultKernelDir
}

// kernelInitSource is the guest init, harness code under the arch directory.
func kernelInitSource() string {
	return filepath.Join(archDir(), "kernel", "t_kernel_init.c")
}

// kernelSysStub is the init's one system-call stub for the row's CPU
// (CP 8.21): the init calls the kernel through it, with no C library or OS
// header, by the numbers of the lane's t_kernel_abi.h. Since CP 8.21b it is
// the CPU's one generated Linux file, whose t_kernel_sys_* labels sit at
// the generic system-call entry.
func kernelSysStub(row lanes.Lane) string {
	return runtimeAsmPath("linux", row.AsmArch)
}

// kernelBootBudget bounds one boot of the row, the programs included.
func kernelBootBudget(row lanes.Lane) time.Duration {
	return time.Duration(row.Kernel.BootBudgetS) * time.Second
}

// kernelCFlags are the C flags of a row's static programs, before include
// paths: the row's ABI flags, then strict C89 as on every lane gate.
func kernelCFlags(row lanes.Lane) []string {
	args := append([]string{}, row.Kernel.CFlags...)
	return append(args, "-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-O2", fpContractOff, "-static")
}

// linksPosixOSCode reports whether a build of m for the lane with facts l
// links OS-calling code: a selected source, test or tree source of the
// slice, or a selected source or tree source of a dependency, whose
// source_when names os_backend posix (risk review Q8). A pure-computation
// slice links none and stays on the user-mode lanes.
func linksPosixOSCode(m *contract.Manifest, l lanes.Lane) bool {
	posix := func(mf *contract.Manifest, files []string) bool {
		for _, s := range files {
			if when, ok := mf.SourceCondition(s); ok && when["os_backend"] == lanes.OSPosix && mf.SourceOnLaneFacts(s, l) {
				return true
			}
		}
		return false
	}
	if posix(m, m.AllSources()) || posix(m, m.Tests) || posix(m, m.TreeSources) {
		return true
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil && (posix(d.Manifest, d.Manifest.AllSources()) || posix(d.Manifest, d.Manifest.TreeSources)) {
			return true
		}
	}
	return false
}

// kernelNoOSReason is the skip summary of a slice that links no OS code.
const kernelNoOSReason = "skipped (no OS-calling code: no selected source or test has a source_when with os_backend posix; " +
	"the real-kernel lanes run only slices that call the OS)"

// RunLayer3Kernel runs L3-kernel: every real-kernel row whose build of the
// slice links OS-calling code boots once and runs the slice's selected test
// programs. The gate is one result; each row's traces join L4-diff-exec
// under the row's trace arch.
func RunLayer3Kernel(ctx context.Context, sliceDir string, m *contract.Manifest) (gateOutput, []TraceResult) {
	if m.Triage == "foreign_quarantine" {
		return gateOutput{Gate: diag.GateResult{Name: kernelGate, Status: diag.StatusSkipped, Summary: "skipped (foreign_quarantine thin shell)"}}, nil
	}
	var rows []lanes.Lane
	for _, row := range lanes.KernelLanes() {
		if linksPosixOSCode(m, selectionLane(row.Name)) {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return gateOutput{Gate: diag.GateResult{Name: kernelGate, Status: diag.StatusSkipped, Summary: kernelNoOSReason}}, nil
	}
	outs := make([]gateOutput, len(rows))
	var traces []TraceResult
	for i, row := range rows {
		var tr []TraceResult
		outs[i], tr = runKernelRow(ctx, sliceDir, m, row)
		traces = append(traces, tr...)
	}
	return mergeKernelRows(rows, outs), traces
}

// mergeKernelRows folds the rows' results into the gate's: it fails if any
// row failed, is skipped only if every row was skipped, and passes
// otherwise. Each row's summary and diagnostics carry the row's name.
func mergeKernelRows(rows []lanes.Lane, outs []gateOutput) gateOutput {
	merged := gateOutput{Gate: diag.GateResult{Name: kernelGate}}
	var failed, passed, skipped []string
	for i, o := range outs {
		name := rows[i].Name
		merged.Gate.DurationMs += o.Gate.DurationMs
		for _, d := range o.Diags {
			d.Message = "[" + name + "] " + d.Message
			merged.Diags = append(merged.Diags, d)
		}
		line := name + ": " + o.Gate.Summary
		switch o.Gate.Status {
		case diag.StatusFail:
			if merged.RunClass == "" {
				merged.RunClass = o.RunClass
			}
			failed = append(failed, line)
		case diag.StatusSkipped:
			skipped = append(skipped, line)
		default:
			passed = append(passed, line)
		}
	}
	switch {
	case len(failed) > 0:
		merged.Gate.Status = diag.StatusFail
		merged.Gate.Summary = strings.Join(append(append(failed, passed...), skipped...), "; ")
	case len(passed) == 0:
		merged.Gate.Status = diag.StatusSkipped
		merged.Gate.Summary = strings.Join(skipped, "; ")
	default:
		merged.Gate.Status = diag.StatusPass
		merged.Gate.Summary = strings.Join(append(passed, skipped...), "; ")
	}
	return merged
}

// kernelProgram is one static program of a boot: its path in the guest
// and the binary on the host side.
type kernelProgram struct {
	guest string
	bin   string
}

// kernelGuestNames gives each test program its path in the guest:
// /t/<test file name without .c>, numbered when two programs would share
// a name. Init is started with these paths and prints them in its markers.
func kernelGuestNames(progs []testProgram) []string {
	out := make([]string, len(progs))
	used := map[string]bool{}
	for i, p := range progs {
		stem := "test"
		if f := testFileName(p); f != "" {
			stem = strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		}
		stem = kernelNameUnsafe.ReplaceAllString(stem, "_")
		for base, n := stem, i+1; used[stem]; n++ {
			stem = fmt.Sprintf("%s-%d", base, n)
		}
		used[stem] = true
		out[i] = kernelGuestDir + "/" + stem
	}
	return out
}

// kernelNameUnsafe matches what a guest program name may not hold: the name
// travels on the kernel command line (spaces split it, "=" makes a word an
// environment setting) and inside the init's colon-separated markers.
var kernelNameUnsafe = regexp.MustCompile(`[^A-Za-z0-9_.+-]`)

// runKernelRow builds the slice's test programs for row, boots the row's
// kernel once and judges every program.
func runKernelRow(ctx context.Context, sliceDir string, m *contract.Manifest, row lanes.Lane) (gateOutput, []TraceResult) {
	arch := row.Kernel.TraceArch
	if hasAsm(m) && len(laneAsmPaths(sliceDir, m, row.Name)) == 0 {
		o, tr := asmSkip(kernelGate, row.AsmArch, arch)
		return o, []TraceResult{tr}
	}
	progs := testPrograms(sliceDir, m, row.Name)
	// A row that fails as a whole leaves one trace per program that did not
	// run, each under its program's name, as the per-program lanes do.
	fail := func(ms int64, summary string, ds ...diag.Diagnostic) (gateOutput, []TraceResult) {
		out := gateOutput{Gate: diag.GateResult{Name: kernelGate, Status: diag.StatusFail, DurationMs: ms, Summary: summary}, Diags: ds}
		if len(ds) > 0 {
			out.RunClass = ds[0].FaultClass
		}
		var traces []TraceResult
		for _, p := range progs {
			traces = append(traces, labelTraces(p, TraceResult{Gate: kernelGate, Arch: arch})...)
		}
		return out, traces
	}
	if len(progs) == 0 {
		return mergeProgramOutputs(kernelGate, progs, nil), []TraceResult{{Gate: kernelGate, Arch: arch, Skipped: true}}
	}
	tmpDir, err := mkdirTempFixed("tartarus-l3-kernel")
	if err != nil {
		return fail(0, err.Error(), diag.Diagnostic{
			Gate: kernelGate, Tool: "tartarus-runner", RuleID: "T-L3-SETUP", Severity: "error", Message: err.Error(),
		})
	}
	defer os.RemoveAll(tmpDir)

	start := time.Now()
	asmObjs, asmDiag := assembleKernelRow(ctx, sliceDir, tmpDir, m, row)
	if asmDiag != nil {
		return fail(time.Since(start).Milliseconds(), "assembly failed", *asmDiag)
	}
	guests := kernelGuestNames(progs)
	boot := make([]kernelProgram, len(progs))
	for i, p := range progs {
		bin := filepath.Join(tmpDir, "prog"+progSuffix(i))
		if ds := buildKernelProgram(ctx, sliceDir, m, row, p, asmObjs, bin); ds != nil {
			for k := range ds {
				ds[k].Message = kernelProgPrefix(progs, i) + ds[k].Message
			}
			return fail(time.Since(start).Milliseconds(), "compile failed", ds...)
		}
		boot[i] = kernelProgram{guest: guests[i], bin: bin}
	}
	buildMs := time.Since(start).Milliseconds()

	run := bootKernel(ctx, row, tmpDir, boot)
	totalMs := buildMs + run.duration.Milliseconds()
	if run.setup != nil {
		return fail(totalMs, "boot setup failed", *run.setup)
	}
	results, booted := parseKernelOutput(run.output, run.token, guests)
	if !booted || len(results) < len(progs) {
		return fail(totalMs, kernelIncompleteSummary(run, booted, len(results), len(progs)),
			kernelIncompleteDiagnostic(row, run, booted, results, progs, guests))
	}

	outs := make([]gateOutput, len(progs))
	traces := make([]TraceResult, 0, len(progs))
	for i, p := range progs {
		var tr TraceResult
		outs[i], tr = judgeKernelProgram(m, row, p, results[i])
		traces = append(traces, labelTraces(p, tr)...)
	}
	merged := mergeProgramOutputs(kernelGate, progs, outs)
	merged.Gate.DurationMs = totalMs
	if merged.Gate.Status == diag.StatusPass {
		banner, _ := kernelBootBanner(run.output, run.token)
		merged.Gate.Summary = fmt.Sprintf("%s on %s %s, %d test program(s), boot and run %.1f s",
			banner, row.Emulator, strings.Join(row.Kernel.Machine, " "), len(progs), run.duration.Seconds())
	}
	return merged, traces
}

// kernelProgPrefix names program i in a build diagnostic when the slice has
// more than one test program.
func kernelProgPrefix(progs []testProgram, i int) string {
	if len(progs) < 2 && progs[i].label == "" {
		return ""
	}
	return "[" + progName(progs[i], i) + "] "
}

// assembleKernelRow assembles the isolated assembly the row links (slice
// and dependency sources of the row's asm_arch, the selected OS-call
// thunks) with the row's compiler and ABI flags.
func assembleKernelRow(ctx context.Context, sliceDir, tmpDir string, m *contract.Manifest, row lanes.Lane) ([]string, *diag.Diagnostic) {
	var objs []string
	// CP 8.21b: the row's per-CPU Linux file is assembled here too, with
	// -fno-pie (the 32-bit SPARC file addresses its flag table and environ
	// absolutely; as a C-driver input the assembler would turn those into
	// GOT offsets), once, ahead of the slice's own assembly.
	cpuFile := runtimeAsmPath("linux", row.AsmArch)
	for i, src := range append([]string{cpuFile}, withoutPath(laneAsmPaths(sliceDir, m, row.Name), cpuFile)...) {
		obj := filepath.Join(tmpDir, fmt.Sprintf("asm%d.o", i))
		args := append(append([]string{}, row.Kernel.CFlags...), "-fno-pie", "-c", src, "-o", obj)
		if res := runCmd(ctx, CompileTimeout, nil, sliceDir, row.Toolchain, args...); res.ExitCode != 0 {
			return nil, &diag.Diagnostic{
				Gate: kernelGate, Tool: row.Toolchain, RuleID: "T-L3-KERNEL-ASM",
				Severity: "error", File: filepath.Base(src), Message: strings.TrimSpace(res.Stderr),
			}
		}
		objs = append(objs, obj)
	}
	return objs, nil
}

// kernelRuntimeInputs are the hosted runtime's C sources for a row: the
// shared runtime and assert printer and, for a concurrent slice, the row's
// sync backend. The row's Linux assembly comes assembled from
// assembleKernelRow (CP 8.21b).
func kernelRuntimeInputs(m *contract.Manifest, row lanes.Lane) []string {
	inputs := []string{runtimeSourcePath(), runtimeAssertSourcePath()}
	return append(inputs, syncBackendInputs(m, row.Name)...)
}

// buildKernelProgram links one test program statically for row. nil means
// the binary is at bin; otherwise the compiler's diagnostics.
func buildKernelProgram(ctx context.Context, sliceDir string, m *contract.Manifest, row lanes.Lane, prog testProgram, asmObjs []string, bin string) []diag.Diagnostic {
	srcs := sliceSourcePaths(sliceDir, m, row.Name)
	deps := depSourcePaths(m, row.Name)
	args := kernelCFlags(row)
	args = append(args, cIncludeRuntimeArgs(sliceDir, m, row.Name)...)
	args = append(args, srcs...)
	args = append(args, prog.tests...)
	args = append(args, deps...)
	args = append(args, rtMathSourcePath(m)...)
	args = append(args, asmObjs...)
	args = append(args, kernelRuntimeInputs(m, row)...)
	args = append(args, f64RuntimeFor(srcs, prog.tests, deps)...)
	args = append(args, gcSections, "-o", bin)
	res := runCmd(ctx, CompileTimeout, nil, sliceDir, row.Toolchain, args...)
	if res.ExitCode == 0 {
		return nil
	}
	ds := diag.ParseCompilerDiagnostics(kernelGate, row.Toolchain, res.Stderr)
	if len(ds) == 0 {
		ds = []diag.Diagnostic{{
			Gate: kernelGate, Tool: row.Toolchain, RuleID: "T-L3-KERNEL-COMPILE",
			Severity: "error", Message: strings.TrimSpace(res.Stderr),
		}}
	}
	return ds
}

// kernelRun is what one boot left behind.
type kernelRun struct {
	// setup is set when the boot could not be prepared or started (init
	// build, initramfs, a missing kernel image); nothing ran then.
	setup    *diag.Diagnostic
	timedOut bool
	duration time.Duration
	// token is the boot's marker token (kernelToken).
	token string
	// output is the row's output port (markers and program output),
	// console the first serial port (kernel messages; the same text on a
	// shared console); both with "\n" line ends.
	output  string
	console string
	qemu    cmdResult
	// guest is what watchKernelBoot read from a boot near the end of its
	// budget ("" for one that ended before that).
	guest string
}

// kernelSerialMinor returns the minor number of a serial device node
// "ttyS<n>" (major 4, minor 64+n on Linux).
func kernelSerialMinor(dev string) (uint32, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(dev, "ttyS"), 10, 8)
	if err != nil || !strings.HasPrefix(dev, "ttyS") || n > 191 {
		return 0, fmt.Errorf("kernel output device %q is not ttyS<n>", dev)
	}
	return 64 + uint32(n), nil
}

// kernelSharedConsole reports whether the row's output shares the console
// port: the kernel is then booted silent and init keeps writing to the
// console the kernel opened for it.
func kernelSharedConsole(row lanes.Lane) bool {
	return row.Kernel.Output == row.Kernel.Console
}

// kernelInitramfs is the newc archive of one boot: the init, the device
// nodes (the kernel opens /dev/console for process 1; /dev/null is what a
// hosted program may open, core/t_os's tests among them; /dev/t_out is the
// second serial port, absent on a shared console), the programs and an
// empty /tmp to run in.
func kernelInitramfs(row lanes.Lane, initBin []byte, progs []kernelProgram) ([]byte, error) {
	return kernelInitramfsWith(row, initBin, progs, os.ReadFile)
}

// kernelInitramfsKey is the exec-cache identity of a boot's initramfs (CP
// 8.21e): the same archive with the init and each program replaced by the
// digest of its loaded image, so a rebuild that leaves every loaded image
// equal keys equal.
func kernelInitramfsKey(row lanes.Lane, initBin []byte, progs []kernelProgram) (string, error) {
	archive, err := kernelInitramfsWith(row, []byte(ImageDigest(maskTempDirs(initBin))), progs, func(path string) ([]byte, error) {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return []byte(ImageDigest(maskTempDirs(raw))), nil
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(archive)
	return hex.EncodeToString(sum[:]), nil
}

func kernelInitramfsWith(row lanes.Lane, initBin []byte, progs []kernelProgram, read func(string) ([]byte, error)) ([]byte, error) {
	entries := []cpioEntry{
		{Name: "dev", Mode: cpioDir | 0o755},
		{Name: "dev/console", Mode: cpioChar | 0o600, Major: 5, Minor: 1},
		{Name: "dev/null", Mode: cpioChar | 0o666, Major: 1, Minor: 3},
	}
	if !kernelSharedConsole(row) {
		minor, err := kernelSerialMinor(row.Kernel.Output)
		if err != nil {
			return nil, err
		}
		entries = append(entries, cpioEntry{Name: "dev/t_out", Mode: cpioChar | 0o600, Major: 4, Minor: minor})
	}
	entries = append(entries,
		cpioEntry{Name: "tmp", Mode: cpioDir | 0o777},
		cpioEntry{Name: "init", Mode: cpioFile | 0o755, Data: initBin},
		cpioEntry{Name: strings.TrimPrefix(kernelGuestDir, "/"), Mode: cpioDir | 0o755},
	)
	for _, p := range progs {
		data, err := read(p.bin)
		if err != nil {
			return nil, err
		}
		entries = append(entries, cpioEntry{Name: strings.TrimPrefix(p.guest, "/"), Mode: cpioFile | 0o755, Data: data})
	}
	var buf bytes.Buffer
	if err := writeCpioNewc(&buf, entries); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// kernelQEMUArgs are the emulator arguments of one boot: the row's machine,
// no display, monitor, network or reboot, software emulation only, each
// serial port as a file, and the kernel command line. On a shared console
// there is one port and the kernel boots silent (quiet loglevel=0: only a
// panic still prints). Everything after "--" on that line reaches init as
// its arguments: the boot's token, then the programs to run.
func kernelQEMUArgs(row lanes.Lane, kernel, initrd, consoleLog, outputLog, token string, progs []kernelProgram) []string {
	cmdline := "console=" + row.Kernel.Console + " rdinit=/init panic=-1"
	if kernelSharedConsole(row) {
		cmdline += " quiet loglevel=0"
	}
	cmdline += " -- " + token
	for _, p := range progs {
		cmdline += " " + p.guest
	}
	args := append([]string{}, row.Kernel.Machine...)
	args = append(args,
		"-accel", "tcg", "-display", "none", "-monitor", "none", "-nic", "none", "-no-reboot",
		"-qmp", "unix:"+kernelControlSocket+",server=on,wait=off", "-serial", "file:"+consoleLog)
	if !kernelSharedConsole(row) {
		args = append(args, "-serial", "file:"+outputLog)
	}
	return append(args, "-kernel", kernel, "-initrd", initrd, "-append", cmdline)
}

// kernelControlSocket is the emulator's control socket, in the boot's own
// directory (the emulator runs there; a Unix socket's path must be short).
const kernelControlSocket = "qmp.sock"

// watchKernelBoot (CP 8.24) keeps the evidence of a boot that hangs: one
// sparc64-kernel boot stood still before init for its whole minute, with
// nothing on its console to say where. Shortly before budget ends it reads
// the guest's registers from a still running emulator. It changes no
// verdict: the text is only part of a timed-out boot's diagnostic. The
// returned stop ends the watch and returns the text.
func watchKernelBoot(ctx context.Context, socket string, budget time.Duration) (stop func() string) {
	ctx, cancel := context.WithCancel(ctx)
	text := make(chan string, 1)
	go func() {
		select {
		case <-ctx.Done():
			text <- ""
		case <-time.After(budget - min(8*time.Second, budget/2)):
			text <- kernelGuestState(ctx, socket)
		}
	}()
	return func() string {
		cancel()
		return <-text
	}
}

// kernelGuestState reads the guest's registers three times, a second apart,
// over the emulator's control socket: the first reading whole, then only the
// lines that changed, so a guest that stands still tells from one that loops.
// What went wrong, if anything, is part of the text.
func kernelGuestState(ctx context.Context, socket string) string {
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", socket)
	if err != nil {
		return "no registers: " + err.Error()
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
	replies := json.NewDecoder(conn)
	ask := func(command string) (string, error) {
		if _, err := conn.Write([]byte(command + "\n")); err != nil {
			return "", err
		}
		for {
			var m struct {
				Return any `json:"return"`
				Error  any `json:"error"`
			}
			if err := replies.Decode(&m); err != nil {
				return "", err
			}
			if m.Error != nil {
				return "", fmt.Errorf("the emulator refused: %v", m.Error)
			}
			if m.Return != nil { // else its greeting, or an event
				s, _ := m.Return.(string)
				return strings.ReplaceAll(s, "\r\n", "\n"), nil
			}
		}
	}
	if _, err := ask(`{"execute":"qmp_capabilities"}`); err != nil {
		return "no registers: " + err.Error()
	}
	var out strings.Builder
	var last []string
	for i := 0; i < 3; i++ {
		if i > 0 {
			time.Sleep(time.Second)
		}
		s, err := ask(`{"execute":"human-monitor-command","arguments":{"command-line":"info registers"}}`)
		if err != nil {
			fmt.Fprintf(&out, "reading %d: %v\n", i+1, err)
			break
		}
		lines := strings.Split(strings.TrimSpace(s), "\n")
		fmt.Fprintf(&out, "reading %d:", i+1)
		changed := 0
		for k, l := range lines {
			if k >= len(last) || last[k] != l {
				out.WriteString("\n" + l)
				changed++
			}
		}
		if changed == 0 {
			out.WriteString(" unchanged")
		}
		out.WriteString("\n")
		last = lines
	}
	return strings.TrimSpace(out.String())
}

// kernelToken draws the token of one boot: init ends every marker with it
// and no program is told it, so nothing a program prints (a marker of its
// own, by accident or not) can stand for init's word on how it ended.
func kernelToken() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// kernelSetupFault is a boot that could not be attempted: a fault of the
// image or the harness, never of the slice.
func kernelSetupFault(rule, tool, msg string) kernelRun {
	d := withFaultClass(diag.Diagnostic{Gate: kernelGate, Tool: tool, RuleID: rule, Severity: "error", Message: msg}, diag.FaultInfrastructure)
	return kernelRun{setup: &d}
}

// bootKernel builds the init for row and boots the row's kernel once with
// progs, within the row's boot budget.
func bootKernel(ctx context.Context, row lanes.Lane, tmpDir string, progs []kernelProgram) kernelRun {
	kernel := filepath.Join(kernelDir(), row.Kernel.Image)
	if _, err := os.Stat(kernel); err != nil {
		return kernelSetupFault("T-L3-KERNEL-BOOT", row.Emulator, fmt.Sprintf("kernel image %s is missing: %v", kernel, err))
	}
	initBin := filepath.Join(tmpDir, "init")
	// CP 8.13: the init declares its words with the lane's generated types
	// (tartarus_sys.h), so it sees the lane's include directory first; CP
	// 8.21: from there it also takes the lane's t_kernel_abi.h, and it links
	// the row's system-call stub.
	initArgs := append(kernelCFlags(row), "-I"+laneIncludeDir(row.Name), "-I"+includeDir(),
		kernelInitSource(), kernelSysStub(row), "-o", initBin)
	if res := runCmd(ctx, CompileTimeout, nil, tmpDir, row.Toolchain, initArgs...); res.ExitCode != 0 {
		return kernelSetupFault("T-L3-KERNEL-COMPILE", row.Toolchain, "the guest init did not build: "+strings.TrimSpace(res.Stderr))
	}
	initData, err := os.ReadFile(initBin)
	if err != nil {
		return kernelSetupFault("T-L3-SETUP", "tartarus-runner", err.Error())
	}
	return bootKernelWith(ctx, row, tmpDir, kernel, initData, progs)
}

// bootKernelWith writes the initramfs around a built init and runs the
// emulator once: the part of a boot that needs no compiler.
func bootKernelWith(ctx context.Context, row lanes.Lane, tmpDir, kernel string, initData []byte, progs []kernelProgram) kernelRun {
	setup := kernelSetupFault
	token, err := kernelToken()
	if err != nil {
		return setup("T-L3-SETUP", "tartarus-runner", err.Error())
	}
	archive, err := kernelInitramfs(row, initData, progs)
	if err != nil {
		return setup("T-L3-SETUP", "tartarus-runner", err.Error())
	}
	initrd := filepath.Join(tmpDir, "initramfs.cpio")
	if err := os.WriteFile(initrd, archive, 0o600); err != nil {
		return setup("T-L3-SETUP", "tartarus-runner", err.Error())
	}
	consoleLog := filepath.Join(tmpDir, "console.log")
	outputLog := filepath.Join(tmpDir, "output.log")
	// CP 8.21e: keyed by the kernel, the initramfs (init and programs) and
	// the emulator; the boot token is named by token, so a replay carries
	// this boot's token where the stored boot had its own.
	outputs := []string{consoleLog}
	if !kernelSharedConsole(row) {
		outputs = append(outputs, outputLog)
	}
	spec := execSpec{
		gate: kernelGate, step: "l3-kernel:" + row.Name, timeout: kernelBootBudget(row), dir: tmpDir, bin: row.Emulator,
		args:    kernelQEMUArgs(row, kernel, initrd, consoleLog, outputLog, token, progs),
		roots:   []proofRoot{{"work", tmpDir}},
		words:   []proofRoot{{"boot-token", token}},
		outputs: outputs,
	}
	if id, err := kernelInitramfsKey(row, initData, progs); err == nil {
		spec.pinned = map[string]string{initrd: id}
	}
	// The slot comes first: the watch and the emulator count one budget.
	ctx, release := holdToolSlot(ctx)
	defer release()
	stop := watchKernelBoot(ctx, filepath.Join(tmpDir, kernelControlSocket), kernelBootBudget(row))
	res := runExec(ctx, spec)
	run := kernelRun{token: token, timedOut: res.TimedOut, duration: res.Duration, console: readSerialLog(consoleLog), qemu: res, guest: stop()}
	if kernelSharedConsole(row) {
		run.output = run.console
	} else {
		run.output = readSerialLog(outputLog)
	}
	return run
}

// readSerialLog reads a serial port's file with "\n" line ends ("" when the
// emulator never created it).
func readSerialLog(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// kernelProgResult is one program's end as init reported it.
type kernelProgResult struct {
	// signal is the killing signal's number, 0 for a normal end with
	// status exit.
	signal int
	exit   int
	// failed reports that init could not run the program at all
	// (T_KERNEL_FAILED): no child process, so no status of its own.
	failed bool
	// output is the program's own output: what the second serial port
	// carried between the previous marker line and this program's.
	output string
}

// Init's marker lines. Each ends with the boot's token, and a line is a
// marker only when that token is the boot's own (kernelMarker).
var (
	kernelBootRe = regexp.MustCompile(`^T_KERNEL_BOOT:(\d+) (\S+) (\S+) (\S+)$`)
	kernelEndRe  = regexp.MustCompile(`^T_KERNEL_(EXIT|SIGNAL|FAILED):(\S+):(\d+) (\S+)$`)
)

// kernelMarker matches line against a marker pattern and requires the
// marker's last field to be the boot's token. The line is taken as it
// stands: leading or trailing blanks make it program output.
func kernelMarker(re *regexp.Regexp, line, token string) []string {
	m := re.FindStringSubmatch(line)
	if m == nil || token == "" || m[len(m)-1] != token {
		return nil
	}
	return m
}

// kernelBanner is what the running kernel said of itself in init's boot
// marker (uname): its release and machine names.
type kernelBanner struct {
	release string
	machine string
}

// String is the banner as a summary names the kernel.
func (b kernelBanner) String() string {
	return "Linux " + b.release + " (" + b.machine + ")"
}

// kernelBootBanner returns the boot marker's banner; ok is false when the
// output holds no T_KERNEL_BOOT line.
func kernelBootBanner(output, token string) (kernelBanner, bool) {
	for _, line := range strings.Split(output, "\n") {
		if m := kernelMarker(kernelBootRe, line, token); m != nil {
			return kernelBanner{release: m[2], machine: m[3]}, true
		}
	}
	return kernelBanner{}, false
}

// parseKernelOutput reads init's markers from the row's output port.
// booted reports the T_KERNEL_BOOT line; results holds, in order, the
// programs whose end marker followed (it stops at the first program whose
// marker is missing or names another program, so len(results) < len(guests)
// means the boot did not finish). Each marker stands on its own line and
// ends with token; init starts it on a fresh line, so the empty line that
// leaves after a program's own last line end is not the program's output.
func parseKernelOutput(output, token string, guests []string) (results []kernelProgResult, booted bool) {
	lines := strings.Split(output, "\n")
	i := 0
	for ; i < len(lines) && !booted; i++ {
		booted = kernelMarker(kernelBootRe, lines[i], token) != nil
	}
	if !booted {
		return nil, false
	}
	for _, guest := range guests {
		var own []string
		found := false
		for ; i < len(lines) && !found; i++ {
			m := kernelMarker(kernelEndRe, lines[i], token)
			if m == nil {
				own = append(own, lines[i])
				continue
			}
			if m[2] != guest {
				return results, true
			}
			n, err := strconv.Atoi(m[3])
			if err != nil {
				return results, true
			}
			if len(own) > 0 && own[len(own)-1] == "" {
				own = own[:len(own)-1]
			}
			r := kernelProgResult{output: strings.Join(own, "\n")}
			switch m[1] {
			case "SIGNAL":
				r.signal = n
			case "FAILED":
				r.failed = true
			default:
				r.exit = n
			}
			results = append(results, r)
			found = true
		}
		if !found {
			return results, true
		}
	}
	return results, true
}

// tailLines returns the last n non-empty lines of s.
func tailLines(s string, n int) string {
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			keep = append(keep, l)
		}
	}
	if len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	return strings.Join(keep, "\n")
}

// kernelIncompleteSummary says how far an unfinished boot got.
func kernelIncompleteSummary(run kernelRun, booted bool, got, want int) string {
	switch {
	case run.timedOut && !booted:
		return "timeout: the kernel did not reach init"
	case run.timedOut:
		return fmt.Sprintf("timeout: %d of %d test programs reported", got, want)
	case !booted:
		return "the kernel did not reach init"
	}
	return fmt.Sprintf("boot ended early: %d of %d test programs reported", got, want)
}

// kernelIncompleteDiagnostic is the diagnostic of a boot that ran over its
// budget or ended without every program's marker: T-L3-KERNEL-TIMEOUT. A
// kernel that never started init is T-L3-KERNEL-BOOT instead: the program
// under test did not run, so the fault is the harness's.
func kernelIncompleteDiagnostic(row lanes.Lane, run kernelRun, booted bool, results []kernelProgResult, progs []testProgram, guests []string) diag.Diagnostic {
	budget := kernelBootBudget(row)
	var msg string
	d := diag.Diagnostic{Gate: kernelGate, Tool: row.Emulator, Severity: "error"}
	switch {
	case !booted:
		d.RuleID = "T-L3-KERNEL-BOOT"
		msg = fmt.Sprintf("The %s kernel did not start init (no T_KERNEL_BOOT marker)", row.Name)
		if run.timedOut {
			msg += fmt.Sprintf(" within the boot budget of %s", budget)
		} else {
			msg += fmt.Sprintf("; %s exited %d%s", row.Emulator, run.qemu.ExitCode, signalSuffix(run.qemu))
		}
		msg += "."
	default:
		d.RuleID = "T-L3-KERNEL-TIMEOUT"
		i := len(results)
		d.File = testFileName(progs[i])
		if run.timedOut {
			msg = fmt.Sprintf("Test program %s (%s) did not end within the boot budget of %s on the %s kernel: no T_KERNEL_EXIT or T_KERNEL_SIGNAL marker.",
				testFileName(progs[i]), guests[i], budget, row.Name)
		} else {
			msg = fmt.Sprintf("The %s boot ended before test program %s (%s) reported: no T_KERNEL_EXIT or T_KERNEL_SIGNAL marker.",
				row.Name, testFileName(progs[i]), guests[i])
		}
	}
	msg += kernelPortsTail(row, run)
	d.Message = msg
	if !booted {
		d.FaultClass = diag.FaultInfrastructure
	}
	return d
}

// kernelPortsTail is the end of a boot's output for a diagnostic: the last
// lines of the output port and, where it is a port of its own, of the
// console, then the emulator's own complaints and, for a boot cut off at its
// budget, the guest's registers.
func kernelPortsTail(row lanes.Lane, run kernelRun) string {
	var msg string
	if t := tailLines(run.output, 12); t != "" {
		msg += " Output port: " + t
	}
	console := run.qemu.Stderr
	if !kernelSharedConsole(row) {
		console = run.console + "\n" + console
	}
	if t := tailLines(console, 12); t != "" {
		msg += " Console: " + t
	}
	if run.timedOut && run.guest != "" {
		msg += " Guest registers before the cut-off: " + run.guest
	}
	return msg
}

// kernelNoExecStatus is T_KERNEL_NO_EXEC of arch/kernel/t_kernel_init.c:
// the status of init's child when execv fails. Init cannot tell that from
// a program that itself ends with 127, so the diagnostic says both.
const kernelNoExecStatus = 127

// kernelSignalClass is the fault class of a guest signal. The numbers are
// the guest's: 4 (SIGILL), 6 (SIGABRT), 8 (SIGFPE) and 11 (SIGSEGV) are the
// same on every Linux CPU; SIGBUS is 10 on SPARC (32- and 64-bit) and 7
// elsewhere.
func kernelSignalClass(row lanes.Lane, sig int) string {
	bus := 7
	if row.AsmArch == "sparc" || row.AsmArch == "sparc64" {
		bus = 10
	}
	switch sig {
	case 4:
		return diag.FaultSignalIll
	case 6:
		return diag.FaultSignalAbrt
	case 8:
		return diag.FaultSignalFpe
	case 11:
		return diag.FaultSignalSegv
	case bus:
		return diag.FaultSignalBus
	}
	return diag.FaultSignalOther
}

// judgeKernelProgram turns one program's end into its result and trace,
// in the order of the other lane gates: a declared test_exit that a clean
// run did not meet is T-TEST-EXIT; any other unexpected end (a signal, an
// assert, an undeclared status) is T-L3-KERNEL-RUNTIME, located at the
// assert site when the guest printed one.
func judgeKernelProgram(m *contract.Manifest, row lanes.Lane, prog testProgram, r kernelProgResult) (gateOutput, TraceResult) {
	rc := r.exit
	if r.signal != 0 {
		rc = kernelRunSignalExit
	}
	if r.failed {
		d := withFaultClass(diag.Diagnostic{
			Gate: kernelGate, Tool: row.Emulator, RuleID: "T-L3-KERNEL-BOOT", Severity: "error", File: prog.label,
			Message: fmt.Sprintf("the guest init could not start a process for the program on the %s kernel (T_KERNEL_FAILED)", row.Name),
		}, diag.FaultInfrastructure)
		return gateOutput{
			Gate:  diag.GateResult{Name: kernelGate, Status: diag.StatusFail, Summary: "init could not run the program"},
			Diags: []diag.Diagnostic{d}, RunClass: diag.FaultInfrastructure,
		}, TraceResult{Gate: kernelGate, Arch: row.Kernel.TraceArch}
	}
	trace := TraceResult{Gate: kernelGate, Arch: row.Kernel.TraceArch, Ran: true, ExitCode: rc, DiffLines: ExtractDiffLines(r.output), PagingState: parsePagingState(r.output)}
	_, _, _, asserted := ParseAssertMarker(r.output)
	if r.signal == 0 && !asserted && testExitMismatch(prog, rc) {
		return gateOutput{
			Gate:     diag.GateResult{Name: kernelGate, Status: diag.StatusFail, Summary: fmt.Sprintf("exited %d, test_exit expects %d", rc, prog.exit)},
			Diags:    []diag.Diagnostic{testExitDiagnostic(kernelGate, row.Emulator, prog, rc, r.output)},
			RunClass: diag.FaultTestFailure,
		}, trace
	}
	if r.signal == 0 && !asserted && rc == prog.exit {
		// CP 8.21a: the exit matched; judge the t_os_halt handle-leak report
		// printed by the guest before its end marker.
		if d := handleLeakDiagnostic(kernelGate, row.Emulator, testFileName(prog), r.output, prog.openAtHalt); d != nil {
			return gateOutput{
				Gate:     diag.GateResult{Name: kernelGate, Status: diag.StatusFail, Summary: "t_os handles left open at halt"},
				Diags:    []diag.Diagnostic{*d},
				RunClass: diag.FaultTestFailure,
			}, trace
		}
		return gateOutput{Gate: diag.GateResult{Name: kernelGate, Status: diag.StatusPass, Summary: fmt.Sprintf("exit %d", rc)}}, trace
	}
	summary := fmt.Sprintf("exited %d", rc)
	detail := strings.TrimSpace(r.output)
	if r.signal != 0 {
		summary = fmt.Sprintf("killed by signal %d", r.signal)
		if detail != "" {
			detail += "\n"
		}
		detail += fmt.Sprintf("the program was killed by signal %d on the %s kernel", r.signal, row.Name)
	} else if detail == "" {
		detail = fmt.Sprintf("the program exited %d on the %s kernel", rc, row.Name)
	}
	if r.signal == 0 && rc == kernelNoExecStatus {
		detail += fmt.Sprintf("\n(status %d is also what the guest init's child ends with when it cannot execute the program)", kernelNoExecStatus)
	}
	d := diag.Diagnostic{
		Gate: kernelGate, Tool: row.Emulator, RuleID: "T-L3-KERNEL-RUNTIME",
		Severity: "error", Message: detail,
	}
	class := ""
	switch {
	case asserted:
		class = diag.FaultAssert
	case r.signal != 0:
		class = kernelSignalClass(row, r.signal)
	}
	d = withFaultClass(d, class)
	if f, l, expr, ok := ParseAssertMarker(r.output, m.AssertSites); ok {
		d.File, d.Line, d.Message = diag.CleanSlicePath(f), l, assertMessage(expr)
	}
	return gateOutput{
		Gate:     diag.GateResult{Name: kernelGate, Status: diag.StatusFail, Summary: summary},
		Diags:    []diag.Diagnostic{d},
		RunClass: class,
	}, trace
}
