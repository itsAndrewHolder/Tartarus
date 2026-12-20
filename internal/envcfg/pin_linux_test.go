//go:build linux

package envcfg

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// TestPinToIsland (CP 8.21e) runs a child narrowed to the island and checks
// what it and its own child may use: never a CPU outside the island.
func TestPinToIsland(t *testing.T) {
	b := HostBudget()
	island := map[int]bool{}
	for _, c := range b.Island {
		island[c] = true
	}
	if got, ok := getAffinity(0); !ok || got == (cpuSet{}) {
		t.Skip("no affinity on this host")
	}
	// In-process: narrow this test binary (it is a throwaway process) and
	// check a child started after it.
	PinToIsland()
	out, err := exec.Command("sh", "-c", "grep Cpus_allowed_list /proc/self/status").Output()
	if err != nil {
		t.Fatal(err)
	}
	list := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(out)), "Cpus_allowed_list:"))
	for _, part := range strings.Split(list, ",") {
		lo, hi, isRange := strings.Cut(part, "-")
		var a, z int
		if _, err := fmt.Sscan(lo, &a); err != nil {
			t.Fatalf("parse %q", list)
		}
		z = a
		if isRange {
			if _, err := fmt.Sscan(hi, &z); err != nil {
				t.Fatalf("parse %q", list)
			}
		}
		for c := a; c <= z; c++ {
			if !island[c] {
				t.Errorf("child may run on CPU %d outside the island %s (allowed %s)", c, b.IslandList(), list)
			}
		}
	}
	if PinToIsland() {
		t.Error("a second PinToIsland changed the set again")
	}
}
