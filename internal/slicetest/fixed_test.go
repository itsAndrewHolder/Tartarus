package slicetest

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fixedExact is the exact result of op on (a, b), clamped to the type range,
// computed in int64 (every exact Q15/Q31 add, sub and product fits) from the
// rational definitions in core/t_fixed/t_fixed.h.
func fixedExact(op int, a, b int64) int64 {
	lo, hi, frac := int64(-32768), int64(32767), uint(15)
	if op >= 5 {
		lo, hi, frac = -2147483648, 2147483647, 31
	}
	clamp := func(v int64) int64 { return min(max(v, lo), hi) }
	switch op % 5 {
	case 0:
		return clamp(a + b)
	case 1:
		return clamp(a - b)
	case 2:
		p := a * b
		half := int64(1) << (frac - 1)
		if p >= 0 {
			return clamp((p + half) >> frac)
		}
		return clamp(-((-p + half) >> frac))
	case 3:
		if a == 0 {
			return 0
		}
		if uint64(b) > 32 {
			b = 32 // |a| * 2^32 is past either range already and fits int64
		}
		return clamp(a * (int64(1) << uint(b)))
	default:
		if uint64(b) > 62 {
			b = 62
		}
		d := int64(1) << uint(b)
		if a >= 0 {
			return a / d
		}
		return -((-a + d - 1) / d)
	}
}

// TestFixedBoundaries (CP 6.12): every Q15/Q31 function on the boundary
// values (min, min+1, -1, 0, 1, max-1, max and neighbours) in every pair,
// including min x min, and every interesting shift count, against the exact
// clamped result. Runs the host x86_64 build and, when the host can link
// it, i386 (-m32); the DOS and LEON3 lanes run test_t_fixed.c under
// L2-dos and L3-sparc-leon3.
func TestFixedBoundaries(t *testing.T) {
	t.Run("min_max_pm1_minxmin", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		q15 := []int64{-32768, -32767, -32766, -16384, -128, -2, -1, 0, 1, 2, 128, 181, 16384, 32766, 32767}
		q31 := []int64{-2147483648, -2147483647, -1073741824, -32768, -2, -1, 0, 1, 2, 32768, 1073741824, 2147483646, 2147483647}
		counts := []int64{0, 1, 2, 14, 15, 16, 17, 30, 31, 32, 33, 1000, 4294967295}
		var in bytes.Buffer
		type row struct {
			op   int
			a, b int64
		}
		var rows []row
		for op := 0; op < 10; op++ {
			vals := q15
			if op >= 5 {
				vals = q31
			}
			for _, a := range vals {
				second := vals
				if op%5 >= 3 {
					second = counts
				}
				for _, b := range second {
					rows = append(rows, row{op, a, b})
					bu := uint64(b)
					if op%5 < 3 {
						bu = uint64(uint32(int32(b)))
						if op < 5 {
							bu = uint64(uint32(b))
						}
					}
					fmt.Fprintf(&in, "%d %d %d\n", op, a, bu)
				}
			}
		}
		lanes := []struct{ name, flag, types string }{{"x86_64", "", "x86_64-gcc"}, {"i386", "-m32", "i386-gcc"}}
		ran := 0
		for _, ln := range lanes {
			bin := filepath.Join(t.TempDir(), "fixed_"+ln.name)
			fx := filepath.Join(f64Repo, "core", "t_fixed")
			args := []string{"-std=c89", "-O2", "-Wall", "-Wextra", "-Werror", "-I" + fx,
				"-I" + filepath.Join(f64Repo, "include", "lanes", ln.types), "-I" + filepath.Join(f64Repo, "include"),
				filepath.Join("testdata", "fixed_harness.c"), filepath.Join(fx, "t_fixed.c"), "-o", bin}
			if ln.flag != "" {
				args = append([]string{ln.flag}, args...)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput()
			if err != nil {
				cancel()
				if ln.flag != "" {
					t.Logf("%s: host cannot build (%v); skipped", ln.name, strings.TrimSpace(string(out)))
					continue
				}
				t.Fatalf("build %s: %v\n%s", ln.name, err, out)
			}
			cmd := exec.CommandContext(ctx, bin)
			cmd.Stdin = bytes.NewReader(in.Bytes())
			res, err := cmd.CombinedOutput()
			cancel()
			if err != nil {
				t.Fatalf("run %s: %v\n%s", ln.name, err, res)
			}
			lines := strings.Fields(string(res))
			if len(lines) != len(rows) {
				t.Fatalf("%s: %d results for %d rows", ln.name, len(lines), len(rows))
			}
			bad := 0
			for i, r := range rows {
				got, err := strconv.ParseInt(lines[i], 10, 64)
				want := fixedExact(r.op, r.a, r.b)
				if err != nil || got != want {
					bad++
					if bad <= 10 {
						t.Errorf("%s: op %d (%d, %d) = %s, want %d", ln.name, r.op, r.a, r.b, lines[i], want)
					}
				}
			}
			t.Logf("%s: %d boundary rows, %d wrong", ln.name, len(rows), bad)
			ran++
		}
		if ran == 0 {
			t.Fatal("no lane ran")
		}
	})

	// Every Q15 product, and 50 million random Q31 products (one in eight
	// with a shifted-down second operand, so small magnitudes are covered),
	// against exact 64-bit arithmetic: the multiply cases CBMC can prove
	// only on bounded input sets (formal_t_fixed.c).
	t.Run("mul_exhaustive_q15_random_q31", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		fx := filepath.Join(f64Repo, "core", "t_fixed")
		bin := filepath.Join(t.TempDir(), "fixed_mul")
		args := []string{"-std=c99", "-O2", "-Wall", "-Wextra", "-Werror", "-I" + fx,
			"-I" + filepath.Join(f64Repo, "include", "lanes", "x86_64-gcc"), "-I" + filepath.Join(f64Repo, "include"),
			filepath.Join("testdata", "fixed_mul_harness.c"), filepath.Join(fx, "t_fixed.c"), "-o", bin}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		out, err := exec.CommandContext(ctx, bin).CombinedOutput()
		if err != nil {
			t.Fatalf("run: %v\n%s", err, out)
		}
		t.Logf("%s", strings.TrimSpace(string(out)))
		if strings.TrimSpace(string(out)) != "q15_pairs=4294967296 q15_wrong=0 q31_pairs=50000000 q31_wrong=0" {
			t.Fatalf("want every product exact, got %s", out)
		}
	})
}
