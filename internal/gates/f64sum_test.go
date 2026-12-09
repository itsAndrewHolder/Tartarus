package gates

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// TestF64SumLanes (CP 6.11): t_f64_sum_lanes returns exactly 1 for the
// cancellation vector (1e16, 1, -1e16) on every lane width, and for lanes 1,
// 2, 4 and 8 agrees bit for bit (NaN with NaN) with a straightforward
// reimplementation of the documented order over 200000 random vectors.
func TestF64SumLanes(t *testing.T) {
	t.Run("cancellation_and_lanes", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		bin := filepath.Join(t.TempDir(), "f64sum")
		rt := filepath.Join(f64Repo, "core", "t_rtmath")
		args := []string{"-std=c89", "-O2", fpContractOff, "-I" + rt, "-I" + filepath.Join(f64Repo, "include"),
			"-I" + filepath.Join(f64Repo, "include", "lanes", "x86_64-gcc"),
			filepath.Join("testdata", "f64sum_harness.c"), filepath.Join(rt, "t_rtmath_f64.c"), "-o", bin}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		out, err := exec.CommandContext(ctx, bin).CombinedOutput()
		if err != nil {
			t.Fatalf("run: %v\n%s", err, out)
		}
		t.Logf("%s", strings.TrimSpace(string(out)))
		if strings.Contains(string(out), "t_assert failed") {
			t.Fatalf("t_assert failed in the harness: %s", out)
		}
		m := regexp.MustCompile(`cancel_bad=(\d+) vectors=(\d+) differences=(\d+)`).FindStringSubmatch(string(out))
		if m == nil {
			t.Fatalf("harness output: %s", out)
		}
		bad, _ := strconv.Atoi(m[1])
		n, _ := strconv.Atoi(m[2])
		diffs, _ := strconv.Atoi(m[3])
		if bad != 0 || diffs != 0 || n < 1000000 {
			t.Fatalf("cancel_bad=%d vectors=%d differences=%d; want 0, >= 1000000, 0", bad, n, diffs)
		}
	})
}

// TestRtMathF64Needed (CP 6.11): t_rtmath_f64.c is linked only for a slice
// or dependency whose .c files (at any depth) call t_f64_sum or
// t_f64_sum_lanes; an unknown directory counts as a caller.
func TestRtMathF64Needed(t *testing.T) {
	write := func(dir, name, body string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plain := t.TempDir()
	write(plain, "a.c", "double t_f64_summary(void);\nint f(void) { return 0; }\n")
	deep := t.TempDir()
	write(deep, "a.c", "int f(void) { return 0; }\n")
	write(deep, "sub/b.c", "double g(const double *x) { return t_f64_sum_lanes (x, 2U, 1U); }\n")
	dep := t.TempDir()
	write(dep, "d.c", "double h(const double *x) { return t_f64_sum(x, 1U); }\n")
	for _, tc := range []struct {
		name string
		m    *contract.Manifest
		want bool
	}{
		{"no_caller", &contract.Manifest{Dir: plain}, false},
		{"caller_in_subdirectory", &contract.Manifest{Dir: deep}, true},
		{"caller_in_dependency", &contract.Manifest{Dir: plain, ResolvedDeps: []contract.ResolvedDep{{Dir: dep}}}, true},
		{"unknown_dir", &contract.Manifest{}, true},
	} {
		if got := rtMathF64Needed(tc.m); got != tc.want {
			t.Errorf("%s: rtMathF64Needed = %v, want %v", tc.name, got, tc.want)
		}
	}
}
