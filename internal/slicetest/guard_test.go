package slicetest

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	selfPath  = "github.com/itsAndrewHolder/Tartarus/internal/slicetest"
	gatesPath = "github.com/itsAndrewHolder/Tartarus/internal/gates"
)

// TestSliceTestNoGates (CP 8.21i) fails if this package, its tests included,
// imports internal/gates directly or through another package: then a
// gate-code edit would re-run every test here again, which is what moving
// them out of internal/gates was for.
func TestSliceTestNoGates(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("go not found: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, gobin, "list", "-deps", "-test", "-f", "{{.ImportPath}}", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps -test: %v\n%s", err, out)
	}
	self := false
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		path, _, _ := strings.Cut(line, " ")
		if path == gatesPath {
			t.Errorf("%s imports %s (%q): move the test that needs gate code back to internal/gates", selfPath, gatesPath, line)
		}
		if path == selfPath {
			self = true
		}
	}
	if !self {
		t.Fatalf("go list -deps -test did not list %s itself:\n%s", selfPath, out)
	}
}

// TestNoSliceTestsInGates (CP 8.21i, 9.13c): every test file of internal/gates
// uses something a non-test file of that package defines, itself or through a
// helper in another test file. One that does not belongs in this package.
func TestNoSliceTestsInGates(t *testing.T) {
	paths, err := filepath.Glob("../gates/*.go")
	if err != nil || len(paths) < 100 {
		t.Fatalf("found %d files (%v)", len(paths), err)
	}
	src := map[string]*ast.File{}
	for _, p := range paths {
		if src[filepath.Base(p)], err = parser.ParseFile(token.NewFileSet(), p, nil, 0); err != nil {
			t.Fatal(err)
		}
	}
	if left := sliceFiles(src); len(left) != 0 {
		t.Errorf("internal/gates holds test files that use no gate code; move them to %s: %v", selfPath, left)
	}
	// The failing example: one file calls a gate, one calls it through a
	// helper, one only runs a compiler.
	example := map[string]*ast.File{}
	for name, body := range map[string]string{
		"gate.go": "func Run() {}", "a_test.go": "func helper() { Run() }", "b_test.go": "func TestB() { helper() }",
		"c_test.go": "func TestC() { exec.Command(\"gcc\").Run() }",
	} {
		if example[name], err = parser.ParseFile(token.NewFileSet(), name, "package gates\n"+body+"\n", 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := sliceFiles(example); !slices.Equal(got, []string{"c_test.go"}) {
		t.Errorf("failing example: got %v, want c_test.go", got)
	}
}

// sliceFiles returns the test files of one package that use no name declared
// in its other files.
func sliceFiles(src map[string]*ast.File) []string {
	declares := func(f *ast.File, into map[string]bool) {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					into[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						into[s.Name.Name] = true
					case *ast.ValueSpec:
						for _, n := range s.Names {
							into[n.Name] = true
						}
					}
				}
			}
		}
	}
	// The name after a dot is a field, a method or another package's.
	var uses func(n ast.Node, names map[string]bool) bool
	uses = func(n ast.Node, names map[string]bool) bool {
		found := false
		ast.Inspect(n, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				found = found || uses(n.X, names)
				return false
			case *ast.Ident:
				found = found || names[n.Name]
			}
			return !found
		})
		return found
	}
	hasTest := func(f *ast.File) bool {
		return slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
			fn, ok := d.(*ast.FuncDecl)
			return ok && strings.HasPrefix(fn.Name.Name, "Test")
		})
	}
	gate, left := map[string]bool{}, map[string]*ast.File{}
	for name, f := range src {
		if strings.HasSuffix(name, "_test.go") {
			left[name] = f
		} else {
			declares(f, gate)
		}
	}
	for more := true; more; {
		more = false
		for name, f := range left {
			if uses(f, gate) {
				declares(f, gate)
				delete(left, name)
				more = true
			}
		}
	}
	maps.DeleteFunc(left, func(_ string, f *ast.File) bool { return !hasTest(f) }) // helpers only
	return slices.Sorted(maps.Keys(left))
}
