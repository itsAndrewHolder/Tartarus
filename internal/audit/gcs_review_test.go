package audit

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// reviewTestInputs returns the synthetic fixture plus one coverage row (and its
// Tier 0 resolution) for a review directive the base fixture does not list, so
// a directive such as "Dir 4.2" has a GCS row to judge.
func reviewTestInputs(t *testing.T, id string) Inputs {
	t.Helper()
	in := synthetic(t)
	in.Coverage.Rows = append(in.Coverage.Rows, misra.CoverageRow{
		ID: id, Status: misra.StatusUnenforced, EvidenceKind: []string{misra.EvidenceReview},
	})
	in.Tier0[id] = misra.Resolved{Original: "required", Tier0: "mandatory"}
	tbl, err := misra.Parse([]byte(`{"standard":"MISRA C:2025","guidelines":[
 {"id":"Dir 4.1","kind":"directive","category":"required","applies_to":{"c90":true}},
 {"id":"` + id + `","kind":"directive","category":"required","applies_to":{"c90":true}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Table = tbl
	return in
}

// reviewTestAttestation builds a schema-1 attestation with one directive entry.
func reviewTestAttestation(id, evidence string) *contract.Review {
	return &contract.Review{Schema: 1, Directives: map[string]contract.ReviewEntry{
		id: {Reviewer: "a.reviewer", Date: "2025-01-02", Evidence: evidence},
	}}
}

// reviewTestRow returns the GCS row for id, failing when the row is absent.
func reviewTestRow(t *testing.T, g GCS, id string) Row {
	t.Helper()
	for _, r := range g.Rows {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no GCS row %q", id)
	return Row{}
}

// TestGCSReviewAttestation (CP 2.17) pins how a recorded review attestation
// reaches the GCS: a fresh entry makes a directive compliant with evidence kind
// review, stale or absent evidence is evidence-missing (never a silent pass),
// and a slice without an attestation keeps the golden behaviour.
func TestGCSReviewAttestation(t *testing.T) {
	const text = "bounded clamp, no failure paths"

	// Fresh attestation: compliant, evidence kind review, text carried through.
	in := synthetic(t)
	in.Review = reviewTestAttestation("4.1", text)
	r := reviewTestRow(t, Build(in), "Dir 4.1")
	if r.Status != StatusCompliant {
		t.Errorf("fresh attestation: Dir 4.1 status %s, want %s", r.Status, StatusCompliant)
	}
	if len(r.EvidenceKind) != 1 || r.EvidenceKind[0] != misra.EvidenceReview {
		t.Errorf("fresh attestation: evidence kind %v, want [%s]", r.EvidenceKind, misra.EvidenceReview)
	}
	if len(r.Evidence) != 1 || !strings.Contains(r.Evidence[0], text) {
		t.Errorf("fresh attestation: evidence %v does not carry the recorded text", r.Evidence)
	}

	// The recorded covers no longer match the slice: evidence-missing, naming
	// the stale rule id, never a silent pass.
	in = synthetic(t)
	in.Review = reviewTestAttestation("4.1", text)
	in.ReviewStale = []string{"4.1"}
	r = reviewTestRow(t, Build(in), "Dir 4.1")
	if r.Status != StatusEvidenceMissing {
		t.Errorf("stale attestation: Dir 4.1 status %s, want %s", r.Status, StatusEvidenceMissing)
	}
	if ev := strings.Join(r.Evidence, "; "); !strings.Contains(ev, "T-REVIEW-STALE") {
		t.Errorf("stale attestation: evidence %q does not name T-REVIEW-STALE", ev)
	}
	if r.OwnerCheckpoint == "" {
		t.Error("stale attestation: no owner checkpoint")
	}

	// The attestation exists but covers another directive: still missing.
	in = reviewTestInputs(t, "Dir 4.2")
	in.Review = reviewTestAttestation("4.1", text)
	r = reviewTestRow(t, Build(in), "Dir 4.2")
	if r.Status != StatusEvidenceMissing {
		t.Errorf("missing entry: Dir 4.2 status %s, want %s", r.Status, StatusEvidenceMissing)
	}
	if ev := strings.Join(r.Evidence, "; "); !strings.Contains(ev, "no review attestation for Dir 4.2") {
		t.Errorf("missing entry: evidence %q does not ask for a review", ev)
	}

	// No attestation at all: the status the golden GCS has always shown.
	in = synthetic(t)
	in.Review = nil
	r = reviewTestRow(t, Build(in), "Dir 4.1")
	if r.Status != StatusEvidenceMissing {
		t.Errorf("no attestation: Dir 4.1 status %s, want %s", r.Status, StatusEvidenceMissing)
	}
	if ev := strings.Join(r.Evidence, "; "); strings.Contains(ev, "review: ") {
		t.Errorf("no attestation: evidence %q claims reviewed evidence", ev)
	}
}
