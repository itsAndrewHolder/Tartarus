package misra

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// c90DirectiveIDs are the 19 C90 directives, in directives.json order.
var c90DirectiveIDs = []string{
	"Dir 1.1", "Dir 1.2", "Dir 2.1", "Dir 3.1",
	"Dir 4.1", "Dir 4.2", "Dir 4.3", "Dir 4.4", "Dir 4.5", "Dir 4.6",
	"Dir 4.7", "Dir 4.8", "Dir 4.9", "Dir 4.10", "Dir 4.11", "Dir 4.12",
	"Dir 4.13", "Dir 4.14", "Dir 4.15",
}

// TestDirectiveRows (CP 2.18, CP 9.13): directives.json covers all 19 C90
// directives plus tracked cross-tier C11 directives (Dir 5.3), once each and
// in order, matching coverage.json; every owner exists in the checkpoint index,
// and every row names a known evidence kind and a short own-words note.
func TestDirectiveRows(t *testing.T) {
	tb := load(t)
	d, err := LoadDirectives()
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := append(append([]string(nil), c90DirectiveIDs...), "Dir 5.3")
	if len(d.Directives) != len(wantIDs) {
		t.Fatalf("%d directive rows, want %d", len(d.Directives), len(wantIDs))
	}
	for i, want := range wantIDs {
		if got := d.Directives[i].ID; got != want {
			t.Errorf("row %d is %s, want %s", i, got, want)
		}
	}
	// The same set in the same order as the coverage table's directive rows.
	cov, err := LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	var covDirs []string
	for _, r := range cov.Rows {
		if strings.HasPrefix(r.ID, "Dir ") {
			covDirs = append(covDirs, r.ID)
		}
	}
	if strings.Join(covDirs, "|") != strings.Join(wantIDs, "|") {
		t.Errorf("coverage.json directive rows are %v, want %v", covDirs, wantIDs)
	}
	index, err := os.ReadFile(filepath.Join("..", "..", "docs", "v0.4.0", "checkpoints", "index.md"))
	if err != nil {
		t.Fatalf("%v (the plan pack is installed by CP 0.0)", err)
	}
	for _, r := range d.Directives {
		if g, ok := tb.Lookup(r.ID); !ok || g.Kind != "directive" {
			t.Errorf("%s is not a directive in the facts table", r.ID)
		}
		if !contains(evidenceKinds, r.EvidenceKind) {
			t.Errorf("%s evidence kind %q is not one of %v", r.ID, r.EvidenceKind, evidenceKinds)
		}
		if len(r.OwnerCheckpoints) == 0 {
			t.Errorf("%s has no owner checkpoint", r.ID)
			continue
		}
		for _, owner := range r.OwnerCheckpoints {
			re := regexp.MustCompile(`(?m)^\| ` + regexp.QuoteMeta(owner) + ` \|`)
			if !re.Match(index) {
				t.Errorf("%s is owned by checkpoint %q, which index.md has no row for", r.ID, owner)
			}
		}
		if r.Note == "" || len(strings.Fields(r.Note)) > 15 || len(r.Note) > 120 {
			t.Errorf("%s note %q is empty, longer than 15 words, or exceeds 120 bytes", r.ID, r.Note)
		}
	}
	if row, ok := d.Row("Dir 4.9"); !ok || row.Status != StatusEnforced {
		t.Errorf("Dir 4.9 = %q, want %s", row.Status, StatusEnforced)
	}
	dr, ok := d.Row("Dir 5.3")
	cr, covered := cov.Row("Dir 5.3")
	if !ok || !covered || dr.Status != StatusEnforced ||
		cr.Status != StatusEnforced || dr.Artifact != "T-L1-THREAD-CREATE" ||
		dr.EvidenceKind != EvidenceStatic ||
		strings.Join(dr.OwnerCheckpoints, ",") != "9.13" ||
		cr.OwnerCheckpoint != "9.13" ||
		strings.Join(cr.EnforcingRuleIDs, ",") != dr.Artifact ||
		strings.Join(cr.EvidenceKind, ",") != EvidenceStatic ||
		cr.Fixture != "testdata/negative/131_thread_create_direct" {
		t.Fatalf("Dir 5.3 metadata mismatch: %+v %+v", dr, cr)
	}
}

// TestDirectiveEnforcedHasArtifact: an enforced directive names evidence that
// exists now, and a path artifact must be on disk.
func TestDirectiveEnforcedHasArtifact(t *testing.T) {
	d, err := LoadDirectives()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range d.Directives {
		if strings.TrimSpace(r.Artifact) == "" {
			t.Errorf("%s has no artifact", r.ID)
			continue
		}
		if r.Status != StatusEnforced {
			continue
		}
		if !strings.ContainsAny(r.Artifact, "./") {
			continue // a rule id; its existence is pinned by coverage.json
		}
		if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(r.Artifact))); err != nil {
			t.Errorf("%s is enforced by %q, which is not in the repo: %v", r.ID, r.Artifact, err)
		}
	}
}
