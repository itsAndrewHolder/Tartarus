package sites

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSiteID(t *testing.T) {
	const file, function = "slice/check.c", "check"
	condition := []byte("count != 0")
	base := ID(file, function, 1, condition)
	t.Run("deterministic_across_moves", func(t *testing.T) {
		moved := ID("./slice\\check.c", function, 1, []byte("  count /* comment */ !=\n 0 "))
		if base == 0 || moved != base {
			t.Fatalf("base %08x, moved %08x", base, moved)
		}
	})
	t.Run("cond_change_new_id", func(t *testing.T) {
		for _, changed := range []uint32{
			ID(file, function, 1, []byte("count == 0")),
			ID(file, function, 2, condition),
		} {
			if changed == 0 || changed == base {
				t.Fatalf("base %08x, changed %08x", base, changed)
			}
		}
		if ID(file, function, 1, []byte(`check("a/*b*/")`)) == ID(file, function, 1, []byte(`check("a")`)) {
			t.Fatal("normalization stripped literal contents")
		}
	})
	t.Run("collision_names_both_sites", func(t *testing.T) {
		table := NewTable("slice")
		if err := table.Add(Site{ID: base, File: file, Line: 10}); err != nil {
			t.Fatal(err)
		}
		err := table.Add(Site{ID: base, File: "slice/other.c", Line: 20, Function: function, Ordinal: 1})
		for _, want := range []string{"slice/check.c:10", "slice/other.c:20", `site_salts["slice/other.c:check:1"]`} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("collision error %v lacks %q", err, want)
			}
		}
	})
	t.Run("salt_changes_only_salted_site", func(t *testing.T) {
		salts := map[string]int{SaltKey(file, function, 1): 2}
		if got := SaltedID(file, function, 1, condition, salts); got == base || got == 0 {
			t.Fatalf("base %08x, salted %08x", base, got)
		}
		if got := SaltedID(file, function, 2, condition, salts); got != ID(file, function, 2, condition) {
			t.Fatalf("salt affected another site: %08x", got)
		}
	})
}

func TestWriteIsWorldReadable(t *testing.T) {
	dir := t.TempDir()
	if err := NewTable("slice").Write(dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, Filename))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o644 {
		t.Fatalf("%s mode %o, want 644 (dependency mounts are read by other uids)", Filename, got)
	}
}
