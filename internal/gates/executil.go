package gates

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/confine"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const (
	DefaultIncludeDir     = "/opt/tartarus/include"
	DefaultArchDir        = "/opt/tartarus/arch"
	DefaultTidyConfig     = "/opt/tartarus/clang-tidy.yaml"
	DefaultDOSImage       = "/opt/tartarus/dos/freedos-boot.img"
	DefaultSPARC32Sysroot = "/opt/tartarus/sparc32-sysroot"
	// DefaultSPARC64Sysroot (CP 7.13e) is the cross toolchain's own 64-bit
	// SPARC glibc tree, where qemu-sparc64 finds the dynamic loader.
	DefaultSPARC64Sysroot = "/usr/sparc64-linux-gnu"
	DefaultMSVCSDKDir     = "/opt/tartarus/msvc-sdk"
	DefaultCoreBin        = "/usr/local/bin/tartarus-core"
	CompileTimeout        = 30 * time.Second
	AnalyzerTimeout       = 90 * time.Second
	TestRunTimeout        = 10 * time.Second
	ArchTimeout           = 15 * time.Second
	// FormalTimeout lives in a var below: it honours TARTARUS_FORMAL_TIMEOUT.
)

// processorTime is the processor time of a program that has ended. A test puts
// its own in its place: a loaded computer gives a program only what it has left.
var processorTime = func(st *os.ProcessState) time.Duration { return st.UserTime() + st.SystemTime() }

// FormalTimeout bounds one CBMC run (30s, raised by TARTARUS_FORMAL_TIMEOUT).
var FormalTimeout = envcfg.FormalTimeout()

type cmdResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
	TimedOut bool
	Err      error
	Duration time.Duration
	// Processor is the processor time that the program had (CP 9.13m).
	Processor time.Duration
	// CP 3.6 (D18): a process killed by a signal keeps ExitCode -1 (Go's
	// convention); Signaled, Signal and SignalName carry the decoded signal.
	Signaled   bool
	Signal     int
	SignalName string
	// CP 9.13h: what was started, and whether the system could start it.
	argv       []string
	notStarted bool
}

// neverRan reports a program that the system could not start.
func (r cmdResult) neverRan() bool { return r.notStarted }

// broken reports a tool that did not run to an end of its own: it never
// started, or a signal or its time limit stopped it. What it did not say then
// says nothing about the slice.
func (r cmdResult) broken() bool { return r.notStarted || r.Signaled || r.TimedOut }

// faultClass is the class of a broken tool's failure.
func (r cmdResult) faultClass() string {
	if r.TimedOut {
		return diag.FaultTimeout
	}
	return diag.FaultInfrastructure
}

func includeDir() string {
	if v := os.Getenv("TARTARUS_INCLUDE_DIR"); v != "" {
		return v
	}
	return DefaultIncludeDir
}

func archDir() string {
	if v := os.Getenv("TARTARUS_ARCH_DIR"); v != "" {
		return v
	}
	return DefaultArchDir
}

func msvcSDKDir() string {
	if v := os.Getenv("TARTARUS_MSVC_SDK_DIR"); v != "" {
		return v
	}
	return DefaultMSVCSDKDir
}

func tidyConfigPath() string {
	if v := os.Getenv("TARTARUS_TIDY_CONFIG"); v != "" {
		return v
	}
	return DefaultTidyConfig
}

func coreBinPath() string {
	if v := os.Getenv("TARTARUS_CORE_BIN"); v != "" {
		return v
	}
	return DefaultCoreBin
}

func hasCoreBin() bool {
	info, err := os.Stat(coreBinPath())
	return err == nil && !info.IsDir()
}

// toolSlots (CP 8.30) holds one slot per CPU of this process. runCmd starts a
// tool only with a slot, so a tool's time limit measures the tool and not the
// queue for a CPU: a full check of core/t_os once started over 20 tools on 6
// CPUs, and a compile that needs 11 s of CPU ran into its 30 s limit.
var toolSlots = make(chan struct{}, envcfg.ToolSlots())

// toolSlotHeld marks a context whose owner already holds a slot.
type toolSlotHeld struct{}

// holdToolSlot waits for a free slot (or for ctx to end) and returns a
// context whose runCmd calls use that slot, with the function that frees it.
func holdToolSlot(ctx context.Context) (context.Context, func()) {
	if ctx.Value(toolSlotHeld{}) != nil {
		return ctx, func() {}
	}
	slots := toolSlots
	select {
	case slots <- struct{}{}:
		return context.WithValue(ctx, toolSlotHeld{}, true), func() { <-slots }
	case <-ctx.Done():
		return ctx, func() {}
	}
}

// memoryLimitKey is the context key of withMemoryLimit.
type memoryLimitKey struct{}

// withMemoryLimit gives each command under ctx at most limit bytes of memory. A
// prover that wants more then says so and ends; the kernel would kill it, and
// that is an alarm on the desktop (CP 9.13l).
func withMemoryLimit(ctx context.Context, limit int64) context.Context {
	return context.WithValue(ctx, memoryLimitKey{}, limit)
}

// runCmd runs one tool to its end or to timeout, which starts once the tool
// has a CPU slot; Duration leaves the wait out. A timed-out tool's Stderr ends
// with a line saying so, or a caller that prints Stderr would report nothing.
func runCmd(ctx context.Context, timeout time.Duration, env []string, dir, bin string, args ...string) cmdResult {
	ctx, release := holdToolSlot(ctx)
	defer release()
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	cmd := exec.CommandContext(cctx, bin, args...)
	if limit, ok := ctx.Value(memoryLimitKey{}).(int64); ok {
		cmd = exec.CommandContext(cctx, "sh", append([]string{"-c", `ulimit -v "$0" && exec "$@"`, strconv.FormatInt(limit>>10, 10), bin}, args...)...)
	}
	if dir != "" {
		cmd.Dir = dir
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	err := confine.Run(ctx, cmd)
	res := cmdResult{
		Stdout:   outBuf.String(),
		Stderr:   errBuf.String(),
		Duration: time.Since(start),
		Err:      err,

		argv:       append([]string{bin}, args...),
		notStarted: cmd.Process == nil,
	}
	if st := cmd.ProcessState; st != nil {
		res.Processor = processorTime(st)
	}
	if cctx.Err() != nil {
		markCacheInterruption(ctx)
	}
	if errors.Is(cctx.Err(), context.DeadlineExceeded) {
		res.TimedOut = true
		res.ExitCode = -1
		if ctx.Err() == nil {
			if res.Stderr != "" && !strings.HasSuffix(res.Stderr, "\n") {
				res.Stderr += "\n"
			}
			res.Stderr += fmt.Sprintf("%s timed out after %s.\n", filepath.Base(bin), timeout)
		}
		return res
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.ExitCode = ee.ExitCode()
			// A run cancelled from outside is killed by exec.CommandContext;
			// that SIGKILL is not the program's own fault, so it is not decoded.
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() && cctx.Err() == nil {
				res.Signaled = true
				res.Signal = int(ws.Signal())
				res.SignalName = ws.Signal().String()
			}
		} else {
			res.ExitCode = -1
		}
	}
	return res
}

func clangResourceDir(ctx context.Context) string {
	res := runCmd(ctx, 5*time.Second, nil, "", "clang-20", "-print-resource-dir")
	if res.ExitCode == 0 {
		return strings.TrimSpace(res.Stdout)
	}
	return ""
}

func depIncludeArgs(m *contract.Manifest) []string {
	if m == nil || len(m.ResolvedDeps) == 0 {
		return nil
	}
	args := make([]string, 0, len(m.ResolvedDeps))
	for _, d := range m.ResolvedDeps {
		args = append(args, "-I"+d.Dir)
	}
	return args
}

// selectionLane is the one resolver of the selection model (CP 7.13a): the
// lane facts every file-selection helper (sliceSourcePaths, depSourcePaths,
// laneAsmPaths, sourcePathOnLane, backendVariants, collectBuildUnits) reads
// for the lane called name. CP 7.13 applies its test-only lane profile here
// and nowhere else (posix lanes only, through lanes.Lane.WithFacts). "" is
// the parse-only view (every source).
func selectionLane(name string) lanes.Lane {
	if name == "" {
		return lanes.Facts(name)
	}
	return applyLaneProfile(lanes.Facts(name))
}

// depSourcePaths returns the dependencies' C sources compiled on lane (CP 6.5:
// a dependency's source_when predicates apply; lane "" keeps every source).
func depSourcePaths(m *contract.Manifest, lane string) []string {
	if m == nil || len(m.ResolvedDeps) == 0 {
		return nil
	}
	l := selectionLane(lane)
	var out []string
	for _, d := range m.ResolvedDeps {
		if d.Manifest == nil {
			continue
		}
		for _, s := range d.Manifest.AllSources() {
			if contract.IsAsmSource(s) || !d.Manifest.SourceOnLaneFacts(s, l) {
				continue // assembly is linked per lane by laneAsmPaths (CP 3.4)
			}
			out = append(out, filepath.Join(d.Dir, filepath.Clean(s)))
		}
	}
	return out
}

func rtMathSourcePath(m *contract.Manifest) []string {
	if m != nil && m.Name == "t_rtmath" {
		return nil
	}
	p := filepath.Join(includeDir(), "t_rtmath.c")
	if _, err := os.Stat(p); err != nil {
		return nil
	}
	out := []string{p}
	// CP 6.11: the slice's floating point (t_f64_sum) is a separate file,
	// linked only for a program that calls it, so others link no floating
	// point (the DOS lanes would pull in the x87 emulator).
	if f := filepath.Join(includeDir(), "t_rtmath_f64.c"); m != nil && rtMathF64Needed(m) {
		if _, err := os.Stat(f); err == nil {
			out = append(out, f)
		}
	}
	return out
}

// sumF64Call matches a call of t_f64_sum or t_f64_sum_lanes.
var sumF64Call = regexp.MustCompile(`\bt_f64_sum(_lanes)?\s*\(`)

// rtMathF64Needed reports whether the slice or one of its dependencies has
// a .c file, at any depth, that calls t_f64_sum or t_f64_sum_lanes. A
// manifest with no known directory, or a tree that cannot be walked or read,
// counts as a caller, so the link never loses the definition.
func rtMathF64Needed(m *contract.Manifest) bool {
	if m.Dir == "" {
		return true
	}
	dirs := []string{m.Dir}
	for _, d := range m.ResolvedDeps {
		dirs = append(dirs, d.Dir)
	}
	found := false
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || filepath.Ext(path) != ".c" {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if sumF64Call.Match(b) {
				found = true
				return fs.SkipAll
			}
			return nil
		})
		if err != nil || found {
			return true
		}
	}
	return false
}

// laneIncludeDir is the lane's generated include directory (CP 5.12): its
// tartarus_types.h comes from tartarus gen lanetypes. It precedes the shared
// include directory so <tartarus_types.h> resolves to the lane's copy.
func laneIncludeDir(lane string) string {
	return filepath.Join(includeDir(), "lanes", lane)
}

// laneSyncBackend is the lane's registry sync backend (single when the lane
// is unknown).
func laneSyncBackend(lane string) string {
	if l, ok := lanes.Get(lane); ok && l.SyncBackend != "" {
		return l.SyncBackend
	}
	return lanes.SyncSingle
}

// syncBackendSourcePath is the backend source the registry selects for lane.
func syncBackendSourcePath(lane string) string {
	return filepath.Join(includeDir(), "tartarus_sync_"+laneSyncBackend(lane)+".c")
}

// syncBackendInputs links the lane's sync backend into the build of a slice
// that is concurrent or depends on a concurrent slice (contract.UsesSync);
// other builds never call t_mutex_* and link no backend.
func syncBackendInputs(m *contract.Manifest, lane string) []string {
	if m == nil || !contract.UsesSync(m, m.ResolvedDeps) {
		return nil
	}
	return []string{syncBackendSourcePath(lane)}
}

func cIncludeRuntimeArgs(sliceDir string, m *contract.Manifest, lane string) []string {
	args := []string{
		"-I" + laneIncludeDir(lane),
		"-I" + includeDir(),
		"-I" + sliceDir,
	}
	args = append(args, depIncludeArgs(m)...)
	if contract.UsesSync(m, m.ResolvedDeps) && laneSyncBackend(lane) == lanes.SyncPthreads {
		args = append(args, "-pthread")
	}
	return args
}

// cIncludeRuntimeArgsForLane returns cIncludeRuntimeArgs plus the LP64-only
// tartarus_u64opt.h include directory when both the lane and slice tier permit it.
func cIncludeRuntimeArgsForLane(sliceDir string, m *contract.Manifest, lane string) []string {
	args := cIncludeRuntimeArgs(sliceDir, m, lane)
	args = append(args, u64OptIncludeArgs(lane, m.EffectiveCompliance())...)
	return args
}

// cStdArgs returns the compiler -std=... flag (plus -pedantic-errors when the
// tier requires strict ISO conformance) from contract.StdFlag.
func cStdArgs(m *contract.Manifest) []string {
	flag, pedantic := contract.StdFlag(m)
	args := []string{flag}
	if pedantic {
		args = append(args, "-pedantic-errors")
	}
	return args
}

// fpContractOff is the float policy flag of every GCC and Clang build that
// compiles slice or runtime code (CP 6.10, D10): fused multiply-add
// contraction differs by lane and would break bit-exact scalar floats, so it
// is forbidden. Open Watcom has no such flag and no fused operation; its
// lanes record that in the Dir 1.1 profile (fpContractRecordWatcom). It is not in
// cStdArgs, which also feeds goto-cc and analysis tools.
const fpContractOff = "-ffp-contract=off"

// i386FloatArgs make the i386-gcc lane evaluate doubles in SSE2 (CP 6.10a):
// its registry record says float_eval=binary64, and GCC's i386 default (x87
// at 64-bit precision, FLT_EVAL_METHOD 2) would round normal-range results
// twice. The lane's cycle counter already requires SSE2.
var i386FloatArgs = []string{"-msse2", "-mfpmath=sse"}

// stdFlagLabel returns the short "std=<dialect>" label for gate summaries.
func stdFlagLabel(m *contract.Manifest) string {
	flag, _ := contract.StdFlag(m)
	return strings.TrimPrefix(flag, "-")
}

// cppcheckStdFlag maps the slice's compliance standard to Cppcheck's --std= flag.
func cppcheckStdFlag(m *contract.Manifest) string {
	flag, _ := contract.StdFlag(m)
	switch flag {
	case "-std=c99", "-std=gnu99":
		return "--std=c99"
	case "-std=c11", "-std=gnu11":
		return "--std=c11"
	case "-std=c17", "-std=gnu17":
		return "--std=c17"
	case "-std=c23":
		return "--std=c23"
	default:
		return "--std=c89"
	}
}

// cbmcStdArgs maps the slice's compliance standard to CBMC language flags.
func cbmcStdArgs(m *contract.Manifest) []string {
	flag, _ := contract.StdFlag(m)
	switch flag {
	case "-std=c99":
		return []string{"--c99"}
	case "-std=c11", "-std=c17":
		return []string{"--c11"}
	case "-std=c23":
		return []string{"--c23"}
	case "-std=gnu99":
		return []string{"--gcc", "--c99"}
	case "-std=gnu11", "-std=gnu17":
		return []string{"--gcc", "--c11"}
	case "-std=c++17", "-std=c++20", "-std=c++23":
		return []string{"--cpp11"}
	case "-std=gnu++17", "-std=gnu++20", "-std=gnu++23":
		return []string{"--gcc", "--cpp11"}
	default:
		return []string{"--c89"}
	}
}

// cbmcStdLabel returns the language flags from cbmcStdArgs joined by spaces
// (e.g. "--cpp11", "--gcc --c11", "--cpp11 --gcc", "--c89") for gate summaries.
func cbmcStdLabel(stdArgs []string) string {
	var parts []string
	for _, a := range stdArgs {
		if strings.HasPrefix(a, "--") {
			parts = append(parts, a)
		}
	}
	if len(parts) == 0 {
		return "--c89"
	}
	return strings.Join(parts, " ")
}

// clangClStdArgs maps the slice's compliance standard to clang-cl /std: flags.
// MSVC/clang-cl has no /std:c99 or /std:c23 switch today; C99 maps to /std:c11
// and C23 maps to /std:c17 (CP 4.4 handles C23-specific MSVC behaviour).
func clangClStdArgs(m *contract.Manifest) []string {
	flag, _ := contract.StdFlag(m)
	switch flag {
	case "-std=c99", "-std=gnu99", "-std=c11", "-std=gnu11":
		return []string{"/std:c11"}
	case "-std=c17", "-std=gnu17":
		return []string{"/std:c17"}
	case "-std=c23":
		return []string{"/clang:-std=c23"}
	default:
		return nil
	}
}

// sliceSourcePaths returns the slice's C (or quarantined C++) sources only.
// Isolated assembly (CP 3.4) never reaches the C-only gates; the build gates
// add it per lane through laneAsmPaths. lane selects the sources a build for
// that lane compiles (CP 6.5 source_when: one t_u64 backend per lane); lane ""
// is for parse-only gates, which see every source.
func sliceSourcePaths(sliceDir string, m *contract.Manifest, lane string) []string {
	return sourcePathsOn(sliceDir, m, selectionLane(lane))
}

// sourcePathsOn is sliceSourcePaths for a lane with the facts l.
func sourcePathsOn(sliceDir string, m *contract.Manifest, l lanes.Lane) []string {
	all := m.AllSources()
	out := make([]string, 0, len(all))
	for _, s := range all {
		if contract.IsAsmSource(s) || !m.SourceOnLaneFacts(s, l) {
			continue
		}
		out = append(out, filepath.Join(sliceDir, filepath.Clean(s)))
	}
	return out
}

// laneAsmPaths returns the isolated assembly a build for lane links, from the
// slice and its resolved dependencies (CP 3.4; CP 7.13a: the same decision
// as every C source, so the file's arch token must equal the lane's asm_arch
// fact and its source_when, if any, must hold). A lane with no asm_arch links
// none, and neither does lane "": no parse-only consumer assembles anything.
// CP 7.13: the selected tree sources (arch/ thunks) follow, from the image's
// arch directory.
func laneAsmPaths(sliceDir string, m *contract.Manifest, lane string) []string {
	if lane == "" {
		return nil
	}
	l := selectionLane(lane)
	var out []string
	for _, s := range m.AllSources() {
		if contract.IsAsmSource(s) && m.SourceOnLaneFacts(s, l) {
			out = append(out, filepath.Join(sliceDir, filepath.Clean(s)))
		}
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest == nil {
			continue
		}
		for _, s := range d.Manifest.AllSources() {
			if contract.IsAsmSource(s) && d.Manifest.SourceOnLaneFacts(s, l) {
				out = append(out, filepath.Join(d.Dir, filepath.Clean(s)))
			}
		}
	}
	return append(out, treeAsmPaths(m, l)...)
}

// hasAsm reports whether the slice or a dependency carries any assembly.
func hasAsm(m *contract.Manifest) bool {
	if m.HasAsmSources() {
		return true
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil && d.Manifest.HasAsmSources() {
			return true
		}
	}
	return false
}

func sliceTestPaths(sliceDir string, m *contract.Manifest) []string {
	out := make([]string, 0, len(m.Tests))
	for _, t := range m.Tests {
		out = append(out, filepath.Join(sliceDir, filepath.Clean(t)))
	}
	return out
}

func runtimeSourcePath() string {
	return filepath.Join(includeDir(), "tartarus_runtime.c")
}

// runtimeAssertSourcePath is the guest assert printer every runtime shares
// (CP 3.5, Q39).
func runtimeAssertSourcePath() string {
	return filepath.Join(includeDir(), "tartarus_rt_assert.c")
}

// runtimeF64SourcePath is t_emit_f64_bits (CP 6.10). Every lane links it
// only when the slice calls it (f64RuntimeFor), so a program that never
// prints a double pays nothing: Open Watcom pulls its x87 emulator into any
// object with a double (~20 KB on dos16), and the GCC/Clang lanes would grow
// by 150-700 bytes.
func runtimeF64SourcePath() string {
	return filepath.Join(includeDir(), "tartarus_rt_f64.c")
}

// emitF64Call matches a call of t_emit_f64_bits (call-shaped, so a longer
// name that starts with it does not count).
var emitF64Call = regexp.MustCompile(`\bt_emit_f64_bits\s*\(`)

// f64RuntimeNeeded reports whether any of files calls t_emit_f64_bits; an
// unreadable file counts as a caller, so the link never loses the definition.
// Pass source paths only, never compiler flags.
func f64RuntimeNeeded(files []string) bool {
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil || emitF64Call.Match(b) {
			return true
		}
	}
	return false
}

// f64RuntimeFor returns runtimeF64SourcePath() when any of the file lists
// calls t_emit_f64_bits, else nothing.
func f64RuntimeFor(fileLists ...[]string) []string {
	var all []string
	for _, l := range fileLists {
		all = append(all, l...)
	}
	if f64RuntimeNeeded(all) {
		return []string{runtimeF64SourcePath()}
	}
	return nil
}

// rtHaltCall matches a use of t_rt_halt: a call or, as core/t_os's uart
// backend has it, the function named as the value of a pointer.
var rtHaltCall = regexp.MustCompile(`\bt_rt_halt\b`)

// rtHaltRuntimeFor returns the UART lane's t_rt_halt source,
// arch/<dir>/t_os_uart.c (dir "dos" or "leon3"; CP 7.12), when any of the
// file lists uses t_rt_halt (core/t_os's uart backend), else nothing. An
// unreadable file counts as a caller, as for f64RuntimeNeeded.
func rtHaltRuntimeFor(dir string, fileLists ...[]string) []string {
	for _, l := range fileLists {
		for _, f := range l {
			b, err := os.ReadFile(f)
			if err != nil || rtHaltCall.Match(b) {
				return []string{filepath.Join(archDir(), dir, "t_os_uart.c")}
			}
		}
	}
	return nil
}

// runtimeAsmPath is a lane's isolated runtime assembly (CP 3.5): t_rt_write
// and t_rt_trap. lane is "linux" or "leon3"; arch names the `.S` variant
// ("x86_64", "sparc"). The DOS lanes have none since CP 8.21c (their port
// kit is C, dosPortKitSourcePath). On Linux it is the CPU's one generated
// file (CP 8.21b), which also holds t_os's system-call entry and t_host's
// environment read, so a build that links it and a t_os tree source passes
// the path through uniquePaths.
func runtimeAsmPath(lane, arch string) string {
	if lane == "linux" {
		return filepath.Join(archDir(), osgen.CPUFileRel(arch))
	}
	return filepath.Join(archDir(), lane, "t_rt_asm."+arch+".S")
}

// withoutPath returns paths without any entry equal (cleaned) to drop: an
// assembly list whose build links drop separately (the Linux per-CPU file
// as the lane runtime, CP 8.21b).
func withoutPath(paths []string, drop string) []string {
	d := filepath.Clean(drop)
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if filepath.Clean(p) != d {
			out = append(out, p)
		}
	}
	return out
}

// uniquePaths returns paths with every repeat of a cleaned path dropped,
// first occurrence kept (CP 8.21b): the Linux per-CPU file is both the
// lane runtime and a t_os tree source, and is assembled and linked once.
func uniquePaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		k := filepath.Clean(p)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	return out
}

// gcSections is on every link of a Linux lane binary that the size gate
// measures or the kernel lane boots (CP 8.21b): the per-CPU file keeps each
// piece in its own section, so a program carries only the pieces it calls.
const gcSections = "-Wl,--gc-sections"

// hostedRuntimeInputs are the hosted runtime's sources for one Linux arch:
// they replace runtimeSourcePath() in every build that links and runs a
// binary (CP 3.5). CBMC keeps runtimeSourcePath() alone.
func hostedRuntimeInputs(m *contract.Manifest, arch string) []string {
	inputs := []string{runtimeSourcePath(), runtimeAssertSourcePath(), runtimeAsmPath("linux", arch)}
	lane := lanes.LaneSPARCUser
	switch arch {
	case "x86_64":
		lane = lanes.LaneX8664GCC
		inputs = append(inputs, cycleSourcePaths(lanes.LaneX8664GCC)...)
	case "sparc64":
		lane = lanes.LaneSPARC64User // CP 7.13e: the lane's own sync backend
	}
	return uniquePaths(append(inputs, syncBackendInputs(m, lane)...))
}

// cycleSourcePaths returns the lane's cycle-counter sources (the registry's
// cycle_sources): assembly and C, in registry order.
func cycleSourcePaths(lane string) []string {
	profile, _ := lanes.Get(lane)
	var out []string
	for _, src := range profile.CycleSources {
		out = append(out, filepath.Join(archDir(), src))
	}
	return out
}

// splitAsmC separates assembly sources (.S, .s, .asm) from C sources.
func splitAsmC(paths []string) (asm, c []string) {
	for _, p := range paths {
		switch filepath.Ext(p) {
		case ".S", ".s", ".asm":
			asm = append(asm, p)
		default:
			c = append(c, p)
		}
	}
	return asm, c
}

func isCppPath(p string) bool {
	return strings.HasSuffix(p, ".cpp") || strings.HasSuffix(p, ".cc") || strings.HasSuffix(p, ".cxx")
}

func sliceOracleSourcePaths(sliceDir string, m *contract.Manifest) []string {
	if m.LegacyOracle == nil {
		return nil
	}
	out := make([]string, 0, len(m.LegacyOracle.Sources))
	for _, s := range m.LegacyOracle.Sources {
		out = append(out, filepath.Join(sliceDir, filepath.Clean(s)))
	}
	return out
}

func sliceOracleIncludeArgs(sliceDir string, m *contract.Manifest) []string {
	var args []string
	if m.LegacyOracle == nil {
		return nil
	}
	for _, idir := range m.LegacyOracle.IncludeDirs {
		args = append(args, "-I"+filepath.Join(sliceDir, filepath.Clean(idir)))
	}
	args = append(args, m.LegacyOracle.CFlags...)
	return args
}

func toolAvailable(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func isCxxDialect(dialect string) bool {
	return strings.HasPrefix(dialect, "c++") || strings.HasPrefix(dialect, "gnu++")
}

func stdArgsForDialect(dialect string) []string {
	if dialect == "" || dialect == "c89" {
		return []string{"-std=c89", "-pedantic-errors"}
	}
	if strings.HasPrefix(dialect, "gnu") {
		return []string{"-std=" + dialect}
	}
	return []string{"-std=" + dialect, "-pedantic-errors"}
}

func driverForCompliance(family, compliance string) string {
	isCxx := contract.IsCxxTier(compliance)
	if strings.HasPrefix(family, "clang") {
		if isCxx {
			return "clang++-20"
		}
		return "clang-20"
	}
	if isCxx {
		return "g++"
	}
	return "gcc"
}

// compileAndLinkDialect compiles C or C++ sources + tests + strict C89 runtime under
// driver ("gcc" or "clang"), sourceDialect, and testDialect, linking objects cleanly.
func compileAndLinkDialect(
	ctx context.Context,
	workDir, objDir, outBin, driver, sourceDialect, testDialect string,
	commonFlags, incArgs, sources, tests, extraC89 []string,
) (cmdResult, string) {
	cBin := "gcc"
	cppBin := "g++"
	if strings.HasPrefix(driver, "clang") {
		cBin = "clang-20"
		cppBin = "clang++-20"
	}

	var cSources, cppSources []string
	for _, s := range sources {
		if isCppPath(s) {
			cppSources = append(cppSources, s)
		} else {
			cSources = append(cSources, s)
		}
	}
	var cTests, cppTests []string
	for _, t := range tests {
		if isCppPath(t) {
			cppTests = append(cppTests, t)
		} else {
			cTests = append(cTests, t)
		}
	}

	// Fast single-command path when all files and dialects are C.
	if len(cppSources) == 0 && len(cppTests) == 0 && !isCxxDialect(sourceDialect) && !isCxxDialect(testDialect) {
		args := []string{"-std=" + sourceDialect}
		args = append(args, commonFlags...)
		args = append(args, incArgs...)
		args = append(args, cSources...)
		args = append(args, cTests...)
		args = append(args, extraC89...)
		args = append(args, hostedRuntimeInputs(nil, "x86_64")...)
		args = append(args, f64RuntimeFor(sources, tests, extraC89)...)
		args = append(args, gcSections, "-o", outBin)
		return runCmd(ctx, CompileTimeout, nil, workDir, cBin, args...), cBin
	}

	// C++ or mixed C/C++ build: compile C runtime/extraC89 as strict C89, C sources/tests
	// in their C dialect, C++ sources/tests in their C++ dialect, and link with the C++ driver.
	_ = os.MkdirAll(objDir, 0755)
	var objs []string
	var totalDur time.Duration

	cRuntime := make([]string, 0, len(extraC89)+3)
	cRuntime = append(cRuntime, extraC89...)
	cRuntime = append(cRuntime, hostedRuntimeInputs(nil, "x86_64")...)
	cRuntime = append(cRuntime, f64RuntimeFor(sources, tests, extraC89)...)
	for i, cf := range cRuntime {
		obj := filepath.Join(objDir, fmt.Sprintf("rt_%d.o", i))
		cArgs := cStdArgs(nil)
		cArgs = append(cArgs, commonFlags...)
		cArgs = append(cArgs, incArgs...)
		cArgs = append(cArgs, "-c", cf, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, workDir, cBin, cArgs...)
		totalDur += res.Duration
		if res.ExitCode != 0 {
			res.Duration = totalDur
			return res, cBin
		}
		objs = append(objs, obj)
	}

	for i, cf := range cTests {
		obj := filepath.Join(objDir, fmt.Sprintf("ct_%d.o", i))
		cArgs := stdArgsForDialect(testDialect)
		cArgs = append(cArgs, commonFlags...)
		cArgs = append(cArgs, incArgs...)
		cArgs = append(cArgs, "-c", cf, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, workDir, cBin, cArgs...)
		totalDur += res.Duration
		if res.ExitCode != 0 {
			res.Duration = totalDur
			return res, cBin
		}
		objs = append(objs, obj)
	}

	for i, cf := range cSources {
		cStd := sourceDialect
		if isCxxDialect(cStd) {
			cStd = "gnu11"
		}
		obj := filepath.Join(objDir, fmt.Sprintf("cf_%d.o", i))
		cArgs := []string{"-std=" + cStd}
		cArgs = append(cArgs, commonFlags...)
		cArgs = append(cArgs, incArgs...)
		cArgs = append(cArgs, "-c", cf, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, workDir, cBin, cArgs...)
		totalDur += res.Duration
		if res.ExitCode != 0 {
			res.Duration = totalDur
			return res, cBin
		}
		objs = append(objs, obj)
	}

	srcCppArgs := stdArgsForDialect(sourceDialect)
	for i, pf := range cppSources {
		obj := filepath.Join(objDir, fmt.Sprintf("cpp_%d.o", i))
		pArgs := append([]string{}, srcCppArgs...)
		pArgs = append(pArgs, commonFlags...)
		pArgs = append(pArgs, incArgs...)
		pArgs = append(pArgs, "-c", pf, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, workDir, cppBin, pArgs...)
		totalDur += res.Duration
		if res.ExitCode != 0 {
			res.Duration = totalDur
			return res, cppBin
		}
		objs = append(objs, obj)
	}

	testCppArgs := stdArgsForDialect(testDialect)
	for i, pf := range cppTests {
		obj := filepath.Join(objDir, fmt.Sprintf("cppt_%d.o", i))
		pArgs := append([]string{}, testCppArgs...)
		pArgs = append(pArgs, commonFlags...)
		pArgs = append(pArgs, incArgs...)
		pArgs = append(pArgs, "-c", pf, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, workDir, cppBin, pArgs...)
		totalDur += res.Duration
		if res.ExitCode != 0 {
			res.Duration = totalDur
			return res, cppBin
		}
		objs = append(objs, obj)
	}

	linkArgs := append([]string{}, commonFlags...)
	linkArgs = append(linkArgs, objs...)
	for _, fl := range incArgs {
		if fl == "-pthread" || strings.HasPrefix(fl, "-l") {
			linkArgs = append(linkArgs, fl)
		}
	}
	linkArgs = append(linkArgs, gcSections, "-o", outBin)
	linkRes := runCmd(ctx, CompileTimeout, nil, workDir, cppBin, linkArgs...)
	linkRes.Duration += totalDur
	return linkRes, cppBin
}
