package gates

import (
	"context"
	"debug/elf"
	"debug/pe"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

const sizeGate = "L4-size"

// sizeRun receives measurements while the producing lanes still own their
// temporary artifacts. Workers never rebuild a binary for an executable lane.
type sizeRun struct {
	budget *contract.SizeBudget
	mu     sync.Mutex
	sizes  []diag.LaneSize
	diags  []diag.Diagnostic
}

func sizeDiagnostic(rule, message string) diag.Diagnostic {
	return diag.Diagnostic{Gate: sizeGate, Tool: "tartarus-runner", RuleID: rule, Severity: "error", Message: message}
}

func (r *sizeRun) record(lane string, size diag.LaneSize, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.diags = append(r.diags, sizeDiagnostic("T-L4-SIZE-MEASURE", fmt.Sprintf("%s: %v", lane, err)))
		return
	}
	size.Lane = lane
	r.sizes = append(r.sizes, size)
}

// sort puts the sizes and findings in one order: the lanes end in any.
func (r *sizeRun) sort() {
	slices.SortFunc(r.sizes, func(a, b diag.LaneSize) int { return strings.Compare(a.Lane, b.Lane) })
	slices.SortFunc(r.diags, func(a, b diag.Diagnostic) int { return strings.Compare(a.Message, b.Message) })
}

func (r *sizeRun) result() gateOutput {
	r.sort()
	out := gateOutput{Gate: diag.GateResult{Name: sizeGate, Status: diag.StatusPass, Sizes: r.sizes}}
	out.Diags = append(out.Diags, r.diags...)
	var summaries []string
	for _, s := range r.sizes {
		detail := fmt.Sprintf("%s .text=%d .rodata=%d .data=%d .bss=%d bytes", s.Lane, s.Text, s.ROData, s.Data, s.BSS)
		for _, region := range slices.Sorted(maps.Keys(s.Regions)) {
			detail += fmt.Sprintf(", %s=%d bytes", region, s.Regions[region])
		}
		summaries = append(summaries, detail)
	}
	out.Gate.Summary = strings.Join(summaries, " | ")
	if r.budget != nil {
		out.Diags = append(out.Diags, checkSizeBudget(r.sizes, r.budget)...)
	}
	if len(out.Diags) != 0 {
		out.Gate.Status = diag.StatusFail
	} else if len(r.sizes) == 0 {
		out.Gate.Status = diag.StatusSkipped
		out.Gate.Summary = "no lane produced a measurable artifact"
	}
	return out
}

func checkSizeBudget(sizes []diag.LaneSize, budget *contract.SizeBudget) []diag.Diagnostic {
	if len(sizes) == 0 && (len(budget.Regions) > 0 || budget.Text != nil ||
		budget.ROData != nil || budget.Data != nil || budget.BSS != nil) {
		return []diag.Diagnostic{sizeDiagnostic("T-L4-SIZE-MEASURE", "no linked lane could be measured against size_budget")}
	}
	var ds []diag.Diagnostic
	check := func(lane, section string, actual, limit uint64) {
		if actual > limit {
			ds = append(ds, sizeDiagnostic("T-L4-SIZE-BUDGET", fmt.Sprintf(
				"%s %s: actual %d bytes, budget %d bytes, delta +%d bytes", lane, section, actual, limit, actual-limit)))
		}
	}
	seen := make(map[string]bool)
	for _, s := range sizes {
		for _, section := range []struct {
			name   string
			actual uint64
			limit  *uint64
		}{
			{".text", s.Text, budget.Text}, {".rodata", s.ROData, budget.ROData},
			{".data", s.Data, budget.Data}, {".bss", s.BSS, budget.BSS},
		} {
			if section.limit != nil {
				check(s.Lane, section.name, section.actual, *section.limit)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(budget.Regions)) {
			if actual, ok := s.Regions[name]; ok {
				check(s.Lane, fmt.Sprintf("region %q", name), actual, budget.Regions[name])
				seen[name] = true
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(budget.Regions)) {
		if !seen[name] {
			ds = append(ds, sizeDiagnostic("T-L4-SIZE-MEASURE", fmt.Sprintf("region %q was not declared by any linked lane", name)))
		}
	}
	return ds
}

// addSection matches the named section families, including split subsections.
func addSection(size *diag.LaneSize, name string, n uint64) {
	family, _, _ := strings.Cut(strings.TrimPrefix(name, "."), ".")
	family, _, _ = strings.Cut(family, "$")
	switch family {
	case "text":
		size.Text += n
	case "rodata", "rdata", "srodata", "sdata2":
		size.ROData += n
	case "data", "sdata", "tdata":
		size.Data += n
	case "bss", "sbss", "sbss2", "tbss":
		size.BSS += n
	}
}

// readELFSize reads the section table directly (the same sizes as size -A).
// The GNU linker map supplies the resolved MEMORY blocks, including expressions
// and aliases resolved by the linker. Only allocated sections consume regions.
func readELFSize(path, mapPath string) (diag.LaneSize, error) {
	f, err := elf.Open(path)
	if err != nil {
		return diag.LaneSize{}, err
	}
	defer f.Close()
	var size diag.LaneSize
	var regions []linkRegion
	if mapPath != "" {
		b, err := os.ReadFile(mapPath)
		if err != nil {
			return size, err
		}
		regions, err = parseLinkRegions(string(b))
		if err != nil {
			return size, err
		}
		size.Regions = make(map[string]uint64, len(regions))
		for _, region := range regions {
			size.Regions[region.name] = 0
		}
	}
	for _, s := range f.Sections {
		if s.Flags&elf.SHF_ALLOC == 0 {
			continue
		}
		addSection(&size, s.Name, s.Size)
		if len(regions) != 0 && s.Size != 0 {
			chargeSection(size.Regions, regions, s, f.Progs)
		}
	}
	return size, nil
}

type linkRegion struct {
	name   string
	origin uint64
	length uint64
}

func parseLinkRegions(linkMap string) ([]linkRegion, error) {
	var regions []linkRegion
	inMemory := false
	for _, line := range strings.Split(linkMap, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "Memory Configuration":
			inMemory = true
			continue
		case strings.HasPrefix(line, "Linker script and memory map"):
			if !inMemory {
				return nil, fmt.Errorf("missing linker memory configuration")
			}
			if len(regions) == 0 {
				return nil, fmt.Errorf("linker script declares no MEMORY regions")
			}
			return regions, nil
		case !inMemory || line == "":
			continue
		}
		f := strings.Fields(line)
		if f[0] == "Name" || f[0] == "*default*" {
			continue
		}
		if len(f) < 3 {
			return nil, fmt.Errorf("invalid linker memory row %q", line)
		}
		origin, err1 := strconv.ParseUint(f[1], 0, 64)
		length, err2 := strconv.ParseUint(f[2], 0, 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("invalid origin or length for region %q", f[0])
		}
		for _, region := range regions {
			if region.name == f[0] || rangesOverlap(region.origin, region.length, origin, length) {
				return nil, fmt.Errorf("ambiguous linker regions %q and %q", region.name, f[0])
			}
		}
		regions = append(regions, linkRegion{f[0], origin, length})
	}
	return nil, fmt.Errorf("incomplete linker memory configuration")
}

func rangesOverlap(a, aLen, b, bLen uint64) bool {
	if aLen == 0 || bLen == 0 {
		return false
	}
	if a <= b {
		return b-a < aLen
	}
	return a-b < bLen
}

func containsRange(origin, length, addr, size uint64) bool {
	return addr >= origin && addr-origin <= length && size <= length-(addr-origin)
}

// Charge the section's runtime address and, for initialized data, its load
// image when the addresses occupy distinct regions (e.g. RAM and flash).
func chargeSection(totals map[string]uint64, regions []linkRegion, s *elf.Section, progs []*elf.Prog) {
	loadAddr := s.Addr
	if s.Type != elf.SHT_NOBITS {
		for _, p := range progs {
			if p.Type == elf.PT_LOAD && containsRange(p.Off, p.Filesz, s.Offset, s.Size) &&
				containsRange(p.Vaddr, p.Memsz, s.Addr, s.Size) {
				loadAddr = p.Paddr + (s.Addr - p.Vaddr)
				break
			}
		}
	}
	for _, region := range regions {
		if containsRange(region.origin, region.length, s.Addr, s.Size) ||
			containsRange(region.origin, region.length, loadAddr, s.Size) {
			totals[region.name] += s.Size
		}
	}
}

func (r *sizeRun) elf(lane, path, mapPath string) {
	if r != nil {
		size, err := readELFSize(path, mapPath)
		r.record(lane, size, err)
	}
}

func (r *sizeRun) dos(lane, path string) {
	if r == nil {
		return
	}
	size, err := readDOSSize(path)
	r.record(lane, size, err)
}

func readDOSSize(path string) (diag.LaneSize, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return diag.LaneSize{}, err
	}
	var size diag.LaneSize
	inSegments := false
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if !inSegments {
			inSegments = f[0] == "Segment" && f[len(f)-1] == "Size"
			continue
		}
		if f[0] == "|" {
			break
		}
		if len(f) < 4 || !strings.Contains(f[len(f)-2], ":") {
			continue
		}
		n, err := strconv.ParseUint(f[len(f)-1], 16, 64)
		if err != nil {
			return size, fmt.Errorf("invalid Watcom segment size in %q", line)
		}
		if f[0] == "CONST" || f[0] == "CONST2" {
			size.ROData += n
			continue
		}
		switch strings.ToUpper(f[1]) {
		case "CODE":
			size.Text += n
		case "CONST":
			size.ROData += n
		case "DATA", "BEGDATA", "FAR_DATA":
			size.Data += n
		case "BSS":
			size.BSS += n
		}
	}
	if size.Text == 0 {
		return size, fmt.Errorf("Watcom map contains no code segments")
	}
	return size, nil
}

func (r *sizeRun) coff(ctx context.Context, lane, dir string, objects []string) {
	if r == nil || len(objects) == 0 {
		return
	}
	// The LLP64 lane is compile-only. Relocatable linking preserves unresolved
	// runtime references and measures the combined COFF section contributions.
	path := filepath.Join(dir, lane+".o")
	args := append([]string{"-r", "-o", path}, objects...)
	res := runCmd(ctx, CompileTimeout, nil, dir, "x86_64-w64-mingw32-ld", args...)
	if res.ExitCode != 0 {
		r.record(lane, diag.LaneSize{}, fmt.Errorf("relocatable link failed: %s", strings.TrimSpace(res.Stderr)))
		return
	}
	f, err := pe.Open(path)
	if err != nil {
		r.record(lane, diag.LaneSize{}, err)
		return
	}
	defer f.Close()
	var size diag.LaneSize
	for _, s := range f.Sections {
		addSection(&size, s.Name, uint64(s.Size))
	}
	r.record(lane, size, nil)
}

// nativeSizeLanes are the native L4 profiles L4-size measures, by gate.
var nativeSizeLanes = map[string]string{
	"L4-gcc-O2":   lanes.LaneX8664GCC,
	"L4-clang-O2": lanes.LaneX8664Clang,
	"L4-musl":     lanes.LaneX8664Musl,
}

func measureNative(r *sizeRun, gate, path string) {
	if lane, ok := nativeSizeLanes[gate]; ok {
		r.elf(lane, path, "")
	}
}
