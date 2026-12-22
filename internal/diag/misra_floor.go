package diag

import (
	"fmt"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// GuidelineID is a MISRA C:2025 guideline identifier (e.g. "Rule 18.8", "Dir 1.1").
type GuidelineID string

// DialectWaiver records a MISRA guideline waived only because a target dialect
// makes it meaningless (Q6). This is NOT a deviation, and it is NOT the
// mechanism for c23_strict or C++ tiers — those carry claim="none" and have
// an empty floor set rather than waived guidelines.
type DialectWaiver struct {
	Guideline GuidelineID `json:"guideline"`
	Dialect   string      `json:"dialect"`
	Reason    string      `json:"reason"`
}

// DialectWaivers lists guidelines waived because the dialect makes them
// meaningless. Each entry must carry a non-empty reason (enforced by
// ValidateWaivers).
var DialectWaivers = []DialectWaiver{}

// ValidateWaivers checks that every waiver names a guideline, a dialect, and
// a non-empty one-line reason.
func ValidateWaivers(waivers []DialectWaiver) error {
	for i, w := range waivers {
		if strings.TrimSpace(string(w.Guideline)) == "" {
			return fmt.Errorf("waiver[%d]: guideline is required", i)
		}
		if strings.TrimSpace(w.Dialect) == "" {
			return fmt.Errorf("waiver[%d] (%s): dialect is required", i, w.Guideline)
		}
		if strings.TrimSpace(w.Reason) == "" || strings.ContainsAny(w.Reason, "\r\n") {
			return fmt.Errorf("waiver[%d] (%s, %s): single-line reason is required", i, w.Guideline, w.Dialect)
		}
	}
	return nil
}

// FloorGuideline records one floor guideline's enforcement state for a slice.
type FloorGuideline struct {
	ID     GuidelineID `json:"id"`
	Status string      `json:"status"`
}

// FloorCoverage is the per-dialect MISRA C:2025 floor summary attached to a
// verification report (CP 4.3, Q6).
type FloorCoverage struct {
	Claim          string           `json:"claim"`
	FloorSize      int              `json:"floor_size"`
	Guidelines     []FloorGuideline `json:"guidelines,omitempty"`
	DialectWaivers []DialectWaiver  `json:"dialect_waivers,omitempty"`
}

// FloorFor returns the MISRA C:2025 floor guidelines applicable to compliance
// (read from c2025-table.json's applies_to booleans) and the compliance claim
// label. For c23_strict and C++ tiers (cxx17_strict, cxx20_strict, cxx23_strict,
// gnu++*_linux), MISRA C:2025 makes no claim: FloorFor returns an empty slice
// and claim "none", and no guideline is marked unenforced.
func FloorFor(compliance string) ([]GuidelineID, string) {
	switch compliance {
	case "c23_strict",
		"cxx17_strict", "cxx20_strict", "cxx23_strict",
		"gnu++17_linux", "gnu++20_linux", "gnu++23_linux":
		return nil, "none"
	}

	tbl, err := misra.Load()
	if err != nil {
		return nil, "none"
	}

	var claim string
	var match func(misra.AppliesTo) bool
	switch compliance {
	case "", "portable", "c89_lp64":
		claim = "misra_c2025_c90"
		match = func(a misra.AppliesTo) bool { return a.C90 }
	case "c99_strict", "gnu99_linux":
		claim = "misra_c2025_c99"
		match = func(a misra.AppliesTo) bool { return a.C99 }
	case "c11_strict", "c17_strict", "gnu11_linux", "gnu17_linux", "gnu11_kernel":
		// MISRA C:2025 treats C17/C18 as C11.
		claim = "misra_c2025_c11"
		match = func(a misra.AppliesTo) bool { return a.C11 }
	default:
		return nil, "none"
	}

	waived := make(map[GuidelineID]bool)
	for _, w := range DialectWaivers {
		if w.Dialect == compliance {
			waived[w.Guideline] = true
		}
	}

	out := make([]GuidelineID, 0, len(tbl.Guidelines))
	for _, g := range tbl.Guidelines {
		if !match(g.AppliesTo) {
			continue
		}
		id := GuidelineID(g.ID)
		if waived[id] {
			continue
		}
		out = append(out, id)
	}
	return out, claim
}

// BuildFloorCoverage builds the report's coverage section for compliance,
// marking floor guidelines with no enforcing checker as "unenforced" (reported,
// not failing). For claim == "none" (c23_strict, C++ tiers), FloorSize is 0
// and Guidelines is empty (no guideline is marked unenforced).
func BuildFloorCoverage(compliance string, diags []Diagnostic) *FloorCoverage {
	ids, claim := FloorFor(compliance)
	if claim == "none" || len(ids) == 0 {
		return &FloorCoverage{
			Claim:     "none",
			FloorSize: 0,
		}
	}

	dialect := "c89"
	switch compliance {
	case "c99_strict", "gnu99_linux":
		dialect = "c99"
	case "c11_strict", "gnu11_linux", "gnu11_kernel":
		dialect = "c11"
	case "c17_strict", "gnu17_linux":
		dialect = "c17"
	}

	findingRules := make(map[string]bool, len(diags))
	findingGuidelines := make(map[string]bool, len(diags))
	for _, d := range diags {
		if strings.HasPrefix(d.RuleID, "T-MISRA-") {
			findingRules[d.RuleID] = true
		}
		if doc, ok := lookupRuleRaw(d.RuleID); ok &&
			(doc.Claim == ClaimMisra ||
				(doc.Claim == ClaimTartarus && !doc.ReplacesDisapplied &&
					d.Severity != "info" &&
					slices.Contains(doc.GuidelineDialects, dialect))) {
			for _, g := range doc.Guidelines {
				findingGuidelines[misra.CanonicalGuidelineID(g)] = true
			}
		}
	}

	cov, _ := misra.LoadCoverage()
	rows := make([]FloorGuideline, 0, len(ids))
	for _, id := range ids {
		status := misra.StatusUnenforced
		if cov != nil {
			if r, ok := cov.Row(string(id)); ok && (r.Status == misra.StatusEnforced || r.Status == misra.StatusPartial || r.Status == misra.StatusNAEdition) {
				status = r.Status
			}
		}
		if findingRules[guidelineToRuleID(string(id))] || findingGuidelines[string(id)] {
			status = "finding"
		}
		rows = append(rows, FloorGuideline{ID: id, Status: status})
	}

	var waivers []DialectWaiver
	for _, w := range DialectWaivers {
		if w.Dialect == compliance {
			waivers = append(waivers, w)
		}
	}

	return &FloorCoverage{
		Claim:          claim,
		FloorSize:      len(rows),
		Guidelines:     rows,
		DialectWaivers: waivers,
	}
}

func guidelineToRuleID(id string) string {
	if strings.HasPrefix(id, "Dir ") {
		return "T-MISRA-DIR-" + strings.TrimPrefix(id, "Dir ")
	}
	if strings.HasPrefix(id, "Rule ") {
		return "T-MISRA-" + strings.TrimPrefix(id, "Rule ")
	}
	return "T-MISRA-" + id
}
