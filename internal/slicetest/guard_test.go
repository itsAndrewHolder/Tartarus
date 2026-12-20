package slicetest

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	selfPath  = "github.com/itsAndrewHolder/Tartarus/internal/slicetest"
	gatesPath = "github.com/itsAndrewHolder/Tartarus/internal/gates"
)

// TestSliceTestNoGates (CP 8.21i) fails if this package, its tests included,
// imports internal/gates directly or through another package: then a
// gate-code edit would re-run every test here again, which is what moving
// them out of internal/gates was for.
func TestSliceTestNoGates(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("go not found: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, gobin, "list", "-deps", "-test", "-f", "{{.ImportPath}}", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps -test: %v\n%s", err, out)
	}
	self := false
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		path, _, _ := strings.Cut(line, " ")
		if path == gatesPath {
			t.Errorf("%s imports %s (%q): move the test that needs gate code back to internal/gates", selfPath, gatesPath, line)
		}
		if path == selfPath {
			self = true
		}
	}
	if !self {
		t.Fatalf("go list -deps -test did not list %s itself:\n%s", selfPath, out)
	}
}
