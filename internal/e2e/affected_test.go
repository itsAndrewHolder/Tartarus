package e2e

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

// TestAffectedMap (CP 7.19b) checks the affected-test map: a path no glob
// covers selects the whole suite, and the map names every test of this
// package, and only those.
func TestAffectedMap(t *testing.T) {
	m, err := affected.Load("affected.json")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("unknown_path_selects_all", func(t *testing.T) {
		for _, p := range []string{"no/such/dir/file.xyz", "core/../unknown.c", "testdata/brand_new_fixture/a.c", "examples/new_example/x.c", "internal/e2e/new_test.go"} {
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
		// binary code the whole suite (not as uncovered).
		if sel := m.Select([]string{"internal/e2e/review_test.go"}); sel.All || !slices.Equal(sel.Tests, []string{"TestReviewFixtures", "TestReviewFlowE2E"}) {
			t.Errorf("review_test.go: %+v", sel)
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
		if sel := m.Select([]string{"internal/gates/cache.go"}); !sel.All || len(sel.Uncovered) != 0 {
			t.Errorf("gate code: %+v", sel)
		}
		if sel := m.Select([]string{"core/t_os/t_os.c"}); !sel.All {
			t.Errorf("t_os is embedded in the binary: %+v", sel)
		}
		if sel := m.Select([]string{"core/t_map/t_map.c"}); sel.All || !slices.Equal(sel.Tests, []string{"TestObjConstZeroCostE2E"}) {
			t.Errorf("t_map: %+v", sel)
		}
		if _, err := affected.Parse([]byte(`{"schema":"e2e-affected/1","rules":[{"paths":["**"],"all":true}]}`)); err == nil {
			t.Error("a bare ** glob must be refused: it would cover unknown paths")
		}
	})

	t.Run("every_test_named", func(t *testing.T) {
		want := e2eTestNames(t)
		got := m.Names()
		for _, n := range want {
			if !slices.Contains(got, n) {
				t.Errorf("%s is not named in affected.json", n)
			}
		}
		for _, n := range got {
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
