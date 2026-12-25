package e2e

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/closure"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/e2e/affected"
)

// e2eTestNames parses this package's test files and returns every top-level
// test function (func TestXxx(t *testing.T)), TestMain excluded.
func e2eTestNames(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob test files: %v (%d)", err, len(files))
	}
	var names []string
	fset := token.NewFileSet()
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || !strings.HasPrefix(fd.Name.Name, "Test") || fd.Name.Name == "TestMain" {
				continue
			}
			if p := fd.Type.Params.List; len(p) == 1 {
				if star, ok := p[0].Type.(*ast.StarExpr); ok {
					if sel, ok := star.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "T" {
						names = append(names, fd.Name.Name)
					}
				}
			}
		}
	}
	slices.Sort(names)
	return names
}

// lockReaders returns the units of this package that may read a committed
// lock: every function that names the lock file or loads a lock, and
// objConstTree, which copies core/ whole. A new one counts until it is shown
// here to touch only its own copy.
func lockReaders(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	names := regexp.MustCompile(`LockFilename|LoadLock|tartarus-lock`)
	ownCopy := map[string]bool{
		"copyDir":         true, // leaves the lock out
		"lockSliceDir":    true, // removes the copy's lock and writes a new one
		"TestFix":         true, // compares the lock it wrote before and after
		"TestAffectedMap": true, // this file: reads no lock
		"lockReaders":     true,
	}
	out := map[string]bool{closure.E2EPackage + ".objConstTree": true}
	fset := token.NewFileSet()
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(fset, f, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && !ownCopy[fd.Name.Name] && names.Match(src[fset.Position(fd.Pos()).Offset:fset.Position(fd.End()).Offset]) {
				out[closure.E2EPackage+"."+fd.Name.Name] = true
			}
		}
	}
	return out
}

// TestAffectedMap (CP 7.19b, CP 7.19e) checks the affected-test map: a
// path neither the closure table nor a glob covers selects the whole suite,
// the committed table has a root for every test of this package, and the
// map names only tests of this package.
func TestAffectedMap(t *testing.T) {
	m, err := affected.Load("affected.json")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("unknown_path_selects_all", func(t *testing.T) {
		for _, p := range []string{"no/such/dir/file.xyz", "core/../unknown.c", "testdata/brand_new_fixture/a.c", "examples/new_example/x.c", "internal/e2e/new_data.txt", "internal/gates/new.json"} {
			sel := m.Select([]string{p})
			if !sel.All || len(sel.Uncovered) != 1 || sel.RunPattern() != "." {
				t.Errorf("%s: want the whole suite as uncovered, got %+v", p, sel)
			}
		}
		// The uncovered path wins over a covered one beside it.
		if sel := m.Select([]string{"docs/v0.4.0/STATE.md", "no/such/file"}); !sel.All {
			t.Errorf("a covered path beside an uncovered one must still select all: %+v", sel)
		}
		// Contrasts: a covered path selects its tests, a none-path nothing,
		// the image's inputs the whole suite (not as uncovered).
		if sel := m.Select([]string{"testdata/positive/a.c"}); sel.All || !slices.Equal(sel.Tests, []string{"TestAsmCheckPositiveE2E"}) {
			t.Errorf("testdata/positive: %+v", sel)
		}
		// CP 7.19c: a transcript or its fixture selects the runner.
		for _, p := range []string{"internal/e2e/transcripts/new_case.txt", "testdata/recursion_adopted/tree.c"} {
			if sel := m.Select([]string{p}); sel.All || !slices.Contains(sel.Tests, "TestTranscripts") {
				t.Errorf("%s: want TestTranscripts, got %+v", p, sel)
			}
		}
		if sel := m.Select([]string{"docs/v0.4.0/STATE.md"}); sel.All || len(sel.Tests) != 0 || sel.RunPattern() != "" {
			t.Errorf("STATE.md: %+v", sel)
		}
		// CP 9.13d: no E2E test reads these; the first two are read by unit tests
		// of internal/gates, the others by scripts/plan-coherence.sh.
		for _, p := range []string{"docs/gate-keys.md", "docs/port-kit.md", "docs/path.json", "docs/path.md", "docs/bug-classes.json", "docs/bug-classes.md"} {
			if sel := m.Select([]string{p}); sel.All || len(sel.Tests) != 0 || sel.RunPattern() != "" {
				t.Errorf("%s: %+v", p, sel)
			}
		}
		if sel := m.Select([]string{"docker/Dockerfile"}); !sel.All || len(sel.Uncovered) != 0 {
			t.Errorf("the image: %+v", sel)
		}
		// CP 7.19e: Go code is the closure table's; without a table it is
		// uncovered, so it can never be skipped by the map alone.
		if sel := m.Select([]string{"internal/gates/cache.go"}); !sel.All || len(sel.Uncovered) != 1 {
			t.Errorf("gate code without a table: %+v", sel)
		}
		if sel := m.Select([]string{"internal/gates/cache_test.go", "internal/gates/testdata/x.c", "internal/gates/closure_gen.json"}); sel.All || len(sel.Tests) != 0 {
			t.Errorf("unit tests, their data and the generated table: %+v", sel)
		}
		if sel := m.Select([]string{"core/t_os/t_os.c"}); !sel.All {
			t.Errorf("t_os is embedded in the binary: %+v", sel)
		}
		if sel := m.Select([]string{"core/t_map/t_map.c"}); sel.All || !slices.Equal(sel.Tests, []string{"TestConstantsCostNothingE2E", "TestCoreSizesE2E", "TestObjConstZeroCostE2E"}) {
			t.Errorf("t_map: %+v", sel)
		}
		if _, err := affected.Parse([]byte(`{"schema":"e2e-affected/2","rules":[{"paths":["**"],"all":true}]}`)); err == nil {
			t.Error("a bare ** glob must be refused: it would cover unknown paths")
		}
	})

	committedTable := func(t *testing.T) *closure.Table {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("..", "..", closure.GeneratedJSON))
		if err != nil {
			t.Fatal(err)
		}
		tab, err := closure.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return tab
	}

	// CP 9.13b: a committed lock is read by the tests that say so in their
	// code, and by nothing in the image.
	t.Run("lock_files", func(t *testing.T) {
		tab := committedTable(t)
		readers := lockReaders(t)
		var want []string
		for _, r := range tab.Roots {
			name, ok := strings.CutPrefix(r.Name, closure.E2EPrefix)
			if !ok {
				continue
			}
			for id := range tab.UnitIDs(r.Name) {
				if readers[id] {
					want = append(want, name)
					break
				}
			}
		}
		slices.Sort(want)
		if len(want) < 15 {
			t.Fatalf("only %d tests read a committed lock; the scan missed some: %v", len(want), want)
		}
		for _, p := range []string{"core/t_os/.tartarus-lock.json", "core/t_map/.tartarus-lock.json", "core/t_threads/.tartarus-lock.json", "core/t_sort/.tartarus-lock.json"} {
			if sel := m.Select([]string{p}); sel.All || !slices.Equal(sel.Tests, want) {
				t.Errorf("%s: want the tests that read a committed lock:\n got %+v\nwant %v", p, sel, want)
			}
		}
		if sel := m.Select([]string{"core/t_os/.tartarus-lock.json", "core/t_os/t_os.c"}); !sel.All {
			t.Errorf("a lock beside its slice's source: %+v", sel)
		}
		ignore, err := os.ReadFile(filepath.Join("..", "..", ".dockerignore"))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(strings.Split(string(ignore), "\n"), "**/.tartarus-*.json") {
			t.Error(".dockerignore no longer keeps lock files out of the image: they need the whole suite again")
		}
	})

	// CP 9.13b: a rule fixture that names a core slice in "deps" is staged
	// with it (stageFixtureDeps), so the slice's change reaches TestMisra25.
	t.Run("fixture_deps", func(t *testing.T) {
		repo := filepath.Join("..", "..")
		manifests, err := filepath.Glob(filepath.Join(repo, "testdata", "misra25", "*", "*", contract.ManifestFilename))
		if err != nil {
			t.Fatal(err)
		}
		core := map[string]bool{}
		var follow func(slug, manifest string)
		follow = func(slug, manifest string) {
			raw, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			var mf struct {
				Deps []string `json:"deps"`
			}
			if err := json.Unmarshal(raw, &mf); err != nil {
				t.Fatalf("%s: %v", manifest, err)
			}
			for _, d := range mf.Deps {
				name := path.Base(d)
				dep := filepath.Join(repo, "testdata", "misra25", slug, name, contract.ManifestFilename)
				if _, err := os.Stat(dep); err != nil {
					core[name] = true
					dep = filepath.Join(repo, "core", name, contract.ManifestFilename)
				}
				follow(slug, dep)
			}
		}
		for _, f := range manifests {
			follow(filepath.Base(filepath.Dir(filepath.Dir(f))), f)
		}
		if len(core) < 4 {
			t.Fatalf("the fixtures reach only %v", core)
		}
		// CP 9.13c: the same for the fixtures TestPassingFixturesE2E mirrors.
		passing := map[string]bool{}
		var mirror func(dir string)
		mirror = func(dir string) {
			mf, err := contract.LoadManifest(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range mf.Deps {
				passing[path.Base(d)] = true
				mirror(filepath.Join(repo, "core", path.Base(d)))
			}
		}
		for _, f := range passingFixtures {
			mirror(filepath.Join(repo, "testdata", f.dir))
			if sel := m.Select([]string{"testdata/" + f.dir + "/x.c"}); !sel.All && !slices.Contains(sel.Tests, "TestPassingFixturesE2E") {
				t.Errorf("testdata/%s does not select TestPassingFixturesE2E: %+v", f.dir, sel)
			}
		}
		if len(passing) < 2 {
			t.Fatalf("the passing fixtures reach only %v", passing)
		}
		for name := range passing {
			if sel := m.Select([]string{"core/" + name + "/" + name + ".c"}); !sel.All && !slices.Contains(sel.Tests, "TestPassingFixturesE2E") {
				t.Errorf("core/%s is a dependency of a passing fixture, but its change does not select TestPassingFixturesE2E: %+v", name, sel)
			}
		}
		// CP 9.13l: and for the examples that TestPositiveExamplesE2E mirrors.
		clear(passing)
		for _, name := range positiveExamples {
			mirror(filepath.Join(repo, "examples", name))
		}
		if len(passing) == 0 {
			t.Fatal("the examples reach no core")
		}
		for name := range passing {
			if sel := m.Select([]string{"core/" + name + "/" + name + ".c"}); !sel.All && !slices.Contains(sel.Tests, "TestPositiveExamplesE2E") {
				t.Errorf("core/%s is a dependency of an example, but its change does not select TestPositiveExamplesE2E: %+v", name, sel)
			}
		}
		for name := range core {
			if sel := m.Select([]string{"core/" + name + "/" + name + ".c"}); !sel.All && !slices.Contains(sel.Tests, "TestMisra25") {
				t.Errorf("core/%s is staged beside a testdata/misra25 fixture, but its change does not select TestMisra25: %+v", name, sel)
			}
		}
	})

	// CP 9.13b: a directory a "none" rule names is named by no E2E test and no
	// transcript.
	t.Run("none_dirs_unread", func(t *testing.T) {
		var text []byte
		for _, g := range []string{"*_test.go", filepath.Join("transcripts", "*.txt")} {
			files, err := filepath.Glob(g)
			if err != nil || len(files) == 0 {
				t.Fatalf("%s: %v (%d files)", g, err, len(files))
			}
			for _, f := range files {
				if f == "affected_test.go" {
					continue
				}
				raw, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				text = append(text, raw...)
			}
		}
		n := 0
		for _, r := range m.Rules {
			for _, p := range r.Paths {
				dir, ok := strings.CutSuffix(p, "/**")
				if !r.None || !ok || !strings.HasPrefix(p, "testdata/") && !strings.HasPrefix(p, "examples/") {
					continue
				}
				n++
				if name := path.Base(dir); regexp.MustCompile(`["/` + "`" + `]` + regexp.QuoteMeta(name) + `["/` + "`" + `\s]`).Match(text) {
					t.Errorf("affected.json says no E2E test reads %s, but one names %q", dir, name)
				}
			}
		}
		// CP 9.13d: the same for each single document.
		docs := 0
		for _, r := range m.Rules {
			for _, p := range r.Paths {
				if !r.None || !strings.HasPrefix(p, "docs/") || strings.Contains(p, "*") {
					continue
				}
				docs++
				if regexp.MustCompile(`["/]` + regexp.QuoteMeta(path.Base(p)) + "[\"`]").Match(text) { // as a string, not in a comment
					t.Errorf("affected.json says no E2E test reads %s, but one names it", p)
				}
			}
		}
		if docs < 10 {
			t.Errorf("checked only %d documents", docs)
		}
		if n < 12 { // 42 before CP 9.13c, which gave most of them an E2E test
			t.Errorf("checked only %d directories", n)
		}
	})

	t.Run("ledger_selects_none", func(t *testing.T) {
		if sel := m.Select([]string{"docs/loosening-ledger.json", "docs/allowed_signers"}); sel.All || len(sel.Tests) != 0 {
			t.Errorf("the signed ledger: %+v", sel)
		}
	})

	t.Run("every_test_named", func(t *testing.T) {
		want := e2eTestNames(t)
		tab := committedTable(t)
		var roots []string
		for _, r := range tab.Roots {
			if n, ok := strings.CutPrefix(r.Name, closure.E2EPrefix); ok {
				roots = append(roots, n)
			}
		}
		if !slices.Equal(roots, want) {
			t.Errorf("closure table E2E roots %v, tests here %v (run `make build`)", roots, want)
		}
		for _, n := range m.Names() {
			if !slices.Contains(want, n) {
				t.Errorf("affected.json names %s, which is not a test here", n)
			}
		}
		if len(want) < 60 {
			t.Errorf("parsed only %d tests; the parser missed some", len(want))
		}
	})
}

func TestAffectedGlob(t *testing.T) {
	for _, c := range []struct {
		glob, path string
		want       bool
	}{
		{"core/**", "core/t_os/t_os.c", true},
		{"core/**", "core", true},
		{"core/**", "corex/a", false},
		{"docs/v0.*/**", "docs/v0.4.0/STATE.md", true},
		{"docs/*.svg", "docs/a/b.svg", false},
		{"a/**/b.go", "a/b.go", true},
		{"a/**/b.go", "a/x/y/b.go", true},
		{"go.mod", "go.mod", true},
		{"go.mod", "x/go.mod", false},
	} {
		if got := affected.Match(c.glob, c.path); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.glob, c.path, got, c.want)
		}
	}
}

var (
	selectBaseOnce sync.Once
	selectBase     *closure.Table
	selectBaseErr  error
)

// TestAffectedSelect (CP 7.19e): a code change selects exactly the tests
// whose closure root reaches a changed declaration.
func TestAffectedSelect(t *testing.T) {
	m, err := affected.Load("affected.json")
	if err != nil {
		t.Fatal(err)
	}
	const repo = "../.."
	selectBaseOnce.Do(func() { selectBase, selectBaseErr = closure.Generate(repo, closure.Options{}) })
	if selectBaseErr != nil {
		t.Fatal(selectBaseErr)
	}
	base := selectBase
	tests := e2eTestNames(t)
	binary := map[string]bool{}
	for _, r := range base.Roots {
		if n, ok := strings.CutPrefix(r.Name, closure.E2EPrefix); ok && slices.Contains(r.Includes, closure.RootBinary) {
			binary[n] = true
		}
	}
	edit := func(t *testing.T, file string, f func([]byte) []byte) affected.Selection {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(repo, file))
		if err != nil {
			t.Fatal(err)
		}
		head, err := closure.Generate(repo, closure.Options{Overlay: map[string][]byte{file: f(raw)}})
		if err != nil {
			t.Fatal(err)
		}
		return m.SelectCode([]string{file}, &affected.Code{Base: base, Head: head})
	}
	inBody := func(fn string) func([]byte) []byte {
		return func(src []byte) []byte {
			sig := []byte("func " + fn + "(")
			i := bytes.Index(src, sig)
			if i < 0 {
				t.Fatalf("no %s", sig)
			}
			j := i + bytes.IndexByte(src[i:], '{') + 1
			return append(append(append([]byte(nil), src[:j]...), []byte(" _ = 0;")...), src[j:]...)
		}
	}

	t.Run("own_test_only", func(t *testing.T) {
		sel := edit(t, "internal/e2e/run_test.go", inBody("TestSlotCap"))
		if sel.All || !slices.Equal(sel.Tests, []string{"TestSlotCap"}) {
			t.Errorf("an edit inside TestSlotCap: %+v", sel)
		}
	})
	t.Run("binary_code_selects_binary_tests", func(t *testing.T) {
		sel := edit(t, "internal/gates/layer2.go", inBody("runLayer2DOSBoth"))
		var want []string
		for _, n := range tests {
			if binary[n] {
				want = append(want, n)
			}
		}
		if sel.All || !slices.Equal(sel.Tests, want) || len(want) < 50 {
			t.Errorf("gate code: want the %d tests that run the binary, got %+v", len(want), sel)
		}
		if slices.Contains(sel.Tests, "TestSlotCap") || slices.Contains(sel.Tests, "TestAffectedGlob") {
			t.Errorf("pure Go tests never run the binary: %v", sel.Tests)
		}
	})
	t.Run("unreached_code_selects_none", func(t *testing.T) {
		// A comment line between declarations changes no declaration.
		sel := edit(t, "internal/gates/layer2.go", func(src []byte) []byte { return append([]byte("// shifted\n"), src...) })
		if sel.All || len(sel.Tests) != 0 || len(sel.ChangedUnits) != 0 {
			t.Errorf("a line shift: %+v", sel)
		}
	})
	t.Run("go_mod_selects_every_test", func(t *testing.T) {
		sel := edit(t, "go.mod", func(src []byte) []byte { return append(append([]byte(nil), src...), "// edited\n"...) })
		if sel.All || !slices.Equal(sel.Tests, tests) {
			t.Errorf("go.mod: want all %d tests, got %+v", len(tests), sel)
		}
	})
	t.Run("embedded_file_selects_binary_tests", func(t *testing.T) {
		sel := edit(t, "docs/misra/c2025-table.json", func(src []byte) []byte { return append(append([]byte(nil), src...), ' ') })
		if sel.All || len(sel.Tests) == 0 || slices.Contains(sel.Tests, "TestSlotCap") {
			t.Errorf("an embedded MISRA table: %+v", sel)
		}
	})
	t.Run("no_base_table_selects_all", func(t *testing.T) {
		sel := m.SelectCode([]string{"internal/gates/layer2.go"}, &affected.Code{Head: base})
		if !sel.All {
			t.Errorf("no table at BASE must select the whole suite: %+v", sel)
		}
	})
	// CP 9.13b: closure_gen.go changes with nearly every commit. It is judged
	// by the walk it is written from, and refused when the two disagree.
	t.Run("generated_file", func(t *testing.T) {
		fresh := &affected.Code{Base: base, Head: base}
		if sel := m.SelectCode([]string{closure.GeneratedGo, closure.GeneratedJSON}, fresh); sel.All || len(sel.Tests) != 0 {
			t.Errorf("generated files that hold what the walk writes: %+v", sel)
		}
		if sel := m.SelectCode([]string{closure.GeneratedGo, "internal/gates/new.json"}, fresh); !sel.All || len(sel.Uncovered) != 1 {
			t.Errorf("an unknown path beside closure_gen.go must select all: %+v", sel)
		}
		if sel := m.SelectCode([]string{closure.GeneratedGo}, &affected.Code{Head: base}); !sel.All {
			t.Errorf("no table at BASE: %+v", sel)
		}
		// The tree's own files, against a walk of changed sources: what a
		// source edit without make build leaves behind.
		const file = "internal/gates/layer2.go"
		raw, err := os.ReadFile(filepath.Join(repo, file))
		if err != nil {
			t.Fatal(err)
		}
		code, err := affected.Walk(repo, closure.Options{Overlay: map[string][]byte{file: inBody("runLayer2DOSBoth")(raw)}})
		if err != nil {
			t.Fatal(err)
		}
		code.Base = base
		if !slices.Contains(code.Stale, closure.GeneratedGo) {
			t.Errorf("closure_gen.go does not hold the changed code's digests, yet stale = %v", code.Stale)
		}
		for _, changed := range [][]string{{closure.GeneratedGo}, {file}, nil} {
			if sel := m.SelectCode(changed, code); !sel.All {
				t.Errorf("a stale closure_gen.go must select all (changed %v): %+v", changed, sel)
			}
		}
		if code, err = affected.Walk(repo, closure.Options{}); err != nil || len(code.Stale) != 0 {
			t.Errorf("the committed files (run `make build`): stale %v, %v", code.Stale, err)
		}
	})
	t.Run("data_rules_still_apply", func(t *testing.T) {
		// core/t_os is embedded (table) and copied into the image (rule).
		sel := m.SelectCode([]string{"core/t_os/t_os.c"}, &affected.Code{Base: base, Head: base})
		if !sel.All {
			t.Errorf("core/t_os: %+v", sel)
		}
	})
}

// TestAffectedPinnedFixtures (CP 9.13h): the CWE claims read the expectations
// and the seeded fixtures, so a change of either runs them.
func TestAffectedPinnedFixtures(t *testing.T) {
	m, err := affected.Load("affected.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, changed := range []string{"testdata/misra25/expect.json", "testdata/negative/41_dialect_c99_as_tier0/tartarus.json"} {
		if sel := m.Select([]string{changed}); !slices.Contains(sel.Tests, "TestCWEClaimFixturesPinned") {
			t.Errorf("a change of %s does not run TestCWEClaimFixturesPinned: %v", changed, sel.Tests)
		}
	}
}
