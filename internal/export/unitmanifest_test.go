package export

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// TestUnitManifestWithoutAmendments (CP 9.13m): max_amendments may be as high
// as the slice's number of source files, and an export carries the files of one
// lane, so the number of the slice can be too high for its export. Nobody amends
// an exported copy: its manifest has no such number, and the slice's own keeps
// the limit.
func TestUnitManifestWithoutAmendments(t *testing.T) {
	const files = 24
	var names []string
	for i := range files {
		names = append(names, fmt.Sprintf("%q", fmt.Sprintf("many%02d.c", i)))
	}
	manifest := func(sources []string, amendments int) string {
		return fmt.Sprintf(`{"schema_version":2,"name":"many","mode":"greenfield","triage":"tartarus_core","purpose":"p","env":"freestanding",
"concurrency":"pure","memory":"no_alloc","header":"many.h","sources":[%s],"tests":["test_many.c"],
"unverified_boundary":"none","max_retries":10,"max_amendments":%d}`, strings.Join(sources, ","), amendments)
	}
	write := func(dir, text string, n int) {
		t.Helper()
		all := map[string]string{contract.ManifestFilename: text, "many.h": "", "test_many.c": ""}
		for i := range n {
			all[fmt.Sprintf("many%02d.c", i)] = ""
		}
		for name, body := range all {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	src := t.TempDir()
	write(src, manifest(names, files), files)
	m, err := contract.LoadManifest(src)
	if err != nil {
		t.Fatalf("the slice itself: %v", err)
	}
	text, err := unitManifest(&carriedSlice{
		name: "many", dir: src, m: m,
		public:  []carriedFile{{rel: "many.h", name: "many.h"}},
		sources: []carriedFile{{rel: "many00.c", name: "many00.c"}},
	}, []string{"test_many.c"})
	if err != nil {
		t.Fatal(err)
	}
	unit := t.TempDir()
	write(unit, text, 1)
	if _, err := contract.LoadManifest(unit); err != nil {
		t.Errorf("the exported copy: %v", err)
	}
	// The limit of a real slice stays: one file, and the number of 24 files.
	write(unit, manifest(names[:1], files), 1)
	if _, err := contract.LoadManifest(unit); err == nil || !strings.Contains(err.Error(), "max_amendments is 24") {
		t.Errorf("a slice of one file with max_amendments 24: %v", err)
	}
}
