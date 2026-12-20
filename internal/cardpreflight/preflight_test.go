// Package cardpreflight holds one test, TestCardPreflight, in a package of its
// own (CP 8.27b). The test runs scripts/card-preflight.sh, so it skips inside
// a preflight and must run after it; Go stores results per package, so beside
// the other script tests it made all of cmd/tartarus run twice in one card
// close.
package cardpreflight

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// TestCardPreflight (CP 8.21d) runs scripts/test-card-preflight.sh: six
// planted faults, each in its own fixture tree, each caught by
// scripts/card-preflight.sh at its own step within five minutes. It needs
// docker and the tartarus:dev image (the lock and lint faults are found by
// check --fast). Inside a preflight it skips: the preflight's own go test
// would otherwise run the preflight again. Outside one it always runs: it
// depends on every file of the repo, on git's state and on the image, and Go
// cannot key on an image (scripttest.NeverReplay).
func TestCardPreflight(t *testing.T) {
	if os.Getenv("TARTARUS_PREFLIGHT") == "1" {
		t.Skip("inside scripts/card-preflight.sh, which this test runs")
	}
	scripttest.NeverReplay(t)
	limit := 9 * time.Minute
	if d, ok := t.Deadline(); ok && time.Until(d) < limit {
		limit = time.Until(d) - 10*time.Second
	}
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		image = "tartarus:dev"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "image", "inspect", image).Run(); err != nil {
		// ci.yml has no Docker image (nightly owns the image); still run the
		// image-free cases (base + closure) before skipping the image-dependent ones.
		scripttest.Run(t, "../..", limit, "test-card-preflight: all 1 planted faults caught, and the base rule holds", "bash", "scripts/test-card-preflight.sh", "base", "closure")
		t.Skipf("Docker image %s not available (%v); image-free preflight cases passed", image, err)
	}
	scripttest.Run(t, "../..", limit, "test-card-preflight: all 6 planted faults caught, and the base rule holds", "bash", "scripts/test-card-preflight.sh")
}
