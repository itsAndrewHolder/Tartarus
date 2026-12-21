// Package atomgen reads arch/ops/atomics.json (CP 9.5, Assembly ruling A1)
// and generates:
//   - core/t_atomic/t_atomic.<arch>.S for each assembly ISA in the table,
//   - arch/linux/san/t_atomic_san.c (compiler-rt TSan/MSan/ASan hooks around
//     the real x86_64 assembly), and
//   - arch/ops/atomics_litmus.json (litmus inputs derived from the exact same
//     operation rows for the v0.4.1 memory-model lane).
package atomgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/itsAndrewHolder/Tartarus/arch"
)

//go:generate go run ./gen

// TablePath is the canonical repository-relative path of the ops table.
const TablePath = "arch/ops/atomics.json"

// LitmusPath is the generated litmus-inputs data file for v0.4.1 lane:litmus.
const LitmusPath = "arch/ops/atomics_litmus.json"

// SanWrapperPath returns the generated x86_64 sanitizer wrapper path for a
// given sanitizer profile ("asan", "msan", or "tsan"). Separate per-profile
// files keep arch/ 100% free of #if/#ifdef directives (TestPPAllowlist).
func SanWrapperPath(sanitizer string) string {
	return "arch/linux/san/t_atomic_" + sanitizer + ".c"
}

// SanProfiles lists the sanitizer profiles that receive generated wrappers.
var SanProfiles = []string{"asan", "msan", "tsan"}

// Param describes one C parameter of an atomic operation.
type Param struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Operation describes one row of the operations list.
type Operation struct {
	Name        string  `json:"name"`
	Symbol      string  `json:"symbol"`
	ModelSymbol string  `json:"model_symbol"`
	Order       string  `json:"order"`
	Kind        string  `json:"kind"`
	Ret         string  `json:"ret"`
	Params      []Param `json:"params"`
}

// ISA describes one target CPU's generated atomic assembly.
type ISA struct {
	Arch        string              `json:"arch"`
	MemoryModel string              `json:"memory_model"`
	LockFree    bool                `json:"lock_free"`
	Reason      string              `json:"reason"`
	Align       int                 `json:"align"`
	BSSBytes    []string            `json:"bss_bytes,omitempty"`
	Bodies      map[string][]string `json:"bodies"`
}

// DOSPolicy documents the non-assembly DOS C port-kit atomic path (A1).
type DOSPolicy struct {
	MemoryModel       string   `json:"memory_model"`
	LockFree          bool     `json:"lock_free"`
	PortKitFile       string   `json:"port_kit_file"`
	Intrinsics        []string `json:"intrinsics"`
	PreservesCallerIF bool     `json:"preserves_caller_if"`
	Note              string   `json:"note"`
}

// Table is arch/ops/atomics.json.
type Table struct {
	Schema     int         `json:"schema"`
	Doc        string      `json:"doc"`
	Slice      string      `json:"slice"`
	Type       string      `json:"type"`
	Operations []Operation `json:"operations"`
	ISAs       []ISA       `json:"isas"`
	DOS        DOSPolicy   `json:"dos"`
}

// SanWrap describes the sanitizer wrapping of the generated x86_64 atomic .S.
type SanWrap struct {
	Wrappers map[string]string
	Symbols  []string
	Raws     []string
}

var validOrders = map[string]bool{
	"relaxed": true,
	"acquire": true,
	"release": true,
	"acq_rel": true,
	"seq_cst": true,
}

var validKinds = map[string]bool{
	"load":  true,
	"store": true,
	"rmw":   true,
	"cas":   true,
	"fence": true,
}

// Parse decodes and validates an atomics machine-operations table.
func Parse(raw []byte) (*Table, error) {
	var t Table
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("atomgen: %w", err)
	}
	if t.Schema != 1 {
		return nil, fmt.Errorf("atomgen: schema %d, want 1", t.Schema)
	}
	if t.Slice == "" || t.Type == "" {
		return nil, fmt.Errorf("atomgen: slice and type are required")
	}
	if len(t.Operations) == 0 || len(t.ISAs) == 0 {
		return nil, fmt.Errorf("atomgen: operations and isas must be non-empty")
	}
	opSeen := make(map[string]bool, len(t.Operations))
	symSeen := make(map[string]bool, len(t.Operations))
	for _, op := range t.Operations {
		if op.Name == "" || op.Symbol == "" || op.ModelSymbol == "" || op.Ret == "" {
			return nil, fmt.Errorf("atomgen: incomplete operation %+v", op)
		}
		if opSeen[op.Name] || symSeen[op.Symbol] {
			return nil, fmt.Errorf("atomgen: duplicate operation %q", op.Name)
		}
		if !validOrders[op.Order] {
			return nil, fmt.Errorf("atomgen: operation %q has invalid order %q", op.Name, op.Order)
		}
		if !validKinds[op.Kind] {
			return nil, fmt.Errorf("atomgen: operation %q has invalid kind %q", op.Name, op.Kind)
		}
		opSeen[op.Name] = true
		symSeen[op.Symbol] = true
	}
	isaSeen := make(map[string]bool, len(t.ISAs))
	for _, isa := range t.ISAs {
		if isa.Arch == "" || isa.MemoryModel == "" || isa.Reason == "" {
			return nil, fmt.Errorf("atomgen: incomplete ISA %q", isa.Arch)
		}
		if isaSeen[isa.Arch] {
			return nil, fmt.Errorf("atomgen: duplicate ISA %q", isa.Arch)
		}
		isaSeen[isa.Arch] = true
		if len(isa.Bodies) != len(t.Operations) {
			return nil, fmt.Errorf("atomgen: ISA %s defines %d bodies, want %d", isa.Arch, len(isa.Bodies), len(t.Operations))
		}
		for _, op := range t.Operations {
			if len(isa.Bodies[op.Name]) == 0 {
				return nil, fmt.Errorf("atomgen: ISA %s missing body for %s", isa.Arch, op.Name)
			}
		}
	}
	if t.DOS.PortKitFile == "" || len(t.DOS.Intrinsics) == 0 {
		return nil, fmt.Errorf("atomgen: dos policy requires port_kit_file and intrinsics")
	}
	return &t, nil
}

// Load parses the embedded arch/ops/atomics.json table.
func Load() (*Table, error) {
	return Parse(arch.AtomicsOps)
}

// LoadFromRepo reads and parses arch/ops/atomics.json from repoRoot.
func LoadFromRepo(repoRoot string) (*Table, error) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(TablePath)))
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

// AsmPath returns the repository-relative path of the generated assembly file for arch.
func (t *Table) AsmPath(archName string) string {
	return t.Slice + "/t_atomic." + archName + ".S"
}

// Symbols returns the exported C symbol names in table order.
func (t *Table) Symbols() []string {
	out := make([]string, len(t.Operations))
	for i, op := range t.Operations {
		out[i] = op.Symbol
	}
	return out
}

// SanWrapX8664 returns the sanitizer wrap specification for the generated
// x86_64 atomic assembly file.
func SanWrapX8664() (SanWrap, error) {
	t, err := Load()
	if err != nil {
		return SanWrap{}, err
	}
	syms := t.Symbols()
	raws := make([]string, len(syms))
	for i, s := range syms {
		raws[i] = s + "_raw"
	}
	wrappers := make(map[string]string, len(SanProfiles)+1)
	for _, p := range SanProfiles {
		wrappers[p] = SanWrapperPath(p)
	}
	wrappers["asan_ubsan"] = SanWrapperPath("asan")
	return SanWrap{
		Wrappers: wrappers,
		Symbols:  syms,
		Raws:     raws,
	}, nil
}

// IsGeneratedAtomicX8664 reports whether asmPath has the exact bytes
// generated by this table for x86_64 (verified by content identity against
// arch/ops/atomics.json, never by slice name or basename alone).
func IsGeneratedAtomicX8664(asmPath string) bool {
	t, err := Load()
	if err != nil {
		return false
	}
	var want []byte
	for _, isa := range t.ISAs {
		if isa.Arch == "x86_64" {
			want = t.EmitAsm(isa)
			break
		}
	}
	if len(want) == 0 {
		return false
	}
	got, err := os.ReadFile(asmPath)
	if err != nil {
		return false
	}
	return bytes.Equal(got, want)
}

// SortedPaths returns the keys of files in sorted order.
func SortedPaths(files map[string][]byte) []string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}
