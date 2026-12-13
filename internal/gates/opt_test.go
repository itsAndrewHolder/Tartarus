package gates

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestOptRefVerifierString runs the locked verifier example and the token model.
func TestOptRefVerifierString(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	args := append(osHostFlags("c89"), osHostSources(t, "t_os_posix.c")...)
	for _, name := range []string{"t_host", "t_str", "t_opt"} {
		dir := filepath.Join(f64Repo, "core", name)
		args = append(args, "-I"+dir, filepath.Join(dir, name+".c"))
	}
	args = append(args, filepath.Join(f64Repo, "arch", "linux", "t_os_env.x86_64.S"))
	for _, driver := range []string{"test_t_opt.c", "fuzz_t_opt.c"} {
		bin := filepath.Join(t.TempDir(), "opt")
		sources := append(args, filepath.Join(f64Repo, "core", "t_opt", driver))
		if driver == "fuzz_t_opt.c" {
			sources = append(sources, filepath.Join("testdata", "opt_model.c"))
		}
		cmd := exec.CommandContext(ctx, "gcc", append(sources, "-o", bin)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s build: %v\n%s", driver, err, out)
		}
		if out, err := exec.CommandContext(ctx, bin).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", driver, err, out)
		}
	}
}
