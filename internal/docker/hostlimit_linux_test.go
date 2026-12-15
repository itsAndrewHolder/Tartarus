package docker

import (
	"os/exec"
	"strings"
	"testing"
)

// Check both the regular launcher and recursive Make recipes. A parent
// guard may already have set the soft limit, so check the hard limit too.
func TestHostBoundedCoreLimit(t *testing.T) {
	for _, inner := range []string{"0", "1"} {
		t.Setenv("TARTARUS_HOST_BOUNDED_INNER", inner)
		t.Setenv("TARTARUS_HOST_BOUNDED", "1")
		out, err := exec.Command("../../scripts/host-bounded.sh", "prlimit", "--core", "--noheadings", "--raw", "--output", "SOFT,HARD").Output()
		if err != nil || strings.TrimSpace(string(out)) != "1 1" {
			t.Fatalf("inner=%s: want one-byte soft and hard core limits, got %q, err=%v", inner, out, err)
		}
	}
}
