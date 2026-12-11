package gates

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// Cell modes. A gate is required in a compliance tier unless the tier's
// language cannot be handled by the gate's toolchain (skip) or the gate only
// reports extra information (advisory).
const (
	ModeRequired = "required"
	ModeAdvisory = "advisory"
	ModeSkip     = "skip"
)

// Cell is one square of the tier x gate matrix.
type Cell struct {
	Mode   string `json:"mode"`
	Reason string `json:"reason,omitempty"`
}

// TierRow is one gate with its sixteen compliance cells.
type TierRow struct {
	Name  string          `json:"name"`
	Cells map[string]Cell `json:"cells"`
}

// TierMatrixReport is the document behind `tartarus explain --tiers --json`.
type TierMatrixReport struct {
	Schema      int       `json:"schema"`
	Compliances []string  `json:"compliances"`
	Gates       []TierRow `json:"gates"`
}

const (
	compliancePortable  = "portable"
	complianceC23Strict = "c23_strict"

	dialectC89 = "c89"
)

// complianceDialect is the C language each compliance tier is written in. A gate
// whose only job is to compile the slice in a fixed dialect can only run for
// tiers that speak that dialect.
var complianceDialect = map[string]string{
	compliancePortable:  dialectC89,
	"c89_lp64":          dialectC89,
	"c99_strict":        "c99",
	"c11_strict":        "c11",
	"c17_strict":        "c17",
	complianceC23Strict: "c23",
	"gnu99_linux":       "gnu99",
	"gnu11_linux":       "gnu11",
	"gnu17_linux":       "gnu17",
	"gnu11_kernel":      "gnu11",
	"cxx17_strict":      "c++17",
	"cxx20_strict":      "c++20",
	"cxx23_strict":      "c++23",
	"gnu++17_linux":     "gnu++17",
	"gnu++20_linux":     "gnu++20",
	"gnu++23_linux":     "gnu++23",
}

// Lane gates build with a toolchain that only accepts C89: the Open Watcom DOS
// lane (layer2.go) and the SPARC lanes (layer3.go). A toolchain that cannot
// compile the tier's language is the only justification for a skip on a lane gate.
var (
	dosLaneGates   = []string{"L2-dos"}
	sparcLaneGates = []string{"L3-sparc-leon3", "L3-sparc-user"}
	// kernelLaneGates (CP 7.13d): the real-kernel rows build strict C89
	// programs (kernel.go), two of the three as ILP32, and the gate is
	// judged as a whole, so it skips exactly where the 32-bit SPARC lanes
	// do. The LP64 sparc64-kernel row (CP 7.13e) could run a c89_lp64
	// slice alone; no such slice calls the OS yet, so the gate has no
	// per-row tier rule (STATE.md, "Found during CP 7.13e").
	kernelLaneGates = []string{kernelGate}
	// sparc64LaneGates (CP 7.13e): the 64-bit SPARC lane is LP64, so unlike
	// the lanes above it runs a c89_lp64 slice; like them it compiles
	// strict C89 only.
	sparc64LaneGates = []string{sparc64UserGate}

	// misraFloorGateList is the mandatory MISRA floor (Q6). L1-cppcheck-misra and
	// the MISRA rules inside L1-tartarus-lint are the claim itself; L1-no-suppress
	// is the anti-suppression gate that keeps the floor honest (no
	// cppcheck-suppress or MISRA deviation comment can silence a finding), so it
	// belongs on the floor too. It only reads source text, so it never needs a skip.
	misraFloorGateList = []string{"L1-cppcheck-misra", "L1-tartarus-lint", "L1-no-suppress"}
)

// misraCheckerGate is the one gate that checks MISRA and nothing else.
const misraCheckerGate = "L1-cppcheck-misra"

const reasonMisraNoC23Claim = "MISRA C:2025 makes no claim for C23: the guidelines do not cover the C23 " +
	"dialect, so there is no rule set to apply. The Q6 floor keeps this MISRA checker required in every " +
	"MISRA-claiming C tier, and Tartarus's own lint rules still run for C23."

const reasonMisraNoCxxClaim = "MISRA C:2025 makes no claim for C++: the guidelines cover C only, so " +
	"there is no MISRA C rule set to apply to a C++ tier. Tartarus's own lint rules still run for C++."

const reasonMuslNoCxxDriver = "The musl lane ships musl-gcc (C only) and has no C++ driver or libstdc++; " +
	"a C++ slice cannot compile or link against musl."

// Matrix is gate name -> compliance name -> Cell. It is built from the compact
// rules above rather than written out cell by cell, so a rule change is one edit.
var Matrix = buildMatrix()

func buildMatrix() map[string]map[string]Cell {
	names := AllGateNames()
	comps := contract.ComplianceNames
	matrix := make(map[string]map[string]Cell, len(names))
	for _, gate := range names {
		row := make(map[string]Cell, len(comps))
		for _, comp := range comps {
			row[comp] = classifyCell(gate, comp)
		}
		matrix[gate] = row
	}
	return matrix
}

func classifyCell(gate, compliance string) Cell {
	if compliance == "" {
		compliance = compliancePortable
	}
	dialect := complianceDialect[compliance]
	if dialect == "" {
		// Unknown compliance: fail safe by running everything.
		dialect = dialectC89
	}
	if containsGate(dosLaneGates, gate) && dialect != dialectC89 {
		return Cell{Mode: ModeSkip, Reason: fmt.Sprintf(
			"The 16/32-bit DOS lane builds with Open Watcom (wcc), which accepts C89 only; "+
				"a %s slice is not C89 source.", compliance)}
	}
	if compliance == contract.ComplianceC89LP64 {
		switch {
		case containsGate(dosLaneGates, gate):
			return Cell{Mode: ModeSkip, Reason: "non-portable 64-bit (c89_lp64 requires 64-bit unsigned long; DOS is I16LP32/ILP32)"}
		case gate == "L4-win-llp64":
			return Cell{Mode: ModeSkip, Reason: "non-portable 64-bit (c89_lp64 requires 64-bit unsigned long; Windows is LLP64)"}
		case containsGate(sparcLaneGates, gate):
			return Cell{Mode: ModeSkip, Reason: "non-portable 64-bit (c89_lp64 requires 64-bit unsigned long; SPARC is ILP32)"}
		case containsGate(kernelLaneGates, gate):
			return Cell{Mode: ModeSkip, Reason: "non-portable 64-bit (c89_lp64 requires 64-bit unsigned long; L3-kernel is one gate and its sparc-kernel and i386-kernel rows are ILP32)"}
		}
	}
	if containsGate(kernelLaneGates, gate) && dialect != dialectC89 {
		return Cell{Mode: ModeSkip, Reason: fmt.Sprintf(
			"The real-kernel lanes compile as strict C89 (kernel.go); a %s slice is not C89 source.", compliance)}
	}
	if containsGate(sparcLaneGates, gate) && dialect != dialectC89 {
		return Cell{Mode: ModeSkip, Reason: fmt.Sprintf(
			"The SPARC lane compiles as strict C89 (layer3.go); a %s slice is not C89 source.", compliance)}
	}
	if containsGate(sparc64LaneGates, gate) && dialect != dialectC89 {
		return Cell{Mode: ModeSkip, Reason: fmt.Sprintf(
			"The 64-bit SPARC lane compiles as strict C89 (layer3.go); a %s slice is not C89 source.", compliance)}
	}
	// CP 4.2 (U8/U9/U10): L1-c23-forward is a Tier 0/1 forward-compatibility
	// promise; tiers ranked 2 or above already compile in their own dialect.
	if gate == "L1-c23-forward" {
		if rank, ok := contract.TierRank(compliance); ok && rank >= contract.RankStrictC {
			return Cell{Mode: ModeSkip, Reason: "Tier 0/1 forward-compatibility promise"}
		}
	}
	// Only the pure MISRA checker skips for C23. L1-tartarus-lint is mostly
	// Tartarus's own rules and L1-no-suppress only reads source text, so both
	// stay required (CP 4.4: Tartarus's own L1/L4/L5 gates stay active for C23;
	// 4.3/4.4 split the MISRA rules inside tartarus-lint by dialect).
	if gate == misraCheckerGate && compliance == complianceC23Strict {
		return Cell{Mode: ModeSkip, Reason: reasonMisraNoC23Claim}
	}
	if gate == misraCheckerGate && contract.IsCxxTier(compliance) {
		return Cell{Mode: ModeSkip, Reason: reasonMisraNoCxxClaim}
	}
	if gate == "L4-musl" && contract.IsCxxTier(compliance) {
		return Cell{Mode: ModeSkip, Reason: reasonMuslNoCxxDriver}
	}
	// CP 4.4 (C23 QC): CBMC 6.6.0 --c23 accepts nullptr but fails to parse C23
	// constexpr (syntax error before 'constexpr' on testdata/dialect_c23/d23.c).
	if gate == "L5-cbmc" && compliance == complianceC23Strict {
		return Cell{Mode: ModeSkip, Reason: "CBMC 6.6.0 --c23 accepts nullptr but fails to parse C23 constexpr (probed on testdata/dialect_c23/d23.c)"}
	}
	if gate == "L4-win-llp64" && strings.HasPrefix(compliance, "gnu") {
		return Cell{Mode: ModeSkip, Reason: "Tier 3 GNU/Linux slice targets Linux, not Windows LLP64"}
	}
	if (gate == "L4-musl" || gate == "L4-msan") && compliance == contract.ComplianceGNU11Kernel {
		return Cell{Mode: ModeSkip, Reason: "kernel profile"}
	}
	return Cell{Mode: ModeRequired}
}

func containsGate(list []string, gate string) bool {
	for _, g := range list {
		if g == gate {
			return true
		}
	}
	return false
}

// Classify returns the cell for one gate in one compliance tier. An empty
// compliance means portable; an unknown gate or compliance fails safe to
// ModeRequired, so a new dialect name added without a matrix row silently
// loses every tier skip until it is added to complianceDialect and TierRank.
func Classify(gate, compliance string) Cell {
	if compliance == "" {
		compliance = compliancePortable
	}
	if row, ok := Matrix[gate]; ok {
		if cell, ok := row[compliance]; ok {
			return cell
		}
	}
	return Cell{Mode: ModeRequired}
}

// MisraFloorGates returns the gates that carry the mandatory MISRA floor (Q6).
// None of them may ever be advisory.
func MisraFloorGates() []string {
	out := make([]string, len(misraFloorGateList))
	copy(out, misraFloorGateList)
	sort.Strings(out)
	return out
}

// BuildTierMatrixReport renders the whole matrix, gates sorted, one row per gate.
func BuildTierMatrixReport() TierMatrixReport {
	comps := make([]string, len(contract.ComplianceNames))
	copy(comps, contract.ComplianceNames)
	names := AllGateNames()
	rows := make([]TierRow, 0, len(names))
	for _, gate := range names {
		cells := make(map[string]Cell, len(comps))
		for _, comp := range comps {
			cells[comp] = Classify(gate, comp)
		}
		rows = append(rows, TierRow{Name: gate, Cells: cells})
	}
	return TierMatrixReport{Schema: 1, Compliances: comps, Gates: rows}
}

// columnAbbrev is the short column header used by WriteText.
var columnAbbrev = map[string]string{
	compliancePortable:  "P",
	"c89_lp64":          "C89",
	"c99_strict":        "C99",
	"c11_strict":        "C11",
	"c17_strict":        "C17",
	complianceC23Strict: "C23",
	"gnu99_linux":       "G99",
	"gnu11_linux":       "G11",
	"gnu17_linux":       "G17",
	"gnu11_kernel":      "GK",
	"cxx17_strict":      "X17",
	"cxx20_strict":      "X20",
	"cxx23_strict":      "X23",
	"gnu++17_linux":     "GX17",
	"gnu++20_linux":     "GX20",
	"gnu++23_linux":     "GX23",
}

func columnLabel(compliance string) string {
	if label, ok := columnAbbrev[compliance]; ok {
		return label
	}
	return compliance
}

func modeAbbrev(mode string) string {
	switch mode {
	case ModeRequired:
		return "R"
	case ModeAdvisory:
		return "A"
	case ModeSkip:
		return "S"
	}
	return "?"
}

// WriteText prints the matrix with gates as rows and compliance tiers as columns,
// abbreviated to R/A/S, followed by the legend and every skip reason in full.
func (r TierMatrixReport) WriteText(w io.Writer) error {
	comps := r.Compliances
	if len(comps) == 0 {
		comps = contract.ComplianceNames
	}
	nameWidth := len("gate")
	for _, row := range r.Gates {
		if len(row.Name) > nameWidth {
			nameWidth = len(row.Name)
		}
	}
	nameWidth += 2

	var b strings.Builder
	fmt.Fprintf(&b, "Tier x gate matrix (schema %d): %d gates, %d compliance tiers\n",
		r.Schema, len(r.Gates), len(comps))
	b.WriteString("Legend: R = required, A = advisory, S = skip (each skip reason is listed below)\n")
	b.WriteString("Columns:")
	for _, comp := range comps {
		fmt.Fprintf(&b, " %s=%s", columnLabel(comp), comp)
	}
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "%-*s", nameWidth, "gate")
	for _, comp := range comps {
		fmt.Fprintf(&b, "%-5s", columnLabel(comp))
	}
	b.WriteString("\n")

	for _, row := range r.Gates {
		fmt.Fprintf(&b, "%-*s", nameWidth, row.Name)
		for _, comp := range comps {
			mode := row.Cells[comp].Mode
			if mode == "" {
				mode = ModeRequired
			}
			fmt.Fprintf(&b, "%-5s", modeAbbrev(mode))
		}
		b.WriteString("\n")
	}

	b.WriteString("\nSkipped cells:\n")
	skips := 0
	for _, row := range r.Gates {
		for _, comp := range comps {
			cell := row.Cells[comp]
			if cell.Mode != ModeSkip {
				continue
			}
			skips++
			fmt.Fprintf(&b, "  %s @ %s: %s\n", row.Name, comp, cell.Reason)
		}
	}
	if skips == 0 {
		b.WriteString("  (none)\n")
	}

	b.WriteString("\nAdvisory cells:\n")
	advisories := 0
	for _, row := range r.Gates {
		for _, comp := range comps {
			cell := row.Cells[comp]
			if cell.Mode != ModeAdvisory {
				continue
			}
			advisories++
			fmt.Fprintf(&b, "  %s @ %s: %s\n", row.Name, comp, cell.Reason)
		}
	}
	if advisories == 0 {
		b.WriteString("  (none)\n")
	}

	_, err := io.WriteString(w, b.String())
	return err
}
