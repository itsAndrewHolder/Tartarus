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

// mapStressRun renders two map instances with 13 entry pages (sm: byte
// keys, wm: t_u32 keys; 208 entries each), builds the stress driver with
// host gcc for each host lane (x86_64, and i386 when the host links -m32)
// and returns its "key value" lines, which must agree across lanes.
func mapStressRun(t *testing.T) map[string]string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	dir := t.TempDir()
	for _, req := range []gen.ContainerRequest{
		{Kind: gen.MapKind, ElemType: "t_u32", Key: gen.MapKeyBytes, Name: "sm", ResidentCap: 13, Codec: "none"},
		{Kind: gen.MapKind, ElemType: "t_u32", Key: gen.MapKeyU32, Name: "wm", ResidentCap: 13, Codec: "none"},
	} {
		files, _, err := gen.RenderFiles(gen.DefaultRegistry, req, ".")
		if err != nil {
			t.Fatalf("RenderFiles %s: %v", req.Name, err)
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	page := filepath.Join(f64Repo, "core", "t_page")
	rt := filepath.Join(f64Repo, "core", "t_rtmath")
	var ref string
	var kv map[string]string
	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "map_"+ln.name)
		args := []string{"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror", "-I" + dir, "-I" + page,
			"-I" + filepath.Join(f64Repo, "include", "lanes", ln.types), "-I" + filepath.Join(f64Repo, "include"),
			filepath.Join("testdata", "map_stress_harness.c"), filepath.Join(dir, "sm.c"), filepath.Join(dir, "wm.c"),
			filepath.Join(page, "t_page.c"), filepath.Join(rt, "t_rtmath.c"), "-o", bin}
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
		res, err := exec.CommandContext(ctx, bin, "churn").CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("run %s: %v\n%s", ln.name, err, res)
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

// TestMapStress (CP 7.8): on generated maps of 208 entries, 200
// identifier-like names with long common prefixes are found and iterate in
// insertion order; filling the map makes the next new key T_MAP_FULL (1)
// with nothing changed (epoch, len, every value); a sliding window of
// deletes and puts over 2000 names forces repeated compactions and keeps
// every live key, every deleted key NOT_FOUND (2) and insertion order;
// t_u32 keys forced onto one slot, and onto the last slot so probes wrap,
// keep their chains through deletes; and 200 000 random operations on each
// map agree with a linear-scan oracle. x86_64 and i386 print the same.
func TestMapStress(t *testing.T) {
	t.Run("full_and_tombstone_churn", func(t *testing.T) {
		kv := mapStressRun(t)
		vecWant(t, kv, map[string]string{
			"names_put": "200", "names_found": "200", "names_in_order": "200",
			"cap": "208", "full": "1", "len_after_full": "208", "epoch_moved": "0", "intact": "209",
			"overwrite_full": "0", "overwrite_value": "3",
			"churn_bad": "0", "churn_compactions_ge_5": "1", "churn_len_ok": "1", "churn_window_ok": "1",
			"churn_in_order_ok": "1", "churn_pins": "0", "clear": "0", "after_clear_found": "1",
			"collide_put": "72", "collide_del": "32", "collide_found": "40", "collide_gone": "32",
			"collide_reput": "0", "collide_order": "41", "collide_pins": "0",
			"oracle_u32_bad": "0", "oracle_bytes_bad": "0",
		})
	})
}
