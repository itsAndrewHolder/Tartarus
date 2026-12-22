// Package affected selects the E2E tests a change reaches (CP 7.19b,
// CP 7.19e).
//
// Code is judged by the gate code closure table (internal/closure,
// internal/gates/closure_gen.json): every file the walk read (Go sources,
// go.mod, embedded files) is compared by declaration digest between the
// table committed at BASE and a fresh walk of the working tree, and a test
// is selected when its root (its own walk from the test function and
// TestMain, plus every main package when it runs the binary) reaches a
// changed declaration. No table at BASE selects the whole suite for any
// code path. CP 9.13b: the two files generated from that walk say nothing
// the declarations do not, so they select nothing themselves; when either is
// not what a fresh walk writes, the whole suite runs.
//
// Files no walk can see (fixtures, docs, scripts, the image's inputs) are
// judged by the data map (internal/e2e/affected.json): rules of path globs
// and the tests each rule's paths reach. A changed path selects the union
// of the tests of every rule it matches; a rule may instead select the
// whole suite ("all") or no test ("none", for paths no E2E test reads). A
// changed path neither the table nor a rule covers selects the whole suite,
// so a new directory is never skipped by default. Milestone closes and make
// verify-run always run the whole suite; the affected set is for checkpoint
// edit loops only.
package affected

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/closure"
)

// Schema is the map's schema string. 2: CP 7.19e, Go code left the map for
// the closure table.
const Schema = "e2e-affected/2"

// Rule maps path globs to the tests they reach.
type Rule struct {
	Paths []string `json:"paths"`
	// Except lists globs the rule does not cover even when Paths match.
	Except []string `json:"except,omitempty"`
	Tests  []string `json:"tests,omitempty"`
	All    bool     `json:"all,omitempty"`
	None   bool     `json:"none,omitempty"`
	Why    string   `json:"why,omitempty"`
}

// Map is the parsed affected-test map.
type Map struct {
	Schema string `json:"schema"`
	Note   string `json:"note,omitempty"`
	Rules  []Rule `json:"rules"`
}

// Selection is what a set of changed paths selects.
type Selection struct {
	// All is true when the whole suite must run.
	All bool
	// Tests are the selected top-level test names (sorted), when !All.
	Tests []string
	// Uncovered lists the changed paths no rule covers (each forces All).
	Uncovered []string
	// AllBy lists the changed paths whose rule selects the whole suite.
	AllBy []string
	// CodePaths are the changed paths the closure table judged, and
	// ChangedUnits the declarations that differ (CP 7.19e).
	CodePaths    []string
	ChangedUnits []string
}

// Code is the closure-table side of a selection: the table committed at
// BASE (nil when BASE has none) and a fresh walk of the working tree.
type Code struct {
	Base, Head *closure.Table
	// Stale lists the generated files (closure.GeneratedGo, GeneratedJSON)
	// of the working tree that differ from what the walk writes.
	Stale []string
}

// Walk is the Head side of a Code: a fresh walk of the module at root, and
// which of its generated files differ from what that walk writes.
func Walk(root string, opts closure.Options) (*Code, error) {
	files, err := closure.Files(root, opts)
	if err != nil {
		return nil, err
	}
	code := &Code{}
	for _, f := range files {
		if f.Path == closure.GeneratedJSON {
			if code.Head, err = closure.Parse(f.Data); err != nil {
				return nil, err
			}
		}
		have, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path)))
		if err != nil || !bytes.Equal(have, f.Data) {
			code.Stale = append(code.Stale, f.Path)
		}
	}
	if code.Head == nil {
		return nil, fmt.Errorf("closure walk: no %s", closure.GeneratedJSON)
	}
	return code, nil
}

// Load reads and validates a map file.
func Load(file string) (*Map, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

// Parse decodes and validates a map.
func Parse(raw []byte) (*Map, error) {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var m Map
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("affected map: %w", err)
	}
	if m.Schema != Schema {
		return nil, fmt.Errorf("affected map: schema %q, want %q", m.Schema, Schema)
	}
	if len(m.Rules) == 0 {
		return nil, fmt.Errorf("affected map: no rules")
	}
	for i, r := range m.Rules {
		kinds := 0
		if r.All {
			kinds++
		}
		if r.None {
			kinds++
		}
		if len(r.Tests) > 0 {
			kinds++
		}
		if kinds != 1 {
			return nil, fmt.Errorf("affected map: rule %d must have exactly one of tests, all, none", i)
		}
		if len(r.Paths) == 0 {
			return nil, fmt.Errorf("affected map: rule %d has no paths", i)
		}
		for _, p := range append(append([]string(nil), r.Paths...), r.Except...) {
			if err := checkGlob(p); err != nil {
				return nil, fmt.Errorf("affected map: rule %d: %w", i, err)
			}
		}
		for _, n := range r.Tests {
			if !strings.HasPrefix(n, "Test") || strings.ContainsAny(n, "/ ") {
				return nil, fmt.Errorf("affected map: rule %d: %q is not a top-level test name", i, n)
			}
		}
	}
	return &m, nil
}

// checkGlob refuses globs the matcher would read differently from a reader:
// absolute or dot segments, empty segments, and a bare "**" (it would cover
// every path, so an unknown path could never select the whole suite).
func checkGlob(g string) error {
	if g == "" || strings.HasPrefix(g, "/") || strings.HasSuffix(g, "/") {
		return fmt.Errorf("glob %q: must be a relative slash path", g)
	}
	if g == "**" || g == "*" {
		return fmt.Errorf("glob %q covers every path", g)
	}
	for _, s := range strings.Split(g, "/") {
		if s == "" || s == "." || s == ".." {
			return fmt.Errorf("glob %q: empty or dot segment", g)
		}
		if strings.Contains(s, "**") && s != "**" {
			return fmt.Errorf("glob %q: ** must be a whole segment", g)
		}
		if _, err := path.Match(s, ""); err != nil {
			return fmt.Errorf("glob %q: %w", g, err)
		}
	}
	return nil
}

// Match reports whether a slash path matches a glob: "*", "?" and classes
// within one segment (path.Match), "**" for zero or more whole segments.
func Match(glob, p string) bool {
	return matchSegs(strings.Split(glob, "/"), strings.Split(p, "/"))
}

func matchSegs(g, p []string) bool {
	for len(g) > 0 {
		if g[0] == "**" {
			for i := 0; i <= len(p); i++ {
				if matchSegs(g[1:], p[i:]) {
					return true
				}
			}
			return false
		}
		if len(p) == 0 {
			return false
		}
		if ok, _ := path.Match(g[0], p[0]); !ok {
			return false
		}
		g, p = g[1:], p[1:]
	}
	return len(p) == 0
}

func matchAny(globs []string, p string) bool {
	for _, g := range globs {
		if Match(g, p) {
			return true
		}
	}
	return false
}

// Select returns what the changed paths (slash paths relative to the
// repository root) select by the data map alone.
func (m *Map) Select(changed []string) Selection {
	return m.SelectCode(changed, nil)
}

// isCode reports whether a path is code a walk would read; with no table
// at BASE such a path selects the whole suite.
func isCode(p string) bool {
	return p == "go.mod" || p == "go.sum" || strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") ||
		strings.HasPrefix(p, closure.E2EPackage+"/") && strings.HasSuffix(p, "_test.go") && !strings.Contains(strings.TrimPrefix(p, closure.E2EPackage+"/"), "/")
}

// SelectCode returns what the changed paths select: code by the closure
// tables (when code is not nil), the rest by the data map.
func (m *Map) SelectCode(changed []string, code *Code) Selection {
	var sel Selection
	tests := map[string]bool{}
	read := map[string]bool{}
	if code != nil {
		for _, t := range []*closure.Table{code.Base, code.Head} {
			if t != nil {
				for _, f := range t.Files {
					read[f] = true
				}
			}
		}
	}
	if code != nil {
		for _, f := range code.Stale {
			sel.All = true
			sel.AllBy = append(sel.AllBy, f+" (stale: run make build)")
		}
	}
	for _, c := range changed {
		c = strings.TrimPrefix(path.Clean(strings.ReplaceAll(c, "\\", "/")), "./")
		covered := false
		if code != nil && (read[c] || code.Base == nil && isCode(c)) {
			covered = true
			sel.CodePaths = append(sel.CodePaths, c)
			if code.Base == nil {
				sel.All = true
				sel.AllBy = append(sel.AllBy, c+" (no closure table at BASE)")
			}
		}
		if c == closure.GeneratedGo && code != nil && len(code.Stale) == 0 {
			covered = true
		}
		for _, r := range m.Rules {
			if !matchAny(r.Paths, c) || matchAny(r.Except, c) {
				continue
			}
			covered = true
			switch {
			case r.All:
				sel.All = true
				sel.AllBy = append(sel.AllBy, c)
			case r.None:
			default:
				for _, n := range r.Tests {
					tests[n] = true
				}
			}
		}
		if !covered {
			sel.All = true
			sel.Uncovered = append(sel.Uncovered, c)
		}
	}
	if code != nil && code.Base != nil && len(sel.CodePaths) > 0 {
		changedUnits := closure.ChangedUnits(code.Base, code.Head)
		for id := range changedUnits {
			sel.ChangedUnits = append(sel.ChangedUnits, id)
		}
		sort.Strings(sel.ChangedUnits)
		for _, r := range code.Head.Roots {
			name, ok := strings.CutPrefix(r.Name, closure.E2EPrefix)
			if !ok || tests[name] {
				continue
			}
			reached := code.Head.UnitIDs(r.Name)
			if _, inBase := code.Base.Root(r.Name); inBase {
				for id := range code.Base.UnitIDs(r.Name) {
					reached[id] = true
				}
			}
			for id := range changedUnits {
				if reached[id] {
					tests[name] = true
					break
				}
			}
		}
	}
	if !sel.All {
		for n := range tests {
			sel.Tests = append(sel.Tests, n)
		}
		sort.Strings(sel.Tests)
	}
	return sel
}

// Names returns every test name the map lists, sorted.
func (m *Map) Names() []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range m.Rules {
		for _, n := range r.Tests {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

// RunPattern is the go test -run pattern for a selection: "" when no test
// is selected, "." for the whole suite.
func (s Selection) RunPattern() string {
	if s.All {
		return "."
	}
	if len(s.Tests) == 0 {
		return ""
	}
	return "^(" + strings.Join(s.Tests, "|") + ")$"
}
