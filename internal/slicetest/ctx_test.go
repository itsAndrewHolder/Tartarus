package slicetest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCtxFuzz runs random programs of resume and yield against the model of
// core/t_ctx/fuzz_t_ctx.c, and shows with a wrong t_ctx.c that the model sees
// a fault: a yield that does not come back at once, and an end that nobody
// notices.
func TestCtxFuzz(t *testing.T) {
	run := func(t *testing.T, find, plant string) (string, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		dir := t.TempDir()
		src, err := os.ReadFile(filepath.Join(f64Repo, "core/t_ctx/t_ctx.c"))
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(src), find); n != 1 {
			t.Fatalf("core/t_ctx/t_ctx.c has %q %d times", find, n)
		}
		file := filepath.Join(dir, "t_ctx.c")
		if err := os.WriteFile(file, []byte(strings.Replace(string(src), find, plant, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(dir, "ctx")
		build := exec.CommandContext(ctx, "gcc", "-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror",
			"-Iinclude/lanes/x86_64-gcc", "-Iinclude", "-Icore/t_ctx", file, "core/t_ctx/t_ctx.x86_64.S",
			"core/t_rtmath/t_rtmath.c", "include/tartarus_runtime.c", "include/tartarus_rt_assert.c",
			"arch/linux/t_os_sys.x86_64.S", "core/t_ctx/fuzz_t_ctx.c", "internal/slicetest/testdata/ctx_model.c", "-o", bin)
		build.Dir = f64Repo
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		out, err := exec.CommandContext(ctx, bin).CombinedOutput()
		return string(out), err
	}
	const busy, done = "        return T_CTX_BUSY;\n", "(co->self.sp == NULL) ? T_CTX_CORO_DONE : T_CTX_CORO_SUSPENDED;"
	if out, err := run(t, busy, busy); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for find, plant := range map[string]string{
		busy: "        return T_CTX_OK;\n",
		done: "(co->self.sp == NULL) ? T_CTX_CORO_SUSPENDED : T_CTX_CORO_SUSPENDED;",
	} {
		if out, err := run(t, find, plant); err == nil {
			t.Errorf("%q in place of %q passes\n%s", plant, find, out)
		}
	}
}
