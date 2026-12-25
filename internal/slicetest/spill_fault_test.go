package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRefusedFaultPlanDisarms (CP 9.13m): t_spill_fault.h promises that nothing is
// armed after a refused plan. The plan before it stayed armed, so a fault run could
// go on with a plan that its caller believed to be gone.
func TestRefusedFaultPlanDisarms(t *testing.T) {
	t.Parallel()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	bin := filepath.Join(t.TempDir(), "spill_fault")
	args := []string{"-std=c89", "-O2", "-Wall", "-Wextra", "-Werror", "-o", bin}
	for _, p := range []string{"include/lanes/x86_64-gcc", "include", "core/t_spill", "core/t_os", "core/t_u64", "core/t_f64"} {
		args = append(args, "-I"+filepath.Join(f64Repo, filepath.FromSlash(p)))
	}
	args = append(args, filepath.Join("testdata", "spill_fault_harness.c"), filepath.Join(f64Repo, "core", "t_spill", "t_spill_fault.c"))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin).CombinedOutput()
	// Three times: armed, refused, the open passes. Then a good plan still fires.
	if got := strings.TrimSpace(string(out)); err != nil || got != "100 100 100 2" {
		t.Fatalf("%v, got %q", err, got)
	}
}
