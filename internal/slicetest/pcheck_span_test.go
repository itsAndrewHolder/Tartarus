package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSafetyCommentAtTheLastByte (CP 9.13m): a text of the longest length that a
// t_u32 can give ends where it ends. The index went past it to 0 before, and the
// first line was read again as a later line, which gave "line 4 1".
func TestSafetyCommentAtTheLastByte(t *testing.T) {
	t.Parallel()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	if exec.Command(gcc, "-m64", "-E", "-x", "c", "/dev/null").Run() != nil {
		t.Skip("4 GiB in one object need 64-bit addresses")
	}
	bin := filepath.Join(t.TempDir(), "pcheck_span")
	args := []string{"-std=c89", "-O2", "-Wall", "-Wextra", "-Werror", "-o", bin}
	for _, p := range []string{"include/lanes/x86_64-gcc", "include", "core/t_pcheck", "core/t_cscan"} {
		args = append(args, "-I"+filepath.Join(f64Repo, filepath.FromSlash(p)))
	}
	args = append(args, filepath.Join("testdata", "pcheck_span_harness.c"), filepath.Join(f64Repo, "core", "t_pcheck", "t_pcheck.c"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin).CombinedOutput()
	got := strings.TrimSpace(string(out))
	if got == "no address space" {
		t.Skip(got)
	}
	if err != nil || got != "line 1 1, line 4 0" {
		t.Fatalf("%v, got %q", err, got)
	}
}
