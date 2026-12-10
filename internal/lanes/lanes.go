// Package lanes is the registry of the execution lanes Tartarus verifies a slice
// on (CP 3.3). A lane fixes the data model, endianness and alignment-fault
// behaviour of the machine the slice runs on, the toolchain that builds it, the
// emulator that executes it, and the provenance of that toolchain (D18:
// pinned_image, user_supplied and substitute entries are never merged).
//
// The package deliberately imports nothing from the rest of Tartarus: diag,
// contract and gates all depend on it, and a plain data registry must not grow
// an import edge back into the pipeline (lanes -> gates -> contract -> lanes
// would be a cycle). Toolchain and Emulator therefore name the binary probed
// with --version by internal/gates/toolversions.go; an empty Emulator means the
// lane needs no emulator.
package lanes

import (
	"encoding/json"
	"fmt"
	"strings"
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
	Name            string   `json:"name"`
	DataModel       string   `json:"data_model"`
	Endian          string   `json:"endian"`
	AlignFaults     string   `json:"align_faults"`
	ToolchainSource string   `json:"toolchain_source"`
	Arch            string   `json:"arch"`
	Toolchain       string   `json:"toolchain"`
	Disassembler    string   `json:"disassembler,omitempty"`
	Emulator        string   `json:"emulator,omitempty"`
	CycleSources    []string `json:"cycle_sources,omitempty"` // cycle-counter sources relative to arch/ (assembly only where C has no syntax for the instruction, CP 6.10c)
	// SyncBackend is the lane's sync adapter record (CP 5.12): "pthreads"
	// links include/tartarus_sync_pthreads.c, "single" links
	// include/tartarus_sync_single.c. For pthreads, MutexSize and MutexAlign
	// are the size and alignment of the native pthread_mutex_t, measured with
	// the lane's own compiler (TestSyncBackend/abi_and_threads re-proves them);
	// tartarus gen lanetypes gives t_mutex_t exactly that storage.
	SyncBackend string `json:"sync_backend"`
	MutexSize   int    `json:"mutex_size,omitempty"`
	MutexAlign  int    `json:"mutex_align,omitempty"`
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
}

// Field resolves a manifest lane predicate by its JSON record key.
func (l Lane) Field(key string) (string, bool) {
	switch key {
	case "name":
		return l.Name, true
	case "data_model":
		return l.DataModel, true
	case "endian":
		return l.Endian, true
	case "align_faults":
		return l.AlignFaults, true
	case "toolchain_source":
		return l.ToolchainSource, true
	case "arch":
		return l.Arch, true
	case "toolchain":
		return l.Toolchain, true
	case "disassembler":
		return l.Disassembler, true
	case "emulator":
		return l.Emulator, true
	case "cycle_sources":
		return strings.Join(l.CycleSources, ","), true
	case "sync_backend":
		return l.SyncBackend, true
	case "u64_backend":
		return l.U64Backend, true
	case "float_eval":
		return l.FloatEval, true
	case "os_backend":
		return l.OSBackend, true
	default:
		return "", false
	}
}

// Matches reports whether the lane satisfies every key of a manifest lane
// predicate (static_checks "when", source_when); an unknown key never matches.
func (l Lane) Matches(when map[string]string) bool {
	for key, want := range when {
		got, ok := l.Field(key)
		if !ok || got != want {
			return false
		}
	}
	return true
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
		Arch: "i386", Toolchain: "gcc", Disassembler: "objdump",
		SyncBackend: SyncPthreads, MutexSize: 24, MutexAlign: 4,
		U64Backend: U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	{
		Name:            LaneX8664GCC,
		Disassembler:    "objdump",
		CycleSources:    []string{"native/cycles.x86_64.S"},
		DataModel:       DataModelLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "x86_64",
		Toolchain:       "gcc",
		SyncBackend:     SyncPthreads, MutexSize: 40, MutexAlign: 8,
		U64Backend: U64Native, UnsignedLongBits: 64, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	{
		Name:            LaneX8664Clang,
		CycleSources:    []string{"native/cycles.x86_64.S"},
		DataModel:       DataModelLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "x86_64",
		Toolchain:       "clang-20",
		SyncBackend:     SyncPthreads, MutexSize: 40, MutexAlign: 8,
		U64Backend: U64Native, UnsignedLongBits: 64, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
	},
	{
		Name:            LaneX8664Musl,
		CycleSources:    []string{"native/cycles.x86_64.S"},
		DataModel:       DataModelLP64,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "x86_64",
		Toolchain:       "musl-gcc",
		SyncBackend:     SyncPthreads, MutexSize: 40, MutexAlign: 8,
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
		CycleSources:    []string{"dos/cycles.asm", "dos/cycles.c"},
		DataModel:       DataModelI16LP32,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "i8086",
		Toolchain:       "wcc",
		Emulator:        "qemu-system-i386",
		SyncBackend:     SyncSingle,
		U64Backend:      U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalX87, OSBackend: OSUart,
	},
	{
		Name:            LaneDOS32,
		Disassembler:    "wdis",
		CycleSources:    []string{"dos/cycles.asm", "dos/cycles.c"},
		DataModel:       DataModelILP32,
		Endian:          EndianLittle,
		AlignFaults:     AlignFaultsLenient,
		ToolchainSource: SourcePinned,
		Arch:            "i386",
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
		Toolchain:       "sparc64-linux-gnu-gcc",
		Emulator:        "qemu-sparc32plus",
		SyncBackend:     SyncPthreads, MutexSize: 24, MutexAlign: 4,
		U64Backend: U64Pair, UnsignedLongBits: 32, FloatEval: FloatEvalBinary64, OSBackend: OSPosix,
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
	"L4-asm-check":    {LaneX8664GCC, LaneI386, LaneDOS16, LaneDOS32, LaneLeon3Bare, LaneSPARCUser},
	"L4-size":         {LaneX8664GCC, LaneX8664Clang, LaneX8664Musl, LaneWinLLP64MinGW, LaneDOS16, LaneDOS32, LaneLeon3Bare, LaneSPARCUser},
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
