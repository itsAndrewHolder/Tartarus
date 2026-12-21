package misra

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadCov(t *testing.T) (*Table, *Coverage) {
	t.Helper()
	tb := load(t)
	c, err := LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	return tb, c
}

// TestCoverageAllC90Rows: every C90 guideline has a row, and any extra rows
// belong to non-C90 guidelines in the facts table (e.g. C11 rules 21.25, 21.26 and 22.11-22.20).
func TestCoverageAllC90Rows(t *testing.T) {
	tb, c := loadCov(t)
	n := 0
	for _, g := range tb.Guidelines {
		if !g.AppliesTo.C90 {
			continue
		}
		n++
		if _, ok := c.Row(g.ID); !ok {
			t.Errorf("C90 guideline %s has no coverage row", g.ID)
		}
	}
	want(t, "C90 guidelines", n, 173)
	c90Rows := 0
	nonC90Rows := 0
	for _, r := range c.Rows {
		g, ok := tb.Lookup(r.ID)
		if !ok {
			continue
		}
		if g.AppliesTo.C90 {
			c90Rows++
		} else {
			nonC90Rows++
			if !g.AppliesTo.C99 && !g.AppliesTo.C11 {
				t.Errorf("%s: non-C90 row does not apply to C99 or C11", r.ID)
			}
		}
	}
	want(t, "C90 coverage rows", c90Rows, 173)
	want(t, "non-C90 coverage rows", nonC90Rows, 12)
	want(t, "total coverage rows", len(c.Rows), 185)
	statuses := map[string]bool{StatusEnforced: true, StatusPartial: true, StatusUnenforced: true, StatusDisapplied: true, StatusNAEdition: true}
	kinds := map[string]bool{EvidenceCompiler: true, EvidenceStatic: true, EvidenceDynamic: true, EvidenceFormal: true, EvidenceReview: true}
	unenforced := 0
	for _, r := range c.Rows {
		g, ok := tb.Lookup(r.ID)
		if !ok {
			t.Errorf("%s: not in the facts table", r.ID)
			continue
		}
		if !statuses[r.Status] {
			t.Errorf("%s: status %q", r.ID, r.Status)
		}
		if r.Status == StatusNAEdition && g.AppliesTo.C90 {
			t.Errorf("%s: n/a(edition) on a C90 guideline", r.ID)
		}
		if r.Status == StatusUnenforced {
			unenforced++
			if len(r.EnforcingRuleIDs) != 0 {
				t.Errorf("%s: unenforced but lists enforcing rules %v", r.ID, r.EnforcingRuleIDs)
			}
		} else if len(r.EnforcingRuleIDs) == 0 {
			t.Errorf("%s: %s needs at least one enforcing rule id", r.ID, r.Status)
		}
		if len(r.EvidenceKind) == 0 {
			t.Errorf("%s: no evidence kind", r.ID)
		}
		for _, k := range r.EvidenceKind {
			if !kinds[k] {
				t.Errorf("%s: evidence kind %q", r.ID, k)
			}
		}
		if n := len(strings.Fields(r.Note)); n > 15 || len(r.Note) > 120 {
			t.Errorf("%s: note too long (%d words)", r.ID, n)
		}
	}
	if unenforced == 0 {
		t.Error("no unenforced rows: the table must stay honest about gaps")
	}
}

// TestCoverageEnforcedHasFixture: every enforced row points at an existing
// negative fixture directory.
func TestCoverageEnforcedHasFixture(t *testing.T) {
	_, c := loadCov(t)
	root := filepath.Join("..", "..")
	for _, r := range c.Rows {
		if r.Status != StatusEnforced {
			continue
		}
		if !strings.HasPrefix(r.Fixture, "testdata/") {
			t.Errorf("%s: enforced without a testdata/ fixture (%q)", r.ID, r.Fixture)
			continue
		}
		if st, err := os.Stat(filepath.Join(root, r.Fixture)); err != nil || !st.IsDir() {
			t.Errorf("%s: fixture %s does not exist", r.ID, r.Fixture)
		}
	}
}

// TestCoverageUndecidableEvidence: an undecidable rule can only be backed by
// dynamic, formal or review evidence (static checks alone cannot settle it).
func TestCoverageUndecidableEvidence(t *testing.T) {
	tb, c := loadCov(t)
	for _, r := range c.Rows {
		g, _ := tb.Lookup(r.ID)
		if g.Decidability != "undecidable" {
			continue
		}
		ok := false
		for _, k := range r.EvidenceKind {
			if k == EvidenceDynamic || k == EvidenceFormal || k == EvidenceReview {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s: undecidable rule with evidence %v", r.ID, r.EvidenceKind)
		}
	}
}

// TestCoverageSeverity: Severity is the MISRA category until CP 2.9.
func TestCoverageSeverity(t *testing.T) {
	tb := load(t)
	if s, ok := tb.Severity("Rule 9.1"); !ok || s != "mandatory" {
		t.Fatalf("Severity(Rule 9.1) = %q, %v", s, ok)
	}
	if _, ok := tb.Severity("Rule 99.1"); ok {
		t.Fatal("unknown id must not have a severity")
	}
}

// TestImageBuildSeesEmbeds: the image's Go build stage copies only named
// paths, so every file a docs/*/embed.go shim embeds (docs/misra, docs/bench,
// docs/cwe and any later one) must be copied there and re-included past
// .dockerignore's docs/ exclusion (the CP 2.5 table once broke `make image`;
// CP 8.17 widened the check from docs/misra to every shim).
func TestImageBuildSeesEmbeds(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	shims, err := filepath.Glob(filepath.Join(root, "docs", "*", "embed.go"))
	if err != nil || len(shims) == 0 {
		t.Fatalf("no docs/*/embed.go shims found: %v", err)
	}
	df := read("docker/Dockerfile")
	di := read(".dockerignore")
	for _, shimPath := range shims {
		dir := "docs/" + filepath.Base(filepath.Dir(shimPath))
		shim := read(dir + "/embed.go")
		files := []string{"embed.go"}
		for _, l := range strings.Split(shim, "\n") {
			if strings.HasPrefix(l, "//go:embed ") {
				files = append(files, strings.Fields(l)[1:]...)
			}
		}
		for _, f := range files {
			p := dir + "/" + f
			if !strings.Contains(df, p) {
				t.Errorf("docker/Dockerfile does not copy %s into the Go build stage", p)
			}
			if !strings.Contains(di, "\n!"+p+"\n") {
				t.Errorf(".dockerignore does not re-include %s", p)
			}
		}
	}
}
