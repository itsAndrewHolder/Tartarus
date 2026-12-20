package slicetest

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestArenaChain (CP 7.3): core/t_arena chain arenas built on the host
// (x86_64 gcc, and i386 when the host links -m32). The DOS and LEON3 lanes
// run test_t_arena.c under L2-dos and L3-sparc-leon3; CBMC proves the
// chain in formal_t_arena.c.
func TestArenaChain(t *testing.T) {
	t.Run("too_large_returns_nomem", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		// Each row: a request larger than every chunk (never a partial
		// block), from a fresh chain and after a first block. Sizes include
		// an empty chunk and a request one past the largest chunk.
		type row struct{ n, s0, s1, s2, pre uint32 }
		var rows []row
		sizes := [][3]uint32{{16, 8, 32}, {0, 0, 0}, {256, 0, 1}, {1, 1, 1}, {64, 128, 64}, {255, 256, 254}}
		for _, sz := range sizes {
			largest := max(sz[0], sz[1], sz[2])
			for _, n := range []uint32{largest + 1, largest + 8, 4096, 0xFFFFFFFF} {
				for _, pre := range []uint32{0, 1, sz[0]} {
					rows = append(rows, row{n, sz[0], sz[1], sz[2], pre})
				}
			}
		}
		var in bytes.Buffer
		for _, r := range rows {
			fmt.Fprintf(&in, "%d %d %d %d %d\n", r.n, r.s0, r.s1, r.s2, r.pre)
		}
		lanes := []struct{ name, flag, types string }{{"x86_64", "", "x86_64-gcc"}, {"i386", "-m32", "i386-gcc"}}
		ran := 0
		for _, ln := range lanes {
			bin := filepath.Join(t.TempDir(), "arena_"+ln.name)
			ad := filepath.Join(f64Repo, "core", "t_arena")
			args := []string{"-std=c89", "-O2", "-Wall", "-Wextra", "-Werror", "-I" + ad,
				"-I" + filepath.Join(f64Repo, "include", "lanes", ln.types), "-I" + filepath.Join(f64Repo, "include"),
				filepath.Join("testdata", "arena_chain_harness.c"), filepath.Join(ad, "t_arena.c"), "-o", bin}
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
			lines := strings.Split(strings.TrimSpace(string(res)), "\n")
			if len(lines) != len(rows) {
				t.Fatalf("%s: %d results for %d rows:\n%s", ln.name, len(lines), len(rows), res)
			}
			for i, r := range rows {
				var st, isNull int
				var ub, ua, cb, ca uint32
				if _, err := fmt.Sscan(lines[i], &st, &isNull, &ub, &ua, &cb, &ca); err != nil {
					t.Fatalf("%s: row %d: parse %q: %v", ln.name, i, lines[i], err)
				}
				// T_ARENA_NOMEM is 1; *out is NULL; used and the current chunk are unchanged.
				if st != 1 || isNull != 1 || ua != ub || ca != cb {
					t.Errorf("%s: %+v: got %q, want NOMEM, NULL out, nothing changed", ln.name, r, lines[i])
				}
			}
			t.Logf("%s: %d too-large requests, all NOMEM", ln.name, len(rows))
			ran++
		}
		if ran == 0 {
			t.Fatal("no lane ran")
		}
	})
}
