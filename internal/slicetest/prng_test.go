package slicetest

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestPrngKnownAnswer(t *testing.T) {
	// Python model in test_t_prng.c with seed 42, stream 54, 1000 draws.
	// Hash the complete decimal trace, including each T_DIFF:pcg= prefix and LF.
	const want = "a541f48bc8e169c1383818a673ca8f199ef267f10cc805c2cc5e6921dff6c263"
	for _, backend := range []string{"native", "pair"} {
		t.Run(backend, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			bin := filepath.Join(t.TempDir(), "prng")
			build := exec.CommandContext(ctx, "gcc", "-std=c89", "-pedantic-errors", "-O2",
				"-Wall", "-Wextra", "-Werror", "-Iinclude/lanes/x86_64-gcc", "-Iinclude", "-Icore/t_prng", "-Icore/t_u64",
				"core/t_prng/test_t_prng.c", "core/t_prng/t_prng.c", "core/t_prng/fuzz_t_prng.c",
				"core/t_u64/t_u64_"+backend+".c", "core/t_rtmath/t_rtmath.c",
				"include/tartarus_runtime.c", "include/tartarus_rt_assert.c",
				"arch/linux/t_os_sys.x86_64.S", "-o", bin)
			build.Dir = f64Repo
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			out, err := exec.CommandContext(ctx, bin).Output()
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(out)); got != want {
				t.Fatalf("PCG32 trace digest %s, want %s", got, want)
			}
		})
	}
}
