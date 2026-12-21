package slicetest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/gen"
)

// vecLanes are the host lanes the t_vec drivers run on; i386 is skipped with
// a log line when the host cannot link -m32.
var vecLanes = []struct{ name, flag, types string }{{"x86_64", "", "x86_64-gcc"}, {"i386", "-m32", "i386-gcc"}}

// vecRun builds harness with host gcc against the vector sources in vecDir
// (plus core/t_page and core/t_rtmath, and any extra include dirs) for each
// lane, runs it in mode and returns the "key value" lines, which must agree
// across lanes.
func vecRun(t *testing.T, harness, vecDir, vecSrc, mode string, extraInc ...string) map[string]string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	page := filepath.Join(f64Repo, "core", "t_page")
	rt := filepath.Join(f64Repo, "core", "t_rtmath")
	var ref string
	var kv map[string]string
	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "vec_"+ln.name)
		sharedIncs, sharedSrcs := pageSharedArgs(ln.name, true)
		args := append([]string{"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror", "-I" + vecDir, "-I" + page}, sharedIncs...)
		for _, inc := range extraInc {
			args = append(args, "-I"+inc)
		}
		args = append(args, "-I"+filepath.Join(f64Repo, "include", "lanes", ln.types), "-I"+filepath.Join(f64Repo, "include"),
			filepath.Join("testdata", harness), filepath.Join(vecDir, vecSrc),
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

func vecWant(t *testing.T, kv map[string]string, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if kv[k] != v {
			t.Errorf("%s = %q, want %q (all: %v)", k, kv[k], v, kv)
		}
	}
}

// TestVecStatuses (CP 7.6): on the core/t_vec reference instance a push on
// a full vector is T_VEC_FULL (1) and changes nothing, and an iterator taken
// before a push, pop or clear answers T_VEC_ITER_INVALIDATED (5), while a
// set or a failed pop leaves it valid.
func TestVecStatuses(t *testing.T) {
	t.Run("full_and_iter_invalidated", func(t *testing.T) {
		kv := vecRun(t, "vec_status_harness.c", filepath.Join(f64Repo, "core", "t_vec"), "t_vec.c", "full")
		vecWant(t, kv, map[string]string{
			"cap": "32", "pushed": "32", "full": "1", "len_after_full": "32", "epoch_moved": "0",
			"reserve1": "1", "reserve0": "0", "iter_after_full": "0", "intact": "32",
			"iter_after_set": "0", "iter_after_pop": "5", "iter_after_push": "5", "iter_after_clear": "5",
			"pop_empty": "2", "iter_after_failed_pop": "4",
		})
	})
}

// TestVecWorklist (CP 7.6): the sanctioned recursion replacement walks a
// 10 000-node, 40 000-edge graph depth first with no recursion, on a vec
// generated for a struct frame type (--type-header) with a capacity of
// 10 000 frames, all resident: in the recursive preorder, reaching the full
// capacity without overflow, and matching a plain-array oracle.
func TestVecWorklist(t *testing.T) {
	t.Run("dfs_10000_nodes", func(t *testing.T) {
		files, _, err := gen.RenderFiles(gen.DefaultRegistry, gen.ContainerRequest{
			Kind: gen.VecKind, ElemType: "wl_frame_t", TypeHeader: "vec_frame.h", Name: "wl_vec",
			ResidentCap: 625, Codec: "none",
		}, ".")
		if err != nil {
			t.Fatalf("RenderFiles: %v", err)
		}
		dir := t.TempDir()
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		testdata, err := filepath.Abs("testdata")
		if err != nil {
			t.Fatal(err)
		}
		chain := vecRun(t, "vec_worklist_harness.c", dir, "wl_vec.c", "chain", testdata)
		vecWant(t, chain, map[string]string{
			"status": "0", "cap": "10000", "edges": "40000", "visited": "10000", "in_order": "10000",
			"max_depth": "10000", "left": "0", "pins": "0",
		})
		random := vecRun(t, "vec_worklist_harness.c", dir, "wl_vec.c", "random", testdata)
		vecWant(t, random, map[string]string{
			"status": "0", "cap": "10000", "edges": "40000", "visited": "10000", "oracle": "10000",
			"in_order": "10000", "left": "0", "pins": "0",
		})
	})
}
