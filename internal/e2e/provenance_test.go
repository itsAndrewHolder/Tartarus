package e2e

import (
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// TestProvenanceE2E (CP 3.3): a verify report of examples/ringbuf carries lane
// provenance on every gate, and gates that ran tools carry real versions.
func TestProvenanceE2E(t *testing.T) {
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

	code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
	if code != 0 || rep.Status != "pass" {
		t.Fatalf("verify of examples/ringbuf failed (exit=%d):\n%s", code, raw)
	}
	if len(rep.Gates) == 0 {
		t.Fatal("verify report has no gates")
	}

	sawVersion := false
	for _, g := range rep.Gates {
		if len(g.Provenance) == 0 {
			t.Errorf("gate %s has no provenance", g.Name)
			continue
		}
		for _, e := range g.Provenance {
			if e.ToolchainVersion != "" || e.EmulatorVersion != "" {
				sawVersion = true
			}
		}
	}
	if !sawVersion {
		t.Errorf("no gate reports a non-empty toolchain_version:\n%s", raw)
	}
}
