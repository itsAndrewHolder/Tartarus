package e2e

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/closure"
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
		if sel := m.Select([]string{"core/t_map/t_map.c"}); sel.All || !slices.Equal(sel.Tests, []string{"TestObjConstZeroCostE2E"}) {
			t.Errorf("t_map: %+v", sel)
		}
		if _, err := affected.Parse([]byte(`{"schema":"e2e-affected/2","rules":[{"paths":["**"],"all":true}]}`)); err == nil {
			t.Error("a bare ** glob must be refused: it would cover unknown paths")
		}
	})

	t.Run("every_test_named", func(t *testing.T) {
		want := e2eTestNames(t)
		raw, err := os.ReadFile(filepath.Join("..", "..", closure.GeneratedJSON))
		if err != nil {
			t.Fatal(err)
		}
		tab, err := closure.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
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
	t.Run("data_rules_still_apply", func(t *testing.T) {
		// core/t_os is embedded (table) and copied into the image (rule).
		sel := m.SelectCode([]string{"core/t_os/t_os.c"}, &affected.Code{Base: base, Head: base})
		if !sel.All {
			t.Errorf("core/t_os: %+v", sel)
		}
	})
}
