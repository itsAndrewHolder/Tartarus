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

// pageWrapRun builds testdata/page_wrap_harness.c with core/t_page and runs
// it in mode: 2^32 public calls, no reach into the space.
func pageWrapRun(t *testing.T, mode, want string) {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	bin := filepath.Join(t.TempDir(), "page_wrap")
	args := []string{"-std=c89", "-O2", "-Wall", "-Wextra", "-Werror", "-o", bin}
	for _, p := range []string{"include/lanes/x86_64-gcc", "include", "core/t_page", "core/t_rtmath"} {
		args = append(args, "-I"+filepath.Join(f64Repo, filepath.FromSlash(p)))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, gcc, append(args, filepath.Join("testdata", "page_wrap_harness.c"))...).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin, mode).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != want {
		t.Fatalf("%s: %v, got %q, want %q", mode, err, out, want)
	}
}

// TestPageEpochCarry (CP 9.13k): the epoch takes 2^32 + 1 bumps, none
// refused. With one word it refused the last two.
func TestPageEpochCarry(t *testing.T) {
	t.Parallel()
	pageWrapRun(t, "epoch", "refused 0")
}

// TestPageClockCarryE2E (CP 9.13k): after 2^32 pins the page pinned first is
// still the victim. With one word both pages carried the last stamp and the
// lower index was evicted.
func TestPageClockCarryE2E(t *testing.T) {
	if os.Getenv("TARTARUS_E2E") == "" {
		t.Skip("set TARTARUS_E2E=1: 2^32 pins take about 20 s")
	}
	t.Parallel()
	pageWrapRun(t, "clock", "bad 0\nvictim 1")
}
