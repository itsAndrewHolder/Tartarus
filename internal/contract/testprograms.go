package contract

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// CP 7.13b: test programs. A schema v2 greenfield manifest makes each listed
// test its own program (it defines main), which source_when may select per
// lane and test_exit may give an expected exit status. Every other manifest
// (schema v1, brownfield and adopted slices, foreign_quarantine shells) keeps
// the one program of every test linked together, exit 0, on every lane:
// brownfield slices compare that program's output with one recorded oracle
// trace, so splitting it would silently weaken the comparison.

// TestProgram is one test program: the tests linked into it (as listed) and
// the exit status it must end with.
type TestProgram struct {
	// Name is the test path for a per-program manifest and "" for the one
	// program of a manifest that links every test together.
	Name  string
	Tests []string
	// Exit is the expected status (0 unless test_exit names the test), and
	// Declared reports that test_exit names it.
	Exit     int
	Declared bool
	// OpenAtHalt is how many t_os handles open_at_halt says the program
	// leaves open at t_os_halt (CP 8.21a; 0 when it declares none).
	OpenAtHalt int
}

// PerProgramTests reports whether each test is its own program.
func (m *Manifest) PerProgramTests() bool {
	return m.SchemaVersion >= ManifestSchemaV2 && m.Mode == ModeGreenfield && m.Triage != "foreign_quarantine"
}

// TestPrograms returns the test programs a build for the lane with facts l
// runs, in manifest order. A test's source_when predicate is decided by
// SourceOnLaneFacts like a source's; the zero Lane (parse-only) keeps them
// all. A manifest that links every test together has one program on every
// lane.
func (m *Manifest) TestPrograms(l lanes.Lane) []TestProgram {
	if !m.PerProgramTests() {
		return []TestProgram{{Tests: append([]string(nil), m.Tests...)}}
	}
	out := make([]TestProgram, 0, len(m.Tests))
	for _, t := range m.Tests {
		if !m.SourceOnLaneFacts(t, l) {
			continue
		}
		code, declared := m.TestExitOf(t)
		open, _ := m.OpenAtHaltOf(t)
		out = append(out, TestProgram{Name: t, Tests: []string{t}, Exit: code, Declared: declared, OpenAtHalt: open})
	}
	return out
}

// TestsOnLaneFacts returns the tests a build for the lane with facts l
// selects, in manifest order (every test where tests are not per program).
func (m *Manifest) TestsOnLaneFacts(l lanes.Lane) []string {
	var out []string
	for _, p := range m.TestPrograms(l) {
		out = append(out, p.Tests...)
	}
	return out
}

// TestExitOf returns the exit status test_exit gives test t, if any. (The
// card's TestExit(path): the name is taken by the test_exit field.)
func (m *Manifest) TestExitOf(t string) (int, bool) {
	key := filepath.ToSlash(filepath.Clean(t))
	for name, code := range m.TestExit {
		if filepath.ToSlash(filepath.Clean(name)) == key {
			return code, true
		}
	}
	return 0, false
}

// OpenAtHaltOf returns how many t_os handles open_at_halt says test t leaves
// open at t_os_halt, if any (CP 8.21a).
func (m *Manifest) OpenAtHaltOf(t string) (int, bool) {
	key := filepath.ToSlash(filepath.Clean(t))
	for name, n := range m.OpenAtHalt {
		if filepath.ToSlash(filepath.Clean(name)) == key {
			return n, true
		}
	}
	return 0, false
}

// HasSourceConditions reports whether some source (not a test) carries a
// source_when predicate: the L5 backend variants depend only on sources.
func (m *Manifest) HasSourceConditions() bool {
	for _, s := range m.AllSources() {
		if _, ok := m.SourceCondition(s); ok {
			return true
		}
	}
	return false
}

// validateTestPrograms checks test_exit (only where each test is its own
// program, every key a listed test, every status 0..255) and that a
// per-program manifest selects at least one test on the reference lane
// (x86_64-gcc), where L0 (contract compile, red phase), the L4 profiles and
// L4-coverage judge the slice: test predicates must never let a slice skip
// them.
func (m *Manifest) validateTestPrograms() error {
	if m.PerProgramTests() && len(m.Tests) > 0 {
		if ref, ok := lanes.Get(lanes.LaneX8664GCC); ok && len(m.TestPrograms(ref)) == 0 {
			return fmt.Errorf("tests: no test runs on %s, the lane where L0, the L4 profiles and L4-coverage judge the slice; give at least one test no source_when predicate, or one that holds there", lanes.LaneX8664GCC)
		}
	}
	if len(m.TestExit) > 0 {
		if !m.PerProgramTests() {
			return fmt.Errorf("test_exit needs each test to be its own program (schema_version 2, greenfield)")
		}
		if err := m.validateProgramInts("test_exit", m.TestExit, 0, 255, "status"); err != nil {
			return err
		}
		for _, test := range slices.Sorted(maps.Keys(m.TestExit)) {
			if m.TestExit[test] == 1 {
				return fmt.Errorf("test_exit: %s expects status 1, which is what a test that failed returns; end the program with another status", test)
			}
		}
	}
	if len(m.OpenAtHalt) > 0 {
		if !m.PerProgramTests() {
			return fmt.Errorf("open_at_halt needs each test to be its own program (schema_version 2, greenfield)")
		}
		if err := m.validateProgramInts("open_at_halt", m.OpenAtHalt, 1, maxOpenAtHalt, "handle count"); err != nil {
			return err
		}
	}
	return nil
}

// maxOpenAtHalt is the largest open_at_halt a manifest may declare: a slice
// has at most 13 t_os handles open at once (CP 8.21a).
const maxOpenAtHalt = 13

// validateProgramInts checks a per-program field: every key a listed test,
// every value in lo..hi. Keys are visited in sorted order so the message is
// deterministic.
func (m *Manifest) validateProgramInts(field string, vals map[string]int, lo, hi int, unit string) error {
	tests := make(map[string]bool, len(m.Tests))
	for _, t := range m.Tests {
		tests[filepath.ToSlash(filepath.Clean(t))] = true
	}
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !tests[filepath.ToSlash(filepath.Clean(k))] {
			return fmt.Errorf("%s: %q is not listed in tests", field, k)
		}
		if v := vals[k]; v < lo || v > hi {
			return fmt.Errorf("%s[%q]: %s %d is outside %d..%d", field, k, unit, v, lo, hi)
		}
	}
	return nil
}
