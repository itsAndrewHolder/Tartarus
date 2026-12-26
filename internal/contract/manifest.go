package contract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	DefaultMaxRetries    = 10
	DefaultMaxAmendments = 3
	amendmentsCeiling    = 20
	ManifestFilename     = "tartarus.json"

	DefaultQuarantineMaxShellLOC   = 150
	DefaultQuarantineMaxFuncLines  = 40
	DefaultQuarantineMaxComplexity = 8

	HardCeilingQuarantineShellLOC   = 200
	HardCeilingQuarantineFuncLines  = 60
	HardCeilingQuarantineComplexity = 10

	// Stack ceilings and call overhead (Q27, CP 9.10). Slices may declare a
	// lower stack_budget in schema_version 2 manifests, never higher.
	StackCeilingFreestanding = 4096
	StackCeilingKernel       = 4096
	StackCeilingHosted       = 16384
	StackCallOverheadBytes   = 32
)

// Manifest schema versions (CP 3.1). v2 adds compliance, reason, kind, targets,
// include_dirs and defines -- all omitempty, so a v1 manifest marshals to the
// same bytes (and therefore the same CanonicalHash) it did before they existed.
const (
	ManifestSchemaV1 = 1
	ManifestSchemaV2 = 2
)

// The sixteen compliance names (M3 D5, U4/U10). Tier 0 is portable; omitting
// the field means portable.
const (
	CompliancePortable     = "portable"
	ComplianceC89LP64      = "c89_lp64"
	ComplianceC99Strict    = "c99_strict"
	ComplianceC11Strict    = "c11_strict"
	ComplianceC17Strict    = "c17_strict"
	ComplianceC23Strict    = "c23_strict"
	ComplianceGNU99Linux   = "gnu99_linux"
	ComplianceGNU11Linux   = "gnu11_linux"
	ComplianceGNU17Linux   = "gnu17_linux"
	ComplianceGNU11Kernel  = "gnu11_kernel"
	ComplianceCxx17Strict  = "cxx17_strict"
	ComplianceCxx20Strict  = "cxx20_strict"
	ComplianceCxx23Strict  = "cxx23_strict"
	ComplianceGnuxx17Linux = "gnu++17_linux"
	ComplianceGnuxx20Linux = "gnu++20_linux"
	ComplianceGnuxx23Linux = "gnu++23_linux"
)

// ComplianceNames is the closed set of sixteen compliance tiers, in tier order.
var ComplianceNames = []string{
	CompliancePortable,
	ComplianceC89LP64,
	ComplianceC99Strict,
	ComplianceC11Strict,
	ComplianceC17Strict,
	ComplianceC23Strict,
	ComplianceGNU99Linux,
	ComplianceGNU11Linux,
	ComplianceGNU17Linux,
	ComplianceGNU11Kernel,
	ComplianceCxx17Strict,
	ComplianceCxx20Strict,
	ComplianceCxx23Strict,
	ComplianceGnuxx17Linux,
	ComplianceGnuxx20Linux,
	ComplianceGnuxx23Linux,
}

// IsCxxTier reports whether compliance is one of the six C++ / GNU C++ tiers.
func IsCxxTier(compliance string) bool {
	switch compliance {
	case ComplianceCxx17Strict, ComplianceCxx20Strict, ComplianceCxx23Strict,
		ComplianceGnuxx17Linux, ComplianceGnuxx20Linux, ComplianceGnuxx23Linux:
		return true
	default:
		return false
	}
}

// StdFlagForCompliance maps a compliance tier to its GCC/Clang -std= flag and
// whether -pedantic-errors applies (true for strict ISO C/C++ tiers, false for
// GNU tiers). Total over ComplianceNames; empty or unknown defaults to C89 strict.
func StdFlagForCompliance(compliance string) (string, bool) {
	switch compliance {
	case "", CompliancePortable, ComplianceC89LP64:
		return "-std=c89", true
	case ComplianceC99Strict:
		return "-std=c99", true
	case ComplianceC11Strict:
		return "-std=c11", true
	case ComplianceC17Strict:
		return "-std=c17", true
	case ComplianceC23Strict:
		return "-std=c23", true
	case ComplianceGNU99Linux:
		return "-std=gnu99", false
	case ComplianceGNU11Linux, ComplianceGNU11Kernel:
		return "-std=gnu11", false
	case ComplianceGNU17Linux:
		return "-std=gnu17", false
	case ComplianceCxx17Strict:
		return "-std=c++17", true
	case ComplianceCxx20Strict:
		return "-std=c++20", true
	case ComplianceCxx23Strict:
		return "-std=c++23", true
	case ComplianceGnuxx17Linux:
		return "-std=gnu++17", false
	case ComplianceGnuxx20Linux:
		return "-std=gnu++20", false
	case ComplianceGnuxx23Linux:
		return "-std=gnu++23", false
	default:
		return "-std=c89", true
	}
}

// EffectiveSourceDialect returns the language dialect name corresponding to
// m's compliance tier (never reusing quarantine-only EffectiveForeignDialect).
func (m *Manifest) EffectiveSourceDialect() string {
	flag, _ := StdFlag(m)
	return strings.TrimPrefix(flag, "-std=")
}

// StdFlag returns the -std= flag and pedantic-errors bit for m's effective
// compliance tier. A nil manifest defaults to Tier 0 (-std=c89, true).
func StdFlag(m *Manifest) (string, bool) {
	if m == nil {
		return StdFlagForCompliance("")
	}
	return StdFlagForCompliance(m.EffectiveCompliance())
}

// ManifestKinds is the closed set of slice kinds; omitting kind means library.
var ManifestKinds = []string{"library", "executable", "kernel_image"}

// DialectNames is the single dialect enum (CP 3.1) shared by foreign_dialect and
// legacy_oracle.dialect. Every dialect a v1 manifest could name stays valid.
var DialectNames = []string{"c89", "c99", "c11", "c17", "c23", "gnu99", "gnu11", "gnu17", "c++17"}

var targetNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// LegacyOracle describes legacy C99/C11/GNU/C++ sources used during Layer 0B
// characterization and L4-diff-exec equivalence verification on brownfield slices.
type LegacyOracle struct {
	Dialect     string   `json:"dialect,omitempty"`
	Sources     []string `json:"sources"`
	IncludeDirs []string `json:"include_dirs,omitempty"`
	CFlags      []string `json:"cflags,omitempty"`
}

// QuarantineCaps overrides thin-shell limits within Tartarus's anti-gaming hard ceilings.
type QuarantineCaps struct {
	MaxShellLOC   int `json:"max_shell_loc,omitempty"`
	MaxFuncLines  int `json:"max_func_lines,omitempty"`
	MaxComplexity int `json:"max_complexity,omitempty"`
}

// CleanRoomUpstream identifies the upstream project that a clean-room slice
// specifies its behaviour from (Rev 8.2 Q3).
type CleanRoomUpstream struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Commit  string `json:"commit"`
	License string `json:"license"`
}

// CleanRoomConfig declares the locked clean-room provenance metadata in
// tartarus.json schema_version 2 (Rev 8.2 Q3).
type CleanRoomConfig struct {
	Spec        string            `json:"spec"`
	Upstream    CleanRoomUpstream `json:"upstream"`
	EvidenceLog string            `json:"evidence_log"`
}

// GeneratedEntry declares files produced by a code generator (CP 4.7, Q7).
// Generated outputs are verified at the slice's declared tier like any other
// source; there is no per-file exemption.
type GeneratedEntry struct {
	Tool    string   `json:"tool"`
	Version string   `json:"version"`
	Inputs  []string `json:"inputs"`
	Outputs []string `json:"outputs"`
	Command string   `json:"command"`
}

var generatedForbiddenKeys = map[string]bool{
	"quarantine": true,
	"exempt":     true,
	"tier":       true,
	"compliance": true,
	"triage":     true,
	"waive":      true,
	"suppress":   true,
}

// UnmarshalJSON rejects per-file quarantine/exemption fields and unknown keys
// inside generated[] entries (CP 4.7, Q7: no per-file exemption).
func (g *GeneratedEntry) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for k := range raw {
		if generatedForbiddenKeys[strings.ToLower(k)] {
			return fmt.Errorf("per-file %q is forbidden in generated[] (Q7): generated outputs must pass the slice's declared tier, or the whole slice must declare triage='foreign_quarantine'", k)
		}
	}
	type alias GeneratedEntry
	var a alias
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return err
	}
	*g = GeneratedEntry(a)
	return nil
}

const (
	ModeGreenfield = "greenfield"
	ModeBrownfield = "brownfield"
	ModeAdopted    = "adopted"
)

// AdoptedConfig configures whole-project adopted-mode verification (CP 4.9, Q8).
// Adopted projects build and test as-is inside the sandbox from a compilation
// database (and optional build_cmd), run with sanitizers and -fanalyzer, and
// carry no compliance tier or MISRA claim.
type AdoptedConfig struct {
	BuildCmd string            `json:"build_cmd,omitempty"`
	Compdb   string            `json:"compdb,omitempty"`
	TestCmd  string            `json:"test_cmd"`
	Env      map[string]string `json:"env,omitempty"`
}

// SizeBudget caps linked section and memory-region sizes in bytes.
type SizeBudget struct {
	Text    *uint64           `json:"text,omitempty"`
	ROData  *uint64           `json:"rodata,omitempty"`
	Data    *uint64           `json:"data,omitempty"`
	BSS     *uint64           `json:"bss,omitempty"`
	Regions map[string]uint64 `json:"regions,omitempty"`
}

// UnmarshalJSON rejects misspelled ceilings instead of silently uncapping them.
func (b *SizeBudget) UnmarshalJSON(data []byte) error {
	type fields SizeBudget
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode((*fields)(b)); err != nil {
		return fmt.Errorf("size_budget: %w", err)
	}
	return nil
}

// Manifest defines the Layer 0 contract for a single Tartarus C89 slice.
// BenchOracle selects the named T_BENCH result to compare against a reference.
// Sources replace the slice implementation behind the same C adapter.
// Command names one standalone executable relative to the slice.
type BenchOracle struct {
	Sources            []string `json:"sources,omitempty"`
	Command            []string `json:"command,omitempty"`
	MinThroughputRatio *float64 `json:"min_throughput_ratio,omitempty"`
	Workload           string   `json:"workload"`
}

func (o BenchOracle) Minimum() float64 {
	if o.MinThroughputRatio != nil {
		return *o.MinThroughputRatio
	}
	return 1.0
}

// Strip complete literals and block comments before checking the boundary of
// the generated declaration. The selected C compiler checks the expression.
var staticCheckLiterals = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|/\*.*?\*/`)

func validStaticCheckExpression(expr string) bool {
	if strings.ContainsAny(expr, "\r\n\x00") || strings.Contains(expr, "??") {
		return false
	}
	expr = staticCheckLiterals.ReplaceAllStringFunc(expr, func(token string) string {
		if token[0] == '/' {
			return " "
		}
		return "0"
	})
	if strings.TrimSpace(expr) == "" || strings.ContainsAny(expr, `#;\"`) ||
		strings.Contains(expr, "/*") || strings.Contains(expr, "//") {
		return false
	}
	var closing []rune
	for _, ch := range expr {
		switch ch {
		case '(':
			closing = append(closing, ')')
		case '[':
			closing = append(closing, ']')
		case '{':
			closing = append(closing, '}')
		case ')', ']', '}':
			if len(closing) == 0 || closing[len(closing)-1] != ch {
				return false
			}
			closing = closing[:len(closing)-1]
		}
	}
	return len(closing) == 0
}

type StaticCheck struct {
	Expr string            `json:"expr"`
	Why  string            `json:"why"`
	When map[string]string `json:"when,omitempty"`
}

type Manifest struct {
	SchemaVersion   int    `json:"schema_version"`
	TartarusVersion string `json:"tartarus_version,omitempty"`
	Name            string `json:"name"`
	Mode            string `json:"mode"`
	Triage          string `json:"triage"`
	Purpose         string `json:"purpose"`
	Env             string `json:"env"`
	Concurrency     string `json:"concurrency"`
	Memory          string `json:"memory"`
	// CP 3.1 (schema_version 2) fields. All omitempty: a v1 manifest, or a v2
	// manifest that leaves them out, marshals exactly as it did before.
	Compliance       string          `json:"compliance,omitempty"`
	ComplianceReason string          `json:"compliance_reason,omitempty"`
	Kind             string          `json:"kind,omitempty"`
	Targets          []string        `json:"targets,omitempty"`
	IncludeDirs      []string        `json:"include_dirs,omitempty"`
	Defines          []string        `json:"defines,omitempty"`
	ForeignDialect   string          `json:"foreign_dialect,omitempty"`
	QuarantineCaps   *QuarantineCaps `json:"quarantine_caps,omitempty"`
	LegacyOracle     *LegacyOracle   `json:"legacy_oracle,omitempty"`
	Header           string          `json:"header"`
	Sources          []string        `json:"sources"`
	// CP 6.5: SourceWhen gives a source a lane predicate (the static_checks
	// "when" keys): the source is compiled only on lanes whose registry
	// record matches every key, e.g. {"t_u64_native.c": {"u64_backend":
	// "native"}}. Parse-only tools (lint, the lock, cppcheck) still see it.
	SourceWhen map[string]map[string]string `json:"source_when,omitempty"`
	// CP 7.13: TreeSources names isolated assembly in the Tartarus arch tree
	// (arch/<os>/<name>.<arch>.S, e.g. core/t_os's generated OS-call thunks)
	// that the slice links on the lanes its source_when predicate selects.
	// Every entry needs a predicate; the lock pins each file's bytes
	// (tree_source_hashes) and the export copies the selected ones.
	TreeSources []string         `json:"tree_sources,omitempty"`
	Generated   []GeneratedEntry `json:"generated,omitempty"`
	Tests       []string         `json:"tests"`
	TestExit    map[string]int   `json:"test_exit,omitempty"`
	// CP 8.21a: open_at_halt declares, per test program, how many t_os
	// handles the program leaves open on purpose at t_os_halt (1..13). A
	// run whose t_os_halt report disagrees is T-L4-HANDLE-LEAK.
	OpenAtHalt      map[string]int   `json:"open_at_halt,omitempty"`
	BenchOracle     *BenchOracle     `json:"bench_oracle,omitempty"`
	Benches         []string         `json:"benches,omitempty"`
	TaintSanitizers SanitizerNames   `json:"taint_sanitizers,omitempty"`
	Deps            []string         `json:"deps,omitempty"`
	FormalHarnesses []string         `json:"formal_harnesses,omitempty"`
	FormalModels    []string         `json:"formal_models,omitempty"`
	StaticChecks    []StaticCheck    `json:"static_checks,omitempty"`
	SiteSalts       map[string]int   `json:"site_salts,omitempty"`
	NegativeProbes  []NegativeProbe  `json:"negative_probes,omitempty"`
	CleanRoom       *CleanRoomConfig `json:"clean_room,omitempty"`
	Adopted         *AdoptedConfig   `json:"adopted,omitempty"`
	// CP 4.11: executable-level differential oracle (schema v2 only).
	SizeBudget *SizeBudget `json:"size_budget,omitempty"`
	// CP 9.10 (Q27): optional per-slice cumulative stack budget in bytes
	// (schema v2 only, positive integer, never above the profile ceiling).
	StackBudget        *int        `json:"stack_budget,omitempty"`
	ExecOracle         *ExecOracle `json:"exec_oracle,omitempty"`
	CBMCUnwind         int         `json:"cbmc_unwind,omitempty"`
	UnverifiedBoundary string      `json:"unverified_boundary"`
	// CP 9.13m: the exported functions that no proof can reach.
	ProofGaps []ProofGap `json:"proof_gaps,omitempty"`
	// CP 9.14a: what the slice's own assembly functions may write.
	AsmWrites     asmframe.Frames `json:"asm_writes,omitempty"`
	MaxRetries    int             `json:"max_retries"`
	MaxAmendments int             `json:"max_amendments"`
	// CP 7.19: the L4-spill workload or fault backend (schema v2 only).
	Spill        *SpillConfig  `json:"spill,omitempty"`
	ResolvedDeps []ResolvedDep `json:"-"`
	// SpillDeps are the spill block's deps not already in ResolvedDeps,
	// resolved for the L4-spill program only (CP 7.19).
	SpillDeps   []ResolvedDep `json:"-"`
	AssertSites *sites.Table  `json:"-"`
	// Dir is the slice directory the manifest was loaded from (CP 6.11:
	// lets a build link t_rtmath_f64.c only for a slice that calls
	// t_f64_sum). Not serialised, so it is not part of the canonical hash.
	Dir string `json:"-"`
}

// Storage policies (CP 7.1, Q39: no permits, no heap). no_alloc: fixed
// arrays only, no containers. static: typed static-capacity containers and
// t_arena over caller-supplied storage, resident only. paged: static plus
// paged page spaces (CP 7.4), which may spill on hosted lanes under the lane
// policy. None of them needs a permit.
const (
	MemoryNoAlloc = "no_alloc"
	MemoryStatic  = "static"
	MemoryPaged   = "paged"
	// MemoryExplicitAllocator is the pre-Q39 heap policy. Greenfield slices
	// reject it; adopted projects (no compliance claim) keep it.
	MemoryExplicitAllocator = "explicit_allocator"
	// MemoryMechanism is the compliant-mechanism catalogue entry (CP 2.14)
	// that replaces every heap policy.
	MemoryMechanism = "mech-static-containers"
)

// legacyMemory maps each removed storage policy to the value tartarus
// upgrade writes in its place: all of them become static, whose containers
// and t_arena replace the heap (mech-static-containers).
var legacyMemory = map[string]string{
	MemoryExplicitAllocator: MemoryStatic,
	"arena":                 MemoryStatic,
	"pool":                  MemoryStatic,
}

// UpgradeMemoryPolicy returns the storage policy tartarus upgrade writes in
// place of a removed one, and false for a value that needs no change.
func UpgradeMemoryPolicy(mem string) (string, bool) {
	next, ok := legacyMemory[mem]
	return next, ok
}

// IsContainerMemory reports a storage policy that admits containers.
func IsContainerMemory(mem string) bool {
	return mem == MemoryStatic || mem == MemoryPaged
}

// ValidateMemoryPolicy accepts exactly no_alloc, static and paged. A removed
// policy is refused with the compliant mechanism that replaces it and the
// upgrade command that rewrites it.
func ValidateMemoryPolicy(mem string) error {
	switch mem {
	case MemoryNoAlloc, MemoryStatic, MemoryPaged:
		return nil
	}
	if next, ok := legacyMemory[mem]; ok {
		return fmt.Errorf("memory %q was removed (Q39: no heap, no permits): use %q, whose typed static-capacity containers and t_arena over caller-supplied storage replace it (compliant-mechanism catalogue %s, docs/misra/mechanisms.md#%s); run 'tartarus upgrade <dir> --to 0.4.0' to rewrite the manifest and stamps",
			mem, next, MemoryMechanism, MemoryMechanism)
	}
	return fmt.Errorf("invalid memory %q (expected no_alloc, static or paged)", mem)
}

// LoadManifest reads, normalizes defaults, and validates tartarus.json inside sliceDir.
func LoadManifest(sliceDir string) (*Manifest, error) {
	return loadManifest(sliceDir, true, false)
}

// LoadManifestLegacy is LoadManifest for tartarus upgrade and the mechanical
// re-pin (CP 7.1): a greenfield manifest that still declares a removed
// storage policy (explicit_allocator, arena, pool) is validated as the
// policy upgrade will write, but keeps its declared value, so the lock it
// was pinned under still verifies.
func LoadManifestLegacy(sliceDir string) (*Manifest, error) {
	return loadManifest(sliceDir, true, true)
}

// LoadManifestInSandbox is LoadManifest for tartarus-runner, where only the
// slice (and its deps) is mounted: clean_room spec and evidence paths point at
// repository-level docs outside the mount, so they are checked for shape only.
// The host CLI resolves them against the repository (L0-cleanroom-spec).
func LoadManifestInSandbox(sliceDir string) (*Manifest, error) {
	return loadManifest(sliceDir, false, false)
}

func loadManifest(sliceDir string, resolveHostPaths, legacyMemory bool) (*Manifest, error) {
	path := filepath.Join(sliceDir, ManifestFilename)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ManifestFilename, err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", ManifestFilename, err)
	}
	if err := checkNoDeviations(sliceDir, data); err != nil {
		return nil, err
	}
	if err := checkNoMisraClaim(data, m.EffectiveCompliance()); err != nil {
		return nil, err
	}
	if m.MaxRetries == 0 {
		m.MaxRetries = DefaultMaxRetries
	}
	if m.MaxAmendments == 0 {
		m.MaxAmendments = DefaultMaxAmendments
	}
	declared := m.Memory
	if legacyMemory && !(m.Mode == ModeAdopted && declared == MemoryExplicitAllocator) {
		if next, ok := UpgradeMemoryPolicy(declared); ok {
			m.Memory = next
		}
	}
	if err := m.validate(sliceDir, resolveHostPaths); err != nil {
		return nil, err
	}
	if err := checkManifestFlagFields(data, m.EffectiveCompliance()); err != nil {
		return nil, err
	}
	if err := checkManifestKeys(data); err != nil {
		return nil, err
	}
	m.Memory = declared
	m.Dir = sliceDir
	return &m, nil
}

// validateLimits holds the two budgets of a slice below a ceiling (CP 9.13i): a
// limit that its author can set to any number is none.
func (m *Manifest) validateLimits() error {
	if m.MaxRetries < 1 || m.MaxAmendments < 0 {
		return fmt.Errorf("invalid retry/amendment limits")
	}
	if m.MaxRetries > DefaultMaxRetries {
		return fmt.Errorf("max_retries is %d; it may be at most %d", m.MaxRetries, DefaultMaxRetries)
	}
	if ceiling := max(amendmentsCeiling, len(m.AllSources())); m.MaxAmendments > ceiling {
		return fmt.Errorf("max_amendments is %d; it may be at most %d for this slice (%d, or one for each source file)", m.MaxAmendments, ceiling, amendmentsCeiling)
	}
	return nil
}

// runtimeHeaderRe and stdHeaderRe match the runtime's own headers and those of
// the C standard library, in any case: DOS and Windows do not tell them apart.
var (
	runtimeHeaderRe = regexp.MustCompile(`(?i)^tartarus\w*\.h$`)
	stdHeaderRe     = regexp.MustCompile(`(?i)^(?:assert|complex|ctype|errno|fenv|float|inttypes|iso646|limits|locale|math|setjmp|signal|std(?:align|arg|atomic|bit|bool|ckdint|def|int|io|lib|noreturn)|string|tgmath|threads|time|uchar|wchar|wctype)\.h$`)
)

// refuseHarnessHeaders refuses a slice that holds a file which the compilers
// would read in place of the runtime's or the system's: its folders are searched
// first, so a tartarus.h whose t_assert does nothing would pass every gate
// (CP 9.13i). Foreign code in quarantine may bring its own stdint.h.
func (m *Manifest) refuseHarnessHeaders(sliceDir string) error {
	dirs := map[string]bool{".": true}
	for _, f := range slices.Concat([]string{m.Header}, m.AllSources(), m.Tests, m.GeneratedHeaders(), m.SpillFiles(), m.FormalModels, m.FormalHarnesses, m.Benches) {
		dirs[filepath.Dir(filepath.Clean(f))] = true
	}
	for dir := range dirs {
		entries, err := os.ReadDir(filepath.Join(sliceDir, dir))
		if err != nil {
			continue // a folder that is not there holds no header; its files are missed elsewhere
		}
		for _, e := range entries {
			if runtimeHeaderRe.MatchString(e.Name()) || m.Triage != "foreign_quarantine" && stdHeaderRe.MatchString(e.Name()) {
				return fmt.Errorf("%s: a slice may not hold a file with the name of a runtime or standard header, which every compiler would read instead", filepath.ToSlash(filepath.Join(dir, e.Name())))
			}
		}
	}
	return nil
}

func validateRelPath(sliceDir, rel string) error {
	if strings.TrimSpace(rel) == "" {
		return fmt.Errorf("empty file path")
	}
	if filepath.IsAbs(rel) {
		return fmt.Errorf("path %q must be relative to slice directory", rel)
	}
	if strings.Contains(rel, ":") {
		return fmt.Errorf("path %q holds a colon, which no file name on Windows can", rel)
	}
	clean := filepath.Clean(rel)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path %q escapes slice directory", rel)
	}
	full := filepath.Join(sliceDir, clean)
	absSlice, err := filepath.Abs(sliceDir)
	if err != nil {
		return err
	}
	absFile, err := filepath.Abs(full)
	if err != nil {
		return err
	}
	if absFile != absSlice && !strings.HasPrefix(absFile, absSlice+string(filepath.Separator)) {
		return fmt.Errorf("path %q resolves outside slice directory", rel)
	}
	if _, err := os.Stat(full); err != nil {
		return fmt.Errorf("file %q: %w", rel, err)
	}
	return nil
}

func isValidSourceExt(rel string, allowCpp bool) bool {
	if strings.HasSuffix(rel, ".c") {
		return true
	}
	if allowCpp && (strings.HasSuffix(rel, ".cpp") || strings.HasSuffix(rel, ".cc") || strings.HasSuffix(rel, ".cxx")) {
		return true
	}
	return false
}

func validateRelDir(sliceDir, rel string) error {
	if err := validateRelPath(sliceDir, rel); err != nil {
		return err
	}
	info, err := os.Stat(filepath.Join(sliceDir, filepath.Clean(rel)))
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("include_dir %q is not a directory", rel)
	}
	return nil
}

func isAllowedOracleCFlag(flag string) bool {
	if flag == "" || strings.ContainsAny(flag, " \t\r\n;|&$`\"'\\<>@") {
		return false
	}
	switch flag {
	case "-O0", "-O1", "-O2", "-lm", "-lpthread":
		return true
	}
	if strings.HasPrefix(flag, "-D") && len(flag) > 2 && !strings.Contains(flag[2:], "/") {
		return true
	}
	if strings.HasPrefix(flag, "-U") && len(flag) > 2 && !strings.Contains(flag[2:], "/") {
		return true
	}
	if strings.HasPrefix(flag, "-Wno-") && len(flag) > 5 {
		return true
	}
	return false
}

// Validate checks schema fields, enums, and referenced file paths.
func (m *Manifest) Validate(sliceDir string) error {
	return m.validate(sliceDir, true)
}

func (m *Manifest) validate(sliceDir string, resolveHostPaths bool) error {
	if err := m.validateSourceWhenAt(sliceDir); err != nil {
		return err
	}
	for i, check := range m.StaticChecks {
		if !validStaticCheckExpression(check.Expr) {
			return fmt.Errorf("static_checks[%d].expr must be a nonempty single-line expression with balanced delimiters", i)
		}
		if strings.TrimSpace(check.Why) == "" {
			return fmt.Errorf("static_checks[%d].why must explain the check", i)
		}
		for key := range check.When {
			if _, ok := (lanes.Lane{}).Field(key); !ok {
				return fmt.Errorf("static_checks[%d].when: unknown lane field %q", i, key)
			}
		}
		if err := validateAlternatives(fmt.Sprintf("static_checks[%d].when", i), check.When); err != nil {
			return err
		}
	}
	if m.SchemaVersion != ManifestSchemaV1 && m.SchemaVersion != ManifestSchemaV2 {
		return fmt.Errorf("unsupported schema_version %d (expected 1 or 2)", m.SchemaVersion)
	}
	// CP 3.1: the v2 fields are never valid in a v1 manifest. Reject them up front
	// so an author who copies a v2 stanza into a v1 file is told exactly what to fix.
	if m.SchemaVersion < ManifestSchemaV2 {
		v2Only := []struct {
			name string
			set  bool
		}{
			{"taint_sanitizers", m.TaintSanitizers != nil},
			{"compliance", m.Compliance != ""},
			{"compliance_reason", m.ComplianceReason != ""},
			{"kind", m.Kind != ""},
			{"targets", len(m.Targets) > 0},
			{"include_dirs", len(m.IncludeDirs) > 0},
			{"defines", len(m.Defines) > 0},
			{"negative_probes", len(m.NegativeProbes) > 0},
			{"benches", len(m.Benches) > 0 || m.BenchOracle != nil},
			{"clean_room", m.CleanRoom != nil},
			{"generated", len(m.Generated) > 0},
			{"adopted", m.Adopted != nil || m.Mode == ModeAdopted},
			{"exec_oracle", m.ExecOracle != nil},
			{"size_budget", m.SizeBudget != nil},
			{"stack_budget", m.StackBudget != nil},
			{"source_when", len(m.SourceWhen) > 0},
			{"test_exit", len(m.TestExit) > 0},
			{"open_at_halt", len(m.OpenAtHalt) > 0},
			{"tree_sources", len(m.TreeSources) > 0},
			{"spill", m.Spill != nil},
			{"formal_models", len(m.FormalModels) > 0},
		}
		for _, f := range v2Only {
			if f.set {
				return fmt.Errorf("field %q requires schema_version 2 (manifest declares schema_version %d)", f.name, m.SchemaVersion)
			}
		}
	}
	if err := m.validateSanitizers(sliceDir, resolveHostPaths); err != nil {
		return err
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("manifest 'name' is required")
	}
	switch m.Mode {
	case ModeGreenfield, ModeBrownfield, ModeAdopted:
	default:
		return fmt.Errorf("invalid mode %q (expected greenfield, brownfield, or adopted)", m.Mode)
	}
	if m.Mode == ModeAdopted {
		if len(m.Benches) > 0 || m.BenchOracle != nil {
			return fmt.Errorf("benches require a contract-locked slice")
		}
		return m.validateAdopted(sliceDir, resolveHostPaths)
	}
	if m.Adopted != nil {
		return fmt.Errorf("adopted config is only allowed when mode is 'adopted'")
	}
	switch m.Triage {
	case "tartarus_core", "extract_core", "foreign_quarantine":
	default:
		return fmt.Errorf("invalid triage %q", m.Triage)
	}
	if strings.TrimSpace(m.Purpose) == "" {
		return fmt.Errorf("manifest 'purpose' is required")
	}
	switch m.Env {
	case "freestanding", "hosted", "kernel":
	default:
		return fmt.Errorf("invalid env %q (expected freestanding, hosted, or kernel)", m.Env)
	}
	switch m.Concurrency {
	case "pure", "concurrent":
	default:
		return fmt.Errorf("invalid concurrency %q (expected pure or concurrent)", m.Concurrency)
	}
	if err := ValidateMemoryPolicy(m.Memory); err != nil {
		return err
	}
	// CP 3.1: declare a compliance tier (default portable), justify it when it is
	// not portable, and validate the v2-only contract fields.
	if m.Triage == "foreign_quarantine" && m.Compliance != "" {
		return fmt.Errorf("compliance %q is forbidden when triage is 'foreign_quarantine': quarantining a slice forfeits its compliance tier", m.Compliance)
	}
	if m.Triage == "foreign_quarantine" && len(m.StaticChecks) > 0 {
		return fmt.Errorf("static_checks are not compiled when triage is 'foreign_quarantine': put them into the slice that calls it")
	}
	compliance := m.EffectiveCompliance()
	if !ValidCompliance(compliance) {
		return fmt.Errorf("invalid compliance %q (expected one of %s)", m.Compliance, strings.Join(ComplianceNames, ", "))
	}
	if compliance == CompliancePortable {
		if m.ComplianceReason != "" {
			return fmt.Errorf("compliance_reason is forbidden when compliance is %q", CompliancePortable)
		}
	} else if len(strings.TrimSpace(m.ComplianceReason)) < 10 {
		return fmt.Errorf("compliance %q requires compliance_reason of at least 10 characters explaining the non-portability", compliance)
	}
	if err := m.validateStackBudget(); err != nil {
		return err
	}
	if kind := m.EffectiveKind(); !containsString(ManifestKinds, kind) {
		return fmt.Errorf("invalid kind %q (expected library, executable, or kernel_image)", m.Kind)
	}
	for _, tgt := range m.Targets {
		if !targetNameRe.MatchString(tgt) {
			return fmt.Errorf("invalid target %q (expected to match ^[a-z0-9][a-z0-9_-]*$)", tgt)
		}
	}
	// CP 3.3: a well-formed target must also name a registered lane.
	if err := lanes.ValidateTargets(m.Targets); err != nil {
		return err
	}
	for _, idir := range m.IncludeDirs {
		if err := validateRelDir(sliceDir, idir); err != nil {
			return fmt.Errorf("include_dir: %w", err)
		}
	}
	for _, def := range m.Defines {
		if err := validateDefine(def, compliance == CompliancePortable); err != nil {
			return err
		}
	}
	if m.ForeignDialect != "" {
		if m.Triage != "foreign_quarantine" {
			return fmt.Errorf("foreign_dialect is only allowed when triage is 'foreign_quarantine'")
		}
		if !ValidDialect(m.ForeignDialect) {
			return fmt.Errorf("invalid foreign_dialect %q (expected one of %s)", m.ForeignDialect, strings.Join(DialectNames, ", "))
		}
	}
	if m.QuarantineCaps != nil {
		if m.Triage != "foreign_quarantine" {
			return fmt.Errorf("quarantine_caps is only allowed when triage is 'foreign_quarantine'")
		}
		if m.QuarantineCaps.MaxShellLOC < 0 || m.QuarantineCaps.MaxFuncLines < 0 || m.QuarantineCaps.MaxComplexity < 0 {
			return fmt.Errorf("quarantine_caps limits must be non-negative")
		}
		if m.QuarantineCaps.MaxShellLOC > HardCeilingQuarantineShellLOC {
			return fmt.Errorf("quarantine_caps.max_shell_loc %d exceeds hard ceiling %d",
				m.QuarantineCaps.MaxShellLOC, HardCeilingQuarantineShellLOC)
		}
		if m.QuarantineCaps.MaxFuncLines > HardCeilingQuarantineFuncLines {
			return fmt.Errorf("quarantine_caps.max_func_lines %d exceeds hard ceiling %d",
				m.QuarantineCaps.MaxFuncLines, HardCeilingQuarantineFuncLines)
		}
		if m.QuarantineCaps.MaxComplexity > HardCeilingQuarantineComplexity {
			return fmt.Errorf("quarantine_caps.max_complexity %d exceeds hard ceiling %d",
				m.QuarantineCaps.MaxComplexity, HardCeilingQuarantineComplexity)
		}
	}
	if m.LegacyOracle != nil {
		if m.Mode != "brownfield" {
			return fmt.Errorf("legacy_oracle is only allowed when mode is 'brownfield'")
		}
		if m.LegacyOracle.Dialect != "" && !ValidDialect(m.LegacyOracle.Dialect) {
			return fmt.Errorf("invalid legacy_oracle.dialect %q (expected one of %s)", m.LegacyOracle.Dialect, strings.Join(DialectNames, ", "))
		}
		if len(m.LegacyOracle.Sources) == 0 {
			return fmt.Errorf("legacy_oracle requires at least one source file")
		}
		for _, os := range m.LegacyOracle.Sources {
			if err := validateRelPath(sliceDir, os); err != nil {
				return fmt.Errorf("legacy_oracle source: %w", err)
			}
			if !isValidSourceExt(os, true) {
				return fmt.Errorf("legacy_oracle source %q must have .c, .cc, or .cpp extension", os)
			}
		}
		for _, idir := range m.LegacyOracle.IncludeDirs {
			if err := validateRelDir(sliceDir, idir); err != nil {
				return fmt.Errorf("legacy_oracle include_dir: %w", err)
			}
		}
		if compliance == CompliancePortable {
			if macro, _, ok := FindFeatureTestMacroInFlags(m.LegacyOracle.CFlags); ok {
				return &FeatureMacroError{Macro: macro, Where: "legacy_oracle.cflags"}
			}
		}
		for _, cf := range m.LegacyOracle.CFlags {
			if !isAllowedOracleCFlag(cf) {
				return fmt.Errorf("legacy_oracle cflag %q is not allowlisted", cf)
			}
		}
	}
	if m.ExecOracle != nil {
		if err := validateExecOracle(sliceDir, m.ExecOracle); err != nil {
			return err
		}
	}
	if m.CleanRoom != nil {
		if err := validateCleanRoomConfig(sliceDir, m.CleanRoom, resolveHostPaths); err != nil {
			return err
		}
	}
	if kind := m.EffectiveKind(); !containsString(ManifestKinds, kind) {
		return fmt.Errorf("invalid kind %q (expected library, executable, or kernel_image)", m.Kind)
	}
	for _, tgt := range m.Targets {
		if !targetNameRe.MatchString(tgt) {
			return fmt.Errorf("invalid target %q (expected to match ^[a-z0-9][a-z0-9_-]*$)", tgt)
		}
	}
	if err := lanes.ValidateTargets(m.Targets); err != nil {
		return err
	}
	for _, idir := range m.IncludeDirs {
		if err := validateRelDir(sliceDir, idir); err != nil {
			return fmt.Errorf("include_dir: %w", err)
		}
	}
	for _, def := range m.Defines {
		if err := validateDefine(def, false); err != nil {
			return err
		}
	}
	if m.Header != "" {
		if err := validateRelPath(sliceDir, m.Header); err != nil {
			return fmt.Errorf("header: %w", err)
		}
	}
	for _, s := range m.Sources {
		if err := validateRelPath(sliceDir, s); err != nil {
			return fmt.Errorf("source: %w", err)
		}
	}
	for _, t := range m.Tests {
		if err := validateRelPath(sliceDir, t); err != nil {
			return fmt.Errorf("test: %w", err)
		}
	}
	if err := m.validateNegativeProbes(sliceDir); err != nil {
		return err
	}
	if err := m.validateSpill(sliceDir); err != nil {
		return err
	}
	if strings.TrimSpace(m.UnverifiedBoundary) == "" {
		return fmt.Errorf("manifest 'unverified_boundary' is required")
	}
	if err := m.validateProofGaps(); err != nil {
		return err
	}
	if err := m.validateAsmWrites(); err != nil {
		return err
	}
	if err := m.validateLimits(); err != nil {
		return err
	}
	if err := validateRelPath(sliceDir, m.Header); err != nil {
		return fmt.Errorf("header: %w", err)
	}
	if err := m.refuseHarnessHeaders(sliceDir); err != nil {
		return err
	}
	isCxx := IsCxxTier(m.EffectiveCompliance())
	if isCxx {
		if !strings.HasSuffix(m.Header, ".hpp") && !strings.HasSuffix(m.Header, ".hh") && !strings.HasSuffix(m.Header, ".h") {
			return fmt.Errorf("header %q must have .hpp, .hh, or .h extension for C++ tier %s", m.Header, m.EffectiveCompliance())
		}
	} else if !strings.HasSuffix(m.Header, ".h") {
		return fmt.Errorf("header %q must have .h extension", m.Header)
	}
	allowCppSources := m.Triage == "foreign_quarantine" || isCxx
	if err := m.validateGenerated(sliceDir, isCxx, allowCppSources); err != nil {
		return err
	}
	if len(m.AllSources()) == 0 {
		return fmt.Errorf("manifest requires at least one source file")
	}
	for _, s := range m.Sources {
		if err := validateRelPath(sliceDir, s); err != nil {
			return fmt.Errorf("source: %w", err)
		}
		if IsAsmSource(s) && m.Triage == "foreign_quarantine" {
			return fmt.Errorf("source %q: isolated assembly is not allowed in a foreign_quarantine slice", s)
		}
		if IsAsmSource(s) {
			// CP 3.4 (Q39, D10): isolated assembly is a source, assembled per
			// lane and kept out of the C-only gates.
			if err := m.validateAsmSource(s); err != nil {
				return err
			}
			continue
		}
		if isCxx {
			if !strings.HasSuffix(s, ".cpp") && !strings.HasSuffix(s, ".cc") && !strings.HasSuffix(s, ".cxx") {
				return fmt.Errorf("source %q must have .cpp, .cc, or .cxx extension for C++ tier %s (no .c sources)", s, m.EffectiveCompliance())
			}
		} else if !isValidSourceExt(s, allowCppSources) {
			if allowCppSources {
				return fmt.Errorf("source %q must have .c, .cc, or .cpp extension", s)
			}
			return fmt.Errorf("source %q must have .c extension", s)
		}
	}
	// CP 7.13: tree sources, after the v2-only fields and the slice sources.
	if err := m.validateTreeSources(); err != nil {
		return err
	}
	if len(m.Tests) == 0 {
		return fmt.Errorf("manifest requires at least one test file")
	}
	if err := m.validateTestPrograms(); err != nil {
		return err
	}
	for _, t := range m.Tests {
		if err := validateRelPath(sliceDir, t); err != nil {
			return fmt.Errorf("test: %w", err)
		}
		if isCxx {
			if !strings.HasSuffix(t, ".cpp") && !strings.HasSuffix(t, ".cc") && !strings.HasSuffix(t, ".cxx") {
				return fmt.Errorf("test %q must have .cpp, .cc, or .cxx extension for C++ tier %s", t, m.EffectiveCompliance())
			}
		} else if !strings.HasSuffix(t, ".c") {
			return fmt.Errorf("test %q must have .c extension", t)
		}
	}
	if err := m.validateBenches(sliceDir); err != nil {
		return err
	}

	for _, fh := range m.FormalHarnesses {
		if err := validateRelPath(sliceDir, fh); err != nil {
			return fmt.Errorf("formal_harness: %w", err)
		}
		if isCxx {
			if !strings.HasSuffix(fh, ".cpp") && !strings.HasSuffix(fh, ".cc") && !strings.HasSuffix(fh, ".cxx") {
				return fmt.Errorf("formal_harness %q must have .cpp, .cc, or .cxx extension for C++ tier %s", fh, m.EffectiveCompliance())
			}
		} else if !strings.HasSuffix(fh, ".c") {
			return fmt.Errorf("formal_harness %q must have .c extension", fh)
		}
	}
	if err := m.validateFormalModels(sliceDir); err != nil {
		return err
	}
	if err := m.validateNegativeProbes(sliceDir); err != nil {
		return err
	}
	if err := m.validateSpill(sliceDir); err != nil {
		return err
	}
	if m.CBMCUnwind < 0 {
		return fmt.Errorf("cbmc_unwind must be non-negative")
	}
	if len(m.Deps) > 0 {
		seenDeps := make(map[string]struct{}, len(m.Deps))
		for _, dep := range m.Deps {
			if strings.TrimSpace(dep) == "" {
				return fmt.Errorf("dep path cannot be empty")
			}
			if strings.ContainsRune(dep, '\x00') {
				return fmt.Errorf("dep path %q contains NUL byte", dep)
			}
			if filepath.IsAbs(dep) {
				return fmt.Errorf("dep path %q must be relative to slice directory", dep)
			}
			cleanDep := filepath.Clean(dep)
			if cleanDep == "." {
				return fmt.Errorf("dep path %q cannot reference the slice itself", dep)
			}
			if _, dup := seenDeps[cleanDep]; dup {
				return fmt.Errorf("duplicate dep path %q", dep)
			}
			seenDeps[cleanDep] = struct{}{}
		}
	}
	if sliceDir != "" {
		if err := CheckTierRatchet(sliceDir, m); err != nil {
			return err
		}
	}
	return nil
}

// ValidCompliance reports whether name is one of the sixteen compliance tiers.
func ValidCompliance(name string) bool {
	return containsString(ComplianceNames, name)
}

// ValidDialect reports whether name is in the unified dialect enum.
func ValidDialect(name string) bool {
	return containsString(DialectNames, name)
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// IsAdopted reports whether m declares adopted mode (CP 4.9, Q8).
func (m *Manifest) IsAdopted() bool {
	return m != nil && m.Mode == ModeAdopted
}

// EffectiveCompliance returns the declared tier, or portable when omitted.
// Adopted-mode projects with no declared compliance carry no tier and return "".
func (m *Manifest) EffectiveCompliance() string {
	if m == nil {
		return CompliancePortable
	}
	if m.Compliance == "" {
		if m.Mode == ModeAdopted {
			return ""
		}
		return CompliancePortable
	}
	return m.Compliance
}

// validateAdopted enforces the Layer 0 contract for mode="adopted" (CP 4.9, Q8):
// adopted projects never receive a compliance tier or MISRA claim, require an
// adopted config with test_cmd and either compdb or build_cmd, and may omit
// single-slice header/sources/tests (their TUs come from compile_commands.json).
func (m *Manifest) validateAdopted(sliceDir string, resolveHostPaths bool) error {
	if m.Triage != "" && m.Triage != "adopted" {
		return fmt.Errorf("invalid triage %q for mode 'adopted' (expected empty or 'adopted')", m.Triage)
	}
	if strings.TrimSpace(m.Purpose) == "" {
		return fmt.Errorf("manifest 'purpose' is required")
	}
	if m.Env != "" {
		switch m.Env {
		case "freestanding", "hosted", "kernel":
		default:
			return fmt.Errorf("invalid env %q (expected freestanding, hosted, or kernel)", m.Env)
		}
	}
	if m.Concurrency != "" {
		switch m.Concurrency {
		case "pure", "concurrent":
		default:
			return fmt.Errorf("invalid concurrency %q (expected pure or concurrent)", m.Concurrency)
		}
	}
	if m.Memory != "" {
		// Adopted code carries no compliance claim (Q8), so its legacy heap
		// policy stays valid; the Q39 storage policies are accepted too.
		if m.Memory != MemoryExplicitAllocator {
			if err := ValidateMemoryPolicy(m.Memory); err != nil {
				return err
			}
		}
	}
	if m.Compliance != "" {
		return fmt.Errorf("compliance %q is forbidden when mode is 'adopted': adopted projects carry no compliance tier or MISRA claim", m.Compliance)
	}
	if err := m.validateStackBudget(); err != nil {
		return err
	}
	if m.ComplianceReason != "" {
		return fmt.Errorf("compliance_reason is forbidden when mode is 'adopted'")
	}
	if m.ForeignDialect != "" {
		return fmt.Errorf("foreign_dialect is only allowed when triage is 'foreign_quarantine'")
	}
	if m.QuarantineCaps != nil {
		return fmt.Errorf("quarantine_caps is only allowed when triage is 'foreign_quarantine'")
	}
	if m.LegacyOracle != nil {
		return fmt.Errorf("legacy_oracle is only allowed when mode is 'brownfield'")
	}
	if m.ExecOracle != nil {
		return fmt.Errorf("exec_oracle is not allowed when mode is 'adopted'")
	}
	if m.SizeBudget != nil {
		return fmt.Errorf("size_budget requires a contract-locked slice")
	}
	if m.CleanRoom != nil {
		if err := validateCleanRoomConfig(sliceDir, m.CleanRoom, resolveHostPaths); err != nil {
			return err
		}
	}
	if kind := m.EffectiveKind(); !containsString(ManifestKinds, kind) {
		return fmt.Errorf("invalid kind %q (expected library, executable, or kernel_image)", m.Kind)
	}
	for _, tgt := range m.Targets {
		if !targetNameRe.MatchString(tgt) {
			return fmt.Errorf("invalid target %q (expected to match ^[a-z0-9][a-z0-9_-]*$)", tgt)
		}
	}
	if err := lanes.ValidateTargets(m.Targets); err != nil {
		return err
	}
	for _, idir := range m.IncludeDirs {
		if err := validateRelDir(sliceDir, idir); err != nil {
			return fmt.Errorf("include_dir: %w", err)
		}
	}
	for _, def := range m.Defines {
		if err := validateDefine(def, false); err != nil {
			return err
		}
	}
	if m.Header != "" {
		if err := validateRelPath(sliceDir, m.Header); err != nil {
			return fmt.Errorf("header: %w", err)
		}
	}
	for _, s := range m.Sources {
		if err := validateRelPath(sliceDir, s); err != nil {
			return fmt.Errorf("source: %w", err)
		}
	}
	for _, t := range m.Tests {
		if err := validateRelPath(sliceDir, t); err != nil {
			return fmt.Errorf("test: %w", err)
		}
	}
	if err := m.validateFormalModels(sliceDir); err != nil {
		return err
	}
	if err := m.validateNegativeProbes(sliceDir); err != nil {
		return err
	}
	if err := m.validateSpill(sliceDir); err != nil {
		return err
	}
	if m.Adopted == nil {
		return fmt.Errorf("mode 'adopted' requires an 'adopted' config block with test_cmd and compdb or build_cmd")
	}
	if strings.TrimSpace(m.Adopted.TestCmd) == "" {
		return fmt.Errorf("adopted.test_cmd is required")
	}
	if strings.TrimSpace(m.Adopted.Compdb) == "" && strings.TrimSpace(m.Adopted.BuildCmd) == "" {
		return fmt.Errorf("adopted requires either adopted.compdb or adopted.build_cmd")
	}
	if strings.TrimSpace(m.Adopted.Compdb) != "" {
		if err := validateRelPath(sliceDir, m.Adopted.Compdb); err != nil {
			return fmt.Errorf("adopted.compdb: %w", err)
		}
	}
	for k, v := range m.Adopted.Env {
		if !isCIdentifier(k) {
			return fmt.Errorf("adopted.env key %q must be a valid environment variable identifier", k)
		}
		if strings.ContainsRune(v, '\x00') {
			return fmt.Errorf("adopted.env[%q] contains NUL byte", k)
		}
	}
	if strings.TrimSpace(m.UnverifiedBoundary) == "" {
		return fmt.Errorf("manifest 'unverified_boundary' is required")
	}
	if err := m.validateProofGaps(); err != nil {
		return err
	}
	if err := m.validateAsmWrites(); err != nil {
		return err
	}
	if err := m.validateLimits(); err != nil {
		return err
	}
	if len(m.Deps) > 0 {
		seenDeps := make(map[string]struct{}, len(m.Deps))
		for _, dep := range m.Deps {
			if strings.TrimSpace(dep) == "" {
				return fmt.Errorf("dep path cannot be empty")
			}
			if strings.ContainsRune(dep, '\x00') {
				return fmt.Errorf("dep path %q contains NUL byte", dep)
			}
			if filepath.IsAbs(dep) {
				return fmt.Errorf("dep path %q must be relative to slice directory", dep)
			}
			cleanDep := filepath.Clean(dep)
			if cleanDep == "." {
				return fmt.Errorf("dep path %q cannot reference the slice itself", dep)
			}
			if _, dup := seenDeps[cleanDep]; dup {
				return fmt.Errorf("duplicate dep path %q", dep)
			}
			seenDeps[cleanDep] = struct{}{}
		}
	}
	if sliceDir != "" {
		if err := CheckTierRatchet(sliceDir, m); err != nil {
			return err
		}
	}
	return nil
}

// EffectiveKind returns the declared kind, or library when omitted.
func (m *Manifest) EffectiveKind() string {
	if m.Kind == "" {
		return "library"
	}
	return m.Kind
}

// isCIdentifier reports whether s is a C identifier ([A-Za-z_][A-Za-z0-9_]*).
func isCIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
		case i > 0 && c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}

// validateDefine accepts NAME or NAME=VALUE with NAME a C identifier.
// Portable (Tier 0) slices take no defines at all (U2, CP 5.12a): a -D switch
// is a macro constant T-L1-OBJ-MACRO-ENUM never sees, and Tier 0 constants are
// typed C (an enum or a typed const object). This replaces the narrower
// feature-test/reserved-name list of Q39b.
func validateDefine(def string, portable bool) error {
	parts := strings.SplitN(def, "=", 2)
	name := parts[0]
	if !isCIdentifier(name) {
		return fmt.Errorf("define %q must be NAME or NAME=VALUE with NAME a C identifier", def)
	}
	if len(parts) == 2 {
		value := parts[1]
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("define %q has an empty value", def)
		}
		if strings.ContainsAny(value, " \t\r\n") {
			return fmt.Errorf("define %q value must not contain whitespace", def)
		}
	}
	if portable {
		if macro, ok := FeatureTestMacroFromDefine(def); ok {
			return &FeatureMacroError{Macro: macro, Where: "manifest defines"}
		}
		return fmt.Errorf("define %q: portable (Tier 0) slices take no defines; write the constant as an enum or a typed const (T-L1-OBJ-MACRO-ENUM)", def)
	}
	return nil
}

// AsmArches are the architectures a `<name>.<arch>.S` source may name (CP 3.4;
// i386 from CP 7.13a, the i386-gcc lane's asm_arch; sparc64 from CP 7.13e,
// the 64-bit SPARC lanes'). A lane links the assembly whose token equals its
// asm_arch fact (SourceOnLaneFacts).
var AsmArches = []string{"x86_64", "i386", "sparc", "sparc64", "aarch64", "riscv64", "thumb"}

// DOSAsmArches are the conventions a `<name>.<arch>.asm` source may name: the
// DOS lanes assemble with wasm, not GNU as, and the 16-bit large model and the
// 32-bit flat model pass arguments and return in different ways (CP 9.14).
var DOSAsmArches = []string{lanes.AsmArchDOS16, lanes.AsmArchDOS32}

// IsAsmSource reports whether a slice source is isolated assembly (`.S` or `.asm`).
func IsAsmSource(rel string) bool {
	return strings.HasSuffix(rel, ".S") || strings.HasSuffix(rel, ".asm")
}

// AsmArch returns the arch a source is written for: the `<arch>` token of
// `<name>.<arch>.S` or `<name>.<arch>.asm`, or "" for a C source or a bad name.
func AsmArch(rel string) string {
	base, arches := path.Base(filepath.ToSlash(rel)), AsmArches
	if strings.HasSuffix(base, ".asm") {
		arches = DOSAsmArches
	} else if !strings.HasSuffix(base, ".S") {
		return ""
	}
	parts := strings.Split(strings.TrimSuffix(base, path.Ext(base)), ".")
	if len(parts) < 2 || parts[0] == "" || !slices.Contains(arches, parts[len(parts)-1]) {
		return ""
	}
	return parts[len(parts)-1]
}

// IsDOSArch reports whether an arch token is a convention of DOS.
func IsDOSArch(arch string) bool { return slices.Contains(DOSAsmArches, arch) }

// AsmStem is an assembly source without its arch and suffix: "k/t" of
// k/t.x86_64.S. The files of one stem are one implementation, a file for each
// machine or convention.
func AsmStem(rel string) string {
	rel = filepath.ToSlash(rel)
	return strings.TrimSuffix(strings.TrimSuffix(rel, path.Ext(rel)), "."+AsmArch(rel))
}

// HasAsmSources reports whether any slice source is isolated assembly.
func (m *Manifest) HasAsmSources() bool {
	for _, s := range m.AllSources() {
		if IsAsmSource(s) {
			return true
		}
	}
	return false
}

// DOSOnlyTargets reports whether targets is non-empty and names only DOS lanes.
func (m *Manifest) DOSOnlyTargets() bool {
	if len(m.Targets) == 0 {
		return false
	}
	for _, t := range m.Targets {
		if t != lanes.LaneDOS16 && t != lanes.LaneDOS32 {
			return false
		}
	}
	return true
}

// validateAsmSource checks the name of assembly source s and, for DOS, the
// files beside it (CP 9.14): L2-dos runs every slice in both conventions, so
// neither may be missing, and a slice that other machines build too has to
// bring their file, or DOS would be the only place where the code exists.
func (m *Manifest) validateAsmSource(s string) error {
	dos := strings.HasSuffix(s, ".asm")
	if AsmArch(s) == "" {
		if dos {
			return fmt.Errorf("source %q: a DOS assembly file must be named <name>.%s.asm (large model) or <name>.%s.asm (flat model): they are two calling conventions", s, lanes.AsmArchDOS16, lanes.AsmArchDOS32)
		}
		return fmt.Errorf("source %q: an assembly file must be named <name>.<arch>.S with arch one of %s", s, strings.Join(AsmArches, ", "))
	}
	if !dos {
		return nil
	}
	stem, unix := AsmStem(s), m.DOSOnlyTargets()
	missing := slices.Clone(DOSAsmArches)
	for _, o := range m.AllSources() {
		if !IsAsmSource(o) || AsmStem(o) != stem {
			continue
		}
		unix = unix || strings.HasSuffix(o, ".S")
		if strings.HasSuffix(o, ".asm") {
			missing = slices.DeleteFunc(missing, func(a string) bool { return a == AsmArch(o) })
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("source %q needs %s.%s.asm beside it: L2-dos runs both DOS conventions", s, path.Base(stem), missing[0])
	}
	if !unix {
		return fmt.Errorf("source %q: there is no %s.<arch>.S beside it, and targets does not say that every target is %s or %s", s, path.Base(stem), lanes.LaneDOS16, lanes.LaneDOS32)
	}
	return nil
}

// HasCppSources reports whether any slice source uses C++ extensions (.cpp/.cc/.cxx).
func (m *Manifest) HasCppSources() bool {
	for _, s := range m.AllSources() {
		if strings.HasSuffix(s, ".cpp") || strings.HasSuffix(s, ".cc") || strings.HasSuffix(s, ".cxx") {
			return true
		}
	}
	return false
}

// IsTartarusOwnedGenerator reports whether tool names a Tartarus-owned
// generator (e.g. "tartarus gen", "tartarus-gen", "/usr/local/bin/tartarus gen",
// "tartarus_gen"). Q7 forbids quarantining Tartarus-owned generated code; it
// must pass its slice's declared tier.
func IsTartarusOwnedGenerator(tool string) bool {
	fields := strings.Fields(strings.TrimSpace(tool))
	if len(fields) == 0 {
		return false
	}
	head := strings.ToLower(filepath.Base(strings.ReplaceAll(fields[0], "\\", "/")))
	if head == "tartarus" || head == "tartarusgen" {
		return true
	}
	for _, sep := range []string{"-", "_", "."} {
		if strings.HasPrefix(head, "tartarus"+sep) {
			return true
		}
	}
	return false
}

// validateFormalModels validates optional CBMC-only C reference models
// declared in formal_models (CP 9.5, A1): each path must be a relative .c file
// under the slice directory, unique, and disjoint from sources/tests/harnesses/benches.
func (m *Manifest) validateFormalModels(sliceDir string) error {
	if len(m.FormalModels) == 0 {
		return nil
	}
	used := make(map[string]bool)
	if m.Header != "" {
		used[relKey(m.Header)] = true
	}
	for _, group := range [][]string{m.AllSources(), m.Tests, m.FormalHarnesses, m.Benches, m.TreeSources} {
		for _, f := range group {
			used[relKey(f)] = true
		}
	}
	if m.LegacyOracle != nil {
		for _, f := range m.LegacyOracle.Sources {
			used[relKey(f)] = true
		}
	}
	if m.BenchOracle != nil {
		for _, f := range m.BenchOracle.Sources {
			used[relKey(f)] = true
		}
	}
	if m.Spill != nil {
		for _, f := range m.SpillSources() {
			used[relKey(f)] = true
		}
	}
	for _, np := range m.NegativeProbes {
		if np.File != "" {
			used[relKey(np.File)] = true
		}
	}
	seen := make(map[string]bool, len(m.FormalModels))
	for _, fm := range m.FormalModels {
		if err := validateRelPath(sliceDir, fm); err != nil {
			return fmt.Errorf("formal_models: %w", err)
		}
		if !strings.HasSuffix(fm, ".c") {
			return fmt.Errorf("formal_models %q must have .c extension", fm)
		}
		key := relKey(fm)
		if seen[key] {
			return fmt.Errorf("duplicate formal_models entry %q", fm)
		}
		if used[key] {
			return fmt.Errorf("formal_models %q overlaps header, sources, tests, formal_harnesses, or benches", fm)
		}
		seen[key] = true
	}
	return nil
}

// validateBenches checks that each standalone C benchmark has its own entry file.
func (m *Manifest) validateBenches(sliceDir string) error {
	if o := m.BenchOracle; o != nil {
		if len(m.Benches) == 0 || (len(o.Sources) == 0) == (len(o.Command) == 0) {
			return fmt.Errorf("bench_oracle requires benches and exactly one of sources or command")
		}
		if len(o.Command) > 1 {
			return fmt.Errorf("bench_oracle command must name one standalone executable without arguments")
		}
		if strings.TrimSpace(o.Workload) == "" || !(o.Minimum() >= 1.0) {
			return fmt.Errorf("bench_oracle requires a workload and a minimum throughput ratio of at least 1.0")
		}
		paths := o.Sources
		if len(o.Command) > 0 {
			paths = o.Command[:1]
		}
		seen := make(map[string]bool)
		for _, file := range paths {
			if err := validateRelPath(sliceDir, file); err != nil {
				return fmt.Errorf("bench_oracle: %w", err)
			}
			full := filepath.Join(sliceDir, file)
			resolved, err := filepath.EvalSymlinks(full)
			if err != nil {
				return fmt.Errorf("resolve bench_oracle %q: %w", file, err)
			}
			root, err := filepath.EvalSymlinks(sliceDir)
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, resolved)
			if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return fmt.Errorf("bench_oracle file %q escapes slice directory", file)
			}
			info, err := os.Stat(resolved)
			if err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("bench_oracle file %q must be regular", file)
			}
			if len(o.Command) > 0 && info.Mode()&0111 == 0 {
				return fmt.Errorf("bench_oracle command %q must be executable", file)
			}
			key := relKey(file)
			if seen[key] || (len(o.Sources) > 0 && filepath.Ext(key) != ".c") {
				return fmt.Errorf("invalid or duplicate bench_oracle source %q", file)
			}
			seen[key] = true
		}
	}
	if len(m.Benches) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	for _, group := range [][]string{m.AllSources(), m.Tests, m.FormalHarnesses} {
		for _, file := range group {
			seen[relKey(file)] = true
		}
	}
	for _, file := range m.Benches {
		if err := validateRelPath(sliceDir, file); err != nil {
			return fmt.Errorf("bench: %w", err)
		}
		key := relKey(file)
		if filepath.Ext(key) != ".c" {
			return fmt.Errorf("bench %q must have .c extension", file)
		}
		if seen[key] {
			return fmt.Errorf("bench %q also appears in another source list or is duplicated", file)
		}
		seen[key] = true
	}
	return nil
}

// relKey normalizes a relative path using forward slashes across all OSes so
// backslash-delimited paths from Windows cannot split lock or dedupe keys on Linux.
func relKey(p string) string {
	return path.Clean(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"))
}

// IsGeneratedHeaderExt reports whether a path uses a C or C++ header extension.
func IsGeneratedHeaderExt(p string) bool {
	return strings.HasSuffix(p, ".h") || strings.HasSuffix(p, ".hpp") ||
		strings.HasSuffix(p, ".hh") || strings.HasSuffix(p, ".hxx")
}

func (m *Manifest) validateGenerated(sliceDir string, isCxx, allowCppSources bool) error {
	if len(m.Generated) == 0 {
		return nil
	}
	seenOut := make(map[string]bool)
	nonGenTestOrFormal := make(map[string]string, len(m.Tests)+len(m.FormalHarnesses))
	for _, tf := range m.Tests {
		nonGenTestOrFormal[filepath.ToSlash(filepath.Clean(tf))] = "tests"
	}
	for _, fh := range m.FormalHarnesses {
		nonGenTestOrFormal[filepath.ToSlash(filepath.Clean(fh))] = "formal_harnesses"
	}
	for i, g := range m.Generated {
		if strings.TrimSpace(g.Tool) == "" {
			return fmt.Errorf("generated[%d]: tool is required", i)
		}
		if strings.TrimSpace(g.Version) == "" {
			return fmt.Errorf("generated[%d]: version is required", i)
		}
		if strings.TrimSpace(g.Command) == "" {
			return fmt.Errorf("generated[%d]: command is required", i)
		}
		if len(g.Inputs) == 0 && !(IsTartarusOwnedGenerator(g.Tool) && IsTartarusOwnedGenerator(g.Command)) {
			return fmt.Errorf("generated[%d]: at least one input file is required (only Tartarus-owned generators naming tartarus in both tool and command may omit file inputs)", i)
		}
		if len(g.Outputs) == 0 {
			return fmt.Errorf("generated[%d]: at least one output file is required", i)
		}
		if m.Triage == "foreign_quarantine" && (IsTartarusOwnedGenerator(g.Tool) || IsTartarusOwnedGenerator(g.Command)) {
			return fmt.Errorf("generated[%d]: Tartarus-owned generator %q may never be quarantined (Q7); generated outputs must pass the slice's declared tier", i, g.Tool)
		}
		seenIn := make(map[string]bool, len(g.Inputs))
		for _, in := range g.Inputs {
			if err := validateRelPath(sliceDir, in); err != nil {
				return fmt.Errorf("generated[%d] input: %w", i, err)
			}
			key := relKey(in)
			if seenIn[key] {
				return fmt.Errorf("generated[%d]: duplicate input %q", i, in)
			}
			seenIn[key] = true
		}
		for _, out := range g.Outputs {
			if err := validateRelPath(sliceDir, out); err != nil {
				return fmt.Errorf("generated[%d] output: %w", i, err)
			}
			key := relKey(out)
			if seenOut[key] {
				return fmt.Errorf("generated[%d]: duplicate generated output %q", i, out)
			}
			if where, bad := nonGenTestOrFormal[key]; bad {
				return fmt.Errorf("generated[%d]: output %q may not also be listed in %s", i, out, where)
			}
			seenOut[key] = true
			if IsGeneratedHeaderExt(out) {
				if !allowCppSources && !strings.HasSuffix(out, ".h") {
					return fmt.Errorf("generated[%d] output %q: C++ header extension is not allowed for tier %s", i, out, m.EffectiveCompliance())
				}
				continue
			}
			if IsAsmSource(out) {
				if m.Triage == "foreign_quarantine" {
					return fmt.Errorf("generated[%d] output %q: isolated assembly is not allowed in a foreign_quarantine slice", i, out)
				}
				if err := m.validateAsmSource(out); err != nil {
					return fmt.Errorf("generated[%d] output: %w", i, err)
				}
				continue
			}
			if isCxx {
				if !strings.HasSuffix(out, ".cpp") && !strings.HasSuffix(out, ".cc") && !strings.HasSuffix(out, ".cxx") {
					return fmt.Errorf("generated[%d] output %q must have .cpp, .cc, or .cxx extension for C++ tier %s (no .c sources)", i, out, m.EffectiveCompliance())
				}
			} else if !isValidSourceExt(out, allowCppSources) {
				if allowCppSources {
					return fmt.Errorf("generated[%d] output %q must have .c, .cc, .cpp, or header extension", i, out)
				}
				return fmt.Errorf("generated[%d] output %q must have .c or .h extension", i, out)
			}
		}
	}
	return nil
}

// UpsertGenerated adds or updates a generated[] entry in m. If an existing
// entry has the exact same normalized output set and tool, it is replaced in
// place; if outputs partially overlap or belong to a different tool, an error
// is returned so an unrelated generator entry is never silently clobbered.
func (m *Manifest) UpsertGenerated(entry GeneratedEntry) error {
	if len(entry.Outputs) == 0 {
		return fmt.Errorf("generated entry requires at least one output")
	}
	if entry.Inputs == nil {
		entry.Inputs = []string{}
	}
	newSet := make(map[string]bool, len(entry.Outputs))
	cleanedOutputs := make([]string, 0, len(entry.Outputs))
	for _, out := range entry.Outputs {
		raw := strings.TrimSpace(out)
		key := relKey(raw)
		if raw == "" || key == "." || key == ".." || strings.HasPrefix(key, "../") || strings.HasPrefix(key, "/") || filepath.IsAbs(raw) {
			return fmt.Errorf("generated entry has invalid output path %q", out)
		}
		if newSet[key] {
			return fmt.Errorf("generated entry contains duplicate output %q", out)
		}
		newSet[key] = true
		cleanedOutputs = append(cleanedOutputs, key)
	}
	entry.Outputs = cleanedOutputs
	newTool := strings.TrimSpace(entry.Tool)
	for i, existing := range m.Generated {
		exSet := generatedOutputKeySet(existing.Outputs)
		if !generatedOutputSetsOverlap(newSet, exSet) {
			continue
		}
		if sameGeneratedOutputSet(newSet, exSet) && strings.TrimSpace(existing.Tool) == newTool {
			m.Generated[i] = entry
			return nil
		}
		return fmt.Errorf("generated outputs %v conflict with existing generated[%d] (%s: %v)",
			entry.Outputs, i, existing.Tool, existing.Outputs)
	}
	m.Generated = append(m.Generated, entry)
	return nil
}

func generatedOutputKeySet(paths []string) map[string]bool {
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		set[relKey(p)] = true
	}
	return set
}

func generatedOutputSetsOverlap(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

func sameGeneratedOutputSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// WriteManifest atomically writes tartarus.json inside sliceDir.
func WriteManifest(sliceDir string, m *Manifest) error {
	if m == nil {
		return fmt.Errorf("cannot write nil manifest")
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(sliceDir, ManifestFilename+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	dst := filepath.Join(sliceDir, ManifestFilename)
	mode := os.FileMode(0o644)
	if st, err := os.Stat(dst); err == nil {
		mode = st.Mode().Perm()
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	if dirFD, err := os.Open(sliceDir); err == nil {
		_ = dirFD.Sync()
		_ = dirFD.Close()
	}
	return nil
}

// AllSources returns the deduplicated list of slice source files: hand-written
// sources followed by any non-header generated[] outputs not already listed.
func (m *Manifest) AllSources() []string {
	out := make([]string, 0, len(m.Sources)+len(m.Generated))
	seen := make(map[string]bool, len(m.Sources)+len(m.Generated))
	for _, s := range m.Sources {
		key := filepath.ToSlash(filepath.Clean(s))
		if !seen[key] {
			seen[key] = true
			out = append(out, s)
		}
	}
	for _, g := range m.Generated {
		for _, o := range g.Outputs {
			if IsGeneratedHeaderExt(o) {
				continue
			}
			key := filepath.ToSlash(filepath.Clean(o))
			if !seen[key] {
				seen[key] = true
				out = append(out, o)
			}
		}
	}
	return out
}

// validateSourceWhen checks source_when (CP 6.5; CP 7.13a): every key is a
// listed source, every predicate is nonempty and names selection facts only
// (lanes.SelectionFactKeys) with nonempty values, an assembly file's explicit
// asm_arch agrees with its name, and every conditional source is selected on
// at least one executing lane (a predicate no lane matches would silently
// drop the file; for assembly the predicate is checked as SourceInLaneSet
// does, so assembly for an arch no lane has yet may still be conditional).
func (m *Manifest) validateSourceWhen() error { return m.validateSourceWhenAt(m.Dir) }

// validateSourceWhenAt is validateSourceWhen with the slice directory the
// sources are read from (for seamBinding).
func (m *Manifest) validateSourceWhenAt(sliceDir string) error {
	allowed := map[string]bool{}
	for _, k := range lanes.SelectionFactKeys() {
		allowed[k] = true
	}
	listed := make(map[string]bool, len(m.Sources)+len(m.TreeSources))
	for _, s := range m.Sources {
		listed[filepath.ToSlash(filepath.Clean(s))] = true
	}
	inTree := make(map[string]bool, len(m.TreeSources))
	for _, s := range m.TreeSources {
		listed[filepath.ToSlash(filepath.Clean(s))] = true
		inTree[filepath.ToSlash(filepath.Clean(s))] = true
	}
	tests := make(map[string]bool, len(m.Tests))
	for _, t := range m.Tests {
		tests[filepath.ToSlash(filepath.Clean(t))] = true
	}
	keys := make([]string, 0, len(m.SourceWhen))
	for src := range m.SourceWhen {
		keys = append(keys, src)
	}
	sort.Strings(keys)
	for _, src := range keys {
		when := m.SourceWhen[src]
		key := filepath.ToSlash(filepath.Clean(src))
		if tests[key] && !listed[key] && !m.PerProgramTests() {
			return fmt.Errorf("source_when: test %q may carry a predicate only where each test is its own program (schema_version 2, greenfield)", src)
		}
		if !listed[key] && !tests[key] {
			return fmt.Errorf("source_when: %q is not listed in sources, tree_sources or tests", src)
		}
		if len(when) == 0 {
			return fmt.Errorf("source_when[%q] must name at least one lane field", src)
		}
		whenKeys := make([]string, 0, len(when))
		for key := range when {
			whenKeys = append(whenKeys, key)
		}
		sort.Strings(whenKeys)
		for _, key := range whenKeys {
			if !allowed[key] {
				return fmt.Errorf("source_when[%q]: unknown lane field %q (selection facts: %s)", src, key, strings.Join(lanes.SelectionFactKeys(), ", "))
			}
			if when[key] == "" {
				return fmt.Errorf("source_when[%q]: %s needs a nonempty value", src, key)
			}
			if strings.HasPrefix(key, lanes.OSDeclFactPrefix) && when[key] != lanes.OSDeclLibc && when[key] != lanes.OSDeclThunk {
				return fmt.Errorf("source_when[%q]: %s is %q, want %s or %s", src, key, when[key], lanes.OSDeclLibc, lanes.OSDeclThunk)
			}
		}
		if IsAsmSource(src) {
			if a, ok := when["asm_arch"]; ok && a != AsmArch(src) {
				return fmt.Errorf("source_when[%q]: asm_arch %q contradicts the file name, which selects asm_arch %q", src, a, AsmArch(src))
			}
		}
		if err := validateAlternatives(fmt.Sprintf("source_when[%q]", src), when); err != nil {
			return err
		}
		// CP 7.13: for a tree source (a generated OS-call thunk) the
		// os_decl.<fn> terms are left out of this check: a lane profile
		// (check --lane-profile) may give any posix lane either value, and
		// no shipped lane needs a thunk, so a thunk's predicate would
		// otherwise never match. Their values are checked above. A slice
		// source or test keeps the whole predicate (review B4), so one that
		// only a profile could select is still refused.
		//
		// CP 8.21b (Andrew 2026-12-15, signed ledger entry): the C binding
		// that replaced a thunk gets the same exemption, keyed to the table
		// and not to a name: only a source byte-identical to the binding
		// osgen generates for that seam function, with exactly its
		// predicate (seamBinding). Sunset: delete this when a libc-free
		// Linux lane selects every binding on a shipped lane; B4 then
		// applies in full.
		probeWhen := when
		if inTree[key] || m.seamBinding(sliceDir, key, when) {
			probeWhen = withoutOSDecl(when)
		}
		probe := &Manifest{SourceWhen: map[string]map[string]string{src: probeWhen}}
		selected := false
		for _, l := range lanes.All() {
			if l.Name != lanes.LaneAnalysis && probe.SourceInLaneSet(src, l) {
				selected = true
				break
			}
		}
		if !selected {
			return fmt.Errorf("source_when[%q]: no lane matches %v", src, when)
		}
	}
	return nil
}

// validateAlternatives checks the values of a predicate that name more than
// one lane value (CP 9.14, "dos16|dos32"): each alternative has to select an
// executing lane on its own, or it is a name nobody notices is wrong.
func validateAlternatives(where string, when map[string]string) error {
	for _, key := range slices.Sorted(maps.Keys(when)) {
		alts := lanes.Alternatives(when[key])
		if len(alts) < 2 {
			continue
		}
		seen := map[string]bool{}
		for _, alt := range alts {
			switch {
			case alt == "":
				return fmt.Errorf("%s: %s %q has an empty alternative", where, key, when[key])
			case seen[alt]:
				return fmt.Errorf("%s: %s %q: %s is listed twice", where, key, when[key], alt)
			}
			seen[alt] = true
			one := maps.Clone(when)
			one[key] = alt
			if !slices.ContainsFunc(lanes.All(), func(l lanes.Lane) bool { return l.Name != lanes.LaneAnalysis && l.Matches(one) }) {
				return fmt.Errorf("%s: no lane matches %s %q", where, key, alt)
			}
		}
	}
	return nil
}

// seamBinding reports whether src, in sliceDir, is osgen's C binding of a
// seam function (CP 8.21b) in the slice osgen writes to (by manifest name:
// the sandbox mounts the slice under another directory name): its content
// is exactly what osgen generates for
// that function at this manifest's tartarus_version, and when is exactly
// {os_backend: posix, os_decl.<fn>: thunk}. A hand-written or edited file,
// or any other predicate, does not qualify.
func (m *Manifest) seamBinding(sliceDir, src string, when map[string]string) bool {
	if sliceDir == "" || m.TartarusVersion == "" || m.Name != path.Base(osgen.SliceDir) {
		return false
	}
	for _, f := range osgen.Funcs {
		if src != path.Base(f.BindingPath()) {
			continue
		}
		if len(when) != 2 || when["os_backend"] != lanes.OSPosix || when[lanes.OSDeclFactPrefix+f.Decl] != lanes.OSDeclThunk {
			return false
		}
		got, err := os.ReadFile(filepath.Join(sliceDir, src))
		return err == nil && bytes.Equal(got, osgen.Binding(m.TartarusVersion, f))
	}
	return false
}

// withoutOSDecl is a predicate without its os_decl.<fn> terms.
func withoutOSDecl(when map[string]string) map[string]string {
	out := make(map[string]string, len(when))
	for k, v := range when {
		if !strings.HasPrefix(k, lanes.OSDeclFactPrefix) {
			out[k] = v
		}
	}
	return out
}

// SourceOnLaneFacts is the one decision function of the selection model
// (CP 7.13a): it reports whether a build for the lane with facts l compiles
// or links source s (as listed in sources). The effective predicate of a
// source is its source_when predicate (none: always true), and, for
// assembly, also asm_arch=<the arch token of its name> (an assembly file
// whose name carries no valid token is never selected). The zero Lane is
// the parse-only view, which sees every source.
func (m *Manifest) SourceOnLaneFacts(s string, l lanes.Lane) bool {
	if l.Name == "" {
		return true
	}
	if IsAsmSource(s) {
		a := AsmArch(s)
		if a == "" || l.AsmArch != a {
			return false
		}
	}
	when, conditional := m.SourceCondition(s)
	return !conditional || l.Matches(when)
}

// LaneCBackend reports whether C source s is the slice's own backend for the
// machine of lane l: its predicate names asm_arch, and the lane builds it.
func (m *Manifest) LaneCBackend(s string, l lanes.Lane) bool {
	when, _ := m.SourceCondition(s)
	return !IsAsmSource(s) && l.AsmArch != "" && when["asm_arch"] != "" && m.SourceOnLaneFacts(s, l)
}

// SourceInLaneSet reports whether s belongs to the file set of the lane with
// facts l: the files export ships and sourcePathOnLane asks about. It is
// SourceOnLaneFacts, except that assembly of every arch stays in the set
// when its own predicate holds (the decision is asked as if the lane had the
// file's arch), so an exported tree still carries every arch's assembly, as
// before CP 7.13a. Narrowing the export to the lane's own assembly is a
// separate, deliberate change (STATE.md, v0.4.1 candidates).
func (m *Manifest) SourceInLaneSet(s string, l lanes.Lane) bool {
	if IsAsmSource(s) && l.Name != "" {
		l.AsmArch = AsmArch(s)
	}
	return m.SourceOnLaneFacts(s, l)
}

// SourceOnLane is SourceInLaneSet for the lane called lane (CP 6.5): lane ""
// means every source (parse-only consumers); an unknown lane gets only the
// unconditional sources.
func (m *Manifest) SourceOnLane(s, lane string) bool {
	return m.SourceInLaneSet(s, lanes.Facts(lane))
}

// SourceCondition returns the source_when predicate of source s, if any.
func (m *Manifest) SourceCondition(s string) (map[string]string, bool) {
	key := filepath.ToSlash(filepath.Clean(s))
	for src, when := range m.SourceWhen {
		if filepath.ToSlash(filepath.Clean(src)) == key {
			return when, true
		}
	}
	return nil, false
}

// SourcesForLane returns AllSources() without the sources whose source_when
// predicate does not match lane (lane "" keeps them all): the lane's file
// set, SourcesForLaneFacts of the lane called lane.
func (m *Manifest) SourcesForLane(lane string) []string {
	return m.SourcesForLaneFacts(lanes.Facts(lane))
}

// SourcesForLaneFacts returns the sources in the file set of the lane with
// facts l (SourceInLaneSet), in AllSources order.
func (m *Manifest) SourcesForLaneFacts(l lanes.Lane) []string {
	all := m.AllSources()
	out := make([]string, 0, len(all))
	for _, s := range all {
		if m.SourceInLaneSet(s, l) {
			out = append(out, s)
		}
	}
	return out
}

// GeneratedHeaders returns deduplicated generated[] header outputs excluding m.Header.
func (m *Manifest) GeneratedHeaders() []string {
	if len(m.Generated) == 0 {
		return nil
	}
	headerKey := filepath.ToSlash(filepath.Clean(m.Header))
	seen := map[string]bool{headerKey: true}
	var out []string
	for _, g := range m.Generated {
		for _, o := range g.Outputs {
			if !IsGeneratedHeaderExt(o) {
				continue
			}
			key := filepath.ToSlash(filepath.Clean(o))
			if !seen[key] {
				seen[key] = true
				out = append(out, o)
			}
		}
	}
	return out
}

// GeneratedOutputPaths returns every cleaned relative path declared in generated[].outputs.
func (m *Manifest) GeneratedOutputPaths() []string {
	if len(m.Generated) == 0 {
		return nil
	}
	var out []string
	for _, g := range m.Generated {
		for _, o := range g.Outputs {
			out = append(out, filepath.ToSlash(filepath.Clean(o)))
		}
	}
	return out
}

// GeneratedForFile finds the GeneratedEntry that produces filePath when
// filePath resolves to a slice-relative output path (relative, ./-prefixed,
// container /workspace/src/<rel>, or sliceDir/<rel>). Paths outside the slice
// or in unrelated directories never match by bare basename.
func (m *Manifest) GeneratedForFile(sliceDir, filePath string) (GeneratedEntry, bool) {
	if len(m.Generated) == 0 || strings.TrimSpace(filePath) == "" {
		return GeneratedEntry{}, false
	}
	norm := filepath.ToSlash(filepath.Clean(filePath))
	if sliceDir != "" {
		sd := filepath.ToSlash(filepath.Clean(sliceDir))
		if strings.HasPrefix(norm, sd+"/") {
			norm = strings.TrimPrefix(norm, sd+"/")
		}
	}
	norm = strings.TrimPrefix(norm, "/workspace/src/")
	norm = strings.TrimPrefix(norm, "./")
	if strings.HasPrefix(norm, "/") || strings.HasPrefix(norm, "../") {
		return GeneratedEntry{}, false
	}

	for _, g := range m.Generated {
		for _, o := range g.Outputs {
			if filepath.ToSlash(filepath.Clean(o)) == norm {
				return g, true
			}
		}
	}
	return GeneratedEntry{}, false
}

// EffectiveForeignDialect returns the compiler standard for foreign_quarantine slices.
func (m *Manifest) EffectiveForeignDialect() string {
	if m.ForeignDialect != "" {
		return m.ForeignDialect
	}
	if m.HasCppSources() {
		return "c++17"
	}
	return "gnu11"
}

// EffectiveQuarantineCaps returns quarantine AST/size limits with Milestone 3 defaults.
func (m *Manifest) EffectiveQuarantineCaps() QuarantineCaps {
	caps := QuarantineCaps{
		MaxShellLOC:   DefaultQuarantineMaxShellLOC,
		MaxFuncLines:  DefaultQuarantineMaxFuncLines,
		MaxComplexity: DefaultQuarantineMaxComplexity,
	}
	if m.QuarantineCaps != nil {
		if m.QuarantineCaps.MaxShellLOC > 0 {
			caps.MaxShellLOC = m.QuarantineCaps.MaxShellLOC
		}
		if m.QuarantineCaps.MaxFuncLines > 0 {
			caps.MaxFuncLines = m.QuarantineCaps.MaxFuncLines
		}
		if m.QuarantineCaps.MaxComplexity > 0 {
			caps.MaxComplexity = m.QuarantineCaps.MaxComplexity
		}
	}
	return caps
}

// OracleHasCpp reports whether the legacy_oracle uses C++ sources or dialect.
func (m *Manifest) OracleHasCpp() bool {
	if m.LegacyOracle == nil {
		return false
	}
	if m.LegacyOracle.Dialect == "c++17" {
		return true
	}
	for _, s := range m.LegacyOracle.Sources {
		if strings.HasSuffix(s, ".cpp") || strings.HasSuffix(s, ".cc") {
			return true
		}
	}
	return false
}

// EffectiveOracleDialect returns the dialect used to build legacy_oracle sources.
func (m *Manifest) EffectiveOracleDialect() string {
	if m.LegacyOracle != nil && m.LegacyOracle.Dialect != "" {
		return m.LegacyOracle.Dialect
	}
	if m.OracleHasCpp() {
		return "c++17"
	}
	return "gnu11"
}

// EffectiveCBMCUnwind returns the configured CBMC unwind bound or default 16.
func (m *Manifest) EffectiveCBMCUnwind() int {
	if m.CBMCUnwind > 0 {
		return m.CBMCUnwind
	}
	return 16
}

// CanonicalHash computes a deterministic SHA-256 hash of the immutable contract metadata.
func (m *Manifest) CanonicalHash() (string, error) {
	payload, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

// FileSHA256 computes the SHA-256 hex digest of a file inside sliceDir.
func FileSHA256(sliceDir, relPath string) (string, error) {
	data, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(relPath)))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// Check resolved names, including shared dependencies reached by a second edge.
// Page policy owns the OS-facing part of the spill adapter; t_threads owns the
// parked OS thread pool boundary (Q25, CP 9.12).
func (m *Manifest) checkHostDependency(dep *Manifest) error {
	if m.EffectiveKind() == "executable" {
		return nil
	}
	switch dep.Name {
	case "t_os":
		switch m.Name {
		case "t_host", "t_spill", "t_page_policy", "t_threads":
			return nil
		}
	case "t_host":
	default:
		return nil
	}
	return fmt.Errorf("pure-core rule: %s cannot depend on %s without kind: executable", m.Name, dep.Name)
}

// StackProfileLabel returns the Q27 profile label ("kernel", "hosted", or
// "freestanding") used for stack ceilings and diagnostics (CP 9.10).
func (m *Manifest) StackProfileLabel() string {
	if m == nil {
		return "freestanding"
	}
	if m.Env == "kernel" || m.EffectiveCompliance() == ComplianceGNU11Kernel {
		return "kernel"
	}
	if m.Env == "hosted" {
		return "hosted"
	}
	return "freestanding"
}

// StackCeiling returns the Q27 worst-case cumulative stack ceiling in bytes
// for m's profile (4096 freestanding/kernel, 16384 hosted).
func (m *Manifest) StackCeiling() int {
	if m == nil {
		return StackCeilingFreestanding
	}
	if m.Env == "kernel" || m.EffectiveCompliance() == ComplianceGNU11Kernel {
		return StackCeilingKernel
	}
	if m.Env == "hosted" {
		return StackCeilingHosted
	}
	return StackCeilingFreestanding
}

// EffectiveStackBudget returns the manifest's stack_budget if set, otherwise
// the profile ceiling (Q27, CP 9.10).
func (m *Manifest) EffectiveStackBudget() int {
	if m != nil && m.StackBudget != nil && *m.StackBudget > 0 {
		return *m.StackBudget
	}
	return m.StackCeiling()
}

func (m *Manifest) validateStackBudget() error {
	if m.StackBudget == nil {
		return nil
	}
	if *m.StackBudget <= 0 {
		return fmt.Errorf("stack_budget must be a positive integer (got %d)", *m.StackBudget)
	}
	ceiling := m.StackCeiling()
	if *m.StackBudget > ceiling {
		return fmt.Errorf("stack_budget %d exceeds %s profile ceiling of %d bytes (Q27: slices may only lower their budget)",
			*m.StackBudget, m.StackProfileLabel(), ceiling)
	}
	return nil
}
