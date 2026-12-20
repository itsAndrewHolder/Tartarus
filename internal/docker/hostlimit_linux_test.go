package docker

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// Check both the regular launcher and recursive Make recipes. A parent
// guard may already have set the soft limit, so check the hard limit too.
func TestHostBoundedCoreLimit(t *testing.T) {
	script := filepath.Join(scripttest.Stage(t, "../..", "scripts"), "scripts", "host-bounded.sh")
	for _, inner := range []string{"0", "1"} {
		t.Setenv("TARTARUS_HOST_BOUNDED_INNER", inner)
		t.Setenv("TARTARUS_HOST_BOUNDED", "1")
		out, err := exec.Command(script, "prlimit", "--core", "--noheadings", "--raw", "--output", "SOFT,HARD").Output()
		if err != nil || strings.TrimSpace(string(out)) != "1 1" {
			t.Fatalf("inner=%s: want one-byte soft and hard core limits, got %q, err=%v", inner, out, err)
		}
	}
}
