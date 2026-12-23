package export

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	tartarus "github.com/itsAndrewHolder/Tartarus"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// The amalgamated form (CP 9.13f): <slice>.h is the lane's runtime types, the
// types of the dependencies its API needs and the slice's own API;
// <slice>.c is the runtime it uses, each dependency with internal linkage,
// and the slice. Every file starts at a mark, so a reader and
// checkExport can tell which file a line comes from.

// fileMark opens the part of a <slice>.c that comes from one file.
func fileMark(name string) string { return "/* --- " + name + " --- */\n\n" }

// apiOf joins the parsed public headers of a slice: types, declarations and
// the names they declare.
type apiOf struct {
	types, protos string
	funcs         []string
	includes      []string
}

func (c *carriedSlice) api() apiOf {
	var a apiOf
	var types, protos []string
	for _, h := range c.public {
		p := parseSliceHeader(h.text)
		if p.TypeSection != "" {
			types = append(types, p.TypeSection)
		}
		if p.ProtoSection != "" {
			protos = append(protos, p.ProtoSection)
		}
		a.funcs = append(a.funcs, p.ExportedFuncs...)
		a.includes = append(a.includes, p.Includes...)
	}
	a.types = strings.Join(types, "\n\n")
	a.protos = strings.Join(protos, "\n\n")
	return a
}

// asmSymbols is the set of functions the slice's assembly defines.
func (c *carriedSlice) asmSymbols() map[string]bool {
	out := map[string]bool{}
	for _, g := range groupAsm(c.name, c.asm) {
		for s := range g.symbols {
			out[s] = true
		}
	}
	return out
}

// internalNames are the names of an embedded dependency that get internal
// linkage: what its headers declare and its C sources define. A name that
// something else defines (assembly, with its functions and its data) stays
// external: "static" would make an object of zeros out of its declaration.
func (c *carriedSlice) internalNames() map[string]bool {
	defined := map[string]bool{}
	for _, f := range c.sources {
		for _, it := range splitTopLevel(f.text) {
			tentative := !strings.HasPrefix(it.code, "extern ") && !it.fn
			if it.defines() || tentative {
				for _, n := range it.names {
					defined[n] = true
				}
			}
		}
	}
	out := map[string]bool{}
	for _, h := range append(append([]carriedFile(nil), c.public...), c.private...) {
		for _, n := range declaredNames(joinedText(h.text, true, nil)) {
			if defined[n] {
				out[n] = true
			}
		}
	}
	return out
}

func typesGuard(name string) string { return "TARTARUS_TYPES_" + strings.ToUpper(name) + "_H" }

// typesBlock is a slice's types under the guard every amalgamation uses for
// them, so two exports with the same dependency compile in one file.
func typesBlock(name, types string) string {
	if types == "" {
		return ""
	}
	g := typesGuard(name)
	return fmt.Sprintf("#ifndef %s\n#define %s\n%s\n#endif /* %s */\n\n", g, g, types, g)
}

// embeddedInHeader returns the dependencies whose types the public header of
// c needs, directly or through another dependency's header.
func embeddedInHeader(c *carriedSlice, deps []*carriedSlice) map[string]bool {
	owner := map[string]*carriedSlice{}
	for _, d := range deps {
		for _, h := range d.public {
			owner[h.name] = d
		}
	}
	out := map[string]bool{}
	var walk func(incs []string)
	walk = func(incs []string) {
		for _, inc := range incs {
			d := owner[filepath.Base(inc)]
			if d == nil || out[d.name] {
				continue
			}
			out[d.name] = true
			walk(d.api().includes)
		}
	}
	walk(c.api().includes)
	return out
}

// runtimePiece is one runtime text an amalgamation can carry.
type runtimePiece struct {
	includes string // the compiler headers it needs
	text     string // its declarations and definitions, internal where defined here
}

func nameSet(names ...string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

// withInternal is text with internal linkage for everything it defines.
func withInternal(text string) string { return makeStatic(text, definedNames([]string{text})) }

// systemIncludes returns the #include <...> lines of src, the runtime's own
// headers apart.
func systemIncludes(src string) string {
	var b strings.Builder
	for _, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#include <") && !strings.HasPrefix(t, "#include <tartarus") {
			b.WriteString(t + "\n")
		}
	}
	return b.String()
}

// runtimePieces returns every runtime text the slices could use, a
// definition before its first use. They are the texts Tartarus ships, with
// internal linkage.
func runtimePieces(lane string, carried []*carriedSlice) ([]runtimePiece, error) {
	site := runtimePiece{text: strings.TrimSpace(strings.ReplaceAll(ExportSiteRuntime, "\nvoid t_", "\nstatic void t_"))}
	pieces := []runtimePiece{site}
	inSite := definedNames([]string{ExportSiteRuntime})
	printers := bodyOf(tartarus.RtAssertC)
	for _, h := range runtimeHeadersOf(carried) {
		text, err := runtimeHeader(h)
		if err != nil {
			return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		// The names this file defines itself have no external declaration.
		text = makeStatic(withoutItems(bodyOf(text), inSite), definedNames([]string{printers}))
		pieces = append(pieces, runtimePiece{text: strings.TrimSpace(text)})
	}
	base := onlyItems(bodyOf(TartarusRuntimeCBase), nameSet("t_secure_zero", "t_secure_zero_u32"))
	pieces = append(pieces,
		runtimePiece{text: withInternal(printers)},
		runtimePiece{text: withInternal(strings.TrimSpace(base))})
	_, sync := syncBackendAsset(lane)
	pieces = append(pieces, runtimePiece{includes: systemIncludes(sync), text: withInternal(bodyOf(sync))})
	for _, c := range carried {
		if c.name == "t_rtmath" {
			return pieces, nil // the slice itself is in the export
		}
	}
	return append(pieces,
		runtimePiece{text: withInternal(bodyOf(TRtMathC))},
		runtimePiece{text: withInternal(bodyOf(TRtMathF64C))}), nil
}

// runtimeSection returns the runtime texts code uses, directly or through
// each other. pruneUnusedStatics then drops the single functions it does not.
func runtimeSection(lane string, carried []*carriedSlice, code string) (string, error) {
	pieces, err := runtimePieces(lane, carried)
	if err != nil {
		return "", err
	}
	type def struct {
		piece int
		refs  map[string]bool
	}
	defs := map[string][]def{}
	for i, p := range pieces {
		for _, it := range splitTopLevel(p.text) {
			for _, n := range itemNames(&it) {
				defs[n] = append(defs[n], def{i, it.refs})
			}
		}
	}
	used := make([]bool, len(pieces))
	seen := map[string]bool{}
	var queue []string
	add := func(ids map[string]bool) {
		for id := range ids {
			if !seen[id] && defs[id] != nil {
				seen[id] = true
				queue = append(queue, id)
			}
		}
	}
	add(identsOf(code))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, d := range defs[id] {
			used[d.piece] = true
			add(d.refs)
		}
	}
	var b strings.Builder
	for i, p := range pieces {
		if !used[i] {
			continue
		}
		b.WriteString(p.includes)
		if p.includes != "" {
			b.WriteByte('\n')
		}
		b.WriteString(p.text)
		b.WriteString("\n\n")
	}
	return b.String(), nil
}

// itemNames is what an item declares: its name, or the constants of an enum.
func itemNames(it *cItem) []string {
	if strings.HasPrefix(it.code, "#") {
		return nil
	}
	if open := strings.IndexByte(it.code, '{'); open >= 0 && strings.HasPrefix(it.code, "enum") {
		return reIdent.FindAllString(it.code[open:], -1)
	}
	if len(it.names) > 1 {
		return it.names
	}
	if it.name == "" {
		return nil
	}
	return []string{it.name}
}

// exportAmalgamated writes <slice>.h, <slice>.c and <slice>.hpp, and the
// assembly the C calls. It returns the files and those a build compiles.
func exportAmalgamated(opts Options, ver string, own *carriedSlice, deps []*carriedSlice, inline []InlineFunc) ([]string, []string, error) {
	m := own.m
	api := own.api()
	inHeader := embeddedInHeader(own, deps)
	carried := append(append([]*carriedSlice(nil), deps...), own)

	banner := exportBanner(ver, m.Name, own.lock)
	guard := "TARTARUS_EXPORT_" + strings.ToUpper(m.Name) + "_H"

	// The slice's own @tartarus-inline functions, callees first (CP 5.11).
	var mine []InlineFunc
	for _, f := range inline {
		if f.Slice == m.Name {
			mine = append(mine, f)
		}
	}
	mine, err := OrderInline(mine)
	if err != nil {
		return nil, nil, &ExportError{RuleID: "T-EXPORT-INLINE", Err: err}
	}
	declared := nameSet(api.funcs...)
	var undeclared []InlineFunc
	inlineNames := make(map[string]bool, len(mine))
	for _, f := range mine {
		inlineNames[f.Name] = true
		if !declared[f.Name] {
			undeclared = append(undeclared, f)
		}
	}

	var tb strings.Builder
	runtimeTypes, err := laneTypeBlocks(opts.Lane)
	if err != nil {
		return nil, nil, err
	}
	tb.WriteString(runtimeTypes)
	for _, d := range deps {
		if inHeader[d.name] {
			tb.WriteString(typesBlock(d.name, d.api().types))
		}
	}
	tb.WriteString(typesBlock(m.Name, api.types))
	typesText := tb.String()

	protoSection := api.protos
	if opts.Std == "c99" {
		protoSection = removeProtoBlocks(protoSection, inlineNames)
	}

	var hb strings.Builder
	hb.WriteString(banner)
	fmt.Fprintf(&hb, "#ifndef %s\n#define %s\n\n", guard, guard)
	hb.WriteString("#include <stddef.h>\n#include <limits.h>\n\n")
	hb.WriteString(typesText)
	if protoSection != "" {
		hb.WriteString(protoSection)
		hb.WriteString("\n\n")
	}
	if opts.Std == "c99" {
		hb.WriteString(inlineDefinitions(mine))
	} else {
		hb.WriteString(inlinePrototypes(undeclared))
	}
	fmt.Fprintf(&hb, "#endif /* %s */\n", guard)

	// The .hpp carries the static inline definitions itself when the C89
	// header has only prototypes, so C++ consumers keep the inlined code.
	hppPrelude := ""
	if opts.Std == "c89" && len(mine) > 0 {
		hppPrelude = typesText + inlineDefinitions(mine)
	}
	hpp := CppConsumerHeader(banner, m.Name, m.Name+".h", guard, []string{"stddef.h", "limits.h"}, hppPrelude)

	joined := newJoint(carried)
	if err := includeOrder(carried); err != nil {
		return nil, nil, err
	}

	// alsoPrune are external functions an export declares only when it calls
	// them: assembly of a dependency and the runtime's hooks.
	alsoPrune := map[string]bool{}
	for _, h := range runtimeHeadersOf(carried) {
		text, err := runtimeHeader(h)
		if err != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		for _, n := range declaredNames(bodyOf(text)) {
			alsoPrune[n] = true
		}
	}
	blocks := make([]string, len(deps))
	for i, d := range deps {
		internal := d.internalNames()
		for s := range d.asmSymbols() {
			alsoPrune[s] = true
		}
		var b strings.Builder
		a := d.api()
		b.WriteString(fileMark(filepath.Base(d.m.Header)))
		if !inHeader[d.name] && a.types != "" {
			b.WriteString(a.types + "\n\n")
		}
		if a.protos != "" {
			b.WriteString(makeStatic(a.protos, internal) + "\n\n")
		}
		for _, h := range d.private {
			b.WriteString(fileMark(h.name) + makeStatic(joinedText(h.text, true, joined), internal) + "\n\n")
		}
		for _, f := range d.sources {
			b.WriteString(fileMark(f.name) + makeStatic(joinedText(f.text, false, joined), internal) + "\n\n")
		}
		blocks[i] = b.String()
	}

	var ob strings.Builder
	for _, h := range own.private {
		ob.WriteString(fileMark(h.name) + joinedText(h.text, true, joined) + "\n\n")
	}
	for _, f := range own.sources {
		ob.WriteString(fileMark(f.name) + joinedText(f.text, false, joined) + "\n\n")
	}
	ownCode := ob.String()
	if opts.Std == "c99" {
		// The C99 header defines them static inline: no TU may also see an
		// external definition of the same name.
		if ownCode, err = removeInlineDefinitions(ownCode, mine); err != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-INLINE", Err: err}
		}
	}

	// A function of the runtime or a dependency that nothing calls is not
	// shipped, so what only it needs is not looked for either.
	total := 2 + len(deps)
	var body strings.Builder
	for i, d := range deps {
		fmt.Fprintf(&body, "/* === [%d/%d] Verified Dependency: %s (lock=%s) === */\n\n", i+2, total, d.name, d.lock)
		body.WriteString(blocks[i])
	}
	fmt.Fprintf(&body, "/* === [%d/%d] Verified Slice: %s (lock=%s) === */\n\n", total, total, m.Name, own.lock)
	body.WriteString(ownCode)
	code := pruneUnusedStatics(body.String(), alsoPrune)
	rt, err := runtimeSection(opts.Lane, carried, code)
	if err != nil {
		return nil, nil, err
	}

	var cb strings.Builder
	cb.WriteString(banner)
	fmt.Fprintf(&cb, "#include \"%s.h\"\n\n", m.Name)
	fmt.Fprintf(&cb, "/* === [1/%d] Tartarus Runtime === */\n\n", total)
	cb.WriteString(rt)
	cb.WriteString(code)
	cText := dropEmptyMarks(pruneUnusedStatics(cb.String(), alsoPrune), carried)
	cText = strings.TrimSpace(cText) + "\n"
	if err := joinedClash(cText, carried, func(c *carriedSlice) bool { return c == own || inHeader[c.name] }); err != nil {
		return nil, nil, err
	}
	var sites []RestrictedParam
	if opts.Restrict {
		for _, f := range mine {
			if len(f.RestrictParams) > 0 {
				return nil, nil, &ExportError{RuleID: "T-EXPORT-INLINE", Err: fmt.Errorf(
					"%s: @tartarus-restrict on @tartarus-inline function %s: its definition goes to the header, which the C++ .hpp includes; drop one marker", f.File, f.Name)}
			}
		}
		cText, sites, err = applyRestrict(cText)
		if err != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-INLINE", Err: err}
		}
	}

	pick, err := opts.pickAsm(ver, carried, []string{hb.String(), cText})
	if err != nil {
		return nil, nil, err
	}
	for _, d := range deps {
		for n := range d.internalNames() {
			if pick.uses[n] {
				return nil, nil, asmError("the assembly of this export uses %s of %s, which the amalgamated form makes static: export with --modular", n, d.name)
			}
		}
	}
	w := newHeldWriter(opts.OutDir)
	for _, f := range []struct{ name, text string }{{m.Name + ".h", hb.String()}, {m.Name + ".c", cText}, {m.Name + ".hpp", hpp}} {
		if err := w.write(f.name, f.text); err != nil {
			return nil, nil, err
		}
	}
	build, err := opts.writeAsm(pick, w.write)
	if err != nil {
		return nil, nil, err
	}
	if err := w.flush(); err != nil {
		return nil, nil, err
	}
	if opts.Restrict {
		if _, err := writeRestrictEvidence(opts.OutDir, m.Name, sites); err != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
	}
	return w.files, append([]string{m.Name + ".c"}, build...), nil
}

// fileNames are the files of the slices, the names a file mark can have.
func fileNames(carried []*carriedSlice) map[string]bool {
	out := map[string]bool{}
	for _, c := range carried {
		out[filepath.Base(c.m.Header)] = true
		for _, f := range c.files() {
			out[f.name] = true
		}
	}
	return out
}

// place is a file of a carried slice.
type place struct{ slice, file string }

// reachOf returns, for every file, itself and the headers of the slices it
// includes, directly or through another.
func reachOf(carried []*carriedSlice) map[place]map[place]bool {
	out := map[place]map[place]bool{}
	for _, c := range carried {
		for _, f := range c.files() {
			reached := map[place]bool{{c.name, f.name}: true}
			var visit func(from *carriedSlice, text string)
			visit = func(from *carriedSlice, text string) {
				for _, inc := range includedNames(text) {
					for _, o := range carried {
						headers := o.public
						if o == from {
							headers = append(append([]carriedFile(nil), o.public...), o.private...)
						}
						for _, h := range headers {
							if at := (place{o.name, h.name}); h.name == filepath.Base(inc) && !reached[at] {
								reached[at] = true
								visit(o, h.text)
							}
						}
					}
				}
			}
			visit(c, f.text)
			out[place{c.name, f.name}] = reached
		}
	}
	return out
}

// includeOrder refuses a slice whose headers would mean something else in an
// amalgamation, which has them all before the sources and each once: a header
// that a file includes after text it depends on, or only under a condition.
func includeOrder(carried []*carriedSlice) error {
	reach := reachOf(carried)
	mentions := map[place]map[string]bool{}
	for _, c := range carried {
		for _, f := range c.files() {
			mentions[place{c.name, f.name}] = identsOf(f.text)
		}
	}
	for _, c := range carried {
		for i, f := range c.files() {
			refuse := func(inc, format string, args ...any) error {
				return checkError("%s of %s includes %s %s; the amalgamated form has every header once, before the sources: export with --modular",
					f.name, c.name, inc, fmt.Sprintf(format, args...))
			}
			drop := leftOut(f.text, i < len(c.public)+len(c.private), nil)
			lines := strings.Split(f.text, "\n")
			depth, pragma := 0, ""
			var set []string // the macros it changed so far
			for k, code := range strings.Split(blankCode(f.text), "\n") {
				code = strings.TrimSpace(code)
				if !strings.HasPrefix(code, "#") || drop[k] {
					continue
				}
				if m := reMacroLine.FindStringSubmatch(code); m != nil {
					set = append(set, m[1])
					continue
				}
				switch word := reIdent.FindString(code); word {
				case "if", "ifdef", "ifndef":
					depth++
				case "endif":
					depth--
				case "pragma":
					pragma = strings.TrimSpace(lines[k])
				case "include":
					for at := range reach[place{c.name, f.name}] {
						m := reIncludeQuoted.FindStringSubmatch(lines[k])
						if m == nil || at.file != filepath.Base(m[1]) {
							continue
						}
						if depth > 0 {
							return refuse(at.file, "inside a condition")
						}
						if pragma != "" {
							return refuse(at.file, "after %s", pragma)
						}
						for in := range reach[at] {
							for _, name := range set {
								if mentions[in][name] {
									return refuse(at.file, "after it changes the macro %s, which %s mentions", name, in.file)
								}
							}
						}
					}
				}
			}
		}
	}
	return nil
}

// conditions are the #if lines a preprocessor line stands under.
type conditions []string

func (c *conditions) read(code string) {
	if !strings.HasPrefix(code, "#") {
		return
	}
	switch n := len(*c); reIdent.FindString(code) {
	case "if", "ifdef", "ifndef":
		*c = append(*c, code)
	case "elif", "else":
		if n > 0 {
			(*c)[n-1] += "\n" + code
		}
	case "endif":
		if n > 0 {
			*c = (*c)[:n-1]
		}
	}
}

// Pragmas that change nothing after the statement or the name they are for:
// the compiler's messages, loops, one symbol, a macro (seen where it is used).
var rePragmaHere = regexp.MustCompile(`^(?:once|warning|message|omp|weak|unroll|ivdep|(?:push|pop)_macro|(?:GCC|clang) (?:diagnostic|unroll|ivdep|novector|loop))$`)

// optionPragmas are the ones that push_options and pop_options save.
var optionPragmas = []string{"GCC optimize", "GCC target"}

// pragmas are the pragmas in force at a place in a C text, by kind.
type pragmas struct {
	open  map[string]string
	saved map[string][]string
}

// closesPragma reports whether a pragma ends an earlier one.
func closesPragma(kind, rest string) bool {
	if kind == "GCC pop_options" || kind == "GCC reset_options" {
		return true
	}
	return !strings.Contains(rest, "push") && (strings.Contains(rest, "pop") || rest == "()" || strings.HasSuffix(rest, "DEFAULT"))
}

func (p *pragmas) read(line string) {
	m := rePragma.FindStringSubmatch(line)
	if m == nil {
		return
	}
	if p.open == nil {
		p.open, p.saved = map[string]string{}, map[string][]string{}
	}
	kind, rest := strings.Join(strings.Fields(m[1]), " "), m[2]
	switch {
	case rePragmaHere.MatchString(kind):
	case kind == "GCC push_options":
		for _, k := range optionPragmas {
			p.saved[k] = append(p.saved[k], p.open[k])
		}
	case kind == "GCC pop_options" || kind == "GCC reset_options":
		for _, k := range optionPragmas {
			back := ""
			if n := len(p.saved[k]); n > 0 && kind == "GCC pop_options" {
				back, p.saved[k] = p.saved[k][n-1], p.saved[k][:n-1]
			}
			p.open[k] = back
		}
	case strings.Contains(rest, "push"):
		p.saved[kind] = append(p.saved[kind], p.open[kind])
		p.open[kind] = line
	case closesPragma(kind, rest):
		back := ""
		if n := len(p.saved[kind]); n > 0 && strings.Contains(rest, "pop") {
			back, p.saved[kind] = p.saved[kind][n-1], p.saved[kind][:n-1]
		}
		p.open[kind] = back
	default:
		p.open[kind] = line
	}
}

// inForce lists them, or is "".
func (p *pragmas) inForce() string {
	var out []string
	for _, kind := range slices.Sorted(maps.Keys(p.open)) {
		if p.open[kind] != "" {
			out = append(out, p.open[kind])
		}
	}
	return strings.Join(out, "\n")
}

// openPragma returns a pragma of a file that still acts on what comes after
// the file, or "".
func openPragma(items []cItem) string {
	var state pragmas
	where := map[string]string{} // the condition the open one stands under
	var under conditions
	for i := range items {
		m := rePragma.FindStringSubmatch(items[i].code)
		if m == nil {
			under.read(items[i].code)
			continue
		}
		kind, at := strings.Join(strings.Fields(m[1]), " "), strings.Join(under, "\n")
		if !closesPragma(kind, m[2]) {
			where[kind] = at
		} else if kind = strings.Replace(kind, "pop_options", "push_options", 1); at != "" && at != where[kind] {
			continue // it may not be there when the open one is
		}
		state.read(items[i].code)
	}
	open, _, _ := strings.Cut(state.inForce(), "\n")
	return open
}

var (
	reMacroLine = regexp.MustCompile(`^#[ \t]*(?:define|undef)[ \t]+([A-Za-z_]\w*)`)
	reMacroIn   = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(define|undef)[ \t]+([A-Za-z_]\w*)`)
	rePragma    = regexp.MustCompile(`^#[ \t]*pragma[ \t]+((?:(?:STDC|GCC|clang)[ \t]+)?\w+)[ \t]*(.*?)[ \t]*$`)
)

// joinedClash refuses a <slice>.c in which two files that were separate
// translation units share a name (CP 9.13f). C merges `static t_u32 n;` of
// one file with any other n of the file it is joined into, and a macro
// reaches every line after it, both without a message. embedded are the
// slices whose types <slice>.h has, before the text of <slice>.c.
func joinedClash(cText string, carried []*carriedSlice, embedded func(*carriedSlice) bool) error {
	type part struct {
		place
		items []cItem
	}
	static := map[place]map[string]bool{} // what each file itself has as static
	var parts []part
	for _, c := range carried {
		for _, f := range c.files() {
			at := place{c.name, f.name}
			static[at] = map[string]bool{}
			for _, it := range splitTopLevel(f.text) {
				for _, n := range it.names {
					static[at][n] = static[at][n] || it.hasStatic()
				}
			}
		}
		if embedded(c) {
			for _, f := range c.public {
				parts = append(parts, part{place{c.name, f.name}, splitTopLevel(joinedText(f.text, true, nil))})
			}
		}
	}
	names := namesOf(carried)
	sections := reSectionMark.FindAllStringSubmatchIndex(cText, -1)
	for i, m := range sections {
		if m[2] < 0 {
			continue // the runtime: its statics have names of their own prefix
		}
		end := len(cText)
		if i+1 < len(sections) {
			end = sections[i+1][0]
		}
		files, _, err := cutFiles(cText[m[1]:end], names[cText[m[2]:m[3]]])
		if err != nil {
			return err
		}
		for _, f := range files {
			parts = append(parts, part{place{cText[m[2]:m[3]], f.name}, splitTopLevel(f.text)})
		}
	}
	clash := func(name string, a, b place) error {
		return checkError("%s of %s and %s of %s both have %s; joined in one file they would share it: rename one, or export with --modular",
			a.file, a.slice, b.file, b.slice, name)
	}

	// A header's macro is for the files that include it.
	together := map[[2]place]bool{}
	for _, reached := range reachOf(carried) {
		for a := range reached {
			for b := range reached {
				together[[2]place{a, b}] = true
			}
		}
	}
	// The part of a dependency's header holds all its public headers: the
	// macro is of the one that defines it.
	home := func(at place, macro string) place {
		for _, c := range carried {
			for _, f := range c.public {
				for _, m := range reMacroIn.FindAllStringSubmatch(f.text, -1) {
					if c.name == at.slice && filepath.Base(c.m.Header) == at.file && m[2] == macro {
						return place{c.name, f.name}
					}
				}
			}
		}
		return at
	}

	declared, macros := map[string][]place{}, map[string][]place{}
	foreign := func(id string, at place) *place {
		for _, o := range macros[id] {
			if o != at && !together[[2]place{o, at}] {
				return &o
			}
		}
		return nil
	}
	for k, p := range parts {
		if open := openPragma(p.items); open != "" && k+1 < len(parts) {
			return checkError("%s of %s ends with %s in force, and joined in one file it would reach the files after it: close it, or export with --modular",
				p.file, p.slice, open)
		}
		var under conditions
		for i := range p.items {
			it := &p.items[i]
			lines := reMacroIn.FindAllStringSubmatch(it.code, -1)
			if len(lines) == 1 && lines[0][1] == "undef" && strings.HasPrefix(it.code, "#") && len(under) == 0 {
				delete(macros, lines[0][2])
				continue
			}
			under.read(it.code)
			for id := range it.refs {
				if o := foreign(id, p.place); o != nil {
					return clash(id, *o, p.place)
				}
			}
			for _, m := range lines {
				if m[1] == "define" {
					macros[m[2]] = append(macros[m[2]], home(p.place, m[2]))
				}
			}
			for _, n := range it.names {
				if o := foreign(n, p.place); o != nil {
					return clash(n, *o, p.place)
				}
				for _, o := range declared[n] {
					if o != p.place && (static[o][n] || static[p.place][n]) {
						return clash(n, o, p.place)
					}
				}
				declared[n] = append(declared[n], p.place)
			}
		}
	}
	return nil
}

var reDefine = regexp.MustCompile(`^#[ \t]*define[ \t]+([A-Za-z_]\w*)`)

// reMark matches the mark of a file or of a slice in a <slice>.c.
var reMark = regexp.MustCompile(`(?m)^/\* (?:--- \S+ ---|=== \[.*\] .* ===) \*/$`)

// namesOf returns the files of each slice.
func namesOf(carried []*carriedSlice) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, c := range carried {
		out[c.name] = fileNames([]*carriedSlice{c})
	}
	return out
}

// dropEmptyMarks removes the part of a file of which no code is left. A
// comment that names no file of its slice is the slice's own.
func dropEmptyMarks(src string, carried []*carriedSlice) string {
	names, slice := namesOf(carried), ""
	marks := slices.DeleteFunc(reMark.FindAllStringIndex(src, -1), func(m []int) bool {
		text := src[m[0]:m[1]]
		if s := reSectionMark.FindStringSubmatch(text); s != nil {
			slice = s[1]
		}
		f := reFileMark.FindStringSubmatch(text)
		return f != nil && !names[slice][f[1]]
	})
	var b strings.Builder
	last := 0
	for i, m := range marks {
		end := len(src)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		if strings.HasPrefix(src[m[0]:], "/* --- ") && strings.TrimSpace(blankCode(src[m[1]:end])) == "" {
			b.WriteString(src[last:m[0]])
			last = end
		}
	}
	b.WriteString(src[last:])
	return b.String()
}

func exportBanner(ver, slice, lock string) string {
	return fmt.Sprintf("/* @tartarus-export version=%s slice=%s lock=%s */\n", ver, slice, lock)
}

// runtimeTypeGuards names the runtime's type headers in an amalgamated header, in order.
var runtimeTypeGuards = []struct {
	guard, header string
	body          func(string) (string, error)
}{
	{"TARTARUS_TYPES_H", "tartarus_types.h", laneTypesBody},
	{"TARTARUS_SYS_H", "tartarus_sys.h", laneSysBody},
	{"TARTARUS_THREAD_H", "tartarus_thread.h", laneThreadBody},
}

// laneTypeBlocks is the lane's runtime types as an amalgamated header has them.
func laneTypeBlocks(lane string) (string, error) {
	var b strings.Builder
	for _, t := range runtimeTypeGuards {
		body, err := t.body(lane)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "#ifndef %s\n#define %s\n%s\n#endif /* %s */\n\n", t.guard, t.guard, body, t.guard)
	}
	return b.String(), nil
}

// callsRuntimePrinters reports whether any text uses the runtime's line printers.
func callsRuntimePrinters(texts []string) bool {
	used := identsOf(texts...)
	return used["t_rt_print_line"] || used["t_rt_report_site"]
}

// exportModular writes every slice's files as they are, the runtime beside
// them and the assembly the C calls, in one flat directory.
func exportModular(opts Options, ver string, own *carriedSlice, deps []*carriedSlice, cxx bool) ([]string, []string, error) {
	m := own.m
	carried := append(append([]*carriedSlice(nil), deps...), own)
	var texts []string
	for _, c := range carried {
		for _, f := range c.files() {
			texts = append(texts, f.text)
		}
	}
	if callsRuntimePrinters(texts) {
		texts = append(texts, tartarus.RtAssertC)
	}
	pick, err := opts.pickAsm(ver, carried, texts)
	if err != nil {
		return nil, nil, err
	}
	w := newHeldWriter(opts.OutDir)
	runtimeC, err := opts.writeRuntime(w, carried)
	if err != nil {
		return nil, nil, err
	}
	cFiles := runtimeC
	for _, c := range carried {
		for _, f := range c.files() {
			if err := w.write(f.name, f.text); err != nil {
				return nil, nil, err
			}
		}
		for _, f := range c.sources {
			cFiles = append(cFiles, f.name)
		}
	}
	build, err := opts.writeAsm(pick, w.write)
	if err != nil {
		return nil, nil, err
	}
	cFiles = append(cFiles, build...)
	if !cxx {
		guard := parseSliceHeader(blankCode(own.public[len(own.public)-1].text)).GuardName
		for _, h := range own.public {
			if h.name == filepath.Base(m.Header) {
				guard = parseSliceHeader(blankCode(h.text)).GuardName
			}
		}
		hpp := CppConsumerHeader(exportBanner(ver, m.Name, own.lock), m.Name, filepath.Base(m.Header), guard, []string{"stddef.h", "limits.h"}, "")
		if err := w.write(m.Name+".hpp", hpp); err != nil {
			return nil, nil, err
		}
	}
	return w.files, cFiles, w.flush()
}

// writeRuntime writes the runtime of a modular export for its lane and
// returns the C files a build compiles.
func (opts Options) writeRuntime(w *fileWriter, carried []*carriedSlice) ([]string, error) {
	typesH, err := laneTypesHeader(opts.Lane)
	if err != nil {
		return nil, err
	}
	// CP 8.13: the OS seam's system-call words (Dir 4.6) for the same lane.
	sysH, err := laneSysHeader(opts.Lane)
	if err != nil {
		return nil, err
	}
	// CP 9.12: lane physical thread stack minimum for thread-pool exports.
	threadH, err := laneThreadHeader(opts.Lane)
	if err != nil {
		return nil, err
	}
	for _, f := range []struct{ name, text string }{
		{"tartarus_types.h", typesH}, {"tartarus_sys.h", sysH}, {"tartarus_thread.h", threadH},
		{"tartarus.h", TartarusH}, {"tartarus_wire.h", TartarusWireH},
		{"tartarus_arch.h", TartarusArchH}, {"tartarus_cycles.h", TartarusCyclesH},
	} {
		if err := w.write(f.name, f.text); err != nil {
			return nil, err
		}
	}
	if err := cycleRuntimeAssets(w.write); err != nil {
		return nil, err
	}
	own := carried[len(carried)-1]
	if own.m.EffectiveCompliance() != contract.CompliancePortable {
		if err := w.write("tartarus_u64opt.h", TartarusU64OptH); err != nil {
			return nil, err
		}
	}
	for _, h := range runtimeHeadersOf(carried) {
		text, err := runtimeHeader(h)
		if err != nil {
			return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		if err := w.write(h, text); err != nil {
			return nil, err
		}
	}
	var cFiles []string
	add := func(name, text string) error {
		cFiles = append(cFiles, name)
		return w.write(name, text)
	}
	concurrent, sum, rtmath := false, false, true
	var texts []string
	for _, c := range carried {
		concurrent = concurrent || c.m.Concurrency == "concurrent"
		rtmath = rtmath && c.name != "t_rtmath"
		for _, f := range append(append(append([]carriedFile(nil), c.public...), c.private...), c.sources...) {
			sum = sum || sumF64Call.MatchString(f.text)
			texts = append(texts, f.text)
		}
	}
	if concurrent {
		// CP 5.12: the export ships the sync backend its lane selects.
		if err := w.write("tartarus_sync.h", TartarusSyncH); err != nil {
			return nil, err
		}
		if err := add(syncBackendAsset(opts.Lane)); err != nil {
			return nil, err
		}
	}
	if err := add("tartarus_rt.c", TartarusRuntimeCBase+ExportSiteRuntime); err != nil {
		return nil, err
	}
	if callsRuntimePrinters(texts) && lanes.Facts(opts.Lane).OSBackend == lanes.OSPosix {
		if err := w.write("tartarus_rt_asm.h", tartarus.RtAsmH); err != nil {
			return nil, err
		}
		if err := add("tartarus_rt_assert.c", tartarus.RtAssertC); err != nil {
			return nil, err
		}
	}
	if rtmath {
		if err := add("t_rtmath.c", strings.ReplaceAll(TRtMathC, `#include "t_rtmath.h"`, `#include "tartarus.h"`)); err != nil {
			return nil, err
		}
		// CP 6.11: t_f64_sum lives in its own file, shipped only when the
		// exported code calls it (no floating point in other exports).
		if sum {
			if err := add("t_rtmath_f64.c", strings.ReplaceAll(TRtMathF64C, `#include "t_rtmath.h"`, `#include "tartarus.h"`)); err != nil {
				return nil, err
			}
		}
	}
	return cFiles, nil
}
