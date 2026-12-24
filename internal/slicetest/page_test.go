package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestPageEvictionDeterminism (CP 7.4): the eviction simulation in
// core/t_page/fuzz_t_page.c (8 pages over 4 frames, every victim chosen by
// the pure t_page_pick_victim and checked against the harness's own model)
// gives the same victim sequence on two runs in one process, in two
// separate processes, and on x86_64 and i386 (when the host links -m32).
// Nothing in t_page reads a clock, so the sequence is a function of the
// seed alone. CBMC proves the rule itself in formal_t_page_count.c.
func TestPageEvictionDeterminism(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	seeds := []string{"1", "2", "3", "77", "4096"}
	pd := filepath.Join(f64Repo, "core", "t_page")
	rt := filepath.Join(f64Repo, "core", "t_rtmath")
	lanes := []struct{ name, flag, types string }{{"x86_64", "", "x86_64-gcc"}, {"i386", "-m32", "i386-gcc"}}
	var ref string
	ran := 0
	for _, ln := range lanes {
		bin := filepath.Join(t.TempDir(), "page_"+ln.name)
		args := []string{"-std=c89", "-O2", "-Wall", "-Wextra", "-Werror", "-I" + pd,
			"-I" + filepath.Join(f64Repo, "include", "lanes", ln.types), "-I" + filepath.Join(f64Repo, "include"),
			filepath.Join("testdata", "page_evict_harness.c"), filepath.Join(pd, "fuzz_t_page.c"),
			filepath.Join(pd, "t_page.c"), filepath.Join(rt, "t_rtmath.c"), "-o", bin}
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
		var runs [2]string
		for r := range runs {
			res, err := exec.CommandContext(ctx, bin, seeds...).CombinedOutput()
			if err != nil {
				cancel()
				t.Fatalf("run %s #%d: %v\n%s", ln.name, r, err, res)
			}
			runs[r] = string(res)
		}
		cancel()
		if runs[0] != runs[1] {
			t.Fatalf("%s: two processes gave different eviction sequences", ln.name)
		}
		lines := strings.Split(strings.TrimSpace(runs[0]), "\n")
		if len(lines) != len(seeds) {
			t.Fatalf("%s: %d lines for %d seeds:\n%s", ln.name, len(lines), len(seeds), runs[0])
		}
		for i, l := range lines {
			f := strings.Fields(l)
			if len(f) < 2 || f[0] != seeds[i] {
				t.Fatalf("%s: seed %s: bad line %q", ln.name, seeds[i], l)
			}
			n, err := strconv.Atoi(f[1])
			if err != nil || n == 0 || len(f) != n+2 {
				t.Fatalf("%s: seed %s: want a non-empty eviction list, got %q", ln.name, seeds[i], l)
			}
			for _, v := range f[2:] {
				if p, err := strconv.Atoi(v); err != nil || p < 0 || p > 7 {
					t.Fatalf("%s: seed %s: victim %q out of 0..7", ln.name, seeds[i], v)
				}
			}
			t.Logf("%s: seed %s: %d evictions", ln.name, seeds[i], n)
		}
		if ref == "" {
			ref = runs[0]
		} else if ref != runs[0] {
			t.Fatalf("%s: eviction sequence differs from x86_64", ln.name)
		}
		ran++
	}
	if ran == 0 {
		t.Fatal("no lane ran")
	}
}
