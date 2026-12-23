package gates

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/closure"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const closureRepo = "../.."

var (
	closureBaseOnce sync.Once
	closureBase     *closure.Table
	closureBaseErr  error
)

// baseClosure is a fresh walk of the tree as it is (once per test process).
func baseClosure(t *testing.T) *closure.Table {
	t.Helper()
	closureBaseOnce.Do(func() { closureBase, closureBaseErr = closure.Generate(closureRepo, closure.Options{}) })
	if closureBaseErr != nil {
		t.Fatal(closureBaseErr)
	}
	return closureBase
}

func overlayClosure(t *testing.T, overlay map[string][]byte) *closure.Table {
	t.Helper()
	tab, err := closure.Generate(closureRepo, closure.Options{Overlay: overlay})
	if err != nil {
		t.Fatal(err)
	}
	return tab
}

// seedMutant returns the file holding a unit's function with a panic as its
// first statement: a mutant that fails whenever the function runs.
func seedMutant(t *testing.T, tab *closure.Table, id string) (string, []byte) {
	t.Helper()
	var file string
	for _, u := range tab.Units {
		if u.ID == id {
			file = u.File
		}
	}
	src, err := os.ReadFile(filepath.Join(closureRepo, filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	_, name, _ := strings.Cut(id, ".")
	recv, fn, isMethod := strings.Cut(name, ".")
	if !isMethod {
		fn, recv = recv, ""
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != fn || fd.Body == nil || (fd.Recv != nil) != (recv != "") {
			continue
		}
		if recv != "" && !strings.Contains(recvIdents(fd), " "+recv+" ") {
			continue
		}
		at := fset.File(fd.Body.Lbrace).Offset(fd.Body.Lbrace) + 1
		out := append(append(append([]byte(nil), src[:at]...), []byte(` panic("closure mutant");`)...), src[at:]...)
		return file, out
	}
	t.Fatalf("no function body for %s in %s", id, file)
	return "", nil
}

func recvIdents(fd *ast.FuncDecl) string {
	var b bytes.Buffer
	ast.Inspect(fd.Recv, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			b.WriteString(id.Name + " ")
		}
		return true
	})
	return " " + b.String()
}

// gateUnits maps each registry gate to the unit ids it reaches.
func gateUnits(tab *closure.Table) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, name := range verifyInvocationNames {
		out[name] = tab.UnitIDs(closure.GatePrefix + name)
	}
	return out
}

func keysWith(t *testing.T, tab *closure.Table, gates ...string) map[string]string {
	t.Helper()
	orig := gateCodeDigests
	t.Cleanup(func() { gateCodeDigests = orig })
	gateCodeDigests = tab.GateDigests()
	in := CacheInput{Tree: "t", Image: "sha256:i", Compliance: contract.ComplianceC89LP64}
	out := map[string]string{}
	for _, g := range gates {
		out[g] = Key(in, g)
	}
	gateCodeDigests = orig
	return out
}

// TestGateClosureKey (CP 7.19e): a gate's key changes when, and only when,
// code or embedded data in its own closure changes.
func TestGateClosureKey(t *testing.T) {
	all := append(verifyInvocationNames[:], "verify", "verify-fast")

	t.Run("outside_edit_keeps", func(t *testing.T) {
		base := baseClosure(t)
		// A host-only package no gate reaches, a seeded mutant there, and a
		// line shift plus a comment in a file every gate reads.
		var target string
		gu := gateUnits(base)
		runner := base.UnitIDs(closure.RootRunner)
		for _, u := range base.Units {
			if !strings.HasPrefix(u.ID, "internal/audit.") || runner[u.ID] {
				continue
			}
			if _, name, _ := strings.Cut(u.ID, "."); strings.Contains(name, ":") || strings.Contains(name, "<") || strings.Contains(name, "#") {
				continue
			}
			hit := false
			for _, set := range gu {
				hit = hit || set[u.ID]
			}
			if !hit && strings.HasSuffix(u.File, ".go") && isFunc(t, base, u.ID) {
				target = u.ID
				break
			}
		}
		if target == "" {
			t.Fatal("no internal/audit function outside every gate closure")
		}
		file, mutant := seedMutant(t, base, target)
		cache, err := os.ReadFile(filepath.Join(closureRepo, "internal/gates/cache.go"))
		if err != nil {
			t.Fatal(err)
		}
		shifted := append([]byte("// a line shift and a comment (CP 7.19e test)\n\n"), cache...)
		head := overlayClosure(t, map[string][]byte{file: mutant, "internal/gates/cache.go": shifted})
		if !closure.ChangedUnits(base, head)[target] {
			t.Fatalf("the mutant in %s changed no unit", target)
		}
		before, after := keysWith(t, base, all...), keysWith(t, head, all...)
		for _, g := range all {
			if before[g] != after[g] {
				t.Errorf("%s: key changed by an edit outside its closure (%s, a line shift in cache.go)", g, target)
			}
		}
	})

	t.Run("inside_edit_misses", func(t *testing.T) {
		base := baseClosure(t)
		file, mutant := seedMutant(t, base, "internal/gates.runLayer2DOSBoth")
		head := overlayClosure(t, map[string][]byte{file: mutant})
		before, after := keysWith(t, base, all...), keysWith(t, head, all...)
		for _, g := range []string{"layer2", "verify", "verify-fast"} {
			if before[g] == after[g] {
				t.Errorf("%s: key kept after a mutant in runLayer2DOSBoth", g)
			}
		}
		for _, g := range []string{"layer1", "layer5", "core-lock"} {
			if before[g] != after[g] {
				t.Errorf("%s: key changed by a mutant outside its closure (runLayer2DOSBoth)", g)
			}
		}
	})

	t.Run("misra_table_misses", func(t *testing.T) {
		base := baseClosure(t)
		const table = "docs/misra/c2025-table.json"
		raw, err := os.ReadFile(filepath.Join(closureRepo, table))
		if err != nil {
			t.Fatal(err)
		}
		head := overlayClosure(t, map[string][]byte{table: append(append([]byte(nil), raw...), ' ')})
		before, after := keysWith(t, base, all...), keysWith(t, head, all...)
		reach := gateUnits(base)
		some := false
		for _, g := range verifyInvocationNames {
			in := reach[g]["file:"+table]
			some = some || in
			if in == (before[g] == after[g]) {
				t.Errorf("%s: reaches %s %v, key changed %v", g, table, in, before[g] != after[g])
			}
		}
		if !some || before["verify"] == after["verify"] {
			t.Errorf("no gate keys on %s (layer1 lints with it)", table)
		}
	})

	// CP 9.13e: a new rule, or another field of one, runs Layer 1 again, which
	// lints with the rules, and no other layer. The text for people and the
	// MISRA coverage table are in no invocation's key.
	t.Run("rules_reach_layer1", func(t *testing.T) {
		base := baseClosure(t)
		const rules, coverage = "internal/diag/rules.go", "docs/misra/coverage.json"
		read := func(name string) []byte {
			raw, err := os.ReadFile(filepath.Join(closureRepo, name))
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		edit := func(field string) []byte {
			raw := read(rules)
			_, body, ok := bytes.Cut(raw, []byte("var ruleRegistry = filledRules(map[string]RuleDoc{"))
			re := regexp.MustCompile(`\n\t\t` + field + `:\s+"`)
			at := re.FindIndex(body)
			if !ok || at == nil {
				t.Fatalf("no %s in ruleRegistry", field)
			}
			cut := len(raw) - len(body) + at[1]
			return append(append(append([]byte(nil), raw[:cut]...), "changed "...), raw[cut:]...)
		}
		check := func(what string, overlay map[string][]byte, rerun ...string) {
			t.Helper()
			head := overlayClosure(t, overlay)
			before, after := keysWith(t, base, all...), keysWith(t, head, all...)
			for _, g := range verifyInvocationNames {
				if changed := before[g] != after[g]; changed != slices.Contains(rerun, g) {
					t.Errorf("%s: %s: key changed %v, want %v", g, what, changed, !changed)
				}
			}
			if before["verify"] == after["verify"] {
				t.Errorf("the whole report's key does not change with %s", what)
			}
			for _, root := range []string{closure.RootRunner, closure.RootBinary} {
				was, _ := base.Root(root)
				now, _ := head.Root(root)
				if was.SHA256 == "" || was.SHA256 == now.SHA256 {
					t.Errorf("root %s does not change with %s", root, what)
				}
			}
		}
		for _, field := range []string{"Summary", "Rationale", "Hint", "Example"} {
			check("another "+field, map[string][]byte{rules: edit(field)})
		}
		for _, field := range []string{"ID", "Layer"} {
			check("another "+field, map[string][]byte{rules: edit(field)}, "layer1")
		}
		// Code in a text's place runs, so it stays in the digest.
		code := edit("Hint")
		at := bytes.Index(code, []byte(`"changed `))
		code = append(append(append([]byte(nil), code[:at]...), `func() string { return "x" }() + `...), code[at:]...)
		check("code in a rule's text", map[string][]byte{rules: code}, "layer1")
		head := []byte("var ruleRegistry = filledRules(map[string]RuleDoc{\n")
		check("a new rule", map[string][]byte{rules: bytes.Replace(read(rules), head,
			append(slices.Clone(head), "\t\"T-L1-NEW\": {ID: \"T-L1-NEW\", Layer: \"L1\"},\n"...), 1)}, "layer1")
		check(coverage, map[string][]byte{coverage: append(read(coverage), ' ')})

		// A gate that starts to read the text must say why it may.
		const file = "internal/gates/layer2.go"
		leaks := map[string]string{
			"proseOf":      "(d diag.RuleDoc) string { return d.Hint }",
			"proseAny":     "(d diag.RuleDoc) any { return d }",
			"proseVar":     "(d diag.RuleDoc) { var v any = d; _ = v }",
			"proseSet":     "(d diag.RuleDoc) { var v any; v = &d; _ = v }",
			"proseArg":     "(d diag.RuleDoc) { func(v any) {}(d) }",
			"proseWrapped": "(d struct{ In []diag.RuleDoc }) string { return fmt.Sprint(d) }",
			"proseInAny":   "(d diag.RuleDoc) []any { return []any{d} }",
			"proseField":   "(d diag.RuleDoc) { _ = struct{ V any }{V: d} }",
			"proseSame":    "(d, e *diag.RuleDoc) bool { return reflect.DeepEqual(d, e) }",
			"proseKey":     "(d *diag.RuleDoc, m map[string]any) { m[\"\"] = *d }",
			"proseAppend":  "(l []any, d diag.RuleDoc) []any { return append(l, d) }",
			"proseCopy":    "(d diag.RuleDoc) string { type c diag.RuleDoc; return c(d).Hint }",
			"proseMethod":  "(d diag.RuleDoc) any { return proseBox[diag.RuleDoc]{V: d}.leak() }",
		}
		const box = "\ntype proseBox[T any] struct{ V T }\n\nfunc (b proseBox[T]) leak() any { return b.V }\n"
		passes := box + "\nfunc proseKept(d []diag.RuleDoc) (string, []diag.RuleDoc) { e, _ := d[0], d[1:]; f := map[string]*diag.RuleDoc{\"\": &e}; for _, g := range d { e = g }; return f[\"\"].ID, append(d, e) }\n"
		reader := append(bytes.Replace(read(file), []byte("import (\n"), []byte("import (\n\t\"reflect\"\n"), 1), passes...)
		calls := "\t_ = proseKept\n"
		for name, body := range leaks {
			reader = append(reader, "\nfunc "+name+body+"\n"...)
			calls += "\t_ = " + name + "\n"
		}
		at = bytes.Index(reader, []byte("func runLayer2DOSBoth("))
		body := bytes.Index(reader[at:], []byte("{\n"))
		reader = append(append(append([]byte(nil), reader[:at+body+2]...), calls...), reader[at+body+2:]...)
		_, err := closure.Generate(closureRepo, closure.Options{Overlay: map[string][]byte{file: reader}})
		if err == nil || !strings.Contains(err.Error(), "reads prose") {
			t.Fatalf("unmarked readers of the text pass the walk: %.500v", err)
		}
		for name := range leaks {
			if !strings.Contains(err.Error(), "internal/gates."+name+",") {
				t.Errorf("%s%s passes the walk: %v", name, leaks[name], err)
			}
		}
		if strings.Contains(err.Error(), "proseKept") {
			t.Errorf("handing a rule on under its own type counts as reading the text: %v", err)
		}
		// Text cannot hide in a literal without field names.
		var values []string
		for doc, i := reflect.TypeOf(diag.RuleDoc{}), 0; i < doc.NumField(); i++ {
			switch doc.Field(i).Type.Kind() {
			case reflect.String:
				values = append(values, `""`)
			case reflect.Bool:
				values = append(values, "false")
			default:
				values = append(values, "nil")
			}
		}
		bare := bytes.Replace(read(rules), head, append(slices.Clone(head), "\t\"T-X\": {"+strings.Join(values, ", ")+"},\n"...), 1)
		if _, err := closure.Generate(closureRepo, closure.Options{Overlay: map[string][]byte{rules: bare}}); err == nil || !strings.Contains(err.Error(), "without field names") {
			t.Errorf("a rule without field names passes the walk: %.300v", err)
		}
	})

	t.Run("seeded_mutant_per_gate", func(t *testing.T) {
		base := baseClosure(t)
		reach := gateUnits(base)
		for _, g := range verifyInvocationNames {
			// The first function only this gate reaches.
			var own []string
			for id := range reach[g] {
				only := true
				for other, set := range reach {
					if other != g && set[id] {
						only = false
					}
				}
				if only && isFunc(t, base, id) {
					own = append(own, id)
				}
			}
			sort.Strings(own)
			if len(own) == 0 {
				t.Errorf("%s: no function of its own to mutate", g)
				continue
			}
			t.Logf("gate %s: mutant in %s", g, own[0])
			file, mutant := seedMutant(t, base, own[0])
			head := overlayClosure(t, map[string][]byte{file: mutant})
			before, after := keysWith(t, base, verifyInvocationNames[:]...), keysWith(t, head, verifyInvocationNames[:]...)
			for _, other := range verifyInvocationNames {
				if changed := before[other] != after[other]; changed != (other == g) {
					t.Errorf("mutant %s (gate %s): %s key changed %v", own[0], g, other, changed)
				}
			}
		}
	})
}

func isFunc(t *testing.T, tab *closure.Table, id string) bool {
	t.Helper()
	_, name, _ := strings.Cut(id, ".")
	if strings.ContainsAny(name, ":<#,") || strings.HasPrefix(id, "file:") {
		return false
	}
	for _, u := range tab.Units {
		if u.ID != id {
			continue
		}
		src, err := os.ReadFile(filepath.Join(closureRepo, filepath.FromSlash(u.File)))
		if err != nil {
			return false
		}
		recv, fn, method := strings.Cut(name, ".")
		if !method {
			return bytes.Contains(src, []byte("\nfunc "+recv+"("))
		}
		return bytes.Contains(src, []byte(") "+fn+"(")) && bytes.Contains(src, []byte(recv))
	}
	return false
}

// TestGateClosureTable (CP 7.19e): the committed table is what a fresh walk
// writes (make build regenerates it), every registry gate has a digest, and
// no gate reaches a reflect method lookup the walk cannot follow.
func TestGateClosureTable(t *testing.T) {
	t.Run("fresh", func(t *testing.T) {
		files, err := closure.Files(closureRepo, closure.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			old, err := os.ReadFile(filepath.Join(closureRepo, filepath.FromSlash(f.Path)))
			if err != nil || !bytes.Equal(old, f.Data) {
				t.Errorf("%s is stale: run `make build` (go run ./internal/gates/closuregen)", f.Path)
			}
		}
	})
	t.Run("registry", func(t *testing.T) {
		for _, g := range verifyInvocationNames {
			if gateCodeDigests[g] == "" {
				t.Errorf("gate %s has no code digest", g)
			}
		}
		if gateCodeDigests[runnerCodeRoot] == "" || len(gateCodeDigests) != len(verifyInvocationNames)+1 {
			t.Errorf("want one digest per registry gate plus the runner, got %d", len(gateCodeDigests))
		}
		if err := gateCodeUsable(); err != nil {
			t.Errorf("the compiled table is not usable from the source tree: %v", err)
		}
	})
	t.Run("no_dynamic", func(t *testing.T) {
		if d := baseClosure(t).Dynamic; len(d) > 0 {
			t.Errorf("gates reach reflect method lookups the walk cannot follow: %v", d)
		}
	})
}
