package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultMaxRetries    = 10
	DefaultMaxAmendments = 3
	ManifestFilename     = "tartarus.json"

	DefaultQuarantineMaxShellLOC   = 150
	DefaultQuarantineMaxFuncLines  = 40
	DefaultQuarantineMaxComplexity = 8

	HardCeilingQuarantineShellLOC   = 200
	HardCeilingQuarantineFuncLines  = 60
	HardCeilingQuarantineComplexity = 10
)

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

// Manifest defines the Layer 0 contract for a single Tartarus C89 slice.
type Manifest struct {
	SchemaVersion      int             `json:"schema_version"`
	TartarusVersion    string          `json:"tartarus_version,omitempty"`
	Name               string          `json:"name"`
	Mode               string          `json:"mode"`
	Triage             string          `json:"triage"`
	Purpose            string          `json:"purpose"`
	Env                string          `json:"env"`
	Concurrency        string          `json:"concurrency"`
	Memory             string          `json:"memory"`
	ForeignDialect     string          `json:"foreign_dialect,omitempty"`
	QuarantineCaps     *QuarantineCaps `json:"quarantine_caps,omitempty"`
	LegacyOracle       *LegacyOracle   `json:"legacy_oracle,omitempty"`
	Header             string          `json:"header"`
	Sources            []string        `json:"sources"`
	Tests              []string        `json:"tests"`
	Deps               []string        `json:"deps,omitempty"`
	FormalHarnesses    []string        `json:"formal_harnesses,omitempty"`
	CBMCUnwind         int             `json:"cbmc_unwind,omitempty"`
	UnverifiedBoundary string          `json:"unverified_boundary"`
	MaxRetries         int             `json:"max_retries"`
	MaxAmendments      int             `json:"max_amendments"`
	ResolvedDeps       []ResolvedDep   `json:"-"`
}

// LoadManifest reads, normalizes defaults, and validates tartarus.json inside sliceDir.
func LoadManifest(sliceDir string) (*Manifest, error) {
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
	if m.MaxRetries == 0 {
		m.MaxRetries = DefaultMaxRetries
	}
	if m.MaxAmendments == 0 {
		m.MaxAmendments = DefaultMaxAmendments
	}
	if err := m.Validate(sliceDir); err != nil {
		return nil, err
	}
	return &m, nil
}

func validateRelPath(sliceDir, rel string) error {
	if strings.TrimSpace(rel) == "" {
		return fmt.Errorf("empty file path")
	}
	if filepath.IsAbs(rel) {
		return fmt.Errorf("path %q must be relative to slice directory", rel)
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
	if allowCpp && (strings.HasSuffix(rel, ".cpp") || strings.HasSuffix(rel, ".cc")) {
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
	if m.SchemaVersion != 1 {
		return fmt.Errorf("unsupported schema_version %d (expected 1)", m.SchemaVersion)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("manifest 'name' is required")
	}
	switch m.Mode {
	case "greenfield", "brownfield":
	default:
		return fmt.Errorf("invalid mode %q (expected greenfield or brownfield)", m.Mode)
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
	case "freestanding", "hosted":
	default:
		return fmt.Errorf("invalid env %q (expected freestanding or hosted)", m.Env)
	}
	switch m.Concurrency {
	case "pure", "concurrent":
	default:
		return fmt.Errorf("invalid concurrency %q (expected pure or concurrent)", m.Concurrency)
	}
	switch m.Memory {
	case "no_alloc", "explicit_allocator":
	default:
		return fmt.Errorf("invalid memory %q (expected no_alloc or explicit_allocator)", m.Memory)
	}
	if m.ForeignDialect != "" {
		if m.Triage != "foreign_quarantine" {
			return fmt.Errorf("foreign_dialect is only allowed when triage is 'foreign_quarantine'")
		}
		switch m.ForeignDialect {
		case "c99", "c11", "gnu11", "c++17":
		default:
			return fmt.Errorf("invalid foreign_dialect %q (expected c99, c11, gnu11, or c++17)", m.ForeignDialect)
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
		switch m.LegacyOracle.Dialect {
		case "", "c99", "c11", "gnu99", "gnu11", "c++17":
		default:
			return fmt.Errorf("invalid legacy_oracle.dialect %q", m.LegacyOracle.Dialect)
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
		for _, cf := range m.LegacyOracle.CFlags {
			if !isAllowedOracleCFlag(cf) {
				return fmt.Errorf("legacy_oracle cflag %q is not allowlisted", cf)
			}
		}
	}
	if strings.TrimSpace(m.UnverifiedBoundary) == "" {
		return fmt.Errorf("manifest 'unverified_boundary' is required")
	}
	if m.MaxRetries < 1 || m.MaxAmendments < 0 {
		return fmt.Errorf("invalid retry/amendment limits")
	}
	if err := validateRelPath(sliceDir, m.Header); err != nil {
		return fmt.Errorf("header: %w", err)
	}
	if !strings.HasSuffix(m.Header, ".h") {
		return fmt.Errorf("header %q must have .h extension", m.Header)
	}
	if len(m.Sources) == 0 {
		return fmt.Errorf("manifest requires at least one source file")
	}
	allowCppSources := m.Triage == "foreign_quarantine"
	for _, s := range m.Sources {
		if err := validateRelPath(sliceDir, s); err != nil {
			return fmt.Errorf("source: %w", err)
		}
		if !isValidSourceExt(s, allowCppSources) {
			if allowCppSources {
				return fmt.Errorf("source %q must have .c, .cc, or .cpp extension", s)
			}
			return fmt.Errorf("source %q must have .c extension", s)
		}
	}
	if len(m.Tests) == 0 {
		return fmt.Errorf("manifest requires at least one test file")
	}
	for _, t := range m.Tests {
		if err := validateRelPath(sliceDir, t); err != nil {
			return fmt.Errorf("test: %w", err)
		}
		if !strings.HasSuffix(t, ".c") {
			return fmt.Errorf("test %q must have .c extension", t)
		}
	}
	for _, fh := range m.FormalHarnesses {
		if err := validateRelPath(sliceDir, fh); err != nil {
			return fmt.Errorf("formal_harness: %w", err)
		}
		if !strings.HasSuffix(fh, ".c") {
			return fmt.Errorf("formal_harness %q must have .c extension", fh)
		}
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
	return nil
}

// HasCppSources reports whether any slice source uses C++ extensions (.cpp/.cc).
func (m *Manifest) HasCppSources() bool {
	for _, s := range m.Sources {
		if strings.HasSuffix(s, ".cpp") || strings.HasSuffix(s, ".cc") {
			return true
		}
	}
	return false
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
