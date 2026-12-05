package contract

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reviewTestSlice(t *testing.T) (string, *Manifest) {
	t.Helper()
	dir := setupTestSlice(t)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	return dir, m
}

// TestOldLocksStillVerify: a lock taken with no .tartarus-review.json verifies
// unchanged, omits attestation_hash, and round-trips byte-identically. CP 3.7:
// it also omits negative_probe_hashes, and every shipped core lock verifies.
func TestOldLocksStillVerify(t *testing.T) {
	checkShippedLocksVerify(t)
	dir, m := reviewTestSlice(t)
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatalf("compute lock: %v", err)
	}
	if lf.AttestationHash != "" {
		t.Fatalf("no review file but attestation_hash = %q", lf.AttestationHash)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("lock without an attestation must verify: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, LockFilename))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "attestation_hash") {
		t.Fatalf("empty attestation_hash must be omitted: %s", data)
	}
	if strings.Contains(string(data), "negative_probe_hashes") {
		t.Fatalf("a slice without negative_probes must omit negative_probe_hashes (CP 3.7): %s", data)
	}
	var round Lockfile
	if err := json.Unmarshal(data, &round); err != nil {
		t.Fatal(err)
	}
	again, err := json.MarshalIndent(&round, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	again = append(again, '\n')
	if string(again) != string(data) {
		t.Fatalf("legacy lock JSON did not round-trip:\n got %s\nwant %s", again, data)
	}
	if round.LockDigest != lf.LockDigest {
		t.Fatalf("digest changed on round-trip: %q vs %q", round.LockDigest, lf.LockDigest)
	}
}

func TestReviewRejectsUnknownDirective(t *testing.T) {
	dir, m := reviewTestSlice(t)
	if IsReviewDirective("4.3") || !IsReviewDirective("4.13") {
		t.Fatal("IsReviewDirective misclassifies directive ids")
	}
	if err := WriteReview(dir, m, "4.3", "reviewed", "qa", time.Now()); err == nil {
		t.Fatal("WriteReview accepted unknown directive 4.3")
	}
	bad := `{"schema":1,"directives":{"4.3":{"reviewer":"qa","date":"2026-12-04","evidence":"x",` +
		`"covers":{"manifest_hash":"","source_hashes":{}}}}}`
	if err := os.WriteFile(filepath.Join(dir, ReviewFile), []byte(bad), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadReview(dir); err == nil {
		t.Fatal("LoadReview accepted unknown directive 4.3")
	}
	if err := os.Remove(filepath.Join(dir, ReviewFile)); err != nil {
		t.Fatal(err)
	}
	if err := WriteReview(dir, m, "3.1", "every function traces to the L0 contract", "qa", time.Now()); err != nil {
		t.Fatalf("WriteReview on a valid directive: %v", err)
	}
	r, err := LoadReview(dir)
	if err != nil || r == nil {
		t.Fatalf("LoadReview: r=%v err=%v", r, err)
	}
	if r.Schema != 1 || len(r.Directives) != 1 || r.Directives["3.1"].Evidence == "" {
		t.Fatalf("unexpected review content: %+v", r)
	}
}

func TestReviewEmptyEvidence(t *testing.T) {
	dir, m := reviewTestSlice(t)
	if err := WriteReview(dir, m, "4.1", " \n\t ", "qa", time.Now()); err == nil {
		t.Fatal("WriteReview accepted whitespace-only evidence")
	}
	if h, err := ReviewFileHash(dir); err != nil || h != "" {
		t.Fatalf("refused review still wrote a file: hash=%q err=%v", h, err)
	}
	if r, err := LoadReview(dir); err != nil || r != nil {
		t.Fatalf("absent review must load as (nil, nil): r=%v err=%v", r, err)
	}
}

func TestReviewStaleAfterSourceEdit(t *testing.T) {
	dir, m := reviewTestSlice(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	if err := WriteReview(dir, m, "4.1", "runtime failures minimised by bounded loops", "qa", now); err != nil {
		t.Fatalf("write review: %v", err)
	}
	r, err := LoadReview(dir)
	if err != nil || r == nil {
		t.Fatalf("load review: r=%v err=%v", r, err)
	}
	if got := r.Directives["4.1"].Date; got != "2026-12-04" {
		t.Fatalf("date = %q, want 2026-12-04", got)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if lf.AttestationHash == "" {
		t.Fatal("ComputeLock did not pin attestation_hash")
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("fresh attestation must verify: %v", err)
	}
	if stale, err := r.Stale(dir, m); err != nil || len(stale) != 0 {
		t.Fatalf("Stale on fresh attestation = %v, %v", stale, err)
	}
	// Editing a source is stale, not lock drift: sources are not in the lock.
	if err := os.WriteFile(filepath.Join(dir, "demo.c"),
		[]byte("#include \"demo.h\"\nint demo_fn(int x) { return x * 2; }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("editing a source must not be lock drift: %v", err)
	}
	stale, err := r.Stale(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 1 || stale[0] != "4.1" {
		t.Fatalf("stale = %v, want [4.1]", stale)
	}
}

func TestReviewDriftAfterLock(t *testing.T) {
	dir, m := reviewTestSlice(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	if err := WriteReview(dir, m, "4.2", "no inline assembly in this slice", "qa", now); err != nil {
		t.Fatal(err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("locked attestation must verify: %v", err)
	}
	if err := WriteReview(dir, m, "4.2", "no inline assembly anywhere", "qa", now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	err = VerifyLock(dir, m)
	var rde *ReviewDriftError
	if !errors.As(err, &rde) || rde.RuleID != ReviewDriftRuleID {
		t.Fatalf("want %s, got %v", ReviewDriftRuleID, err)
	}
	// Raw byte tampering drifts too.
	if err := os.WriteFile(filepath.Join(dir, ReviewFile), []byte("{\"schema\":1,\"directives\":{}}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); !errors.As(err, &rde) {
		t.Fatalf("tampered bytes did not drift: %v", err)
	}
	// Re-locking clears the drift.
	lf2, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteLock(dir, lf2); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("re-locked attestation must verify: %v", err)
	}
}
