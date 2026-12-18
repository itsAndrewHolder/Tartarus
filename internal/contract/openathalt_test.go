package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// twoTests is a manifest that lists test_demo.c and test_halt.c (the same
// shape TestTestPrograms uses).
func twoTests(schema int, mode, triage, extra string) string {
	body := manifestJSON(schema, mode, triage, extra)
	return strings.Replace(body, `"tests": ["test_demo.c"]`, `"tests": ["test_demo.c", "test_halt.c"]`, 1)
}

// loadTwoTests writes body and both tests into a slice and loads it.
func loadTwoTests(t *testing.T, body string) (*Manifest, error) {
	t.Helper()
	dir := writeManifestSlice(t, body)
	halt := "#include \"demo.h\"\nint main(void) { return demo_fn(2) == 3 ? 3 : 1; }\n"
	if err := os.WriteFile(filepath.Join(dir, "test_halt.c"), []byte(halt), 0644); err != nil {
		t.Fatal(err)
	}
	return LoadManifest(dir)
}

// CP 8.21a: open_at_halt is schema v2 (greenfield, per-program) only, every
// key a listed test, every value a handle count in 1..13.
func TestOpenAtHaltValidation(t *testing.T) {
	cases := map[string]struct {
		manifest string
		wantErr  string
	}{
		"ok":         {twoTests(2, "greenfield", "tartarus_core", `, "open_at_halt": {"test_halt.c": 3}`), ""},
		"ok_max":     {twoTests(2, "greenfield", "tartarus_core", `, "open_at_halt": {"test_halt.c": 13}`), ""},
		"v1":         {twoTests(1, "greenfield", "tartarus_core", `, "open_at_halt": {"test_halt.c": 3}`), `"open_at_halt" requires schema_version 2`},
		"not_a_test": {twoTests(2, "greenfield", "tartarus_core", `, "open_at_halt": {"demo.c": 3}`), `open_at_halt: "demo.c" is not listed in tests`},
		"zero":       {twoTests(2, "greenfield", "tartarus_core", `, "open_at_halt": {"test_halt.c": 0}`), `handle count 0 is outside 1..13`},
		"fourteen":   {twoTests(2, "greenfield", "tartarus_core", `, "open_at_halt": {"test_halt.c": 14}`), `handle count 14 is outside 1..13`},
		"brownfield": {twoTests(2, "brownfield", "tartarus_core", `, "open_at_halt": {"test_halt.c": 3}`), `open_at_halt needs each test to be its own program`},
	}
	for name, c := range cases {
		_, err := loadTwoTests(t, c.manifest)
		switch {
		case c.wantErr == "" && err != nil:
			t.Errorf("%s: unexpected error %v", name, err)
		case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
			t.Errorf("%s: error = %v, want it to contain %q", name, err, c.wantErr)
		}
	}
}

func TestOpenAtHaltReachesTestPrograms(t *testing.T) {
	m, err := loadTwoTests(t, twoTests(2, "greenfield", "tartarus_core", `, "open_at_halt": {"test_halt.c": 2}`))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	seen := false
	for _, p := range m.TestPrograms(lanes.Lane{}) {
		if p.Name == "test_halt.c" {
			seen = true
			if p.OpenAtHalt != 2 {
				t.Fatalf("TestPrograms(%q): OpenAtHalt = %d, want 2", p.Name, p.OpenAtHalt)
			}
		}
	}
	if !seen {
		t.Fatalf("twoTests() no longer lists test_halt.c as a test program")
	}
	if n, ok := m.OpenAtHaltOf("./test_halt.c"); !ok || n != 2 {
		t.Errorf("OpenAtHaltOf(./test_halt.c) = (%d, %v), want (2, true)", n, ok)
	}
}
