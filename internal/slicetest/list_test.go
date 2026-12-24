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

// listHarnessRun builds testdata/list_lru_harness.c against core/t_list
// (including fuzz_t_list.c), core/t_page and core/t_rtmath with host gcc
// for x86_64 and, when the host links -m32, i386, runs it in mode and
// returns the "key value" map (requiring identical output across lanes).
func listHarnessRun(t *testing.T, mode string) map[string]string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	listDir := filepath.Join(f64Repo, "core", "t_list")
	page := filepath.Join(f64Repo, "core", "t_page")
	rt := filepath.Join(f64Repo, "core", "t_rtmath")
	lanes := []struct{ name, flag, types string }{{"x86_64", "", "x86_64-gcc"}, {"i386", "-m32", "i386-gcc"}}
	var ref string
	var kv map[string]string
	for _, ln := range lanes {
		bin := filepath.Join(t.TempDir(), "list_"+ln.name)
		args := []string{"-std=c89", "-O2", "-Wall", "-Wextra", "-Werror", "-I" + listDir, "-I" + page,
			"-I" + filepath.Join(f64Repo, "include", "lanes", ln.types), "-I" + filepath.Join(f64Repo, "include"),
			filepath.Join("testdata", "list_lru_harness.c"), filepath.Join(listDir, "t_list.c"),
			filepath.Join(listDir, "fuzz_t_list.c"), filepath.Join(page, "t_page.c"),
			filepath.Join(rt, "t_rtmath.c"), "-o", bin}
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

// TestListLru (CP 7.24): runs a capacity-8 LRU workload over 100 accesses
// against an independent array model (checking forward and backward links on
// every access and confirming evicted handles go stale), plus 20,000 random
// differential fuzz steps across x86_64 and i386.
func TestListLru(t *testing.T) {
	t.Run("cap8_100_accesses", func(t *testing.T) {
		kv := listHarnessRun(t, "lru")
		poolWant(t, kv, map[string]string{
			"accesses":   "100",
			"final_len":  "8",
			"mismatches": "0",
			"fuzz_bad":   "0",
		})
		hits, err := strconv.Atoi(kv["hits"])
		if err != nil || hits <= 0 {
			t.Errorf("hits = %q, want > 0", kv["hits"])
		}
		evictions, err := strconv.Atoi(kv["evictions"])
		if err != nil || evictions <= 0 {
			t.Errorf("evictions = %q, want > 0", kv["evictions"])
		}
		if kv["stale_evicted_ok"] != kv["evictions"] {
			t.Errorf("stale_evicted_ok = %q, want %q", kv["stale_evicted_ok"], kv["evictions"])
		}
	})
}

// TestListStale (CP 7.24): verifies that null, removed, popped, wrong-gen,
// out-of-range and reused-slot stale handles return T_LIST_STALE (1) without
// modifying the list or outputs, and that a slot retires after its 4,095
// generations: no handle comes twice, no old one is live again, and a list
// whose 16 slots all retired (65,520 nodes) is empty and FULL (2).
func TestListStale(t *testing.T) {
	kv := listHarnessRun(t, "stale")
	poolWant(t, kv, map[string]string{
		"remove": "0", "double_remove": "1", "stale_mtf": "1", "stale_ins": "1",
		"stale_next": "1", "stale_prev": "1", "stale_get": "1", "stale_put": "1",
		"stale_read": "1", "stale_write": "1", "stale_live": "0",
		"null_remove": "1", "null_mtf": "1", "null_release": "1",
		"wrong_gen": "1", "hi_slot": "1", "outs_untouched": "1", "list_intact": "1",
		"reused_slot": "1", "reused_gen": "2", "old_after_reuse": "1",
		"popped_stale": "1", "retire_total": "65520", "retire_twice": "0",
		"retire_revived": "0", "retire_end": "2", "retire_len": "0",
	})
}
