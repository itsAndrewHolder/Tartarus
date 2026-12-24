package slicetest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// poolHandlesRun builds testdata/pool_handles_harness.c against the
// generated core/t_pool reference instance (and core/t_page) with host gcc
// for x86_64 and, when the host links -m32, i386, runs it in mode and
// returns the "key value" lines of each lane, which must agree.
func poolHandlesRun(t *testing.T, mode string) map[string]string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	pool := filepath.Join(f64Repo, "core", "t_pool")
	page := filepath.Join(f64Repo, "core", "t_page")
	rt := filepath.Join(f64Repo, "core", "t_rtmath")
	lanes := []struct{ name, flag, types string }{{"x86_64", "", "x86_64-gcc"}, {"i386", "-m32", "i386-gcc"}}
	var ref string
	var kv map[string]string
	for _, ln := range lanes {
		bin := filepath.Join(t.TempDir(), "pool_"+ln.name)
		sharedIncs, sharedSrcs := pageSharedArgs(ln.name, true)
		args := append([]string{"-std=c89", "-O2", "-Wall", "-Wextra", "-Werror", "-I" + pool, "-I" + page}, sharedIncs...)
		args = append(args, "-I"+filepath.Join(f64Repo, "include", "lanes", ln.types), "-I"+filepath.Join(f64Repo, "include"),
			filepath.Join("testdata", "pool_handles_harness.c"), filepath.Join(pool, "t_pool.c"),
			filepath.Join(page, "t_page.c"), filepath.Join(rt, "t_rtmath.c"))
		args = append(append(args, sharedSrcs...), "-o", bin)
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
		res, err := exec.CommandContext(ctx, bin, mode).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("run %s %s: %v\n%s", ln.name, mode, err, res)
		}
		if ref == "" {
			ref = string(res)
			kv = map[string]string{}
			for _, l := range strings.Split(strings.TrimSpace(ref), "\n") {
				f := strings.Fields(l)
				if len(f) != 2 {
					t.Fatalf("%s: bad line %q", ln.name, l)
				}
				if _, dup := kv[f[0]]; dup {
					t.Fatalf("%s: duplicate key %q", ln.name, f[0])
				}
				kv[f[0]] = f[1]
			}
		} else if ref != string(res) {
			t.Fatalf("%s output differs from x86_64:\n%s\nvs\n%s", ln.name, res, ref)
		}
	}
	return kv
}

func poolWant(t *testing.T, kv map[string]string, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got, ok := kv[k]; !ok || got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

// TestPoolHandles (CP 7.5, 9.13j): the generated pool never hands out the
// null handle, a slot retires after its 4,095 generations, so no handle is
// ever handed out twice and none of a retired slot's handles is live again,
// a pool whose slots all retired is FULL (32 slots: 131,040 allocations), and
// a freed handle is T_POOL_STALE (1) for every call, a double free
// included, without corrupting the free list. CBMC proves the same
// properties on bounded states in core/t_pool/formal_t_pool*.c.
func TestPoolHandles(t *testing.T) {
	t.Run("null_never_allocated", func(t *testing.T) {
		kv := poolHandlesRun(t, "null")
		poolWant(t, kv, map[string]string{
			"filled": "32", "full": "2", "nulls": "0", "misplaced": "0", "live": "32",
		})
	})
	t.Run("slot_retires", func(t *testing.T) {
		kv := poolHandlesRun(t, "retire")
		poolWant(t, kv, map[string]string{
			"cycles": "4094", "badgen": "0", "last_gen": "4095", "retired_full": "2",
			"retired_live": "31", "revived": "0", "total": "131040", "twice": "0", "full": "2", "live": "0",
		})
	})
	t.Run("stale_and_double_free", func(t *testing.T) {
		kv := poolHandlesRun(t, "stale")
		poolWant(t, kv, map[string]string{
			"free": "0", "double_free": "1", "triple_free": "1", "get_copy": "1", "put": "1",
			"get_read": "1", "get_write": "1", "is_live": "0", "free_null": "1",
			"ptrs_untouched": "1", "other_live": "1", "reuse_gen": "2", "refill": "31",
			"reused": "1", "full": "2", "old_after_reuse": "1", "live": "32",
		})
	})
}
