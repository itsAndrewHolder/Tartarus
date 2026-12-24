package contract

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestTestPrograms (CP 7.13b): in a schema v2 greenfield manifest each test
// is its own program, which source_when selects per lane (through the same
// resolver as a source) and test_exit gives an expected status; schema v1,
// brownfield and quarantine manifests keep one program of every test,
// exit 0, on every lane, and refuse both fields for tests.
func TestTestPrograms(t *testing.T) {
	two := func(schema int, mode, triage, extra string) string {
		body := manifestJSON(schema, mode, triage, extra)
		return strings.Replace(body, `"tests": ["test_demo.c"]`, `"tests": ["test_demo.c", "test_halt.c"]`, 1)
	}
	load := func(t *testing.T, body string) (*Manifest, error) {
		t.Helper()
		dir := writeManifestSlice(t, body)
		halt := "#include \"demo.h\"\nint main(void) { return demo_fn(2) == 3 ? 3 : 1; }\n"
		if err := os.WriteFile(filepath.Join(dir, "test_halt.c"), []byte(halt), 0644); err != nil {
			t.Fatal(err)
		}
		return LoadManifest(dir)
	}
	lane := func(t *testing.T, name string) lanes.Lane {
		t.Helper()
		l, ok := lanes.Get(name)
		if !ok {
			t.Fatalf("no lane %s", name)
		}
		return l
	}
	const posixHalt = `, "source_when": {"test_halt.c": {"os_backend": "posix"}}, "test_exit": {"test_halt.c": 3}`

	t.Run("per_program_selected_per_lane", func(t *testing.T) {
		m, err := load(t, two(2, "greenfield", "tartarus_core", posixHalt))
		if err != nil {
			t.Fatal(err)
		}
		if !m.PerProgramTests() {
			t.Fatal("v2 greenfield must make each test its own program")
		}
		all := []TestProgram{
			{Name: "test_demo.c", Tests: []string{"test_demo.c"}},
			{Name: "test_halt.c", Tests: []string{"test_halt.c"}, Exit: 3, Declared: true},
		}
		for name, want := range map[string][]TestProgram{
			"":                      all, // parse-only: every test
			lanes.LaneX8664GCC:      all,
			lanes.LaneSPARCUser:     all,
			lanes.LaneDOS16:         all[:1],
			lanes.LaneLeon3Bare:     all[:1],
			lanes.LaneWinLLP64MinGW: all[:1],
		} {
			var l lanes.Lane
			if name != "" {
				l = lane(t, name)
			}
			if got := m.TestPrograms(l); !reflect.DeepEqual(got, want) {
				t.Errorf("TestPrograms(%q) = %+v, want %+v", name, got, want)
			}
		}
		if m.HasSourceConditions() {
			t.Error("a test predicate is not a source condition (no L5 backend variants)")
		}
	})
	t.Run("explicit_zero_is_declared", func(t *testing.T) {
		m, err := load(t, two(2, "greenfield", "tartarus_core", `, "test_exit": {"./test_demo.c": 0}`))
		if err != nil {
			t.Fatal(err)
		}
		if code, ok := m.TestExitOf("test_demo.c"); !ok || code != 0 {
			t.Errorf("TestExitOf = %d, %v, want 0, true", code, ok)
		}
		if code, ok := m.TestExitOf("test_halt.c"); ok || code != 0 {
			t.Errorf("undeclared TestExitOf = %d, %v, want 0, false", code, ok)
		}
	})
	t.Run("one_program_elsewhere", func(t *testing.T) {
		for _, tc := range []struct {
			schema       int
			mode, triage string
		}{
			{1, "greenfield", "tartarus_core"},
			{2, "brownfield", "tartarus_core"},
		} {
			m, err := load(t, two(tc.schema, tc.mode, tc.triage, ""))
			if err != nil {
				t.Fatalf("v%d %s: %v", tc.schema, tc.mode, err)
			}
			want := []TestProgram{{Tests: []string{"test_demo.c", "test_halt.c"}}}
			for _, name := range []string{"", lanes.LaneX8664GCC, lanes.LaneDOS16} {
				var l lanes.Lane
				if name != "" {
					l = lane(t, name)
				}
				if got := m.TestPrograms(l); !reflect.DeepEqual(got, want) {
					t.Errorf("v%d %s TestPrograms(%q) = %+v, want %+v", tc.schema, tc.mode, name, got, want)
				}
			}
		}
		q := &Manifest{SchemaVersion: 2, Mode: ModeGreenfield, Triage: "foreign_quarantine", Tests: []string{"a.c", "b.c"}}
		if q.PerProgramTests() || len(q.TestPrograms(lanes.Lane{})) != 1 {
			t.Error("a quarantine shell keeps one program")
		}
	})
	for name, tc := range map[string]struct{ body, want string }{
		"exit_not_a_test":    {two(2, "greenfield", "tartarus_core", `, "test_exit": {"demo.c": 3}`), `test_exit: "demo.c" is not listed in tests`},
		"exit_out_of_range":  {two(2, "greenfield", "tartarus_core", `, "test_exit": {"test_halt.c": 256}`), `status 256 is outside 0..255`},
		"exit_negative":      {two(2, "greenfield", "tartarus_core", `, "test_exit": {"test_halt.c": -1}`), `status -1 is outside 0..255`},
		"exit_of_a_failure":  {two(2, "greenfield", "tartarus_core", `, "test_exit": {"test_halt.c": 1}`), `test_halt.c expects status 1, which is what a test that failed returns`},
		"exit_v1":            {two(1, "greenfield", "tartarus_core", `, "test_exit": {"test_halt.c": 3}`), `"test_exit" requires schema_version 2`},
		"exit_brownfield":    {two(2, "brownfield", "tartarus_core", `, "test_exit": {"test_halt.c": 3}`), `test_exit needs each test to be its own program`},
		"when_brownfield":    {two(2, "brownfield", "tartarus_core", `, "source_when": {"test_halt.c": {"os_backend": "posix"}}`), `may carry a predicate only where each test is its own program`},
		"when_not_listed":    {two(2, "greenfield", "tartarus_core", `, "source_when": {"test_x.c": {"os_backend": "posix"}}`), `"test_x.c" is not listed in sources, tree_sources or tests`},
		"when_no_lane":       {two(2, "greenfield", "tartarus_core", `, "source_when": {"test_halt.c": {"os_backend": "vms"}}`), `no lane matches`},
		"none_on_reference":  {two(2, "greenfield", "tartarus_core", `, "source_when": {"test_demo.c": {"os_backend": "uart"}, "test_halt.c": {"os_backend": "none"}}`), `tests: no test runs on x86_64-gcc`},
		"when_unknown_field": {two(2, "greenfield", "tartarus_core", `, "source_when": {"test_halt.c": {"name": "x86_64-gcc"}}`), `unknown lane field "name"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, tc.body)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestTestProgramsFixture (CP 7.13b): the committed fixture loads, and its
// halting program is selected exactly on the posix lanes.
func TestTestProgramsFixture(t *testing.T) {
	m, err := LoadManifest(filepath.Join("..", "..", "testdata", "test_programs_ok"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lanes.All() {
		got := m.TestPrograms(l)
		want := 1
		if l.OSBackend == lanes.OSPosix {
			want = 2
		}
		if len(got) != want {
			t.Errorf("lane %s (os_backend %s): %d programs, want %d", l.Name, l.OSBackend, len(got), want)
		}
	}
	neg := filepath.Join("..", "..", "testdata", "negative")
	unmet, err := LoadManifest(filepath.Join(neg, "101_test_exit_unmet"))
	if err != nil {
		t.Fatal(err)
	}
	if code, ok := unmet.TestExitOf("test_tp_halt.c"); !ok || code != 0 {
		t.Errorf("101: TestExitOf = %d, %v, want a declared 0", code, ok)
	}
	_, err = LoadManifest(filepath.Join(neg, "102_test_exit_not_a_test"))
	if err == nil || !strings.Contains(err.Error(), `test_exit: "test_missing.c" is not listed in tests`) {
		t.Errorf("102: err = %v", err)
	}
}
