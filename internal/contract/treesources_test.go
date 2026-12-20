package contract

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestTreeSources (CP 7.13): tree_sources names isolated assembly of the
// built-in arch tree, each with a predicate, selected by the one decision;
// the lock and the review covers pin its bytes.
func TestTreeSources(t *testing.T) {
	const thunk = "arch/linux/t_os_sys.x86_64.S"
	pred := map[string]string{"os_backend": "posix", "os_decl.write": "thunk"}
	mk := func(trees []string, when map[string]map[string]string) *Manifest {
		sw := map[string]map[string]string{}
		for k, v := range when {
			sw[k] = v
		}
		return &Manifest{SchemaVersion: ManifestSchemaV2, Sources: []string{"demo.c", "t_os_sys.sparc.S"}, TreeSources: trees, SourceWhen: sw}
	}
	t.Run("valid", func(t *testing.T) {
		m := mk([]string{thunk}, map[string]map[string]string{thunk: pred})
		if err := m.validateSourceWhen(); err != nil {
			t.Fatal(err)
		}
		m.Sources = []string{"demo.c"}
		if err := m.validateTreeSources(); err != nil {
			t.Fatal(err)
		}
		raw, err := TreeSourceBytes(thunk)
		if err != nil || !strings.Contains(string(raw), "@tartarus-asm arch=x86_64") {
			t.Fatalf("bytes: %v", err)
		}
	})
	for name, tc := range map[string]struct {
		trees []string
		when  map[string]map[string]string
		want  string
	}{
		"outside_arch":  {[]string{"core/t_os/t.x86_64.S"}, nil, "under arch/"},
		"dot_dot":       {[]string{"arch/../core/t.x86_64.S"}, nil, "clean"},
		"not_asm":       {[]string{"arch/linux/t.c"}, nil, "isolated assembly"},
		"bad_token":     {[]string{"arch/linux/t_os_sys_write.mips.S"}, nil, "isolated assembly"},
		"missing":       {[]string{"arch/linux/nosuch.x86_64.S"}, map[string]map[string]string{"arch/linux/nosuch.x86_64.S": pred}, "not a file"},
		"no_predicate":  {[]string{thunk}, nil, "needs a source_when predicate"},
		"twice":         {[]string{thunk, thunk}, map[string]map[string]string{thunk: pred}, "listed twice"},
		"same_basename": {[]string{"arch/linux/t_os_sys.sparc.S"}, map[string]map[string]string{"arch/linux/t_os_sys.sparc.S": {"os_decl.close": "thunk"}}, "same file name"},
	} {
		t.Run(name, func(t *testing.T) {
			err := mk(tc.trees, tc.when).validateTreeSources()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("selection", func(t *testing.T) {
		m := mk([]string{thunk}, map[string]map[string]string{thunk: pred})
		gcc := lanes.Facts(lanes.LaneX8664GCC)
		if got := m.TreeSourcesOnLaneFacts(gcc); len(got) != 0 {
			t.Errorf("shipped x86_64-gcc links %v", got)
		}
		prof, err := gcc.WithFacts(map[string]string{"os_decl.write": "thunk"})
		if err != nil {
			t.Fatal(err)
		}
		if got := m.TreeSourcesOnLaneFacts(prof); len(got) != 1 || got[0] != thunk {
			t.Errorf("profiled x86_64-gcc links %v", got)
		}
		i386, err := lanes.Facts(lanes.LaneI386).WithFacts(map[string]string{"os_decl.write": "thunk"})
		if err != nil {
			t.Fatal(err)
		}
		if got := m.TreeSourcesOnLaneFacts(i386); len(got) != 0 {
			t.Errorf("profiled i386 links the x86_64 thunk: %v", got)
		}
		if got := m.TreeSourcesForLaneFacts(i386); len(got) != 1 {
			t.Errorf("the i386 file set (export) lacks the x86_64 thunk: %v", got)
		}
	})
	t.Run("v1_refused", func(t *testing.T) {
		raw, _ := json.Marshal(map[string]any{"schema_version": 1, "tree_sources": []string{thunk}})
		var m Manifest
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if err := m.validate(t.TempDir(), false); err == nil || !strings.Contains(err.Error(), `"tree_sources" requires schema_version 2`) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("lock_and_covers_pin_bytes", func(t *testing.T) {
		dir := filepath.Join("..", "..", "core", "t_os")
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		// CP 8.21b (Path A): no shipped slice lists a tree source any more
		// (the CPU files are lane runtime), so t_os gains one in memory.
		m.TreeSources = []string{thunk}
		m.SourceWhen[thunk] = map[string]string{"os_backend": "posix"}
		lf, err := ComputeLock(dir, m)
		if err != nil {
			t.Fatal(err)
		}
		if len(lf.TreeSourceHashes) != len(m.TreeSources) || lf.TreeSourceHashes[thunk] == "" {
			t.Fatalf("tree_source_hashes %v", lf.TreeSourceHashes)
		}
		cov, err := ComputeCovers(dir, m)
		if err != nil {
			t.Fatal(err)
		}
		if cov.SourceHashes[thunk] != lf.TreeSourceHashes[thunk] {
			t.Errorf("covers %q, lock %q", cov.SourceHashes[thunk], lf.TreeSourceHashes[thunk])
		}
		cur := *lf
		cur.TreeSourceHashes = map[string]string{}
		for k, v := range lf.TreeSourceHashes {
			cur.TreeSourceHashes[k] = v
		}
		cur.TreeSourceHashes[thunk] = strings.Repeat("0", 64)
		if err := generatedHashDrift("tree source", cur.TreeSourceHashes, lf.TreeSourceHashes); err == nil || !strings.Contains(err.Error(), thunk) {
			t.Errorf("drift not named: %v", err)
		}
	})
}
