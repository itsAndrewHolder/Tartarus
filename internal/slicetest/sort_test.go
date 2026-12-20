package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func runSortDriver(t *testing.T, driver string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	bin := filepath.Join(t.TempDir(), "sort")
	args := []string{"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror",
		"-Iinclude/lanes/x86_64-gcc", "-Iinclude", "-Icore/t_sort", "-Icore/t_u64", "core/t_sort/t_sort.c",
		"core/t_u64/t_u64_native.c", "core/t_rtmath/t_rtmath.c", "include/tartarus_runtime.c",
		"include/tartarus_rt_assert.c", "arch/linux/t_os_sys.x86_64.S",
		"core/t_sort/fuzz_t_sort.c", "internal/slicetest/testdata/" + driver, "-o", bin}
	build := exec.CommandContext(ctx, "gcc", args...)
	build.Dir = f64Repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", driver, err, out)
	}
	if out, err := exec.CommandContext(ctx, bin).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", driver, err, out)
	}
}

func TestSortFuzz(t *testing.T) {
	t.Run("10000_arrays", func(t *testing.T) { runSortDriver(t, "sort_model.c") })
}

func TestSortPermU32(t *testing.T) {
	runSortDriver(t, "sort_perm.c")
}
