// Package lanes is the registry of the execution lanes Tartarus verifies a slice
// on (CP 3.3). A lane fixes the data model, endianness and alignment-fault
// behaviour of the machine the slice runs on, the toolchain that builds it, the
// emulator that executes it, and the provenance of that toolchain (D18:
// pinned_image, user_supplied and substitute entries are never merged).
//
// The package imports nothing from the rest of Tartarus except the leaf asset
// package arch (embedded files, no imports of its own): diag, contract and gates
// all depend on lanes, and a plain data registry must not grow an import edge
// back into the pipeline (lanes -> gates -> contract -> lanes would be a cycle).
// Toolchain and Emulator therefore name the binary probed with --version by
// internal/gates/toolversions.go; an empty Emulator means the lane needs no
// emulator.
//
// CP 7.13a: a lane is also the set of facts every build selects its files by.
// Fact reads any registry field by its JSON key, plus the derived facts
// os_decl.<fn> from the committed arch/<lane>/os_decls.json; manifest
// source_when predicates may name the SelectionFactKeys only.
package lanes

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/arch"
)

// Toolchain sources (D18). A user_supplied or substitute toolchain is always
// reported as its own entry: a local substitution must never masquerade as the
// pinned image in a report or a stamp.
const (
	SourcePinned       = "pinned_image"
	SourceUserSupplied = "user_supplied"
	SourceSubstitute   = "substitute"
)

// Data models a lane may declare.
const (
	DataModelI16LP32 = "I16LP32"
	DataModelILP32   = "ILP32"
	DataModelLP64    = "LP64"
	DataModelLLP64   = "LLP64"
)

// Byte orders a lane may declare.
const (
	EndianLittle = "little"
	EndianBig    = "big"
)

// Alignment-fault behaviour: trap faults on an unaligned access, lenient
// tolerates it, none means the lane runs no slice code at all.
const (
	AlignFaultsTrap    = "trap"
	AlignFaultsLenient = "lenient"
	AlignFaultsNone    = "none"
)

// Lane names. These are also the only allowed values of manifest.targets.
const (
	LaneAnalysis        = "analysis"
	LaneI386            = "i386-gcc"
	LaneX8664GCC        = "x86_64-gcc"
	LaneX8664Clang      = "x86_64-clang"
	LaneX8664Musl       = "x86_64-musl"
	LaneWinLLP64MinGW   = "win-llp64-mingw"
	LaneWinLLP64ClangCL = "win-llp64-clang-cl"
	LaneDOS16           = "dos16"
	LaneDOS32           = "dos32"
	LaneLeon3Bare       = "leon3-bare"
	LaneSPARCUser       = "sparc-user"
	LaneSPARCKernel     = "sparc-kernel"
	LaneI386Kernel      = "i386-kernel"
	LaneSPARC64User     = "sparc64-user"
	LaneSPARC64Kernel   = "sparc64-kernel"
)

// Sync backends a lane may declare (CP 5.12).
const (
	SyncPthreads = "pthreads"
	SyncSingle   = "single"
)

// t_u64 backends a lane may declare (CP 6.5). native compiles a slice's
// u64_backend=native sources (one unsigned long per value); pair compiles its
// u64_backend=pair sources (two 32-bit halves). A lane may say native only
// when its Dir 1.1 profile records a 64-bit unsigned long (UnsignedLongBits,
// cross-checked against docs/impl/profile.json by TestU64BackendProfile).
const (
	U64Native = "native"
	U64Pair   = "pair"
)

// core/t_os backends a lane may declare (CP 7.12). posix compiles a
// slice's os_backend=posix sources, which call the C library's open, read,
// write, close, lseek, unlink, getpid and _exit through the lane's own
// headers (the lane's arch/<lane>/os_decls.json, written by the doctor probe
// doc-os-decls, must say libc for every one of them); uart compiles the
// os_backend=uart sources, whose write goes to the lane console through
// t_rt_write and whose halt is the lane's arch/<dir>/t_os_uart.c; none
// compiles the os_backend=none sources, where every call is unsupported
// (lanes that run no slice code, and Windows until its backend in M12).
const (
	OSPosix = "posix"
	OSUart  = "uart"
	OSNone  = "none"
)

// How a lane evaluates double operations (CP 6.10a, D10). binary64 lanes
// round each operation once in binary64 (SSE2, SPARC); x87 lanes use the x87
// at 53-bit precision, which keeps a 15-bit exponent, so a multiply or divide
// whose exact result is below DBL_MIN rounds twice. A slice's
// float_eval=<this> sources are compiled (core/t_f64 picks its target this
// way); the Dir 1.1 probe measures the behaviour and TestFloatEvalProfile
// checks the two agree.
const (
	FloatEvalBinary64 = "binary64"
	FloatEvalX87      = "x87"
)

// HostLane is the lane whose generated tartarus_types.h is committed as
// include/tartarus_types.h and that export targets by default (CP 5.12).
const HostLane = LaneX8664GCC

// ToolchainTartarus names the Tartarus binary itself as a toolchain: the
// analysis lane's gates (contract, lock, state, no-suppress) are Go code in
// the CLI or runner, so their version is the build version, not a probe.
const ToolchainTartarus = "tartarus"

// GateWinLLP64 is the one gate that can run on two lanes at once: the pinned
// MinGW lane and -- only when setup-msvc supplied an MS SDK -- the
// user_supplied clang-cl lane.
const GateWinLLP64 = "L4-win-llp64"

// Lane is one execution lane. Toolchain and Emulator name the binaries probed
// with --version; Emulator is empty when the lane needs none.
type Lane struct {
	Paging          Paging `json:"paging"`
	Name            string `json:"name"`
	DataModel       string `json:"data_model"`
	Endian          string `json:"endian"`
	AlignFaults     string `json:"align_faults"`
	ToolchainSource string `json:"toolchain_source"`
	Arch            string `json:"arch"`
	// AsmArch is the arch token of the isolated assembly the lane assembles
	// (CP 7.13a): a slice's `<name>.<asm_arch>.S` (on the DOS lanes `.asm`)
	// is linked on the lane, every other arch's assembly is not. The DOS lanes
	// are two conventions and so two tokens (CP 9.14). Empty for a
	// lane that assembles no slice source (analysis, the Windows lanes).
	AsmArch      string   `json:"asm_arch"`
	Toolchain    string   `json:"toolchain"`
	Disassembler string   `json:"disassembler,omitempty"`
	Emulator     string   `json:"emulator,omitempty"`
	CycleSources []string `json:"cycle_sources,omitempty"` // cycle-counter sources relative to arch/ (assembly only where C has no syntax for the instruction, CP 6.10c)
	// SyncBackend is the lane's sync adapter record (CP 5.12): "pthreads"
	// links include/tartarus_sync_pthreads.c, "single" links
	// include/tartarus_sync_single.c. For pthreads, MutexSize and MutexAlign
	// are the size and alignment of the native pthread_mutex_t, measured with
	// the lane's own compiler (TestSyncBackend/abi_and_threads re-proves them);
	// tartarus gen lanetypes gives t_mutex_t exactly that storage.
	SyncBackend      string `json:"sync_backend"`
	MutexSize        int    `json:"mutex_size,omitempty"`
	MutexAlign       int    `json:"mutex_align,omitempty"`
	ThreadNativeType string `json:"thread_native_type,omitempty"`
	// ThreadMinStack is the lane's minimum physical OS thread stack reservation
	// in bytes for POSIX lanes (CP 9.12, Andrew ruling 2026-12-21): 24576 on
	// SPARC POSIX (glibc PTHREAD_STACK_MIN), 16384 on other POSIX lanes, 0 on
	// non-POSIX lanes. Q27 logical stack classes (4096/8192/16384 B) remain
	// unchanged across all lanes.
	ThreadMinStack int `json:"thread_min_stack,omitempty"`
	// U64Backend is the lane's t_u64 backend (CP 6.5): the build compiles a
	// slice source whose manifest source_when says u64_backend=<this> and
	// skips the other backend's source. UnsignedLongBits is the width of
	// unsigned long on the lane (the Dir 1.1 profile's long_width where the
	// lane is probed; the data model where it is not).
	U64Backend       string `json:"u64_backend"`
	UnsignedLongBits int    `json:"unsigned_long_bits"`
	// FloatEval is how the lane evaluates double operations (CP 6.10a):
	// FloatEvalBinary64 or FloatEvalX87.
	FloatEval string `json:"float_eval"`
	// OSBackend is the lane's core/t_os backend (CP 7.12): OSPosix, OSUart
	// or OSNone. The build compiles a slice source whose manifest
	// source_when says os_backend=<this>.
	OSBackend string `json:"os_backend"`
	// Kernel is the kernel record of a real-kernel lane (CP 7.13d), nil on
	// every other lane: gate L3-kernel boots it under Emulator and runs the
	// slice's test programs on it. As a fact its value is the image name.
	Kernel *Kernel `json:"kernel,omitempty"`
	// osDecls is the lane's os_decl.<fn> facts (CP 7.13a): function ->
	// OSDeclLibc or OSDeclThunk, from the committed arch/<lane>/os_decls.json
	// (nil for a lane with no table); WithFacts overrides it on a copy.
	osDecls map[string]string
}

// Kernel is the kernel record of a real-kernel lane (CP 7.13d; risk review
// Q2): a CPU family whose own system-call code must meet a real kernel is
// one registry row with this record, never new gate code. The kernels are
// built from one pinned kernel.org release by docker/build-kernels.sh.
type Kernel struct {
	// Image is the kernel image file under KernelDir in the image.
	Image string `json:"image"`
	// Release is the kernel release the image reports about itself (uname);
	// the doctor requires the booted kernel to say exactly this, so it
	// moves with the source pin in docker/Dockerfile.
	Release string `json:"release"`
	// Machine are the emulator arguments that describe the guest machine
	// (model and memory). Acceleration, network and display are the
	// gate's to set (software emulation, none, none), never a row's.
	Machine []string `json:"machine,omitempty"`
	// Console is the kernel console device (console=<this>): the first
	// serial port, which carries kernel messages only.
	Console string `json:"console"`
	// Output is the guest serial device that carries the init's markers
	// and the programs' output: a second port where the machine and its
	// kernel driver offer one, else the console itself. On a shared
	// console the kernel is booted silent, so only panics can mix in.
	Output string `json:"output"`
	// CFlags are the compiler flags that select the row's ABI; its
	// programs are linked statically with them.
	CFlags []string `json:"cflags"`
	// TraceArch names the row's runs in L4-diff-exec.
	TraceArch string `json:"trace_arch"`
	// BootBudgetS bounds one boot, the programs' run included, in seconds.
	BootBudgetS int `json:"boot_budget_s"`
}

// KernelDir is where the image keeps the kernels of the real-kernel lanes.
const KernelDir = "/opt/tartarus/kernels"

// KernelLanes returns the real-kernel lanes in registry order.
func KernelLanes() []Lane {
	var out []Lane
	for _, l := range registry {
		if l.Kernel != nil {
			out = append(out, l)
		}
	}
	return out
}

// Values of an os_decl.<fn> fact (CP 7.12 table values): libc when the
// lane's headers declare the function under strict C89, thunk when not.
const (
	OSDeclLibc  = "libc"
	OSDeclThunk = "thunk"
)

// OSDeclFactPrefix starts every derived per-function fact key.
const OSDeclFactPrefix = "os_decl."

// OSDeclFunc is one POSIX seam function and the header that declares it.
// An empty header means there is no libc wrapper to probe.
type OSDeclFunc struct {
	Name   string
	Header string
}

// OSDeclFuncs lists, in table order, every function an os_decls.json table
// records and so every os_decl.<fn> fact (CP 7.12; moved here from the
// doctor in CP 7.13a so the facts and the probe share one list).
var OSDeclFuncs = []OSDeclFunc{
	{"open", "fcntl.h"},
	{"read", "unistd.h"},
	{"write", "unistd.h"},
	{"close", "unistd.h"},
	{"lseek", "unistd.h"},
	{"unlink", "unistd.h"},
	{"getpid", "unistd.h"},
	{"_exit", "unistd.h"},
	{"clock_gettime", "time.h"},
	{"nanosleep", "time.h"},
	{"futex", ""},
	// CP 7.15: <signal.h> is banned in Tier 0 (T-L1-BANNED-HEADER since CP 8.20) and pipe2 is
	// a GNU extension, so these have no libc path on any lane.
	{"rt_sigaction", ""},
	// CP 9.16: gettid and tgkill are GNU extensions.
	{"gettid", ""},
	{"tgkill", ""},
	{"pipe2", ""},
	// CP 7.17: Tier 0 never includes <sys/socket.h> (the card's "Do not"),
	// so the socket calls have no libc path on any lane, and neither does
	// poll (its libc path would convert void * back to struct pollfd);
	// fcntl does where the lane's headers declare it under strict C89.
	{"socket", ""},
	{"bind", ""},
	{"listen", ""},
	{"accept4", ""},
	{"connect", ""},
	{"sendto", ""},
	{"recvfrom", ""},
	{"shutdown", ""},
	{"getsockopt", ""},
	{"fcntl", "fcntl.h"},
	{"poll", ""},
	// CP 9.11: Tier 0 never includes <sched.h> (card Done-when) and Linux
	// affinity calls are GNU extensions, so they have no libc path on any lane.
	{"sched_getaffinity", ""},
	{"sched_setaffinity", ""},
}

// isOSDeclFunc reports whether fn is in OSDeclFuncs.
func isOSDeclFunc(fn string) bool {
	for _, f := range OSDeclFuncs {
		if f.Name == fn {
			return true
		}
	}
	return false
}

// recordKeys are the JSON keys of every registry field, in struct order.
var recordKeys = func() []string {
	t := reflect.TypeOf(Lane{})
	var out []string
	for i := 0; i < t.NumField(); i++ {
		if k := jsonKey(t.Field(i)); k != "" {
			out = append(out, k)
		}
	}
	return out
}()

// jsonKey is a struct field's JSON key ("" for an unexported or skipped field).
func jsonKey(f reflect.StructField) string {
	if !f.IsExported() {
		return ""
	}
	k, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if k == "-" {
		return ""
	}
	return k
}

// FactKeys returns every fact key: each registry JSON key, then
// os_decl.<fn> for every OSDeclFuncs entry.
func FactKeys() []string {
	out := slices.Clone(recordKeys)
	for _, f := range OSDeclFuncs {
		out = append(out, OSDeclFactPrefix+f.Name)
	}
	return out
}

// SelectionFactKeys returns the facts a manifest source_when predicate may
// name (CP 7.13a): the implementation choices a lane makes, never its
// identity or tooling (name, toolchain, emulator, comment-like fields), so a
// slice selects by what a lane is, not by which lane it is.
func SelectionFactKeys() []string {
	out := []string{"u64_backend", "float_eval", "os_backend", "asm_arch"}
	for _, f := range OSDeclFuncs {
		out = append(out, OSDeclFactPrefix+f.Name)
	}
	return out
}

// Fact returns the lane's value for fact key: any registry field by its
// JSON key (a list joins with ",", a number in decimal), or a derived
// os_decl.<fn> fact ("" when the lane has no table). ok is false for a key
// that is not a fact. A new choice point is one struct field.
func (l Lane) Fact(key string) (string, bool) {
	if fn, ok := strings.CutPrefix(key, OSDeclFactPrefix); ok {
		if !isOSDeclFunc(fn) {
			return "", false
		}
		return l.osDecls[fn], true
	}
	if key == "" {
		return "", false
	}
	v := reflect.ValueOf(l)
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if jsonKey(t.Field(i)) != key {
			continue
		}
		f := v.Field(i)
		switch f.Kind() {
		case reflect.String:
			return f.String(), true
		case reflect.Int:
			return strconv.FormatInt(f.Int(), 10), true
		case reflect.Slice:
			if f.Type().Elem().Kind() != reflect.String {
				break
			}
			parts := make([]string, f.Len())
			for j := range parts {
				parts[j] = f.Index(j).String()
			}
			return strings.Join(parts, ","), true
		case reflect.Struct:
			if p, ok := f.Interface().(Paging); ok {
				return fmt.Sprintf("%d/%d", p.Frames, p.PageBytes), true
			}
		case reflect.Ptr:
			if k, ok := f.Interface().(*Kernel); ok {
				if k == nil {
					return "", true
				}
				return k.Image, true
			}
		}
		panic(fmt.Sprintf("lanes: field %s has unsupported kind %s", t.Field(i).Name, f.Kind()))
	}
	return "", false
}

// Field resolves a manifest lane predicate key; it is Fact (kept for the
// static_checks "when" callers).
func (l Lane) Field(key string) (string, bool) {
	return l.Fact(key)
}

// AsmArchDOS16 and AsmArchDOS32 are the two conventions of DOS assembly: the
// 16-bit large model (far code and data) and the 32-bit flat model.
const (
	AsmArchDOS16 = "dos16"
	AsmArchDOS32 = "dos32"
)

// Alternatives are the values a predicate's value names: "dos16|dos32" is two.
func Alternatives(want string) []string { return strings.Split(want, "|") }

// Matches reports whether the lane satisfies every key of a manifest lane
// predicate (static_checks "when", source_when), a key with alternatives by
// one of them; an unknown key never matches.
func (l Lane) Matches(when map[string]string) bool {
	for key, want := range when {
		got, ok := l.Fact(key)
		if !ok || !slices.Contains(Alternatives(want), got) {
			return false
		}
	}
	return true
}

// WithFacts returns a copy of the lane whose os_decl.<fn> facts are
// overridden by over (CP 7.13a; the one hook a test-only lane profile uses).
// Any other key, or a value other than libc or thunk, is an error: a
// profile may change how a function is reached, never what the lane is.
func (l Lane) WithFacts(over map[string]string) (Lane, error) {
	decls := make(map[string]string, len(OSDeclFuncs))
	for k, v := range l.osDecls {
		decls[k] = v
	}
	keys := make([]string, 0, len(over))
	for k := range over {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fn, ok := strings.CutPrefix(k, OSDeclFactPrefix)
		if !ok || !isOSDeclFunc(fn) {
			return Lane{}, fmt.Errorf("lane %s: fact %q cannot be overridden (only %s<fn> for a function in the os_decls list)", l.Name, k, OSDeclFactPrefix)
		}
		if v := over[k]; v != OSDeclLibc && v != OSDeclThunk {
			return Lane{}, fmt.Errorf("lane %s: fact %q = %q, want %s or %s", l.Name, k, v, OSDeclLibc, OSDeclThunk)
		}
		decls[fn] = over[k]
	}
	out := l
	out.CycleSources = slices.Clone(l.CycleSources)
	out.osDecls = decls
	return out, nil
}

// Facts returns the lane a file selection reads (CP 7.13a): the registry
// lane called name; the zero Lane for "" (the parse-only view, which sees
// every source); and, for a name that is no lane, a lane with only that
// name, on which no source_when predicate holds and no assembly is linked.
func Facts(name string) Lane {
	if name == "" {
		return Lane{}
	}
	if l, ok := Get(name); ok {
		return l
	}
	return Lane{Name: name}
}

// osDeclsFile is the committed table of lane inside the arch asset tree.
func osDeclsFile(lane string) string { return lane + "/os_decls.json" }

// loadOSDecls reads every committed arch/<lane>/os_decls.json into the
// registry's os_decl facts. A malformed table is a broken build, not a
// runtime condition, so it panics (TestLaneFacts reads the same files).
func loadOSDecls() {
	for i := range registry {
		b, err := arch.OSDecls.ReadFile(osDeclsFile(registry[i].Name))
		if err != nil {
			if registry[i].OSBackend == OSPosix {
				// Every posix lane has a table (doc-os-decls); a missing one
				// would silently turn every os_decl.<fn> predicate off.
				panic(fmt.Sprintf("lanes: posix lane %s has no committed arch/%s: %v", registry[i].Name, osDeclsFile(registry[i].Name), err))
			}
			continue
		}
		var doc map[string]string
		if err := json.Unmarshal(b, &doc); err != nil {
			panic(fmt.Sprintf("lanes: arch/%s: %v", osDeclsFile(registry[i].Name), err))
		}
		if doc["lane"] != registry[i].Name {
			panic(fmt.Sprintf("lanes: arch/%s names lane %q", osDeclsFile(registry[i].Name), doc["lane"]))
		}
		decls := make(map[string]string, len(OSDeclFuncs))
		for _, f := range OSDeclFuncs {
			v := doc[f.Name]
			if v != OSDeclLibc && v != OSDeclThunk {
				panic(fmt.Sprintf("lanes: arch/%s: %s = %q", osDeclsFile(registry[i].Name), f.Name, v))
			}
			decls[f.Name] = v
		}
		registry[i].osDecls = decls
	}
}

type Paging struct {
	Frames    int `json:"frames"`
	PageBytes int `json:"page_bytes"`
}

func init() {
	loadOSDecls()
	for i := range registry {
		l := &registry[i]
		l.Paging = Paging{Frames: 8, PageBytes: 256}
		if l.OSBackend == OSUart {
			l.Paging = Paging{Frames: 2, PageBytes: 192}
		}
	}
}

// registry is the closed set of lanes, in All()/Names() order. The order is
// stable on purpose: reports, tests and the tier matrix rely on it.
var registry = []Lane{
	// analysis runs no slice code: the model fields describe the host the probes
	// run on. Its default tool is Tartarus's own lint, so gates that use cppcheck,
	// cbmc or clang-tidy ask ToolFor for their own tool. It is never probed, so
	// it may not claim the native t_u64 backend; L5-cbmc proves every backend
	// variant of a slice instead of the analysis lane's one (CP 6.5).
	{
		Name:            LaneAnalysis,
		DataModel:       DataModelLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsNone,
		ToolchainSource: SourcePinned,
		Arch:            "x86_64",
		Toolchain:       ToolchainTartarus,
		SyncBackend:     SyncSingle,
		U64Backend:      U64Pair, UnsignedLongBits: 64, FloatEval: FloatEvalBinary64, OSBackend: OSNone,
	},
	{
		Name: LaneI386, DataModel: DataModelILP32, Endian: EndianLittle,
		AlignFaults: AlignFaultsLenient, ToolchainSource: SourcePinned,
		Arch: "i386", AsmArch: "i386", Toolchain: "gcc", Disassembler: "objdump",
		SyncBackend: SyncPthreads, MutexSize: 24, MutexAlign: 4, ThreadMinStack: 16384,
		U64Backend: U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	{
		Name:            LaneX8664GCC,
		Disassembler:    "objdump",
		CycleSources:    []string{"linux/t_os_sys.x86_64.S"},
		DataModel:       DataModelLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "x86_64",
		AsmArch:         "x86_64",
		Toolchain:       "gcc",
		SyncBackend:     SyncPthreads, MutexSize: 40, MutexAlign: 8, ThreadMinStack: 16384,
		U64Backend: U64Native, UnsignedLongBits: 64, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	{
		Name:            LaneX8664Clang,
		CycleSources:    []string{"linux/t_os_sys.x86_64.S"},
		DataModel:       DataModelLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "x86_64",
		AsmArch:         "x86_64",
		Toolchain:       "clang-20",
		SyncBackend:     SyncPthreads, MutexSize: 40, MutexAlign: 8, ThreadMinStack: 16384,
		U64Backend: U64Native, UnsignedLongBits: 64, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	{
		Name:            LaneX8664Musl,
		CycleSources:    []string{"linux/t_os_sys.x86_64.S"},
		DataModel:       DataModelLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "x86_64",
		AsmArch:         "x86_64",
		Toolchain:       "musl-gcc",
		SyncBackend:     SyncPthreads, MutexSize: 40, MutexAlign: 8,
		ThreadNativeType: "struct __pthread *", ThreadMinStack: 16384,
		U64Backend: U64Native, UnsignedLongBits: 64, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	{
		Name:            LaneWinLLP64MinGW,
		DataModel:       DataModelLLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "x86_64",
		Toolchain:       "x86_64-w64-mingw32-gcc",
		SyncBackend:     SyncSingle,
		U64Backend:      U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSNone,
	},
	{
		Name:            LaneWinLLP64ClangCL,
		DataModel:       DataModelLLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourceUserSupplied,
		Arch:            "x86_64",
		Toolchain:       "clang-cl-20",
		SyncBackend:     SyncSingle,
		U64Backend:      U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSNone,
	},
	{
		Name:            LaneDOS16,
		Disassembler:    "wdis",
		CycleSources:    []string{"dos/cycles.c"},
		DataModel:       DataModelI16LP32,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "i8086",
		AsmArch:         AsmArchDOS16,
		Toolchain:       "wcc",
		Emulator:        "qemu-system-i386",
		SyncBackend:     SyncSingle,
		U64Backend:      U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalX87, OSBackend: OSUart,
	},
	{
		Name:            LaneDOS32,
		Disassembler:    "wdis",
		CycleSources:    []string{"dos/cycles.c"},
		DataModel:       DataModelILP32,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "i386",
		AsmArch:         AsmArchDOS32,
		Toolchain:       "wcc386",
		Emulator:        "qemu-system-i386",
		SyncBackend:     SyncSingle,
		U64Backend:      U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalX87, OSBackend: OSUart,
	},
	{
		Name:            LaneLeon3Bare,
		Disassembler:    "sparc64-linux-gnu-objdump",
		CycleSources:    []string{"leon3/cycles.c"},
		DataModel:       DataModelILP32,
		Endian:          EndianBig,
		AlignFaults:     AlignFaultsTrap,
		ToolchainSource: SourcePinned,
		Arch:            "sparc-v8",
		AsmArch:         "sparc",
		Toolchain:       "sparc64-linux-gnu-gcc",
		Emulator:        "qemu-system-sparc",
		SyncBackend:     SyncSingle,
		U64Backend:      U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSUart,
	},
	{
		Name:            LaneSPARCUser,
		Disassembler:    "sparc64-linux-gnu-objdump",
		DataModel:       DataModelILP32,
		Endian:          EndianBig,
		AlignFaults:     AlignFaultsTrap,
		ToolchainSource: SourcePinned,
		Arch:            "sparc-v8",
		AsmArch:         "sparc",
		Toolchain:       "sparc64-linux-gnu-gcc",
		Emulator:        "qemu-sparc32plus",
		SyncBackend:     SyncPthreads, MutexSize: 24, MutexAlign: 4, ThreadMinStack: 24576,
		U64Backend: U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	// The real-kernel lanes (CP 7.13d): the same programs as the user-mode
	// lane of their CPU family, linked statically and run on a Linux kernel
	// Tartarus builds and boots under QEMU's system emulation. sparc-kernel
	// is a sparc64 kernel on sun4u running 32-bit SPARC programs through
	// the kernel's 32-bit system-call path; i386-kernel is a native kernel.
	{
		Name:            LaneSPARCKernel,
		Disassembler:    "sparc64-linux-gnu-objdump",
		DataModel:       DataModelILP32,
		Endian:          EndianBig,
		AlignFaults:     AlignFaultsTrap,
		ToolchainSource: SourcePinned,
		Arch:            "sparc-v8",
		AsmArch:         "sparc",
		Toolchain:       "sparc64-linux-gnu-gcc",
		Emulator:        "qemu-system-sparc64",
		SyncBackend:     SyncPthreads, MutexSize: 24, MutexAlign: 4, ThreadMinStack: 24576,
		U64Backend: U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
		Kernel: &Kernel{
			// Measured (CP 7.13d): on QEMU's sun4u this kernel registers
			// only ttyS0; a second -serial port receives nothing and its
			// device node cannot be opened. The output shares the console.
			Image: "linux-sparc64", Release: "6.18.67", Machine: []string{"-M", "sun4u", "-m", "512"},
			Console: "ttyS0", Output: "ttyS0",
			CFlags: []string{"-m32", "-mcpu=v8"}, TraceArch: "sparc32-linux", BootBudgetS: 60,
		},
	},
	{
		Name: LaneI386Kernel, DataModel: DataModelILP32, Endian: EndianLittle,
		AlignFaults: AlignFaultsLenient, ToolchainSource: SourcePinned,
		Arch: "i386", AsmArch: "i386", Toolchain: "gcc", Disassembler: "objdump",
		Emulator:    "qemu-system-i386",
		SyncBackend: SyncPthreads, MutexSize: 24, MutexAlign: 4, ThreadMinStack: 16384,
		U64Backend: U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
		Kernel: &Kernel{
			Image: "linux-i386", Release: "6.18.67", Machine: []string{"-M", "pc", "-m", "512"},
			Console: "ttyS0", Output: "ttyS1",
			// SSE2 arithmetic keeps double operations binary64 (float_eval);
			// the x87 default would evaluate them in extended precision.
			CFlags: []string{"-m32", "-msse2", "-mfpmath=sse"}, TraceArch: "i386-linux", BootBudgetS: 60,
		},
	},
	// The 64-bit SPARC lanes (CP 7.13e; risk review Q9): the first lanes
	// that are both LP64 and big-endian. sparc64-user runs hosted slices
	// against 64-bit SPARC glibc under QEMU's user mode. Measured in the
	// image with the lane's compiler: pthread_mutex_t is 40 bytes aligned
	// to 8, unsigned long is 64 bits, and an unaligned load raises SIGBUS.
	// They are appended, so the order of the earlier lanes is unchanged.
	{
		Name:            LaneSPARC64User,
		Disassembler:    "sparc64-linux-gnu-objdump",
		DataModel:       DataModelLP64,
		Endian:          EndianBig,
		AlignFaults:     AlignFaultsTrap,
		ToolchainSource: SourcePinned,
		Arch:            "sparc-v9",
		AsmArch:         "sparc64",
		Toolchain:       "sparc64-linux-gnu-gcc",
		Emulator:        "qemu-sparc64",
		SyncBackend:     SyncPthreads, MutexSize: 40, MutexAlign: 8, ThreadMinStack: 24576,
		U64Backend: U64Native, UnsignedLongBits: 64, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	// sparc64-kernel is the native 64-bit ABI of the same sun4u kernel
	// image sparc-kernel boots (a second kernel ABI, so the Q2 rule admits
	// the row; no second kernel is built): system calls enter through
	// ta 0x6d instead of the 32-bit ta 0x10. One serial port, like
	// sparc-kernel, so the output shares the console.
	{
		Name:            LaneSPARC64Kernel,
		Disassembler:    "sparc64-linux-gnu-objdump",
		DataModel:       DataModelLP64,
		Endian:          EndianBig,
		AlignFaults:     AlignFaultsTrap,
		ToolchainSource: SourcePinned,
		Arch:            "sparc-v9",
		AsmArch:         "sparc64",
		Toolchain:       "sparc64-linux-gnu-gcc",
		Emulator:        "qemu-system-sparc64",
		SyncBackend:     SyncPthreads, MutexSize: 40, MutexAlign: 8, ThreadMinStack: 24576,
		U64Backend: U64Native, UnsignedLongBits: 64, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
		Kernel: &Kernel{
			Image: "linux-sparc64", Release: "6.18.67", Machine: []string{"-M", "sun4u", "-m", "512"},
			Console: "ttyS0", Output: "ttyS0",
			CFlags: []string{"-m64"}, TraceArch: "sparc64-linux", BootBudgetS: 60,
		},
	},
}

// All returns every lane in registry order (a copy: callers may modify it).
func All() []Lane {
	out := make([]Lane, len(registry))
	copy(out, registry)
	return out
}

// Names returns every lane name in registry order (a copy).
func Names() []string {
	out := make([]string, len(registry))
	for i, l := range registry {
		out[i] = l.Name
	}
	return out
}

// Get returns the lane called name.
func Get(name string) (Lane, bool) {
	for _, l := range registry {
		if l.Name == name {
			return l, true
		}
	}
	return Lane{}, false
}

// ValidateTargets rejects a manifest.targets entry that is not a lane. An empty
// list is valid: a slice that declares no targets is verified on the default
// lanes. The error names the offending target and every valid lane, so an author
// who types a machine name instead of a lane is told what to use.
func ValidateTargets(names []string) error {
	for _, name := range names {
		if _, ok := Get(name); !ok {
			return fmt.Errorf("unknown target %q (valid lanes: %s)", name, strings.Join(Names(), ", "))
		}
	}
	return nil
}

// gateLanes maps every gate in internal/gates.AllGateNames() to the lanes it
// runs on. Gate names are literals here because importing internal/gates would
// close an import cycle (gates -> contract -> lanes). L0/meta gates and the
// pure-logic L1 gates run on analysis; compile gates run on the lane of the
// compiler they invoke; the executing lanes (DOS, SPARC) run on their own lane.
// TestEveryGateHasLane fails when a new gate is missing a row.
var gateLanes = map[string][]string{
	// Layer 0: contract, manifest, brownfield and orchestration gates (logical).
	"L0-amend-nonvacuous":          {LaneAnalysis},
	"L0-brownfield-baseline-tests": {LaneAnalysis},
	"L0-brownfield-oracle":         {LaneAnalysis},
	"L0-circuit-breaker":           {LaneAnalysis},
	"L0-cleanroom-similarity":      {LaneAnalysis},
	"L0-cleanroom-spec":            {LaneAnalysis},
	"L0-contract-compile":          {LaneX8664GCC},
	"L0-contract-lock":             {LaneAnalysis},
	"L0-core-lock-verify":          {LaneAnalysis},
	"L0-deps":                      {LaneAnalysis},
	"L0-exec-oracle":               {LaneAnalysis},
	"L0-fast-mode":                 {LaneAnalysis},
	"L0-lock":                      {LaneAnalysis},
	"L0-manifest":                  {LaneAnalysis},
	"L0-polyglot-header":           {LaneX8664Clang},
	"L0-ratchet-policy":            {LaneAnalysis},
	"L0-red-phase":                 {LaneX8664GCC},
	"L0-sandbox":                   {LaneAnalysis},
	"L0-setup":                     {LaneAnalysis},
	"L0-state":                     {LaneAnalysis},
	"L0-version":                   {LaneAnalysis},

	// Layer 1: gcc compile gates on the gcc lane (including the C23
	// forward-compatibility oracle, which gcc answers), clang/clang-tidy on the
	// clang lane, and every pure-logic gate on analysis.
	"L1-asm-isolation":    {LaneAnalysis},
	"L1-c23-forward":      {LaneX8664GCC},
	"L1-clang":            {LaneX8664Clang},
	"L1-clang-tidy":       {LaneX8664Clang},
	"L1-cppcheck-misra":   {LaneAnalysis},
	"L1-gcc":              {LaneX8664GCC},
	"L1-no-suppress":      {LaneAnalysis},
	"L1-gnu-inventory":    {LaneAnalysis},
	"L1-stamp-justified":  {LaneAnalysis},
	"L1-quarantine-shell": {LaneAnalysis},
	"L1-ratchet":          {LaneAnalysis},
	"L1-ratchet-init":     {LaneAnalysis},
	"L1-tartarus-lint":    {LaneAnalysis},

	// Layer 2: the DOS lane builds both the 16-bit and the 32-bit image.
	"L2-dos": {LaneDOS16, LaneDOS32},

	// Layer 3: the SPARC lanes.
	"L3-sparc-leon3": {LaneLeon3Bare},
	"L3-sparc-user":  {LaneSPARCUser},
	// CP 7.13e: the hosted 64-bit SPARC lane (LP64, big-endian).
	"L3-sparc64-user": {LaneSPARC64User},
	// The real-kernel lanes (CP 7.13d): one gate, one lane per kernel row.
	"L3-kernel": {LaneSPARCKernel, LaneI386Kernel, LaneSPARC64Kernel},

	// Layer 4: sanitiser, coverage and optimisation gates compile with clang-20;
	// the -O0/-O2 and trace-diff gates pair gcc with clang on the native lanes.
	"L4-asan-ubsan":   {LaneX8664Clang},
	"L4-clang-O0":     {LaneX8664Clang},
	"L4-clang-O2":     {LaneX8664Clang},
	"L4-coverage":     {LaneX8664Clang},
	"L4-diff-exec":    {LaneX8664GCC},
	"L4-gcc-O0":       {LaneX8664GCC},
	"L4-gcc-O2":       {LaneX8664GCC},
	"L4-msan":         {LaneX8664Clang},
	"L4-musl":         {LaneX8664Musl},
	"L4-setup":        {LaneAnalysis},
	"L4-asm-check":    {LaneX8664GCC, LaneI386, LaneDOS16, LaneDOS32, LaneLeon3Bare, LaneSPARCUser, LaneSPARC64User},
	"L4-size":         {LaneX8664GCC, LaneX8664Clang, LaneX8664Musl, LaneWinLLP64MinGW, LaneDOS16, LaneDOS32, LaneLeon3Bare, LaneSPARCUser, LaneSPARC64User},
	"L4-tsan":         {LaneX8664Clang},
	"L4-tysan":        {LaneX8664Clang},
	"L4-negprobe":     {LaneX8664Clang},
	"L4-win-llp64":    {LaneWinLLP64MinGW},
	"L4-gcc-analyzer": {LaneX8664GCC},

	// Layer 5: bounded model checking is a pure-logic gate on analysis.
	"L5-cbmc": {LaneAnalysis},
}

// ForGate returns the lanes gate runs on, in provenance order. A gate that needs
// the MS SDK (L4-win-llp64 with sdkPresent) adds the user_supplied clang-cl lane
// after the pinned MinGW lane; the two are never collapsed into one entry. An
// unknown gate falls back to analysis so a gate added before its row still gets
// provenance instead of an empty list.
func ForGate(gate string, sdkPresent bool) []string {
	base, ok := gateLanes[gate]
	if !ok {
		return []string{LaneAnalysis}
	}
	out := make([]string, 0, len(base)+1)
	out = append(out, base...)
	if (gate == GateWinLLP64 || gate == "L4-size") && sdkPresent {
		out = append(out, LaneWinLLP64ClangCL)
	}
	return out
}

// gateTools lists the gates whose probed tool is not their lane's default
// Toolchain. L1-tartarus-lint is absent on purpose: the analysis lane's default
// tool is tartarus-lint, so the lane default already applies.
var gateTools = map[string]string{
	"L1-clang-tidy":     "clang-tidy-20",
	"L1-tartarus-lint":  "tartarus-lint",
	"L1-cppcheck-misra": "cppcheck",
	"L5-cbmc":           "cbmc",
}

// ToolFor returns the tool the lane of gate must probe, for gates whose tool
// differs from the lane's default Toolchain, and "" when the lane default
// already applies.
func ToolFor(gate string) string {
	return gateTools[gate]
}

// RegistryFile is the committed JSON form of the registry (CP 6.5), relative
// to the repository root. TestRegistryFileInSync keeps it equal to JSON();
// regenerate it with TARTARUS_UPDATE_LANES=1 go test ./internal/lanes.
const RegistryFile = "arch/lanes.json"

// registryDoc is the shape of RegistryFile.
type registryDoc struct {
	Schema  int    `json:"schema"`
	Comment string `json:"comment"`
	Lanes   []Lane `json:"lanes"`
}

// JSON returns the registry as the committed RegistryFile bytes: every lane in
// registry order with its record fields, u64_backend and unsigned_long_bits
// included, so shell checks (jq) can read the registry without Go.
func JSON() ([]byte, error) {
	doc := registryDoc{
		Schema:  1,
		Comment: "Generated from internal/lanes/lanes.go; do not edit (TARTARUS_UPDATE_LANES=1 go test ./internal/lanes).",
		Lanes:   All(),
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
