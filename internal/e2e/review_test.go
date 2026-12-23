package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/audit"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// runTartarus runs the binary for the non-report commands (review, audit) and
// returns its exit code and output. On success out is stdout alone so a JSON
// payload decodes directly; on failure stderr is appended for the message.
func runTartarus(t *testing.T, bin string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("exec tartarus %v: %v (stderr=%s)", args, err, stderr.String())
		}
		code = ee.ExitCode()
	}
	if code != 0 {
		return code, stdout.String() + stderr.String()
	}
	return code, stdout.String()
}

// appendSourceComment appends text to a source file, the way a reviewer's
// post-review edit changes the slice content.
func appendSourceComment(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatalf("append %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

// decodeGCS decodes an 'audit --gcs --json' payload, tolerating any text the
// binary prints before it.
func decodeGCS(t *testing.T, out string) audit.GCS {
	t.Helper()
	i := strings.Index(out, "{")
	if i < 0 {
		t.Fatalf("audit --gcs --json printed no JSON:\n%s", out)
	}
	var g audit.GCS
	if err := json.NewDecoder(strings.NewReader(out[i:])).Decode(&g); err != nil {
		t.Fatalf("decode GCS JSON: %v\n%s", err, out)
	}
	return g
}

// requireGCSRow returns the GCS row for id, failing when the row is absent.
func requireGCSRow(t *testing.T, g audit.GCS, id string) audit.Row {
	t.Helper()
	for _, r := range g.Rows {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no GCS row %q in:\n%+v", id, g.Rows)
	return audit.Row{}
}

// TestReviewFixtures (CP 2.17) pins the two review fixtures: an attestation
// edited after the contract lock fails verify as T-L0-REVIEW-DRIFT, and a
// source edited after the review shows up as a stale directive in the audit.
func TestReviewFixtures(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	t.Run("80_review_drift", func(t *testing.T) {
		dir := lockFixture(t, root, "80_review_drift")
		if code, out := runTartarus(t, bin, "review", dir, "--directive", "4.1", "--evidence", "bounded clamp, no failure paths"); code != 0 {
			t.Fatalf("review failed (exit=%d):\n%s", code, out)
		}
		// Re-lock so the contract lock pins the attestation, then change the
		// file: the remedy is re-recording the review, not amending the contract.
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatalf("load manifest: %v", err)
		}
		lf, err := contract.ComputeLock(dir, m)
		if err != nil {
			t.Fatalf("compute lock: %v", err)
		}
		if err := contract.WriteLock(dir, lf); err != nil {
			t.Fatalf("write lock: %v", err)
		}
		if code, out := runTartarus(t, bin, "review", dir, "--directive", "4.1", "--evidence", "evidence re-recorded after the lock"); code != 0 {
			t.Fatalf("second review failed (exit=%d):\n%s", code, out)
		}

		code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--fast", "--image", image, "--json")
		if code == 0 {
			t.Fatalf("expected verify to fail on review drift:\n%s", raw)
		}
		assertFinding(t, rep, planted{"L0-contract-lock", "T-L0-REVIEW-DRIFT", "", 0, `\.tartarus-review\.json changed after contract lock`})
	})

	t.Run("81_review_stale", func(t *testing.T) {
		dir := lockFixture(t, root, "81_review_stale")
		if code, out := runTartarus(t, bin, "review", dir, "--directive", "4.1", "--evidence", "bounded clamp, no failure paths"); code != 0 {
			t.Fatalf("review failed (exit=%d):\n%s", code, out)
		}
		appendSourceComment(t, filepath.Join(dir, "clamp.c"), "/* edited after review */\n")

		_, out := runTartarus(t, bin, "audit", dir, "--gcs", "--image", image, "--json")
		r := requireGCSRow(t, decodeGCS(t, out), "Dir 4.1")
		if r.Status != audit.StatusEvidenceMissing {
			t.Errorf("Dir 4.1 status %s, want %s", r.Status, audit.StatusEvidenceMissing)
		}
		if ev := strings.Join(r.Evidence, "; "); !strings.Contains(ev, "T-REVIEW-STALE") {
			t.Errorf("Dir 4.1 evidence %q does not name T-REVIEW-STALE", ev)
		}
	})
}

// TestReviewFlowE2E (CP 2.17) walks the whole attestation lifecycle on a
// positive example: review, audit (compliant via review evidence), edit the
// source, audit again (evidence-missing).
func TestReviewFlowE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	dir := t.TempDir()
	copyDir(t, fixture(root, "examples", "ringbuf"), dir)
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	lf, err := contract.ComputeLock(dir, m)
	if err != nil {
		t.Fatalf("compute lock: %v", err)
	}
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatalf("write lock: %v", err)
	}

	if code, out := runTartarus(t, bin, "review", dir, "--directive", "4.1",
		"--evidence", "bounded clamp, no failure paths", "--reviewer", "e2e"); code != 0 {
		t.Fatalf("review failed (exit=%d):\n%s", code, out)
	}

	_, out := runTartarus(t, bin, "audit", dir, "--gcs", "--image", image, "--json")
	r := requireGCSRow(t, decodeGCS(t, out), "Dir 4.1")
	if r.Status != audit.StatusCompliant {
		t.Fatalf("Dir 4.1 status %s after review, want %s", r.Status, audit.StatusCompliant)
	}
	hasReview := false
	for _, k := range r.EvidenceKind {
		if k == "review" {
			hasReview = true
			break
		}
	}
	if !hasReview {
		t.Errorf("Dir 4.1 evidence kind %v does not contain review", r.EvidenceKind)
	}

	appendSourceComment(t, filepath.Join(dir, "ringbuf.c"), "/* edited after review */\n")

	_, out = runTartarus(t, bin, "audit", dir, "--gcs", "--image", image, "--json")
	r = requireGCSRow(t, decodeGCS(t, out), "Dir 4.1")
	if r.Status != audit.StatusEvidenceMissing {
		t.Errorf("Dir 4.1 status %s after the post-review edit, want %s", r.Status, audit.StatusEvidenceMissing)
	}
}
