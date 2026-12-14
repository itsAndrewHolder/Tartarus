package misra

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGRPLegality (CP 2.9): the embedded Tier 0 plan resolves over the embedded
// facts table for every C90 guideline, and every move it makes is one MISRA
// allows. Mandatory never moves; Disapplied only ever comes from Advisory or a
// guideline that MISRA already disapplied.
func TestGRPLegality(t *testing.T) {
	tb := load(t)
	res := resolveEmbedded(t, tb)
	c90 := 0
	for _, g := range tb.Guidelines {
		if !g.AppliesTo.C90 {
			continue
		}
		c90++
		r, ok := res[g.ID]
		if !ok {
			t.Errorf("%s: C90 guideline not resolved", g.ID)
			continue
		}
		if r.Original != g.Category {
			t.Errorf("%s: Original = %q, want the facts table category %q", g.ID, r.Original, g.Category)
		}
		if err := LegalMove(r.Original, r.Tier0); err != nil {
			t.Errorf("%s: illegal Tier 0 move: %v", g.ID, err)
		}
		if g.Category == CatMandatory && r.Tier0 != CatMandatory {
			t.Errorf("%s: Mandatory moved to %q; Mandatory never changes", g.ID, r.Tier0)
		}
		if r.Tier0 == CatDisapplied && g.Category != CatAdvisory && g.Category != CatDisapplied {
			t.Errorf("%s: %s guideline disapplied; only Advisory (or already Disapplied) may be", g.ID, g.Category)
		}
	}
	want(t, "C90 guidelines resolved", c90, 173)
	want(t, "Resolve rows", len(res), 173)
}

// TestGRPCounts: the Tier 0 plan holds every C90 Required as Mandatory and
// every C90 Advisory as Required, with three disapplications, and Severity
// reports the Tier 0 category for C90 guidelines only.
func TestGRPCounts(t *testing.T) {
	tb := load(t)
	res := resolveEmbedded(t, tb)
	tiers := counts{}
	var disapplied []string
	for id, r := range res {
		tiers[r.Tier0]++
		if r.Tier0 == CatDisapplied {
			disapplied = append(disapplied, id)
		}
	}
	want(t, "Tier 0 mandatory", tiers[CatMandatory], 134)
	want(t, "Tier 0 required", tiers[CatRequired], 36)
	want(t, "Tier 0 disapplied", tiers[CatDisapplied], 3)
	want(t, "Tier 0 advisory", tiers[CatAdvisory], 0)
	sortStrings(disapplied)
	if got := strings.Join(disapplied, ", "); got != "Rule 15.5, Rule 19.2, Rule 8.7" {
		t.Errorf("disapplied guidelines = %s, want Rule 15.5, Rule 19.2, Rule 8.7", got)
	}
	if res["Rule 8.7"].Scope == "" {
		t.Error("Rule 8.7 is disapplied only for header exports, but Scope is empty")
	}
	if res["Rule 19.2"].ReplacedBy != "T-L1-TAGGED-UNION" {
		t.Errorf("Rule 19.2 ReplacedBy = %q, want T-L1-TAGGED-UNION", res["Rule 19.2"].ReplacedBy)
	}
	if got, ok := tb.Severity("Rule 8.1"); !ok || got != res["Rule 8.1"].Tier0 || got != CatMandatory {
		t.Errorf("Severity(Rule 8.1) = %q, %v; want the Tier 0 category mandatory", got, ok)
	}
	// A guideline outside C90 keeps its MISRA category: the GRP is a C90 plan.
	nonC90, _ := tb.Lookup(findBy(t, tb, func(g Guideline) bool { return !g.AppliesTo.C90 }))
	if got, ok := tb.Severity(nonC90.ID); !ok || got != nonC90.Category {
		t.Errorf("Severity(%s) = %q, %v; want its MISRA category %q", nonC90.ID, got, ok, nonC90.Category)
	}
}

// TestGRPRejectsIllegalMoves: every illegal plan is rejected by Resolve, and
// the LegalMove matrix itself allows only what MISRA allows.
func TestGRPRejectsIllegalMoves(t *testing.T) {
	tb := load(t)
	base, err := LoadGRP()
	if err != nil {
		t.Fatal(err)
	}
	res := resolveEmbedded(t, tb)
	mandatoryID := findBy(t, tb, func(g Guideline) bool { return g.AppliesTo.C90 && g.Category == CatMandatory })
	requiredID := findBy(t, tb, func(g Guideline) bool { return g.AppliesTo.C90 && g.Category == CatRequired })
	// An Advisory guideline the plan does not override, so the empty-rationale
	// case fails only on its rationale.
	advisoryID := findBy(t, tb, func(g Guideline) bool {
		r, ok := res[g.ID]
		return ok && g.Category == CatAdvisory && r.Tier0 == CatRequired
	})
	nonC90ID := findBy(t, tb, func(g Guideline) bool { return !g.AppliesTo.C90 })

	clone := func(t *testing.T) *GRP {
		t.Helper()
		b, err := json.Marshal(base)
		if err != nil {
			t.Fatal(err)
		}
		p, err := ParseGRP(b)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	cases := []struct {
		name string
		edit func(p *GRP)
	}{
		{"mandatory moved to required", func(p *GRP) {
			p.Overrides = append(p.Overrides, GRPOverride{ID: mandatoryID, To: CatRequired, Rationale: "must be rejected"})
		}},
		{"required disapplied", func(p *GRP) {
			p.Overrides = append(p.Overrides, GRPOverride{ID: requiredID, To: CatDisapplied, Rationale: "must be rejected"})
		}},
		{"rule required to advisory", func(p *GRP) {
			p.Rules = []GRPRule{{Match: "category=required", To: CatAdvisory, Rationale: "must be rejected"}}
		}},
		{"override of a non-C90 guideline", func(p *GRP) {
			p.Overrides = append(p.Overrides, GRPOverride{ID: nonC90ID, To: CatMandatory, Rationale: "must be rejected"})
		}},
		{"same id overridden twice", func(p *GRP) {
			p.Overrides = append(p.Overrides, p.Overrides[0])
		}},
		{"disapplication without scope or replacement", func(p *GRP) {
			p.Overrides = append(p.Overrides, GRPOverride{ID: advisoryID, To: CatDisapplied, Rationale: "must be rejected"})
		}},
		{"scope on a non-disapplication", func(p *GRP) {
			p.Overrides = append(p.Overrides, GRPOverride{ID: advisoryID, To: CatMandatory, Scope: "part", Rationale: "must be rejected"})
		}},
		{"override without a rationale", func(p *GRP) {
			p.Overrides = append(p.Overrides, GRPOverride{ID: advisoryID, To: CatRequired, Rationale: "   "})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := clone(t)
			tc.edit(p)
			if _, err := p.Resolve(tb); err == nil {
				t.Fatalf("Resolve accepted a plan with %s", tc.name)
			}
		})
	}
	if _, err := clone(t).Resolve(tb); err != nil {
		t.Fatalf("unmodified control plan: %v", err)
	}

	moves := []struct {
		from, to string
		ok       bool
	}{
		{CatAdvisory, CatRequired, true},
		{CatAdvisory, CatMandatory, true},
		{CatAdvisory, CatDisapplied, true},
		{CatRequired, CatMandatory, true},
		{CatMandatory, CatMandatory, true},
		{CatDisapplied, CatDisapplied, true},
		{CatMandatory, CatRequired, false},
		{CatRequired, CatDisapplied, false},
		{CatRequired, CatAdvisory, false},
		{CatDisapplied, CatAdvisory, false},
	}
	for _, m := range moves {
		if err := LegalMove(m.from, m.to); (err == nil) != m.ok {
			t.Errorf("LegalMove(%s, %s) = %v, want ok=%v", m.from, m.to, err, m.ok)
		}
	}
}

// TestGEPInSync: docs/misra/gep.md is exactly what renderGEP produces, so the
// enforcement plan cannot drift from coverage.json and grp.json.
// scripts/gen-gep.sh rewrites it (TARTARUS_UPDATE_GEP=1).
func TestGEPInSync(t *testing.T) {
	tb, cov := loadCov(t)
	fresh := renderGEP(tb, cov, resolveEmbedded(t, tb))
	path := filepath.Join("..", "..", "docs", "misra", "gep.md")
	if os.Getenv("TARTARUS_UPDATE_GEP") == "1" {
		if err := os.WriteFile(path, []byte(fresh), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: run scripts/gen-gep.sh", err)
	}
	if string(onDisk) != fresh {
		t.Errorf("docs/misra/gep.md is out of date: run scripts/gen-gep.sh\n%s", diffHint(string(onDisk), fresh))
	}
}

// renderGEP renders docs/misra/gep.md: one row per coverage.json row, in file
// order, with the resolved Tier 0 category and what enforces the guideline.
func renderGEP(t *Table, cov *Coverage, res map[string]Resolved) string {
	tiers, status := counts{}, counts{}
	for _, r := range res {
		tiers[r.Tier0]++
	}
	for _, row := range cov.Rows {
		status[row.Status]++
	}
	var b strings.Builder
	b.WriteString("# MISRA C:2025 Guideline Enforcement Plan (Tier 0, C90)\n\n")
	b.WriteString("Generated by `scripts/gen-gep.sh` from `docs/misra/coverage.json` and `docs/misra/grp.json`; do not edit this file by hand.\n")
	b.WriteString("Tartarus records no deviation permits: a guideline it cannot meet stays a finding. Summaries are Tartarus's own words, not MISRA text.\n")
	b.WriteString("Capabilities a guideline seems to forbid are provided by compliant mechanisms instead: see [mechanisms.md](mechanisms.md) (CP 2.14).\n\n")
	fmt.Fprintf(&b, "Tier 0: mandatory %d, required %d, disapplied %d, advisory %d. Coverage: enforced %d, partial %d, unenforced %d, disapplied %d.\n\n",
		tiers[CatMandatory], tiers[CatRequired], tiers[CatDisapplied], tiers[CatAdvisory],
		status[StatusEnforced], status[StatusPartial], status[StatusUnenforced], status[StatusDisapplied])
	b.WriteString("| Guideline | Original | Tier 0 | Status | Enforced by | Evidence | Owner | Note |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, row := range cov.Rows {
		r := res[row.ID]
		original := r.Original
		if g, ok := t.Lookup(row.ID); ok && original == "" {
			original = g.Category
		}
		tier := r.Tier0
		if tier == "" {
			tier = "—"
		}
		if r.Scope != "" {
			tier += " (scope: " + r.Scope + ")"
		}
		if r.ReplacedBy != "" {
			tier += " → replaced by " + r.ReplacedBy
		}
		enforcedBy := "—"
		if len(row.EnforcingRuleIDs) > 0 {
			enforcedBy = strings.Join(row.EnforcingRuleIDs, ", ")
		}
		evidence := row.Evidence()
		if evidence == "" {
			evidence = "—"
		}
		var owner string
		switch {
		case row.OwnerCheckpoint != "":
			owner = "CP " + row.OwnerCheckpoint
		case r.Tier0 == CatDisapplied:
			owner = "— (disapplied)"
		case row.Status == StatusEnforced:
			owner = "—"
		default:
			owner = "owner needed"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
			mdCell(row.ID), mdCell(original), mdCell(tier), mdCell(row.Status),
			mdCell(enforcedBy), mdCell(evidence), mdCell(owner), mdCell(row.Note))
	}
	return b.String()
}

func resolveEmbedded(t *testing.T, tb *Table) map[string]Resolved {
	t.Helper()
	p, err := LoadGRP()
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Resolve(tb)
	if err != nil {
		t.Fatalf("Resolve(embedded plan): %v", err)
	}
	return res
}

// mdCell keeps a value inside one Markdown table cell.
func mdCell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

// diffHint names the first line where the file on disk and the rendered plan differ.
func diffHint(file, fresh string) string {
	a, b := strings.Split(file, "\n"), strings.Split(fresh, "\n")
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return fmt.Sprintf("first difference at line %d:\n  on disk:  %q\n  rendered: %q", i+1, a[i], b[i])
		}
	}
	return fmt.Sprintf("on disk has %d lines, rendered has %d", len(a), len(b))
}

// findBy returns the first guideline id matching keep, failing the test if none.
func findBy(t *testing.T, tb *Table, keep func(Guideline) bool) string {
	t.Helper()
	for _, g := range tb.Guidelines {
		if keep(g) {
			return g.ID
		}
	}
	t.Fatal("no guideline matches the search")
	return ""
}
