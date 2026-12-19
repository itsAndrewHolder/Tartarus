package misra_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

type misra25ExpectRow struct {
	Slug string `json:"slug"`
	Kind string `json:"kind"`
	Dir  string `json:"dir,omitempty"`
	Rule string `json:"rule"`
	File string `json:"file"`
	Line int    `json:"line"`
	Gate string `json:"gate,omitempty"`
}

// comparesRuns (CP 8.32): the row expects a finding about whole runs, which
// has no source line. The e2e row then matches only a finding without one.
func (r misra25ExpectRow) comparesRuns() bool {
	return r.Kind == "neg" && strings.HasPrefix(r.Gate, "L4-") && r.File == "" && r.Line == 0
}

func (r misra25ExpectRow) fixtureDirName() string {
	if strings.TrimSpace(r.Dir) != "" {
		return r.Dir
	}
	return r.Kind
}

// TestM25RulesHaveFixtures (CP 8.1, Axiom 7) verifies that:
//  1. Every registry rule whose ID starts with "T-M25-" appears in
//     testdata/misra25/expect.json with both a "neg" and a "pos" fixture
//     directory that exist on disk.
//  2. Every row in testdata/misra25/expect.json points to an existing fixture
//     directory with a tartarus.json manifest.
//  3. Every "enforced" row in docs/misra/coverage.json that names a T-M25- rule
//     points to an existing fixture directory.
func TestM25RulesHaveFixtures(t *testing.T) {
	root := filepath.Join("..", "..")
	expectPath := filepath.Join(root, "testdata", "misra25", "expect.json")
	raw, err := os.ReadFile(expectPath)
	if err != nil {
		t.Fatalf("read %s: %v", expectPath, err)
	}
	var rows []misra25ExpectRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("parse %s: %v", expectPath, err)
	}
	if len(rows) == 0 {
		t.Fatalf("%s has no rows", expectPath)
	}

	hasNeg := map[string]bool{}
	hasPos := map[string]bool{}
	for i, r := range rows {
		if r.Slug == "" || r.Rule == "" || (r.File == "" && !r.comparesRuns()) {
			t.Errorf("row %d missing required slug/rule/file: %+v", i, r)
			continue
		}
		if r.Kind != "neg" && r.Kind != "pos" {
			t.Errorf("row %d invalid kind %q (want neg or pos): %+v", i, r.Kind, r)
			continue
		}
		if r.Kind == "neg" && r.Line <= 0 && !r.comparesRuns() {
			t.Errorf("row %d neg fixture must specify positive line number: %+v", i, r)
		}
		dir := filepath.Join(root, "testdata", "misra25", r.Slug, r.fixtureDirName())
		st, err := os.Stat(dir)
		if err != nil || !st.IsDir() {
			t.Errorf("row %d fixture dir missing: %s", i, dir)
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "tartarus.json")); err != nil {
			t.Errorf("row %d fixture dir missing tartarus.json: %s", i, dir)
		}
		if r.Kind == "neg" {
			hasNeg[r.Rule] = true
		} else {
			hasPos[r.Rule] = true
		}
	}

	m25Count := 0
	for _, doc := range diag.AllRegisteredRules() {
		if !strings.HasPrefix(doc.ID, "T-M25-") {
			continue
		}
		m25Count++
		if !hasNeg[doc.ID] {
			t.Errorf("registry rule %s has no neg fixture row in testdata/misra25/expect.json", doc.ID)
		}
		if !hasPos[doc.ID] {
			t.Errorf("registry rule %s has no pos fixture row in testdata/misra25/expect.json", doc.ID)
		}
	}
	if m25Count == 0 {
		t.Fatal("expected at least one T-M25-* rule in registry (T-M25-R0-0)")
	}

	cov, err := misra.LoadCoverage()
	if err != nil {
		t.Fatalf("LoadCoverage: %v", err)
	}
	for _, cr := range cov.Rows {
		if cr.Status == misra.StatusDisapplied {
			if err := misra.ValidateDisappliedRow(cr, root, func(id string) bool {
				_, ok := diag.LookupRule(id)
				return ok
			}); err != nil {
				t.Error(err)
			}
			if !hasNeg[cr.ReplacedBy] {
				t.Errorf("disapplied coverage row %s replacement %s has no neg fixture row in testdata/misra25/expect.json", cr.ID, cr.ReplacedBy)
			}
			if !hasPos[cr.ReplacedBy] {
				t.Errorf("disapplied coverage row %s replacement %s has no pos fixture row in testdata/misra25/expect.json", cr.ID, cr.ReplacedBy)
			}
			continue
		}
		if cr.Status != misra.StatusEnforced {
			continue
		}
		usesM25 := false
		for _, rid := range cr.EnforcingRuleIDs {
			if strings.HasPrefix(rid, "T-M25-") {
				usesM25 = true
				break
			}
		}
		if !usesM25 {
			continue
		}
		if cr.Fixture == "" {
			t.Errorf("coverage row %s is enforced by T-M25-* but has empty fixture", cr.ID)
			continue
		}
		fixPath := filepath.Join(root, filepath.FromSlash(cr.Fixture))
		if st, err := os.Stat(fixPath); err != nil || !st.IsDir() {
			t.Errorf("coverage row %s fixture directory missing: %s", cr.ID, fixPath)
		}
	}
}

// TestSeverityForComplianceTier0VsTier1 (CP 8.1) proves that Tier 0 returns
// the stricter GRP category while Tiers 1-3 return the original MISRA C:2025
// category.
func TestSeverityForComplianceTier0VsTier1(t *testing.T) {
	tbl, err := misra.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// Rule 8.18 is Required in MISRA C:2025 -> mandatory in Tier 0, required in Tier 1.
	t0, ok := tbl.SeverityForCompliance("Rule 8.18", "tier0")
	if !ok || t0 != "mandatory" {
		t.Fatalf("Rule 8.18 tier0 = (%q, %v), want (mandatory, true)", t0, ok)
	}
	t1, ok := tbl.SeverityForCompliance("Rule 8.18", "tier1")
	if !ok || t1 != "required" {
		t.Fatalf("Rule 8.18 tier1 = (%q, %v), want (required, true)", t1, ok)
	}
	// Rule 8.9 is Advisory in MISRA C:2025 -> required in Tier 0, advisory in Tier 1.
	a0, ok := tbl.SeverityForCompliance("Rule 8.9", "portable")
	if !ok || a0 != "required" {
		t.Fatalf("Rule 8.9 portable = (%q, %v), want (required, true)", a0, ok)
	}
	a1, ok := tbl.SeverityForCompliance("Rule 8.9", "c89_lp64")
	if !ok || a1 != "advisory" {
		t.Fatalf("Rule 8.9 c89_lp64 = (%q, %v), want (advisory, true)", a1, ok)
	}
}

// TestDisappliedRowRequiresReplacementAndFixture (CP 8.6) proves that a
// coverage row with status "disapplied" is rejected unless it names both an
// existing registered replacement rule and an existing testdata/ fixture dir.
func TestDisappliedRowRequiresReplacementAndFixture(t *testing.T) {
	root := filepath.Join("..", "..")
	lookup := func(id string) bool {
		_, ok := diag.LookupRule(id)
		return ok
	}

	valid := misra.CoverageRow{
		ID:         "Rule 19.2",
		Status:     misra.StatusDisapplied,
		ReplacedBy: "T-L1-TAGGED-UNION",
		Fixture:    "testdata/misra25/tagged_union",
	}
	if err := misra.ValidateDisappliedRow(valid, root, lookup); err != nil {
		t.Fatalf("valid disapplied row rejected: %v", err)
	}

	badCases := []struct {
		name string
		row  misra.CoverageRow
	}{
		{
			name: "missing replacement rule",
			row: misra.CoverageRow{
				ID:      "Rule 19.2",
				Status:  misra.StatusDisapplied,
				Fixture: "testdata/misra25/tagged_union",
			},
		},
		{
			name: "unknown replacement rule",
			row: misra.CoverageRow{
				ID:         "Rule 19.2",
				Status:     misra.StatusDisapplied,
				ReplacedBy: "T-L1-NO-SUCH-RULE",
				Fixture:    "testdata/misra25/tagged_union",
			},
		},
		{
			name: "empty fixture",
			row: misra.CoverageRow{
				ID:         "Rule 19.2",
				Status:     misra.StatusDisapplied,
				ReplacedBy: "T-L1-TAGGED-UNION",
			},
		},
		{
			name: "missing fixture directory",
			row: misra.CoverageRow{
				ID:         "Rule 19.2",
				Status:     misra.StatusDisapplied,
				ReplacedBy: "T-L1-TAGGED-UNION",
				Fixture:    "testdata/misra25/does_not_exist",
			},
		},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := misra.ValidateDisappliedRow(tc.row, root, lookup); err == nil {
				t.Fatalf("expected ValidateDisappliedRow to reject %s", tc.name)
			}
		})
	}
}
