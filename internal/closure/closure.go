// Package closure computes the code closure of each gate and each E2E test
// (CP 7.19e, docs/gate-keys.md §3): a stdlib go/parser + go/types walk from
// root declarations to every top-level declaration they reach, written as a
// language-neutral table (root -> reached declarations -> text digests).
//
// The unit is the top-level declaration (function, method, type, variable
// spec, constant group), hashed by its source text without position data,
// so a line shift or an edit elsewhere in the file changes nothing. Edges
// are conservative:
//
//   - every identifier a declaration uses that names a module declaration
//     (generic instantiations by their origin);
//   - a reached type brings all its methods; a call through an interface
//     reaches the methods of every reached type (a value's dynamic type is
//     built by code that names it, or stored by a writer the next rule
//     reaches);
//   - a unit brings its package's init functions and the files its build
//     constraints leave out (whole), and a blank import brings the imported
//     package's init functions;
//   - a reached package-level variable brings every declaration that may
//     write it (assignment, &v, a method call on it, an argument to
//     delete/clear/copy, and any use of a map, slice, pointer, channel or
//     interface variable other than an index read, len/cap, a range, a
//     comparison or an argument of a listed read-only stdlib call), counted
//     only when linked into the same binary as the reading side, and never
//     another E2E test function;
//   - a variable's //go:embed files are file units hashed by content;
//   - a variable marked "//tartarus:closure prose <Field>..." (CP 9.13e) is two
//     units: its text without those fields of its struct literals, and the text
//     of those fields ("<id>#prose"). The second is in no gate invocation's
//     closure, only in the runner's, the binary's and the E2E tests'. A
//     declaration that reads such a field and that an invocation reaches needs
//     the mark "//tartarus:closure prose-reader", which says that the text only
//     goes into a diagnostic (a result with a diagnostic is never stored);
//     without it the walk fails;
//   - go.mod is in every root.
//
// Roots come from the source, never from a list kept here: the gate
// registry (internal/gates verifyInvocationCalls, keyed like
// verifyInvocationNames), declarations marked "//tartarus:closure shared"
// (runner side) and "//tartarus:closure host" (host side) that every gate's
// cached verdict passes through, "//tartarus:closure runner" (the runner's
// main), every main package's main (the binary the E2E suite runs), and
// every top-level TestXxx of the E2E package with TestMain; a test whose
// walk reaches a "//tartarus:closure binary" declaration (requireE2E) also
// depends on the binary.
//
// What the walk cannot see: a call made only through reflect, code reached
// only from outside the module, an init function whose only effect is
// outside module variables. Gate roots never reach a reflect
// Method/MethodByName/Call (Table.Dynamic lists any that do; a test fails),
// and every milestone close verifies with the gate cache off.
package closure

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/build"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/srcdigest"
)

// Schema is the table's schema string.
const Schema = "tartarus-closure/1"

// GeneratedJSON and GeneratedGo are the generated files, relative to the
// module root. They are never part of any closure.
const (
	GeneratedJSON = "internal/gates/closure_gen.json"
	GeneratedGo   = "internal/gates/closure_gen.go"
)

// E2EPackage is the module-relative directory of the E2E suite.
const E2EPackage = "internal/e2e"

const (
	gatesPkg        = "internal/gates"
	registryCalls   = "verifyInvocationCalls"
	registryNames   = "verifyInvocationNames"
	directivePrefix = "//tartarus:closure "
)

// Table is the generated, language-neutral closure table.
type Table struct {
	Schema string `json:"schema"`
	Note   string `json:"note"`
	// Files lists every file the walk read (module-relative, sorted): Go
	// sources, go.mod and embedded files. A changed path in this list is
	// judged by unit digests; any other path by the E2E data map.
	Files []string `json:"files"`
	Units []Unit   `json:"units"`
	Roots []Root   `json:"roots"`
	// Dynamic lists declarations that call a reflect method lookup; a gate
	// root reaching one would make its key unsound.
	Dynamic []string `json:"dynamic,omitempty"`
	// embedPatterns feed the source digest (closure_gen.go), not the JSON.
	embedPatterns []string
}

// Unit is one declaration or file.
type Unit struct {
	ID     string `json:"id"`
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

// Root is a gate, the binary, or an E2E test, with the units it reaches
// (indexes into Table.Units) and the digest over them.
type Root struct {
	Name     string   `json:"name"`
	SHA256   string   `json:"sha256"`
	Includes []string `json:"includes,omitempty"`
	Units    []int    `json:"units"`
}

// Root names.
const (
	RootRunner = "gate:runner"
	RootBinary = "binary"
	GatePrefix = "gate:"
	E2EPrefix  = "e2e:"
)

// Options changes what the walk reads.
type Options struct {
	// Overlay replaces file contents by module-relative slash path (tests).
	Overlay map[string][]byte
}

// Generate walks the module at root and returns its table.
func Generate(root string, opts Options) (*Table, error) {
	l, err := newLoader(root, opts)
	if err != nil {
		return nil, err
	}
	if err := l.loadAll(); err != nil {
		return nil, err
	}
	g := newGraph(l)
	if err := g.build(); err != nil {
		return nil, err
	}
	return g.table()
}

// Marshal is the table's canonical file form.
func (t *Table) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("{\n")
	field := func(name string, v any, last bool) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		fmt.Fprintf(&buf, "  %q: %s", name, raw)
		if !last {
			buf.WriteString(",")
		}
		buf.WriteString("\n")
		return nil
	}
	list := func(name string, n int, item func(i int) any, last bool) error {
		fmt.Fprintf(&buf, "  %q: [", name)
		for i := 0; i < n; i++ {
			raw, err := json.Marshal(item(i))
			if err != nil {
				return err
			}
			if i > 0 {
				buf.WriteString(",")
			}
			buf.WriteString("\n    ")
			buf.Write(raw)
		}
		if n > 0 {
			buf.WriteString("\n  ")
		}
		buf.WriteString("]")
		if !last {
			buf.WriteString(",")
		}
		buf.WriteString("\n")
		return nil
	}
	if err := field("schema", t.Schema, false); err != nil {
		return nil, err
	}
	if err := field("note", t.Note, false); err != nil {
		return nil, err
	}
	if err := list("files", len(t.Files), func(i int) any { return t.Files[i] }, false); err != nil {
		return nil, err
	}
	if err := list("units", len(t.Units), func(i int) any { return t.Units[i] }, false); err != nil {
		return nil, err
	}
	last := len(t.Dynamic) == 0
	if err := list("roots", len(t.Roots), func(i int) any { return t.Roots[i] }, last); err != nil {
		return nil, err
	}
	if !last {
		if err := field("dynamic", t.Dynamic, true); err != nil {
			return nil, err
		}
	}
	buf.WriteString("}\n")
	return buf.Bytes(), nil
}

// Parse decodes a table file.
func Parse(raw []byte) (*Table, error) {
	var t Table
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("closure table: %w", err)
	}
	if t.Schema != Schema {
		return nil, fmt.Errorf("closure table: schema %q, want %q", t.Schema, Schema)
	}
	for _, r := range t.Roots {
		for _, u := range r.Units {
			if u < 0 || u >= len(t.Units) {
				return nil, fmt.Errorf("closure table: root %s: unit index %d out of range", r.Name, u)
			}
		}
	}
	return &t, nil
}

// Root returns the named root.
func (t *Table) Root(name string) (Root, bool) {
	i := sort.Search(len(t.Roots), func(i int) bool { return t.Roots[i].Name >= name })
	if i < len(t.Roots) && t.Roots[i].Name == name {
		return t.Roots[i], true
	}
	return Root{}, false
}

// UnitIDs returns the ids a root reaches, its includes' included.
func (t *Table) UnitIDs(name string) map[string]bool {
	out := map[string]bool{}
	var add func(string)
	seen := map[string]bool{}
	add = func(n string) {
		if seen[n] {
			return
		}
		seen[n] = true
		r, ok := t.Root(n)
		if !ok {
			return
		}
		for _, u := range r.Units {
			out[t.Units[u].ID] = true
		}
		for _, inc := range r.Includes {
			add(inc)
		}
	}
	add(name)
	return out
}

// GateDigests maps each gate root (without the "gate:" prefix) to its digest.
func (t *Table) GateDigests() map[string]string {
	out := map[string]string{}
	for _, r := range t.Roots {
		if name, ok := strings.CutPrefix(r.Name, GatePrefix); ok {
			out[name] = r.SHA256
		}
	}
	return out
}

// ---------------------------------------------------------------- loading

type pkg struct {
	rel, path, dir string
	main, test     bool
	files          []*ast.File
	names          []string // module-relative slash paths, parallel to files
	ignored        []string // constrained-out non-test .go files
	imports        []string // module-relative imports
	types          *types.Package
	info           *types.Info
}

type loader struct {
	root, modPath, goVersion string
	opts                     Options
	fset                     *token.FileSet
	ctx                      build.Context
	pkgs                     map[string]*pkg // by import path
	order                    []*pkg
	std                      types.Importer
	checking                 map[string]bool
	files                    map[string]bool // every file read
}

func newLoader(root string, opts Options) (*loader, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	l := &loader{root: abs, opts: opts, fset: token.NewFileSet(), pkgs: map[string]*pkg{}, checking: map[string]bool{}, files: map[string]bool{}}
	mod, err := l.read("go.mod")
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(mod), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == "module" {
			l.modPath = f[1]
		}
		if len(f) == 2 && f[0] == "go" {
			l.goVersion = "go" + f[1]
		}
	}
	if l.modPath == "" {
		return nil, fmt.Errorf("closure: no module line in %s", filepath.Join(abs, "go.mod"))
	}
	l.ctx = build.Default
	// The runner is always linux/amd64 and the host builds here on Linux;
	// files other targets would build are hashed whole (pkg.ignored).
	l.ctx.GOOS, l.ctx.GOARCH, l.ctx.CgoEnabled = "linux", "amd64", false
	l.ctx.OpenFile = func(p string) (io.ReadCloser, error) {
		raw, err := l.readAbs(p)
		if err != nil {
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(raw)), nil
	}
	l.std = importer.ForCompiler(l.fset, "gc", nil)
	return l, nil
}

func (l *loader) relOf(abs string) string {
	rel, err := filepath.Rel(l.root, abs)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}

func (l *loader) readAbs(p string) ([]byte, error) {
	if raw, ok := l.opts.Overlay[l.relOf(p)]; ok {
		return raw, nil
	}
	return os.ReadFile(p)
}

func (l *loader) read(rel string) ([]byte, error) {
	l.files[rel] = true
	return l.readAbs(filepath.Join(l.root, filepath.FromSlash(rel)))
}

func (l *loader) loadAll() error {
	var dirs []string
	err := filepath.WalkDir(l.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if srcdigest.SkipDir(l.root, p, d) {
				return filepath.SkipDir
			}
			dirs = append(dirs, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		bp, err := l.ctx.ImportDir(dir, 0)
		if err != nil {
			if _, ok := err.(*build.NoGoError); ok {
				continue
			}
			return fmt.Errorf("closure: %s: %w", l.relOf(dir), err)
		}
		rel := l.relOf(dir)
		test := rel == E2EPackage
		files := append([]string(nil), bp.GoFiles...)
		if test {
			files = append(files, bp.TestGoFiles...)
		}
		if len(files) == 0 {
			continue
		}
		p := &pkg{rel: rel, path: l.modPath + "/" + rel, dir: dir, main: bp.Name == "main", test: test}
		if rel == "." {
			p.path = l.modPath
		}
		for _, f := range bp.IgnoredGoFiles {
			if !strings.HasSuffix(f, "_test.go") {
				p.ignored = append(p.ignored, path.Join(rel, f))
			}
		}
		if rel == path.Dir(GeneratedGo) && !slices.Contains(files, path.Base(GeneratedGo)) {
			files = append(files, path.Base(GeneratedGo))
		}
		for _, f := range files {
			name := path.Join(rel, f)
			var src []byte
			var err error
			if name == GeneratedGo {
				// Type-checked as a fixed stub (gates code uses its names),
				// never hashed or listed, so a stale or missing file never
				// breaks the walk that regenerates it.
				src = []byte(generatedStub)
			} else {
				src, err = l.read(name)
			}
			if err != nil {
				return err
			}
			af, err := parser.ParseFile(l.fset, filepath.Join(dir, f), src, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("closure: %w", err)
			}
			p.files = append(p.files, af)
			p.names = append(p.names, name)
		}
		l.pkgs[p.path] = p
	}
	paths := make([]string, 0, len(l.pkgs))
	for k := range l.pkgs {
		paths = append(paths, k)
	}
	sort.Strings(paths)
	for _, k := range paths {
		if _, err := l.check(k); err != nil {
			return err
		}
		l.order = append(l.order, l.pkgs[k])
	}
	return nil
}

func (l *loader) inModule(path string) bool {
	return path == l.modPath || strings.HasPrefix(path, l.modPath+"/")
}

func (l *loader) Import(path string) (*types.Package, error) {
	if !l.inModule(path) {
		return l.std.Import(path)
	}
	return l.check(path)
}

func (l *loader) check(path string) (*types.Package, error) {
	p, ok := l.pkgs[path]
	if !ok {
		return nil, fmt.Errorf("closure: module package %s not found (testdata, a build constraint or a nested module?)", path)
	}
	if p.types != nil {
		return p.types, nil
	}
	if l.checking[path] {
		return nil, fmt.Errorf("closure: import cycle through %s", path)
	}
	l.checking[path] = true
	defer delete(l.checking, path)
	info := &types.Info{
		Uses:       map[*ast.Ident]types.Object{},
		Defs:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Types:      map[ast.Expr]types.TypeAndValue{},
	}
	var errs []string
	conf := types.Config{
		Importer:  l,
		GoVersion: l.goVersion,
		Sizes:     types.SizesFor("gc", "amd64"),
		Error: func(err error) {
			if len(errs) < 10 {
				errs = append(errs, err.Error())
			}
		},
	}
	tp, _ := conf.Check(path, l.fset, p.files, info)
	if len(errs) > 0 {
		return nil, fmt.Errorf("closure: type-check %s: %s", p.rel, strings.Join(errs, "; "))
	}
	p.types, p.info = tp, info
	seen := map[string]bool{}
	for _, f := range p.files {
		for _, im := range f.Imports {
			ip, _ := strconv.Unquote(im.Path.Value)
			if l.inModule(ip) && !seen[ip] {
				seen[ip] = true
				p.imports = append(p.imports, ip)
			}
		}
	}
	sort.Strings(p.imports)
	return tp, nil
}

// ---------------------------------------------------------------- graph

type node struct {
	id, file, digest string
	edges            map[int]bool
	pkg              *pkg
	decl             ast.Node // nil for file units
	writers          []int    // declarations that may write this variable
	directives       []string // //tartarus:closure <word>
	alwaysIn         bool     // an init function
	dynamic          bool     // calls a reflect method lookup
	prose            bool     // the prose of a "prose" variable
	readsProse       bool     // reads a prose field
	objs             []types.Object
}

type graph struct {
	l         *loader
	nodes     []*node
	byID      map[string]int
	byObj     map[types.Object]int
	anchor    map[string]int // package path -> anchor node
	typeMeth  map[types.Object][]int
	writers   map[*types.Var][]int
	fileNode  map[string]int
	goMod     int
	registry  map[string]int // gate name -> entry node
	shared    []int          // runner-side shared roots
	host      []int          // host-side shared roots
	runner    []int
	binary    []int
	binMarker map[int]bool
	tests     map[string]int
	testMain  []int // TestMain runs around every E2E test
	// embedPatterns are the module's //go:embed patterns, module-relative.
	embedPatterns []string
	// otherTest marks every E2E test function: one test's writes reach
	// another only when both run, so a test is never another's writer.
	otherTest map[int]bool
	// proseFields are the fields the "prose" directives name, proseTypes the
	// structs that have them.
	proseFields map[types.Object]bool
	proseTypes  map[types.Object]bool
	prose       map[types.Type]bool // holdsProse's answers
}

func newGraph(l *loader) *graph {
	return &graph{l: l, byID: map[string]int{}, byObj: map[types.Object]int{}, anchor: map[string]int{},
		typeMeth: map[types.Object][]int{}, writers: map[*types.Var][]int{},
		fileNode: map[string]int{}, registry: map[string]int{}, binMarker: map[int]bool{}, tests: map[string]int{},
		proseFields: map[types.Object]bool{}, proseTypes: map[types.Object]bool{}, prose: map[types.Type]bool{}}
}

func (g *graph) add(n *node) int {
	if i, ok := g.byID[n.id]; ok {
		// Two declarations with one id (an init per file is numbered, so
		// this is a constrained-out duplicate): keep both texts.
		g.nodes[i].digest = digestOf(g.nodes[i].digest, n.digest)
		return i
	}
	n.edges = map[int]bool{}
	g.nodes = append(g.nodes, n)
	g.byID[n.id] = len(g.nodes) - 1
	return len(g.nodes) - 1
}

func digestOf(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s\n", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (g *graph) file(rel string) (int, error) {
	if i, ok := g.fileNode[rel]; ok {
		return i, nil
	}
	raw, err := g.l.read(rel)
	if err != nil {
		return 0, fmt.Errorf("closure: %w", err)
	}
	sum := sha256.Sum256(raw)
	i := g.add(&node{id: "file:" + rel, file: rel, digest: hex.EncodeToString(sum[:])})
	g.fileNode[rel] = i
	return i, nil
}

func (g *graph) text(n ast.Node) string {
	tf := g.l.fset.File(n.Pos())
	src := g.srcOf(tf.Name())
	return string(src[tf.Offset(n.Pos()):tf.Offset(n.End())])
}

func (g *graph) srcOf(abs string) []byte {
	raw, _ := g.l.readAbs(abs)
	return raw
}

func directives(groups ...*ast.CommentGroup) (out []string, embeds []string) {
	for _, cg := range groups {
		if cg == nil {
			continue
		}
		for _, c := range cg.List {
			if w, ok := strings.CutPrefix(c.Text, directivePrefix); ok {
				out = append(out, strings.TrimSpace(w))
			}
			if pats, ok := strings.CutPrefix(c.Text, "//go:embed "); ok {
				embeds = append(embeds, splitEmbed(pats)...)
			}
		}
	}
	return out, embeds
}

func splitEmbed(s string) []string {
	var out []string
	s = strings.TrimSpace(s)
	for s != "" {
		if s[0] == '"' || s[0] == '`' {
			q, err := strconv.QuotedPrefix(s)
			if err != nil {
				out = append(out, s)
				return out
			}
			v, _ := strconv.Unquote(q)
			out = append(out, v)
			s = strings.TrimSpace(s[len(q):])
			continue
		}
		f, rest, _ := strings.Cut(s, " ")
		out = append(out, f)
		s = strings.TrimSpace(rest)
	}
	return out
}

// embedFiles resolves a package's //go:embed patterns (srcdigest.Expand)
// and records them for the source digest.
func (g *graph) embedFiles(p *pkg, patterns []string) ([]string, error) {
	var rel []string
	for _, pat := range patterns {
		all := strings.HasPrefix(pat, "all:")
		r := path.Join(p.rel, strings.TrimPrefix(pat, "all:"))
		if all {
			r = "all:" + r
		}
		rel = append(rel, r)
	}
	files, err := srcdigest.Expand(g.l.root, rel)
	if err != nil {
		return nil, fmt.Errorf("closure: %s: %w", p.rel, err)
	}
	g.embedPatterns = append(g.embedPatterns, rel...)
	return files, nil
}

func recvName(fd *ast.FuncDecl) string {
	t := fd.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.ParenExpr:
			t = x.X
		case *ast.Ident:
			return x.Name
		default:
			return "?"
		}
	}
}

func (g *graph) build() error {
	var err error
	if g.goMod, err = g.file("go.mod"); err != nil {
		return err
	}
	// Pass 1: units.
	for _, p := range g.l.order {
		a := g.add(&node{id: p.rel + ".<package>", file: p.rel, digest: digestOf(p.path), pkg: p})
		g.anchor[p.path] = a
		for _, ig := range p.ignored {
			fi, err := g.file(ig)
			if err != nil {
				return err
			}
			g.nodes[a].edges[fi] = true
		}
		for fi, f := range p.files {
			name := p.names[fi]
			if name == GeneratedGo {
				continue
			}
			base := path.Base(name)
			inits, blanks := 0, 0
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					id := p.rel + "." + d.Name.Name
					if d.Recv != nil {
						id = p.rel + "." + recvName(d) + "." + d.Name.Name
					} else if d.Name.Name == "init" {
						inits++
						id = fmt.Sprintf("%s.init#%s:%d", p.rel, base, inits)
					}
					dirs, _ := directives(d.Doc)
					n := &node{id: id, file: name, digest: digestOf("func", g.text(d)), pkg: p, decl: d, directives: dirs}
					n.alwaysIn = d.Recv == nil && d.Name.Name == "init"
					if obj := p.info.Defs[d.Name]; obj != nil {
						n.objs = append(n.objs, obj)
					}
					i := g.add(n)
					g.bind(i)
				case *ast.GenDecl:
					switch d.Tok {
					case token.CONST:
						var names []string
						var objs []types.Object
						for _, s := range d.Specs {
							for _, nm := range s.(*ast.ValueSpec).Names {
								names = append(names, nm.Name)
								if obj := p.info.Defs[nm]; obj != nil {
									objs = append(objs, obj)
								}
							}
						}
						if len(names) == 0 {
							continue
						}
						dirs, _ := directives(d.Doc)
						i := g.add(&node{id: p.rel + ".const:" + names[0], file: name, digest: digestOf("const", g.text(d)), pkg: p, decl: d, objs: objs, directives: dirs})
						g.bind(i)
					case token.TYPE:
						for _, s := range d.Specs {
							ts := s.(*ast.TypeSpec)
							doc := ts.Doc
							if !d.Lparen.IsValid() {
								doc = d.Doc
							}
							dirs, _ := directives(doc)
							n := &node{id: p.rel + "." + ts.Name.Name, file: name, digest: digestOf("type", g.text(ts)), pkg: p, decl: ts, directives: dirs}
							if obj := p.info.Defs[ts.Name]; obj != nil {
								n.objs = append(n.objs, obj)
							}
							g.bind(g.add(n))
						}
					case token.VAR:
						for _, s := range d.Specs {
							vs := s.(*ast.ValueSpec)
							docs := []*ast.CommentGroup{vs.Doc}
							if !d.Lparen.IsValid() {
								docs = append(docs, d.Doc)
							}
							dirs, embeds := directives(docs...)
							var names []string
							var objs []types.Object
							blank := true
							for _, nm := range vs.Names {
								names = append(names, nm.Name)
								if nm.Name != "_" {
									blank = false
								}
								if obj := p.info.Defs[nm]; obj != nil {
									objs = append(objs, obj)
								}
							}
							id := p.rel + "." + strings.Join(names, ",")
							if blank {
								blanks++
								id = fmt.Sprintf("%s._#%s:%d", p.rel, base, blanks)
							}
							n := &node{id: id, file: name, digest: digestOf("var", g.text(vs)), pkg: p, decl: vs, objs: objs, directives: dirs}
							text, prose, err := g.splitProse(p, vs, dirs)
							if err != nil {
								return fmt.Errorf("closure: %s: %w", id, err)
							}
							if prose != "" {
								n.digest = digestOf("var", text)
							}
							i := g.add(n)
							g.bind(i)
							if prose != "" {
								pi := g.add(&node{id: id + "#prose", file: name, digest: digestOf("prose", prose), prose: true})
								g.nodes[i].edges[pi] = true
							}
							if len(embeds) > 0 {
								files, err := g.embedFiles(p, embeds)
								if err != nil {
									return err
								}
								for _, ef := range files {
									fi, err := g.file(ef)
									if err != nil {
										return err
									}
									g.nodes[i].edges[fi] = true
								}
							}
						}
					}
				}
			}
		}
	}
	// Pass 2: edges.
	for i, n := range g.nodes {
		if n.decl == nil {
			continue
		}
		g.edges(i)
		a := g.anchor[n.pkg.path]
		n.edges[a] = true
		if n.alwaysIn {
			g.nodes[a].edges[i] = true
		}
		for _, w := range n.directives {
			switch w {
			case "shared":
				g.shared = append(g.shared, i)
			case "host":
				g.host = append(g.host, i)
			case "runner":
				g.runner = append(g.runner, i)
			case "binary":
				g.binMarker[i] = true
			case "prose-reader":
			default:
				if strings.HasPrefix(w, proseWord) {
					break // splitProse read it
				}
				return fmt.Errorf("closure: %s: unknown directive %q", n.id, directivePrefix+w)
			}
		}
		if fd, ok := n.decl.(*ast.FuncDecl); ok && fd.Recv == nil && n.pkg.main && !n.pkg.test && fd.Name.Name == "main" {
			g.binary = append(g.binary, i)
		}
		if fd, ok := n.decl.(*ast.FuncDecl); ok && n.pkg.rel == E2EPackage && isTestFunc(fd) {
			g.tests[fd.Name.Name] = i
		}
		if fd, ok := n.decl.(*ast.FuncDecl); ok && n.pkg.rel == E2EPackage && fd.Recv == nil && fd.Name.Name == "TestMain" {
			g.testMain = append(g.testMain, i)
		}
	}
	// A reached type brings its methods; an interface call every method of
	// its name; a reached variable every declaration that may write it.
	// A blank import runs the imported package's init functions.
	for _, p := range g.l.order {
		for _, f := range p.files {
			for _, im := range f.Imports {
				ip, _ := strconv.Unquote(im.Path.Value)
				if im.Name != nil && im.Name.Name == "_" && g.l.inModule(ip) {
					g.nodes[g.anchor[p.path]].edges[g.anchor[ip]] = true
				}
			}
		}
	}
	for obj, ms := range g.typeMeth {
		if ti, ok := g.byObj[obj]; ok {
			for _, m := range ms {
				g.nodes[ti].edges[m] = true
			}
		}
	}
	for v, ws := range g.writers {
		if vi, ok := g.byObj[v]; ok {
			for _, w := range ws {
				if w != vi {
					g.nodes[vi].writers = append(g.nodes[vi].writers, w)
				}
			}
		}
	}
	if len(g.runner) != 1 {
		return fmt.Errorf("closure: want one %srunner declaration, found %d", directivePrefix, len(g.runner))
	}
	if len(g.shared) == 0 || len(g.host) == 0 {
		return fmt.Errorf("closure: want %sshared (runner side) and %shost declarations", directivePrefix, directivePrefix)
	}
	if len(g.binMarker) == 0 {
		return fmt.Errorf("closure: no %sbinary declaration", directivePrefix)
	}
	return g.readRegistry()
}

func isTestFunc(fd *ast.FuncDecl) bool {
	if fd.Recv != nil || !strings.HasPrefix(fd.Name.Name, "Test") || fd.Name.Name == "TestMain" {
		return false
	}
	p := fd.Type.Params.List
	if len(p) != 1 {
		return false
	}
	star, ok := p[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

func (g *graph) bind(i int) {
	n := g.nodes[i]
	for _, obj := range n.objs {
		g.byObj[obj] = i
	}
	if fd, ok := n.decl.(*ast.FuncDecl); ok && fd.Recv != nil {
		if obj := n.pkg.info.Defs[fd.Name]; obj != nil {
			recv := obj.(*types.Func).Type().(*types.Signature).Recv().Type()
			if ptr, ok := recv.(*types.Pointer); ok {
				recv = ptr.Elem()
			}
			if named, ok := recv.(*types.Named); ok {
				o := named.Origin().Obj()
				g.typeMeth[o] = append(g.typeMeth[o], i)
			}
		}
	}
}

func origin(obj types.Object) types.Object {
	switch o := obj.(type) {
	case *types.Func:
		return o.Origin()
	case *types.Var:
		return o.Origin()
	}
	return obj
}

func isRef(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Map, *types.Slice, *types.Pointer, *types.Chan, *types.Interface:
		return true
	}
	return false
}

// pkgVar is the module package-level variable an identifier names, or nil.
func (g *graph) pkgVar(p *pkg, id *ast.Ident) *types.Var {
	v, ok := p.info.Uses[id].(*types.Var)
	if !ok || v.IsField() || v.Pkg() == nil || !g.l.inModule(v.Pkg().Path()) || v.Parent() != v.Pkg().Scope() {
		return nil
	}
	return v
}

// rootIdent is the identifier an lvalue-like expression starts from.
func rootIdent(p *pkg, e ast.Expr) *ast.Ident {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return x
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if _, isPkg := p.info.Uses[id].(*types.PkgName); isPkg {
					return x.Sel
				}
			}
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			return nil
		}
	}
}

// readOnlyStd are stdlib functions that only read a slice or map argument;
// a reference-typed variable passed to any other function counts as written.
var readOnlyStd = map[string]bool{
	"fmt.Sprintf": true, "fmt.Sprint": true, "fmt.Sprintln": true, "fmt.Printf": true, "fmt.Print": true,
	"fmt.Println": true, "fmt.Fprintf": true, "fmt.Fprint": true, "fmt.Fprintln": true, "fmt.Errorf": true,
	"strings.Join": true, "slices.Contains": true, "slices.ContainsFunc": true, "slices.Index": true,
	"slices.IndexFunc": true, "slices.Equal": true, "slices.Clone": true, "slices.Values": true, "slices.All": true,
	"maps.Clone": true, "maps.Keys": true, "maps.Values": true, "maps.All": true, "maps.Equal": true,
	"bytes.Equal": true, "bytes.Contains": true, "bytes.HasPrefix": true, "bytes.Index": true,
	"encoding/json.Marshal": true, "encoding/json.MarshalIndent": true, "encoding/hex.EncodeToString": true,
	"crypto/sha256.Sum256": true, "os.WriteFile": true, "errors.Is": true,
}

func (g *graph) edges(i int) {
	n := g.nodes[i]
	p := n.pkg
	writes := map[*ast.Ident]bool{}
	reads := map[*ast.Ident]bool{} // reference variables used in read-only positions
	markWrite := func(e ast.Expr) {
		if id := rootIdent(p, e); id != nil {
			writes[id] = true
		}
	}
	directRef := func(e ast.Expr) *ast.Ident {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return x
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if _, isPkg := p.info.Uses[id].(*types.PkgName); isPkg {
					return x.Sel
				}
			}
		}
		return nil
	}
	markRead := func(e ast.Expr) {
		if id := directRef(e); id != nil {
			reads[id] = true
		}
	}
	ast.Inspect(n.decl, func(x ast.Node) bool {
		switch x := x.(type) {
		case *ast.AssignStmt:
			if x.Tok != token.DEFINE {
				for _, l := range x.Lhs {
					markWrite(l)
				}
			}
		case *ast.IncDecStmt:
			markWrite(x.X)
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				if x.Key != nil {
					markWrite(x.Key)
				}
				if x.Value != nil {
					markWrite(x.Value)
				}
			}
			markRead(x.X)
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				markWrite(x.X)
			}
		case *ast.IndexExpr:
			markRead(x.X)
		case *ast.BinaryExpr:
			markRead(x.X)
			markRead(x.Y)
		case *ast.SelectorExpr:
			if s := p.info.Selections[x]; s != nil && s.Kind() == types.FieldVal {
				markRead(x.X)
				if v, ok := s.Obj().(*types.Var); ok && g.proseFields[v.Origin()] {
					n.readsProse = true
				}
			}
		case *ast.CallExpr:
			fun := ast.Unparen(x.Fun)
			var callee types.Object
			switch f := fun.(type) {
			case *ast.Ident:
				callee = p.info.Uses[f]
			case *ast.SelectorExpr:
				callee = p.info.Uses[f.Sel]
				if s := p.info.Selections[f]; s != nil && s.Kind() == types.MethodVal {
					markWrite(f.X)
				}
			}
			if b, ok := callee.(*types.Builtin); ok {
				switch b.Name() {
				case "delete", "clear", "copy":
					if len(x.Args) > 0 {
						markWrite(x.Args[0])
					}
					if b.Name() == "copy" && len(x.Args) > 1 {
						markRead(x.Args[1])
					}
				case "len", "cap", "print", "println":
					for _, a := range x.Args {
						markRead(a)
					}
				case "append":
					for _, a := range x.Args[1:] {
						markRead(a)
					}
				}
			}
			if fn, ok := callee.(*types.Func); ok && fn.Pkg() != nil && readOnlyStd[fn.Pkg().Path()+"."+fn.Name()] {
				for _, a := range x.Args {
					markRead(a)
				}
			}
		case *ast.Ident:
			if obj := p.info.Uses[x]; obj != nil {
				g.use(i, p, x, obj)
			}
		}
		return true
	})
	if len(g.proseTypes) > 0 && !n.readsProse {
		n.readsProse = g.leaksProse(p, n.decl)
	}
	// Writes, and every other use of a reference-typed variable (an alias,
	// an argument a callee may change).
	seen := map[*types.Var]bool{}
	ast.Inspect(n.decl, func(x ast.Node) bool {
		id, ok := x.(*ast.Ident)
		if !ok {
			return true
		}
		v := g.pkgVar(p, id)
		if v == nil || seen[v] {
			return true
		}
		if writes[id] || (isRef(v.Type()) && !reads[id]) {
			seen[v] = true
			g.writers[v] = append(g.writers[v], i)
		}
		return true
	})
}

const proseWord = "prose "

// splitProse splits a variable marked "prose <Field>..." into its text without
// those fields and the text of the fields; prose is "" without the mark. Every
// literal of the struct must be keyed, so that no text can hide by position.
func (g *graph) splitProse(p *pkg, vs *ast.ValueSpec, dirs []string) (text, prose string, err error) {
	var fields []string
	for _, w := range dirs {
		if rest, ok := strings.CutPrefix(w, proseWord); ok {
			fields = append(fields, strings.Fields(rest)...)
		}
	}
	if len(fields) == 0 {
		return "", "", nil
	}
	type span struct{ from, to token.Pos }
	var cuts []span
	found := map[string]bool{}
	for _, v := range vs.Values {
		ast.Inspect(v, func(x ast.Node) bool {
			cl, ok := x.(*ast.CompositeLit)
			if !ok || err != nil {
				return err == nil
			}
			t := p.info.Types[cl].Type
			if ptr, ok := t.Underlying().(*types.Pointer); ok {
				t = ptr.Elem()
			}
			st, ok := t.Underlying().(*types.Struct)
			if !ok {
				return true
			}
			named, _ := types.Unalias(t).(*types.Named)
			has := map[string]*types.Var{}
			for i := range st.NumFields() {
				if f := st.Field(i); slices.Contains(fields, f.Name()) {
					has[f.Name()] = f
				}
			}
			if len(has) != len(fields) {
				return true
			}
			if named != nil {
				g.proseTypes[named.Origin().Obj()] = true
			}
			for name, f := range has {
				found[name] = true
				g.proseFields[f.Origin()] = true
			}
			for _, e := range cl.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					err = fmt.Errorf("a %s literal without field names", t)
					return false
				}
				// Only a constant is text for people. Anything else runs code and
				// stays in the digest, with what it refers to.
				if k, ok := kv.Key.(*ast.Ident); ok && has[k.Name] != nil && p.info.Types[kv.Value].Value != nil {
					cuts = append(cuts, span{kv.Pos(), kv.End()})
				}
			}
			return true
		})
	}
	if err != nil {
		return "", "", err
	}
	if len(found) != len(fields) || len(cuts) == 0 {
		return "", "", fmt.Errorf("no struct literal here has the fields %v", fields)
	}
	sort.Slice(cuts, func(i, j int) bool { return cuts[i].from < cuts[j].from })
	tf := g.l.fset.File(vs.Pos())
	src := string(g.srcOf(tf.Name()))
	var rest, cut strings.Builder
	at := tf.Offset(vs.Pos())
	for _, c := range cuts {
		from, to := tf.Offset(c.from), tf.Offset(c.to)
		if from < at {
			return "", "", fmt.Errorf("a literal inside a prose field")
		}
		rest.WriteString(src[at:from])
		cut.WriteString(src[from:to] + "\n")
		at = to
	}
	rest.WriteString(src[at:tf.Offset(vs.End())])
	return rest.String(), cut.String(), nil
}

// holdsProse reports whether a value of type t can hold a struct with prose
// fields: the struct, or a pointer, list, map, channel or struct with one in it.
func (g *graph) holdsProse(t types.Type) bool {
	if t == nil {
		return false
	}
	if v, ok := g.prose[t]; ok {
		return v
	}
	seen := map[types.Type]bool{}
	var walk func(t types.Type) bool
	walk = func(t types.Type) bool {
		if seen[t] {
			return false
		}
		seen[t] = true
		if n, ok := types.Unalias(t).(*types.Named); ok && g.proseTypes[n.Origin().Obj()] {
			return true
		}
		switch u := t.Underlying().(type) {
		case *types.Pointer:
			return walk(u.Elem())
		case *types.Slice:
			return walk(u.Elem())
		case *types.Array:
			return walk(u.Elem())
		case *types.Chan:
			return walk(u.Elem())
		case *types.Map:
			return walk(u.Key()) || walk(u.Elem())
		case *types.Struct:
			for f := range u.Fields() {
				if walk(f.Type()) {
					return true
				}
			}
		}
		return false
	}
	g.prose[t] = walk(t)
	return g.prose[t]
}

// leaksProse reports whether decl does anything with a value that holds prose
// besides selecting a field of it, looking it up, and handing it on under its
// own type inside the module. A conversion to an interface (a printer, an
// encoder, reflection), a comparison and a call into another module read every
// field, and so may whatever this function does not know.
func (g *graph) leaksProse(p *pkg, decl ast.Node) bool {
	var stack []ast.Node
	leak := false
	keeps := func(t types.Type) bool { return t != nil && !types.IsInterface(t) }
	typeOf := func(e ast.Expr) types.Type {
		if id, ok := e.(*ast.Ident); ok {
			if obj := p.info.ObjectOf(id); obj != nil {
				return obj.Type()
			}
		}
		return p.info.Types[e].Type
	}
	generic := func(t types.Type) bool {
		if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
			t = ptr.Elem()
		}
		n, ok := types.Unalias(t).(*types.Named)
		return ok && n.TypeArgs() != nil
	}
	blank := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && id.Name == "_"
	}
	// fine reports whether parent, e's innermost ancestor that is not a
	// parenthesis, only hands e on.
	fine := func(e ast.Expr, parent ast.Node, outer []ast.Node) bool {
		into := func(lhs, rhs []ast.Expr) bool {
			for i, r := range rhs {
				if len(lhs) == len(rhs) && ast.Unparen(r) == e {
					return blank(lhs[i]) || keeps(typeOf(lhs[i]))
				}
			}
			return !slices.ContainsFunc(lhs, func(l ast.Expr) bool { return !blank(l) && !keeps(typeOf(l)) })
		}
		switch x := parent.(type) {
		case *ast.SelectorExpr:
			// A generic type's method sees the struct as a type parameter.
			s := p.info.Selections[x]
			if s == nil || s.Kind() == types.FieldVal {
				return true
			}
			sig, ok := s.Obj().Type().(*types.Signature)
			return ok && sig.RecvTypeParams() == nil && !generic(s.Recv())
		case *ast.StarExpr, *ast.RangeStmt, *ast.ExprStmt:
			return true
		case *ast.UnaryExpr:
			return x.Op == token.AND || x.Op == token.ARROW
		case *ast.IndexExpr:
			return ast.Unparen(x.X) == e
		case *ast.SliceExpr:
			return ast.Unparen(x.X) == e
		case *ast.AssignStmt:
			return into(x.Lhs, x.Rhs)
		case *ast.ValueSpec:
			lhs := make([]ast.Expr, len(x.Names))
			for i, id := range x.Names {
				lhs[i] = id
			}
			return into(lhs, x.Values)
		case *ast.ReturnStmt:
			for i := len(outer) - 1; i >= 0; i-- {
				var ft *ast.FuncType
				switch f := outer[i].(type) {
				case *ast.FuncLit:
					ft = f.Type
				case *ast.FuncDecl:
					ft = f.Type
				default:
					continue
				}
				return ft.Results == nil || !slices.ContainsFunc(ft.Results.List, func(f *ast.Field) bool { return !keeps(p.info.Types[f.Type].Type) })
			}
			return false
		case *ast.KeyValueExpr, *ast.CompositeLit:
			lit, ok := parent.(*ast.CompositeLit)
			if !ok {
				lit, ok = outer[len(outer)-1].(*ast.CompositeLit)
			}
			if !ok {
				return false
			}
			t := p.info.Types[lit].Type
			if ptr, ok := t.Underlying().(*types.Pointer); ok {
				t = ptr.Elem()
			}
			switch u := t.Underlying().(type) {
			case *types.Slice:
				return keeps(u.Elem())
			case *types.Array:
				return keeps(u.Elem())
			case *types.Map:
				return keeps(u.Key()) && keeps(u.Elem())
			case *types.Struct:
				kv, ok := parent.(*ast.KeyValueExpr)
				if !ok {
					return false
				}
				id, ok := kv.Key.(*ast.Ident)
				return ok && keeps(typeOf(id))
			}
			return false
		case *ast.CallExpr:
			if tv := p.info.Types[x.Fun]; tv.IsType() {
				return false // the new type's fields have no mark
			} else if tv.IsBuiltin() {
				id, ok := ast.Unparen(x.Fun).(*ast.Ident)
				if !ok {
					return false
				}
				switch id.Name {
				case "len", "cap", "clear":
					return true
				case "append", "copy": // converts to the list's type
					return g.holdsProse(p.info.Types[x.Args[0]].Type)
				case "delete":
					return ast.Unparen(x.Args[0]) == e
				}
				return false
			}
			var callee types.Object
			switch f := ast.Unparen(x.Fun).(type) {
			case *ast.Ident:
				callee = p.info.Uses[f]
			case *ast.SelectorExpr:
				callee = p.info.Uses[f.Sel]
			}
			fn, ok := callee.(*types.Func)
			if !ok || fn.Pkg() == nil || !g.l.inModule(fn.Pkg().Path()) {
				return false
			}
			sig := fn.Type().(*types.Signature)
			return sig.TypeParams() == nil && !slices.ContainsFunc(x.Args, func(a ast.Expr) bool {
				if ast.Unparen(a) != e {
					return false
				}
				i := slices.Index(x.Args, a)
				if sig.Variadic() && i >= sig.Params().Len()-1 {
					last := sig.Params().At(sig.Params().Len() - 1).Type()
					return !keeps(last.(*types.Slice).Elem())
				}
				return i >= sig.Params().Len() || !keeps(sig.Params().At(i).Type())
			})
		}
		return false
	}
	ast.Inspect(decl, func(x ast.Node) bool {
		if x == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if e, ok := x.(ast.Expr); ok && !leak && len(stack) > 0 {
			if _, paren := e.(*ast.ParenExpr); !paren {
				if tv := p.info.Types[e]; tv.IsValue() && !tv.IsNil() && g.holdsProse(tv.Type) {
					at := len(stack) - 1
					for at > 0 {
						if _, ok := stack[at].(*ast.ParenExpr); !ok {
							break
						}
						at--
					}
					leak = !fine(e, stack[at], stack[:at])
				}
			}
		}
		stack = append(stack, x)
		return true
	})
	return leak
}

func (g *graph) use(i int, p *pkg, id *ast.Ident, obj types.Object) {
	n := g.nodes[i]
	if fn, ok := obj.(*types.Func); ok {
		if fn.Pkg() != nil && fn.Pkg().Path() == "reflect" {
			if r := fn.Type().(*types.Signature).Recv(); r != nil {
				switch fn.Name() {
				case "Method", "MethodByName", "Call", "CallSlice":
					n.dynamic = true
				}
			}
		}
		if sig := fn.Type().(*types.Signature); sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
			// A call through an interface reaches the methods of every
			// reached type: a value's dynamic type is built by code that
			// names it, and a reached type brings all its methods.
			return
		}
	}
	if obj.Pkg() == nil || !g.l.inModule(obj.Pkg().Path()) {
		return
	}
	if v, ok := obj.(*types.Var); ok && v.IsField() {
		return
	}
	if j, ok := g.byObj[origin(obj)]; ok && j != i {
		n.edges[j] = true
	}
}

func (g *graph) readRegistry() error {
	p, ok := g.l.pkgs[g.l.modPath+"/"+gatesPkg]
	if !ok {
		return fmt.Errorf("closure: no %s package", gatesPkg)
	}
	lit := func(name string) (*ast.CompositeLit, error) {
		for _, f := range p.files {
			for _, d := range f.Decls {
				gd, ok := d.(*ast.GenDecl)
				if !ok || gd.Tok != token.VAR {
					continue
				}
				for _, s := range gd.Specs {
					vs := s.(*ast.ValueSpec)
					if len(vs.Names) == 1 && vs.Names[0].Name == name && len(vs.Values) == 1 {
						if cl, ok := vs.Values[0].(*ast.CompositeLit); ok {
							return cl, nil
						}
					}
				}
			}
		}
		return nil, fmt.Errorf("closure: %s.%s is not a composite literal (the gate registry)", gatesPkg, name)
	}
	calls, err := lit(registryCalls)
	if err != nil {
		return err
	}
	names, err := lit(registryNames)
	if err != nil {
		return err
	}
	keyed := func(cl *ast.CompositeLit) (map[types.Object]ast.Expr, error) {
		out := map[types.Object]ast.Expr{}
		for _, e := range cl.Elts {
			kv, ok := e.(*ast.KeyValueExpr)
			if !ok {
				return nil, fmt.Errorf("closure: registry element %s is not keyed by its cache constant", g.text(e))
			}
			k, ok := kv.Key.(*ast.Ident)
			if !ok || p.info.Uses[k] == nil {
				return nil, fmt.Errorf("closure: registry key %s is not a constant", g.text(kv.Key))
			}
			out[p.info.Uses[k]] = kv.Value
		}
		return out, nil
	}
	kc, err := keyed(calls)
	if err != nil {
		return err
	}
	kn, err := keyed(names)
	if err != nil {
		return err
	}
	if len(kc) != len(kn) {
		return fmt.Errorf("closure: %s has %d entries, %s %d", registryCalls, len(kc), registryNames, len(kn))
	}
	for k, call := range kc {
		nameLit, ok := kn[k].(*ast.BasicLit)
		if !ok || nameLit.Kind != token.STRING {
			return fmt.Errorf("closure: %s has no string name for %s", registryNames, k.Name())
		}
		name, _ := strconv.Unquote(nameLit.Value)
		id, ok := ast.Unparen(call).(*ast.Ident)
		if !ok {
			return fmt.Errorf("closure: %s entry %s is not a named function", registryCalls, name)
		}
		fn, ok := p.info.Uses[id].(*types.Func)
		j, found := g.byObj[fn]
		if !ok || !found {
			return fmt.Errorf("closure: %s entry %s: %s is not a module function", registryCalls, name, id.Name)
		}
		if _, dup := g.registry[name]; dup || name == "runner" {
			return fmt.Errorf("closure: gate name %q twice", name)
		}
		g.registry[name] = j
	}
	if len(g.registry) == 0 {
		return fmt.Errorf("closure: the gate registry is empty")
	}
	return nil
}

// linked is the set of module packages a binary whose entry is in pkg p
// links: p and its module imports, transitively.
func (g *graph) linked(p *pkg) map[string]bool {
	out := map[string]bool{}
	var walk func(string)
	walk = func(path string) {
		if out[path] {
			return
		}
		out[path] = true
		for _, ip := range g.l.pkgs[path].imports {
			walk(ip)
		}
	}
	walk(p.path)
	return out
}

// reach is every unit the roots reach; a variable's writers count only
// when linked into the same binary (a host-only writer cannot change what
// the runner reads).
func (g *graph) reach(binary map[string]bool, roots ...int) map[int]bool {
	seen := map[int]bool{}
	stack := append([]int(nil), roots...)
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[i] {
			continue
		}
		seen[i] = true
		for j := range g.nodes[i].edges {
			if !seen[j] {
				stack = append(stack, j)
			}
		}
		for _, w := range g.nodes[i].writers {
			if !seen[w] && binary[g.nodes[w].pkg.path] && !g.otherTest[w] {
				stack = append(stack, w)
			}
		}
	}
	return seen
}

// side is one binary's part of a root: its starts and its linked packages.
type side struct {
	starts []int
	binary map[string]bool
}

func (g *graph) reachSides(sides ...side) map[int]bool {
	out := map[int]bool{}
	for _, sd := range sides {
		for i := range g.reach(sd.binary, sd.starts...) {
			out[i] = true
		}
	}
	return out
}

func (g *graph) table() (*Table, error) {
	order := make([]int, len(g.nodes))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return g.nodes[order[a]].id < g.nodes[order[b]].id })
	index := make([]int, len(g.nodes))
	t := &Table{Schema: Schema, Note: "Generated by go run ./internal/gates/closuregen (make build); do not edit. CP 7.19e, docs/gate-keys.md §3."}
	for k, i := range order {
		index[i] = k
		n := g.nodes[i]
		t.Units = append(t.Units, Unit{ID: n.id, File: n.file, SHA256: n.digest})
	}
	for f := range g.l.files {
		t.Files = append(t.Files, f)
	}
	sort.Strings(t.Files)
	mk := func(name string, set map[int]bool, includes ...string) Root {
		set[g.goMod] = true
		r := Root{Name: name, Includes: includes}
		for i := range set {
			r.Units = append(r.Units, index[i])
		}
		sort.Ints(r.Units)
		return r
	}
	var dynamic []string
	g.otherTest = map[int]bool{}
	for _, j := range g.tests {
		g.otherTest[j] = true
	}
	runnerBin := g.linked(g.nodes[g.runner[0]].pkg)
	hostBin := map[string]bool{}
	for _, h := range g.host {
		if g.nodes[h].pkg.main {
			for k := range g.linked(g.nodes[h].pkg) {
				hostBin[k] = true
			}
		}
	}
	if len(hostBin) == 0 {
		return nil, fmt.Errorf("closure: no %shost declaration in a main package", directivePrefix)
	}
	hostSide := side{starts: g.host, binary: hostBin}
	gateRoot := func(name string, entry ...int) Root {
		set := g.reachSides(side{starts: append(append([]int(nil), g.shared...), entry...), binary: runnerBin}, hostSide)
		for i := range set {
			if g.nodes[i].dynamic {
				dynamic = append(dynamic, name+": "+g.nodes[i].id)
			}
		}
		return mk(GatePrefix+name, set)
	}
	var unmarked []string
	for name, j := range g.registry {
		r := gateRoot(name, j)
		// No invocation keys on prose: what reads it is marked, and says why
		// that cannot reach a stored result.
		r.Units = slices.DeleteFunc(r.Units, func(u int) bool {
			n := g.nodes[order[u]]
			if n.readsProse && !slices.Contains(n.directives, "prose-reader") {
				unmarked = append(unmarked, n.id)
			}
			return n.prose
		})
		t.Roots = append(t.Roots, r)
	}
	if len(unmarked) > 0 {
		sort.Strings(unmarked)
		return nil, fmt.Errorf("closure: a gate reaches %s, which reads prose that is not in the gate's key: mark it %sprose-reader if the text only goes into a diagnostic", strings.Join(slices.Compact(unmarked), ", "), directivePrefix)
	}
	t.Roots = append(t.Roots, gateRoot("runner", g.runner...))
	var mains []side
	for _, b := range g.binary {
		mains = append(mains, side{starts: []int{b}, binary: g.linked(g.nodes[b].pkg)})
	}
	t.Roots = append(t.Roots, mk(RootBinary, g.reachSides(mains...)))
	for name, j := range g.tests {
		set := g.reach(g.linked(g.nodes[j].pkg), append([]int{j}, g.testMain...)...)
		var inc []string
		for m := range g.binMarker {
			if set[m] {
				inc = []string{RootBinary}
				break
			}
		}
		t.Roots = append(t.Roots, mk(E2EPrefix+name, set, inc...))
	}
	sort.Slice(t.Roots, func(a, b int) bool { return t.Roots[a].Name < t.Roots[b].Name })
	byID := map[string]string{}
	for _, u := range t.Units {
		byID[u.ID] = u.SHA256
	}
	for k := range t.Roots {
		ids := t.UnitIDs(t.Roots[k].Name)
		lines := make([]string, 0, len(ids))
		for id := range ids {
			lines = append(lines, id+" "+byID[id])
		}
		sort.Strings(lines)
		t.Roots[k].SHA256 = digestOf(lines...)
	}
	sort.Strings(dynamic)
	t.Dynamic = slices.Compact(dynamic)
	t.embedPatterns = append([]string(nil), g.embedPatterns...)
	sort.Strings(t.embedPatterns)
	t.embedPatterns = slices.Compact(t.embedPatterns)
	return t, nil
}

// ChangedUnits compares two tables by unit id: every id whose digest
// differs or that only one table has.
func ChangedUnits(base, head *Table) map[string]bool {
	out := map[string]bool{}
	b := map[string]string{}
	for _, u := range base.Units {
		b[u.ID] = u.SHA256
	}
	h := map[string]bool{}
	for _, u := range head.Units {
		h[u.ID] = true
		if d, ok := b[u.ID]; !ok || d != u.SHA256 {
			out[u.ID] = true
		}
	}
	for id := range b {
		if !h[id] {
			out[id] = true
		}
	}
	return out
}

// generatedStub declares the names closure_gen.go provides (Files writes
// the real values).
const generatedStub = "package gates\n\nvar gateCodeDigests = map[string]string{}\n\nconst closureSourceDigest = \"\"\n\nvar closureEmbedPatterns = []string{}\n"

// GeneratedFile is one generated file's module-relative path and bytes.
type GeneratedFile struct {
	Path string
	Data []byte
}

// Files generates the table and returns both generated files.
func Files(root string, opts Options) ([]GeneratedFile, error) {
	t, err := Generate(root, opts)
	if err != nil {
		return nil, err
	}
	js, err := t.Marshal()
	if err != nil {
		return nil, err
	}
	embeds := t.embedPatterns
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	src, err := srcdigest.Digest(abs, embeds, func(rel string) ([]byte, error) {
		if raw, ok := opts.Overlay[rel]; ok {
			return raw, nil
		}
		return os.ReadFile(filepath.Join(abs, filepath.FromSlash(rel)))
	})
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by go run ./internal/gates/closuregen; DO NOT EDIT.\n\npackage gates\n\n")
	b.WriteString("// gateCodeDigests maps each gate registry invocation, and \"runner\" (every\n// other gate name), to the sha256 of its code closure (CP 7.19e; the\n// declarations are in closure_gen.json).\n")
	b.WriteString("var gateCodeDigests = map[string]string{\n")
	digests := t.GateDigests()
	names := make([]string, 0, len(digests))
	for n := range digests {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(&b, "\t%q: %q,\n", n, digests[n])
	}
	b.WriteString("}\n\n// closureSourceDigest is srcdigest.Digest of the sources the table was\n// generated from (a run from the source tree checks it).\n")
	fmt.Fprintf(&b, "const closureSourceDigest = %q\n\n", src)
	b.WriteString("// closureEmbedPatterns are the module's //go:embed patterns; the digest\n// covers the files they match.\nvar closureEmbedPatterns = []string{\n")
	for _, e := range embeds {
		fmt.Fprintf(&b, "\t%q,\n", e)
	}
	b.WriteString("}\n")
	gosrc, err := format.Source(b.Bytes())
	if err != nil {
		return nil, err
	}
	return []GeneratedFile{{Path: GeneratedGo, Data: gosrc}, {Path: GeneratedJSON, Data: js}}, nil
}
