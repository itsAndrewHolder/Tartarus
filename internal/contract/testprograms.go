package contract

import (
	"fmt"
	"path/filepath"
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
		out = append(out, TestProgram{Name: t, Tests: []string{t}, Exit: code, Declared: declared})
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
	if len(m.TestExit) == 0 {
		return nil
	}
	if !m.PerProgramTests() {
		return fmt.Errorf("test_exit needs each test to be its own program (schema_version 2, greenfield)")
	}
	tests := make(map[string]bool, len(m.Tests))
	for _, t := range m.Tests {
		tests[filepath.ToSlash(filepath.Clean(t))] = true
	}
	keys := make([]string, 0, len(m.TestExit))
	for k := range m.TestExit {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !tests[filepath.ToSlash(filepath.Clean(k))] {
			return fmt.Errorf("test_exit: %q is not listed in tests", k)
		}
		if code := m.TestExit[k]; code < 0 || code > 255 {
			return fmt.Errorf("test_exit[%q]: status %d is outside 0..255", k, code)
		}
	}
	return nil
}
