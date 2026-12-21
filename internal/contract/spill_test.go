package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// spillCopy copies core/t_pool (no lock) to a temp dir beside a copy of its
// dep core/t_page (with its lock), applies edit to its manifest and returns the dir.
func spillCopy(t *testing.T, edit func(map[string]any)) string {
	t.Helper()
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "t_pool")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "core", "t_pool"))); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(dir, LockFilename))
	// CP 9.9: t_pool's shared owner brings t_page_shared, t_spinlock and t_atomic.
	for _, s := range []string{"t_page", "t_page_shared", "t_spinlock", "t_atomic"} {
		if err := os.CopyFS(filepath.Join(tmp, s), os.DirFS(filepath.Join("..", "..", "core", s))); err != nil {
			t.Fatal(err)
		}
	}
	if edit != nil {
		mpath := filepath.Join(dir, ManifestFilename)
		raw, err := os.ReadFile(mpath)
		if err != nil {
			t.Fatal(err)
		}
		var mm map[string]any
		if err := json.Unmarshal(raw, &mm); err != nil {
			t.Fatal(err)
		}
		edit(mm)
		out, err := json.MarshalIndent(mm, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mpath, out, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// CP 7.19: the spill block's files are listed, typed and checked.
func TestSpillManifestValidation(t *testing.T) {
	m, err := LoadManifest(filepath.Join("..", "..", "core", "t_pool"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.SpillSources(), []string{"spill_t_pool.c", "t_pool_min.c", "t_pool_all.c"}; !slices.Equal(got, want) {
		t.Errorf("SpillSources = %v, want %v", got, want)
	}
	if got := m.SpillFiles(); len(got) != 5 {
		t.Errorf("SpillFiles = %v, want the workload and four generated files", got)
	}
	if slices.Contains(m.AllSources(), "t_pool_min.c") {
		t.Error("a spill instance became a slice source")
	}
	sp, err := LoadManifest(filepath.Join("..", "..", "core", "t_spill"))
	if err != nil {
		t.Fatal(err)
	}
	if got := sp.SpillLintFiles(); !slices.Equal(got, []string{"t_spill_fault.c"}) {
		t.Errorf("t_spill SpillLintFiles = %v", got)
	}
	if got := sp.SpillFiles(); !slices.Equal(got, []string{"t_spill_fault.c", "t_spill_fault.h"}) {
		t.Errorf("t_spill SpillFiles = %v, want the backend and its header", got)
	}
	cases := []struct {
		name string
		edit func(map[string]any)
		want string
	}{
		{"empty", func(mm map[string]any) { mm["spill"] = map[string]any{} }, "declare a workload or a fault backend"},
		{"deps without workload", func(mm map[string]any) {
			mm["spill"] = map[string]any{"fault": "t_pool.c", "deps": []any{"../t_spill"}}
		}, "belong to a workload"},
		{"no deps", func(mm map[string]any) { mm["spill"].(map[string]any)["deps"] = nil }, "needs deps naming the spill store"},
		{"not paged", func(mm map[string]any) { mm["memory"] = "no_alloc" }, "a workload needs memory"},
		{"missing file", func(mm map[string]any) { mm["spill"].(map[string]any)["workload"] = "spill_gone.c" }, "spill_gone.c"},
		{"also a test", func(mm map[string]any) { mm["spill"].(map[string]any)["workload"] = "test_t_pool.c" }, "also appears in another file list"},
		{"header workload", func(mm map[string]any) { mm["spill"].(map[string]any)["workload"] = "t_pool_min.h" }, "also appears"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadManifest(spillCopy(t, c.edit))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want one containing %q", err, c.want)
			}
		})
	}
}

// CP 7.19: the lock pins every spill file, and a change to one is drift.
func TestSpillLockPins(t *testing.T) {
	dir := spillCopy(t, nil)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"spill_t_pool.c", "t_pool_min.c", "t_pool_min.h", "t_pool_all.c", "t_pool_all.h"} {
		if lf.SpillHashes[f] == "" {
			t.Errorf("lock does not pin %s: %v", f, lf.SpillHashes)
		}
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("fresh lock: %v", err)
	}
	p := filepath.Join(dir, "t_pool_min.c")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(raw, []byte("\n/* drift */\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err == nil || !strings.Contains(err.Error(), "spill file") {
		t.Fatalf("err = %v, want spill file drift", err)
	}
}

// CP 7.19: spill deps are the ones the slice's own deps do not bring.
func TestResolveSpillDeps(t *testing.T) {
	dir := filepath.Join("..", "..", "core", "t_pool")
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	deps, err := ResolveSpillDeps(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range deps {
		names = append(names, d.Name)
	}
	slices.Sort(names)
	if want := []string{"t_f64", "t_os", "t_page_policy", "t_spill", "t_u64"}; !slices.Equal(names, want) {
		t.Errorf("spill deps = %v, want %v (t_page comes from the slice's own deps)", names, want)
	}
	own, err := ResolveDeps(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var ownNames []string
	for _, d := range own {
		ownNames = append(ownNames, d.Name)
	}
	slices.Sort(ownNames)
	if want := []string{"t_atomic", "t_page", "t_page_shared", "t_spinlock"}; !slices.Equal(ownNames, want) {
		t.Errorf("own deps = %v, want %v (CP 9.9: the shared owner brings t_page_shared)", ownNames, want)
	}
}
