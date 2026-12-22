package audit

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// copySlice copies a committed slice (its regular files, lock included, state
// excluded) to a temp dir and returns the copy.
func copySlice(t *testing.T, rel string) string {
	t.Helper()
	src := filepath.Join("..", "..", rel)
	dst := filepath.Join(t.TempDir(), filepath.Base(rel))
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, r), 0o755)
		}
		if d.Name() == contract.StateFilename {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, r), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func relock(t *testing.T, dir string) {
	t.Helper()
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if old, err := contract.LoadLock(dir); err == nil {
		lf.CarryAmendments(old)
	}
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
}

func onlyEntry(t *testing.T, dir string) LockEntry {
	t.Helper()
	r, err := BuildLocks(LocksInputs{Target: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Locks) != 1 {
		t.Fatalf("want 1 slice, got %+v", r.Locks)
	}
	if r.Summary.Deviations != 0 {
		t.Fatal("deviations must always be 0")
	}
	return r.Locks[0]
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, []byte(text)...), 0o644); err != nil {
		t.Fatal(err)
	}
}

// recordReview writes a schema-1 Dir 4.2 attestation covering the slice as it
// stands now.
func recordReview(t *testing.T, dir string) {
	t.Helper()
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	cov, err := contract.ComputeCovers(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	rev := contract.Review{Schema: 1, Directives: map[string]contract.ReviewEntry{
		"4.2": {Reviewer: "test", Date: "2026-12-15", Evidence: "no assembly", Covers: cov}}}
	b, err := json.MarshalIndent(rev, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, contract.ReviewFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestLocksValid: the committed core/t_diff verifies, has no attestation.
func TestLocksValid(t *testing.T) {
	e := onlyEntry(t, copySlice(t, "core/t_diff"))
	if !e.LockValid || e.Lock != LockValid || len(e.DriftRules) != 0 || e.Attestation != AttestAbsent || e.Slice != "t_diff" {
		t.Fatalf("entry = %+v", e)
	}
}

// TestLocksTierChange (CP 3.1): another compliance in the manifest after
// locking is T-L0-CONTRACT-DRIFT, by the same mapping the L0 gate uses.
func TestLocksTierChange(t *testing.T) {
	dir := copySlice(t, "testdata/dialect_c99")
	path := filepath.Join(dir, "tartarus.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(raw), `"c99_strict"`, `"c11_strict"`, 1)
	if changed == string(raw) {
		t.Fatal("the fixture no longer declares c99_strict")
	}
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if e := onlyEntry(t, dir); e.LockValid || e.Lock != LockDrift || !slices.Equal(e.DriftRules, []string{"T-L0-CONTRACT-DRIFT"}) {
		t.Fatalf("entry = %+v", e)
	}
}

// TestLocksDrift (card step 4): a test file changed after locking reports
// T-L0-CONTRACT-DRIFT, and the report fails.
func TestLocksDrift(t *testing.T) {
	dir := copySlice(t, "core/t_diff")
	appendTo(t, filepath.Join(dir, "test_t_diff.c"), "\n/* edited after the lock */\n")
	r, err := BuildLocks(LocksInputs{Target: dir})
	if err != nil {
		t.Fatal(err)
	}
	e := r.Locks[0]
	if e.LockValid || e.Lock != LockDrift || len(e.DriftRules) != 1 || e.DriftRules[0] != "T-L0-CONTRACT-DRIFT" {
		t.Fatalf("entry = %+v", e)
	}
	if r.Status != "fail" || r.ExitCode() != 1 || r.Summary.LockInvalid != 1 {
		t.Fatalf("report = %+v", r)
	}
}

// TestLocksMissing: no lock file at all.
func TestLocksMissing(t *testing.T) {
	dir := copySlice(t, "core/t_diff")
	if err := os.Remove(filepath.Join(dir, contract.LockFilename)); err != nil {
		t.Fatal(err)
	}
	e := onlyEntry(t, dir)
	if e.LockValid || e.Lock != LockMissing || e.DriftRules[0] != "T-L0-CONTRACT-DRIFT" {
		t.Fatalf("entry = %+v", e)
	}
}

// TestLocksAttestation covers the four attestation states, including the
// card's case: an attestation edited after the lock reports stale (and the
// lock reports T-L0-REVIEW-DRIFT).
func TestLocksAttestation(t *testing.T) {
	t.Run("fresh", func(t *testing.T) {
		dir := copySlice(t, "core/t_diff")
		recordReview(t, dir)
		relock(t, dir)
		if e := onlyEntry(t, dir); e.Attestation != AttestFresh || !e.LockValid {
			t.Fatalf("entry = %+v", e)
		}
	})
	t.Run("edited after lock", func(t *testing.T) {
		dir := copySlice(t, "core/t_diff")
		recordReview(t, dir)
		relock(t, dir)
		appendTo(t, filepath.Join(dir, contract.ReviewFile), "\n")
		e := onlyEntry(t, dir)
		if e.Attestation != AttestStale || e.LockValid || e.DriftRules[0] != contract.ReviewDriftRuleID {
			t.Fatalf("entry = %+v", e)
		}
	})
	t.Run("never locked", func(t *testing.T) {
		dir := copySlice(t, "core/t_diff")
		recordReview(t, dir)
		e := onlyEntry(t, dir)
		if e.Attestation != AttestStale {
			t.Fatalf("entry = %+v", e)
		}
	})
	t.Run("sources changed", func(t *testing.T) {
		dir := copySlice(t, "core/t_diff")
		recordReview(t, dir)
		relock(t, dir)
		appendTo(t, filepath.Join(dir, "t_diff.c"), "\n")
		e := onlyEntry(t, dir)
		if e.Attestation != AttestStale || len(e.StaleDirectives) != 1 || e.StaleDirectives[0] != "4.2" {
			t.Fatalf("entry = %+v", e)
		}
	})
	t.Run("missing", func(t *testing.T) {
		dir := copySlice(t, "core/t_diff")
		recordReview(t, dir)
		relock(t, dir)
		if err := os.Remove(filepath.Join(dir, contract.ReviewFile)); err != nil {
			t.Fatal(err)
		}
		if e := onlyEntry(t, dir); e.Attestation != AttestMissing || e.LockValid {
			t.Fatalf("entry = %+v", e)
		}
	})
}

// TestLocksTree: a tree target lists every slice once, sorted, skipping
// hidden directories and not descending into a slice.
func TestLocksTree(t *testing.T) {
	root := t.TempDir()
	a := copySlice(t, "core/t_diff")
	for _, d := range []string{"b_slice", ".hidden/c_slice", "b_slice/nested"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(a, filepath.Join(root, "a_slice")); err != nil {
		t.Fatal(err)
	}
	// A tartarus.json inside a slice (a fixture, say) is not a second slice.
	if err := os.MkdirAll(filepath.Join(root, "a_slice", "fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a_slice", "fixture", contract.ManifestFilename), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{".hidden/c_slice", "b_slice/nested"} {
		if err := os.WriteFile(filepath.Join(root, d, contract.ManifestFilename), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := BuildLocks(LocksInputs{Target: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Locks) != 2 || !strings.HasSuffix(r.Locks[0].Dir, "/a_slice") || !strings.HasSuffix(r.Locks[1].Dir, "/b_slice/nested") {
		t.Fatalf("locks = %+v", r.Locks)
	}
	if r.Locks[1].LockValid || r.Locks[1].DriftRules[0] == "" {
		t.Fatalf("an unloadable manifest must be invalid with a rule: %+v", r.Locks[1])
	}
	var buf bytes.Buffer
	r.WriteText(&buf)
	for _, want := range []string{"a_slice", "deviations: 0", "suppressions: 0", "status: fail"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("text lacks %q:\n%s", want, buf.String())
		}
	}
	if _, err := BuildLocks(LocksInputs{Target: filepath.Join(root, "none")}); err == nil {
		t.Fatal("a missing target must be an error")
	}
	empty, err := BuildLocks(LocksInputs{Target: t.TempDir()})
	if err != nil || empty.Status != "fail" {
		t.Fatalf("a target with no slice must fail: %+v %v", empty, err)
	}
}

// TestLocksSuppressions: the injected counter is summed for portable slices
// and fails the report.
func TestLocksSuppressions(t *testing.T) {
	dir := copySlice(t, "core/t_diff")
	r, err := BuildLocks(LocksInputs{Target: dir, CountSuppressions: func(string, *contract.Manifest) int { return 2 }})
	if err != nil {
		t.Fatal(err)
	}
	if r.Summary.Suppressions != 2 || r.Status != "fail" {
		t.Fatalf("report = %+v", r)
	}
}

// TestCommittedCoreLocksClean: every committed core slice's lock and
// dependency locks verify and no review attestation is stale or missing. It
// runs host-side in go test ./..., so a change that leaves an attestation
// covering edited sources (as CP 8.13 did to t_os) fails here, not silently.
func TestCommittedCoreLocksClean(t *testing.T) {
	r, err := BuildLocks(LocksInputs{Target: filepath.Join("..", "..", "core")})
	if err != nil {
		t.Fatal(err)
	}
	if r.Summary.Slices < 20 {
		t.Fatalf("only %d core slices found", r.Summary.Slices)
	}
	for _, e := range r.Locks {
		if !e.LockValid || e.Attestation == AttestStale || e.Attestation == AttestMissing {
			t.Errorf("%s: lock %s %v, attestation %s %v %v", e.Dir, e.Lock, e.DriftRules, e.Attestation, e.StaleDirectives, e.Detail)
		}
	}
}

func entryFor(t *testing.T, r *LocksReport, name string) LockEntry {
	t.Helper()
	for _, e := range r.Locks {
		if filepath.Base(e.Dir) == name {
			return e
		}
	}
	t.Fatalf("no entry for %s", name)
	return LockEntry{}
}

// TestLocksDependencies uses the real t_vec chain (deps ../t_page, spill.deps
// ../t_spill) in a copy of core, and checks the rules check would report.
func TestLocksDependencies(t *testing.T) {
	t.Run("spill dependency unlocked", func(t *testing.T) {
		core := copySlice(t, "core")
		if err := os.Remove(filepath.Join(core, "t_spill", contract.LockFilename)); err != nil {
			t.Fatal(err)
		}
		r, err := BuildLocks(LocksInputs{Target: core})
		if err != nil {
			t.Fatal(err)
		}
		e := entryFor(t, r, "t_vec")
		if e.LockValid || e.DriftRules[0] != "T-L0-DEPS" {
			t.Fatalf("t_vec = %+v", e)
		}
		if p := entryFor(t, r, "t_page"); !p.LockValid {
			t.Fatalf("t_page must stay valid: %+v", p)
		}
	})
	t.Run("dependency re-locked under the dependent", func(t *testing.T) {
		core := copySlice(t, "core")
		page := filepath.Join(core, "t_page")
		m, err := contract.LoadManifest(page)
		if err != nil {
			t.Fatal(err)
		}
		appendTo(t, filepath.Join(page, m.Tests[0]), "\n/* changed */\n")
		relock(t, page)
		r, err := BuildLocks(LocksInputs{Target: core})
		if err != nil {
			t.Fatal(err)
		}
		if p := entryFor(t, r, "t_page"); !p.LockValid {
			t.Fatalf("re-locked t_page must be valid: %+v", p)
		}
		// t_page_policy (deps t_os, t_page; no spill): the dependencies' own
		// locks verify, its pin of t_page does not. check renders that pin
		// through verifyLockDiagnostic: contract drift, not T-L0-DEP-DRIFT.
		if e := entryFor(t, r, "t_page_policy"); e.LockValid || len(e.DriftRules) != 1 || e.DriftRules[0] != "T-L0-CONTRACT-DRIFT" {
			t.Fatalf("t_page_policy = %+v", e)
		}
		// t_vec: since CP 9.9 its own dependency t_page_shared pins t_page
		// too, so check stops first on the dependency step (T-L0-DEP-DRIFT,
		// before the spill step), then the slice's own pin.
		if e := entryFor(t, r, "t_vec"); e.LockValid || len(e.DriftRules) != 2 ||
			e.DriftRules[0] != "T-L0-DEP-DRIFT" || e.DriftRules[1] != "T-L0-CONTRACT-DRIFT" {
			t.Fatalf("t_vec = %+v", e)
		}
	})
}

// TestLocksCorruptLock: an unparsable lock is contract drift, as in check.
func TestLocksCorruptLock(t *testing.T) {
	dir := copySlice(t, "core/t_diff")
	if err := os.WriteFile(filepath.Join(dir, contract.LockFilename), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if e := onlyEntry(t, dir); e.LockValid || e.Lock != LockDrift || e.DriftRules[0] != "T-L0-CONTRACT-DRIFT" {
		t.Fatalf("entry = %+v", e)
	}
}

// TestLocksRefusedManifestAttestation: when the manifest does not load, a
// pinned attestation whose file is gone is still reported missing.
func TestLocksRefusedManifestAttestation(t *testing.T) {
	dir := copySlice(t, "core/t_diff")
	recordReview(t, dir)
	relock(t, dir)
	if err := os.Remove(filepath.Join(dir, contract.ReviewFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, contract.ManifestFilename), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if e := onlyEntry(t, dir); e.LockValid || e.Attestation != AttestMissing {
		t.Fatalf("entry = %+v", e)
	}
}
