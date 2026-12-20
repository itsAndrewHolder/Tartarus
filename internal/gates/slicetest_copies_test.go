package gates

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// sliceTestCopies are the declarations internal/slicetest copies from this
// package (CP 8.21i): gate code its tests build with (the C standard flag,
// the float policy flags) and test helpers both packages use. The anchor
// below names the gate declarations, so renaming one breaks the build here.
var sliceTestCopies = []string{
	"cStdArgs", "fpContractOff", "i386FloatArgs",
	"copyDirForMigrateTest", "writeFixtureFile", "osHostFlags",
	"f64Repo", "skipIfHostLacksM32", "nocore_linux_test.go:init",
}

var _ = []any{cStdArgs, fpContractOff, i386FloatArgs}

// TestSliceTestCopiesMatch (CP 8.21i) fails when a declaration copied into
// internal/slicetest differs from its original here, comments aside: a gate
// edit to the C standard or float flags must reach the moved slice tests,
// and a helper fix must reach both sides.
func TestSliceTestCopiesMatch(t *testing.T) {
	here := sliceTestDecls(t, ".", "gates")
	there := sliceTestDecls(t, filepath.Join("..", "slicetest"), "slicetest")
	for _, name := range sliceTestCopies {
		a, ok := here[name]
		if !ok {
			t.Errorf("%s: not declared in internal/gates", name)
			continue
		}
		b, ok := there[name]
		if !ok {
			t.Errorf("%s: not declared in internal/slicetest", name)
			continue
		}
		if a != b {
			t.Errorf("%s differs:\ninternal/gates:\n%s\ninternal/slicetest:\n%s", name, a, b)
		}
	}
}

// sliceTestDecls prints every package-level function, constant and variable
// of the package in dir without its comments, keyed by name; init functions
// are keyed "<file>:init" because a package may have several.
func sliceTestDecls(t *testing.T, dir, pkg string) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files in %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	out := map[string]string{}
	print := func(n any) string {
		var b bytes.Buffer
		if err := printer.Fprint(&b, fset, n); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if af.Name.Name != pkg {
			continue
		}
		for _, d := range af.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil {
					continue
				}
				d.Doc = nil
				name := d.Name.Name
				if name == "init" {
					name = filepath.Base(f) + ":init"
				}
				out[name] = print(d)
			case *ast.GenDecl:
				if d.Tok != token.CONST && d.Tok != token.VAR {
					continue
				}
				for _, s := range d.Specs {
					vs := s.(*ast.ValueSpec)
					vs.Doc, vs.Comment = nil, nil
					for _, n := range vs.Names {
						out[n.Name] = strings.ToLower(d.Tok.String()) + " " + print(vs)
					}
				}
			}
		}
	}
	return out
}
