package diag

import (
	"fmt"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/cwe"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// withCWE fills a rule's CWE tags (CP 8.17, D17) from its two sources:
//
//   - MISRA C:2025 Addendum 5: the ids MISRA maps to each guideline the rule
//     fully enforces (coverage status "enforced" with this rule among the
//     enforcing ids). A guideline the rule only partly covers lends no tags:
//     MISRA's claim is about the whole guideline, and a partial check would
//     overstate what the rule catches.
//   - Tartarus: the rule's own claims, each proven by a fixture.
//
// CWE is the union; CWEMisra and CWETartarus keep the sources apart. All
// three are empty lists, never null, so `explain <rule> --json` and
// `explain --misra --json` have the same shape. The embedded tables' load
// errors cannot reach here in a built binary: TestCWE* and TestCWEPairs*
// decode them strictly, and TestRuleGuidelinesResolve checks every rule's
// guideline spelling.
func withCWE(doc RuleDoc) RuleDoc {
	doc.CWE, doc.CWEMisra, doc.CWETartarus = []string{}, []string{}, []cwe.Claim{}
	var misraIDs []string
	if cov, err := misra.LoadCoverage(); err == nil {
		for _, g := range doc.Guidelines {
			id := misra.CanonicalGuidelineID(g)
			row, ok := cov.Row(id)
			if !ok || row.Status != misra.StatusEnforced || !slices.Contains(row.EnforcingRuleIDs, doc.ID) {
				continue
			}
			misraIDs = append(misraIDs, misra.CWEFor(id)...)
		}
	}
	all := slices.Clone(misraIDs)
	if m, err := cwe.LoadMapping(); err == nil {
		if cs := m.ClaimsForRule(doc.ID); cs != nil {
			doc.CWETartarus = cs
		}
		for _, c := range doc.CWETartarus {
			all = append(all, c.CWE)
		}
	}
	if len(misraIDs) > 0 {
		doc.CWEMisra = cwe.SortIDs(misraIDs)
	}
	if len(all) > 0 {
		doc.CWE = cwe.SortIDs(all)
	}
	return doc
}

// formatRuleCWE renders a rule's CWE tags for `tartarus explain`, each with
// its source.
func formatRuleCWE(doc RuleDoc) string {
	if len(doc.CWE) == 0 {
		return ""
	}
	var b strings.Builder
	if len(doc.CWEMisra) > 0 {
		fmt.Fprintf(&b, "  CWE (MISRA C:2025 Addendum 5): %s\n", strings.Join(doc.CWEMisra, ", "))
	}
	for _, c := range doc.CWETartarus {
		fmt.Fprintf(&b, "  CWE (Tartarus, %s): %s, proven by %s\n", c.Layer, c.CWE, strings.Join(c.Fixtures, ", "))
	}
	return b.String()
}
