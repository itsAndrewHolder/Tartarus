package misra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestPromisedRows (CP 9.13c): what finished cards promised of one coverage
// row. The general tests accept any two evidence kinds, so a row could lose
// the evidence its card names and stay green.
func TestPromisedRows(t *testing.T) {
	_, c := loadCov(t)
	for _, tc := range []struct {
		card, id, status, evidence string
		note                       []string
	}{
		{"8.5", "Rule 19.3", "partial", "static-decidable,review", []string{"8.6"}},
		{"8.11", "Dir 4.14", "partial", "static-decidable,review", []string{"Intraprocedural"}},
		{"8.11b", "Dir 4.15", "partial", "static-decidable,dynamic", []string{"mech-ieee-detected"}},
		{"8.21a", "Dir 4.13", "enforced", "static-decidable,dynamic,formal", nil},
		{"8.32", "Rule 13.2", "partial", "static-decidable,dynamic", nil},
		{"8.38", "Rule 22.4", "enforced", "static-decidable,review", []string{"Tier 0 by construction"}},
		{"8.38", "Rule 22.5", "enforced", "static-decidable,review", []string{"Tier 0 by construction"}},
		{"8.38", "Rule 22.6", "enforced", "static-decidable,review", []string{"Tier 0 by construction"}},
		{"8.34", "Rule 19.1", "partial", "static-decidable,dynamic,formal", nil},
		{"8.35", "Rule 21.18", "partial", "static-decidable,dynamic,formal", nil},
		{"8.36", "Rule 21.19", "partial", "static-decidable,review", nil},
		{"8.36", "Rule 21.20", "partial", "static-decidable,review", nil},
		{"8.37", "Rule 22.2", "enforced", "static-decidable,dynamic", []string{"Tier 0 by construction: T-L1-NO-MALLOC", "Tiers 1-3: T-M25-R22-2"}},
	} {
		owner := tc.card
		if later := map[string]string{"Rule 19.3": "8.6", "Dir 4.15": "8.10"}[tc.id]; later != "" {
			owner = later
		}
		r, ok := c.Row(tc.id)
		if !ok || r.OwnerCheckpoint != owner || r.Status != tc.status || strings.Join(r.EvidenceKind, ",") != tc.evidence || r.Fixture == "" {
			t.Errorf("CP %s: %s is %q on %v with fixture %q, want %q on %s", tc.card, tc.id, r.Status, r.EvidenceKind, r.Fixture, tc.status, tc.evidence)
		}
		for _, n := range tc.note {
			if !strings.Contains(r.Note, n) {
				t.Errorf("CP %s: the note of %s no longer says %q: %s", tc.card, tc.id, n, r.Note)
			}
		}
	}
	for _, id := range []string{"Rule 17.1", "Rule 21.4", "Rule 21.5", "Rule 21.9", "Rule 21.10", "Rule 21.14"} {
		if r, ok := c.Row(id); !ok || r.Status != "enforced" || r.OwnerCheckpoint != "8.20" {
			t.Errorf("CP 8.20: %s is %q, owner %q", id, r.Status, r.OwnerCheckpoint)
		}
	}
	for _, id := range []string{"Rule 8.18", "Rule 8.19"} {
		if r, ok := c.Row(id); !ok || r.Status != "enforced" || !slices.Equal(r.EnforcingRuleIDs, []string{"T-L1-NO-TENTATIVE-DEF"}) || r.Fixture == "" {
			t.Errorf("CP 8.2: %s is %q by %v with fixture %q", id, r.Status, r.EnforcingRuleIDs, r.Fixture)
		}
	}
	ms, err := LoadMechanisms()
	if err != nil || !slices.ContainsFunc(ms, func(m Mechanism) bool { return m.ID == "mech-ieee-detected" }) {
		t.Errorf("CP 8.11b: mechanisms.json has no mech-ieee-detected (%v)", err)
	}
	if cat, ok := load(t).Lookup("Rule 21.18"); !ok || !strings.EqualFold(cat.Category, "mandatory") {
		t.Errorf("CP 8.35: Rule 21.18 is %q", cat.Category)
	}
}

// TestCompilerEvidenceRows (CP 2.16, 9.13c): the rows enforced by a compiler
// and the slices of TestCompilerEvidence are the same set. TestCompilerEvidence
// (internal/e2e) runs what expect.json lists; nothing tied that list to the
// coverage table. A row whose fixture lies in testdata/misra25 has its must-fail
// run there (TestMisra25).
func TestCompilerEvidenceRows(t *testing.T) {
	_, c := loadCov(t)
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "compiler_evidence", "expect.json"))
	if err != nil {
		t.Fatal(err)
	}
	var exp struct {
		Items []struct{ Guideline, Dir string }
	}
	if err := json.Unmarshal(raw, &exp); err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{}
	for _, it := range exp.Items {
		listed[it.Guideline] = "testdata/compiler_evidence/" + it.Dir
	}
	for _, p := range compilerRowProblems(c.Rows, listed) {
		t.Error(p)
	}
	if len(listed) < 10 {
		t.Errorf("%d compiler evidence slices, want at least 10", len(listed))
	}
	// The failing example: a new row that names any existing directory.
	seeded := append(slices.Clone(c.Rows), CoverageRow{ID: "Rule 99.9", Status: "enforced", EvidenceKind: []string{EvidenceCompiler}, Fixture: "testdata/clean"})
	if got := compilerRowProblems(seeded, listed); len(got) != 1 {
		t.Errorf("a compiler row without a must-fail slice gives %v", got)
	}
}

func compilerRowProblems(rows []CoverageRow, listed map[string]string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range rows {
		if r.Status != "enforced" || !slices.Contains(r.EvidenceKind, EvidenceCompiler) {
			continue
		}
		seen[r.ID] = true
		if r.Fixture != listed[r.ID] && !strings.HasPrefix(r.Fixture, "testdata/misra25/") {
			out = append(out, r.ID+": enforced by a compiler, but expect.json does not run its fixture "+r.Fixture)
		}
	}
	for id := range listed {
		if !seen[id] {
			out = append(out, id+": in expect.json, but its row is not enforced by a compiler")
		}
	}
	return out
}
