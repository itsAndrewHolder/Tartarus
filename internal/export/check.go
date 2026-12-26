package export

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// This file lays an export out for its check (CP 9.13f). Layer 1 judges
// slices, so each slice in the export becomes one again, from the text the
// export wrote: a modular export has its files already, an amalgamated one is
// cut at its marks. What the amalgamation took away (the unused functions of
// a dependency, `static`, #include lines) is put back from the slice; text
// the slice does not have stays in, so Layer 1 judges it too, and a
// declaration the export lost is an error. White space between two
// declarations and a comment the export left out are not compared. The
// runtime's own texts are not slices: they must be the ones Tartarus ships.

func checkError(format string, args ...any) error {
	return &ExportError{RuleID: "T-EXPORT-VERIFY", Err: fmt.Errorf(format, args...)}
}

// token is a comment or a top-level item of C text.
type token struct {
	text       string
	start, end int
	names      []string // the functions and objects it declares
}

var reComment = regexp.MustCompile(`(?s:/\*.*?\*/)|//[^\n]*`)

func tokensOf(src string) []token { return appendTokens(nil, src, 0, len(src)) }

// reLinkageBlock opens the wrapper a header of a tier above Tier 0 may have
// for C++. What it holds are declarations of the file, like the rest.
var reLinkageBlock = regexp.MustCompile(`^extern\s+"C"\s*\{`)

// appendTokens adds the tokens of src[from:to].
func appendTokens(out []token, src string, from, to int) []token {
	// Between two items is white space and comments.
	gap := func(from, to int) {
		for _, c := range reComment.FindAllStringIndex(src[from:to], -1) {
			out = append(out, token{text: src[from+c[0] : from+c[1]], start: from + c[0], end: from + c[1]})
		}
	}
	last := from
	for _, it := range splitTopLevel(src[from:to]) {
		start, end := from+it.start, from+it.end
		gap(last, start)
		last = end
		if open := reLinkageBlock.FindString(src[start:end]); open != "" {
			// The item runs on to the next ';', so find the block's own end.
			inner := start + len(open)
			stop := inner + closing(blankCode(src[inner:to]), '{', '}')
			out = append(out, token{text: open, start: start, end: inner})
			out = appendTokens(out, src, inner, stop)
			return appendTokens(out, src, min(stop+1, to), to)
		}
		out = append(out, token{text: src[start:end], start: start, end: end, names: it.names})
	}
	gap(last, to)
	return out
}

// restorer puts the exported text of one slice back into the slice's files.
type restorer struct {
	files    []carriedFile
	tokens   [][]token
	internal map[string]bool // names the amalgamation made static
	inserts  []map[int][]string
	found    []map[int]bool // the tokens of each file that the export has
	out      []map[int]bool // and those an amalgamation leaves out (leftOut)
	open     string         // an internal name that the export has without static
}

// newRestorer takes a slice's files, the first headers of them headers.
func newRestorer(files []carriedFile, headers int, j *joint, internal map[string]bool) *restorer {
	r := &restorer{files: files, internal: internal}
	for i, f := range files {
		tokens, out := tokensOf(f.text), map[int]bool{}
		drop := leftOut(f.text, i < headers, j)
		for k, t := range tokens {
			out[k] = drop[strings.Count(f.text[:t.start], "\n")]
		}
		r.tokens = append(r.tokens, tokens)
		r.inserts = append(r.inserts, map[int][]string{})
		r.found = append(r.found, map[int]bool{})
		r.out = append(r.out, out)
	}
	return r
}

// lost returns a line of the slice that the export does not have, or "".
// Pruning takes a dependency's unused functions, and then nothing that is
// left refers to the name (refs); an exported slice loses none.
func (r *restorer) lost(refs map[string]bool, own bool) string {
	for f := range r.files {
		for k, t := range r.tokens[f] {
			if r.found[f][k] || r.out[f][k] || strings.HasPrefix(t.text, "/") {
				continue
			}
			if len(t.names) > 0 && !own && !slices.ContainsFunc(t.names, func(n string) bool { return refs[n] }) {
				continue
			}
			line, _, _ := strings.Cut(t.text, "\n")
			return r.files[f].name + ": " + line
		}
	}
	return ""
}

// original undoes the linkage change of an exported token.
func (r *restorer) original(t token) []string {
	rest, ok := strings.CutPrefix(t.text, "static ")
	if !allIn(t.names, r.internal) {
		return []string{t.text}
	}
	if !ok {
		r.open = t.names[0]
		return []string{t.text}
	}
	return []string{rest, "extern " + rest, t.text}
}

// put matches the exported text against files from..to in order. Every token
// of it is either the next such token of a file or new text, which goes in
// right after the last match.
func (r *restorer) put(exported string, from, to int) {
	file, tok := from, 0
	at := 0
	for _, t := range tokensOf(exported) {
		forms := r.original(t)
		found := false
	search:
		for f := file; f < to; f++ {
			k := 0
			if f == file {
				k = tok
			}
			for ; k < len(r.tokens[f]); k++ {
				if r.out[f][k] {
					continue
				}
				for _, form := range forms {
					if r.tokens[f][k].text == form {
						file, tok, at, found = f, k+1, r.tokens[f][k].end, true
						r.found[f][k] = true
						break search
					}
				}
			}
		}
		if !found {
			r.inserts[file][at] = append(r.inserts[file][at], forms[0])
		}
	}
}

// result returns the files with the new text in them.
func (r *restorer) result() []carriedFile {
	out := make([]carriedFile, len(r.files))
	for i, f := range r.files {
		offsets := make([]int, 0, len(r.inserts[i]))
		for at := range r.inserts[i] {
			offsets = append(offsets, at)
		}
		sort.Ints(offsets)
		var b strings.Builder
		last := 0
		for _, at := range offsets {
			b.WriteString(f.text[last:at])
			for _, text := range r.inserts[i][at] {
				b.WriteString("\n\n" + text)
			}
			last = at
		}
		b.WriteString(f.text[last:])
		f.text = b.String()
		out[i] = f
	}
	return out
}

var (
	reSectionMark = regexp.MustCompile(`(?m)^/\* === \[\d+/\d+\] (?:Verified (?:Dependency|Slice): (\S+) \(lock=[0-9a-f]*\)|(Tartarus Runtime)) === \*/$`)
	reFileMark    = regexp.MustCompile(`(?m)^/\* --- (\S+) --- \*/$`)
	reTypesGuard  = regexp.MustCompile(`(?m)^#ifndef (TARTARUS_\w+_H)\n#define (TARTARUS_\w+_H)\n`)
)

// cutHeader takes an amalgamated <slice>.h apart: the types of each slice in
// it by guard, and the slice's own declarations.
func cutHeader(opts Options, slice, text string) (map[string]string, string, error) {
	first, rest, _ := strings.Cut(text, "\n")
	if !strings.HasPrefix(first, "/* @tartarus-export ") {
		return nil, "", checkError("%s.h: line 1 is not the export's stamp", slice)
	}
	guard := "TARTARUS_EXPORT_" + strings.ToUpper(slice) + "_H"
	rest, ok := strings.CutPrefix(rest, fmt.Sprintf("#ifndef %s\n#define %s\n\n#include <stddef.h>\n#include <limits.h>\n\n", guard, guard))
	if !ok {
		return nil, "", checkError("%s.h: the include guard is not the export's", slice)
	}
	rest, ok = strings.CutSuffix(rest, fmt.Sprintf("#endif /* %s */\n", guard))
	if !ok {
		return nil, "", checkError("%s.h: the include guard does not end the file", slice)
	}
	blocks := map[string]string{}
	runtime, err := laneTypeBlocks(opts.Lane)
	if err != nil {
		return nil, "", err
	}
	if rest, ok = strings.CutPrefix(rest, runtime); !ok {
		return nil, "", checkError("%s.h: the runtime's types are not the ones of lane %s", slice, opts.Lane)
	}
	for {
		m := reTypesGuard.FindStringSubmatchIndex(rest)
		if m == nil || strings.TrimSpace(rest[:m[0]]) != "" {
			break
		}
		g := rest[m[2]:m[3]]
		body, after, ok := strings.Cut(rest[m[1]:], "\n#endif /* "+g+" */\n")
		if !ok || rest[m[4]:m[5]] != g {
			return nil, "", checkError("%s.h: the types under %s have no end", slice, g)
		}
		blocks[g] = body
		rest = after
	}
	return blocks, rest, nil
}

// filePart is the text a <slice>.c has from one file.
type filePart struct{ name, text string }

// cutFiles splits a section of <slice>.c at its file marks and returns the
// text before the first. names are the files a mark can name; any other
// comment of that form is the slice's own.
func cutFiles(section string, names map[string]bool) ([]filePart, string, error) {
	var out []filePart
	seen := map[string]bool{}
	marks := slices.DeleteFunc(reFileMark.FindAllStringSubmatchIndex(section, -1), func(m []int) bool { return !names[section[m[2]:m[3]]] })
	if marks == nil {
		return out, section, nil
	}
	for i, m := range marks {
		end := len(section)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		name := section[m[2]:m[3]]
		if seen[name] {
			return nil, "", checkError("the comment /* --- %s --- */ is the export's mark of a file, and it is there twice: reword the slice's own", name)
		}
		seen[name] = true
		out = append(out, filePart{name, section[m[1]:end]})
	}
	return out, section[:marks[0][0]], nil
}

// cutAmalgam returns the slices of an amalgamated export as their files, with
// the text the export has for them.
func (opts Options) cutAmalgam(own *carriedSlice, deps []*carriedSlice, h, c string) ([]*carriedSlice, error) {
	name := own.m.Name
	blocks, protos, err := cutHeader(opts, name, h)
	if err != nil {
		return nil, err
	}
	carried := append(append([]*carriedSlice(nil), deps...), own)
	marks := reSectionMark.FindAllStringSubmatchIndex(c, -1)
	if len(marks) != len(carried)+1 || marks[0][4] < 0 {
		return nil, checkError("%s.c: %d section marks, want the runtime and %d slices", name, len(marks), len(carried))
	}
	if first, rest, _ := strings.Cut(c[:marks[0][0]], "\n"); !strings.HasPrefix(first, "/* @tartarus-export ") ||
		strings.TrimSpace(rest) != fmt.Sprintf("#include %q", name+".h") {
		return nil, checkError("%s.c: text before the first mark", name)
	}
	if err := opts.checkRuntimeSection(carried, c[marks[0][1]:marks[1][0]]); err != nil {
		return nil, err
	}
	refs, joined := map[string]bool{}, newJoint(carried)
	for _, it := range splitTopLevel(c) {
		for id := range it.refs {
			refs[id] = true
		}
	}
	var out []*carriedSlice
	for i, s := range carried {
		m := marks[i+1]
		if m[2] < 0 || c[m[2]:m[3]] != s.name {
			return nil, checkError("%s.c: section %d is not %s", name, i+2, s.name)
		}
		end := len(c)
		if i+2 < len(marks) {
			end = marks[i+2][0]
		}
		parts, before, err := cutFiles(c[m[1]:end], fileNames([]*carriedSlice{s}))
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(before) != "" {
			return nil, checkError("%s.c: text of %s before its first file mark", name, s.name)
		}
		files := map[string]string{}
		for _, p := range parts {
			files[p.name] = p.text
		}
		internal := map[string]bool{}
		if s != own {
			internal = s.internalNames()
		}
		all := append(append(append([]carriedFile(nil), s.public...), s.private...), s.sources...)
		r := newRestorer(all, len(s.public)+len(s.private), joined, internal)
		nPublic := len(s.public)
		if types, ok := blocks[typesGuard(s.name)]; ok {
			r.put(types, 0, nPublic)
			delete(blocks, typesGuard(s.name))
		}
		if s == own {
			r.put(protos, 0, nPublic)
		} else if text, ok := files[filepath.Base(s.m.Header)]; ok {
			// Types and declarations are two runs, each in the headers' order.
			types, decls := splitTypes(text)
			r.put(types, 0, nPublic)
			r.put(decls, 0, nPublic)
			delete(files, filepath.Base(s.m.Header))
		}
		for k := nPublic; k < len(all); k++ {
			if text, ok := files[all[k].name]; ok {
				r.put(text, k, k+1)
				delete(files, all[k].name)
			}
		}
		for f := range files {
			return nil, checkError("%s.c: the text of %s of %s has no place", name, f, s.name)
		}
		if r.open != "" {
			return nil, checkError("%s.c: %s of %s is not static", name, r.open, s.name)
		}
		if text := r.lost(refs, s == own); text != "" {
			return nil, checkError("the export lost this text of %s: %s", s.name, text)
		}
		back := *s
		got := r.result()
		back.public, back.private, back.sources = got[:nPublic], got[nPublic:nPublic+len(s.private)], got[nPublic+len(s.private):]
		out = append(out, &back)
	}
	for g := range blocks {
		return nil, checkError("%s.h: %s belongs to no slice of the export", name, g)
	}
	return out, nil
}

// splitTypes separates a dependency header's types from the declarations
// that follow them.
func splitTypes(text string) (string, string) {
	end := 0
	for _, it := range splitTopLevel(text) {
		if it.declaresType() {
			end = it.end
		}
	}
	return text[:end], text[end:]
}

// checkRuntimeSection compares the runtime part of <slice>.c with the texts
// Tartarus ships: every declaration and comment must be one of theirs.
func (opts Options) checkRuntimeSection(carried []*carriedSlice, section string) error {
	pieces, err := runtimePieces(opts.Lane, carried)
	if err != nil {
		return err
	}
	shipped := map[string]bool{}
	for _, p := range pieces {
		for _, t := range tokensOf(p.includes + p.text) {
			shipped[t.text] = true
		}
	}
	for _, t := range tokensOf(section) {
		if !shipped[t.text] {
			line, _, _ := strings.Cut(t.text, "\n")
			return checkError("the runtime part of the export has text that Tartarus does not ship: %s", line)
		}
	}
	return nil
}

// readExported returns an exported file without the non-portable banner that
// a slice above Tier 0 has in every file (CP 3.11).
func (opts Options) readExported(name string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(opts.OutDir, name))
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	banner := opts.banner
	if strings.HasSuffix(name, ".asm") && banner != "" {
		banner = dosExportBanner(banner)
	}
	return strings.Replace(string(raw), banner, "", 1), nil
}

// cutModular returns the slices of a modular export with the files it wrote,
// and compares every other file with the runtime Tartarus ships.
func (opts Options) cutModular(carried []*carriedSlice, files []string) ([]*carriedSlice, error) {
	owner := map[string]bool{}
	var out []*carriedSlice
	for _, s := range carried {
		back := *s
		for _, list := range []*[]carriedFile{&back.public, &back.private, &back.sources} {
			copied := append([]carriedFile(nil), *list...)
			for i := range copied {
				text, err := opts.readExported(copied[i].name)
				if err != nil {
					return nil, err
				}
				copied[i].text = text
				owner[copied[i].name] = true
			}
			*list = copied
		}
		out = append(out, &back)
	}
	tmp, err := os.MkdirTemp("", "tartarus-export-runtime-*")
	if err != nil {
		return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	defer os.RemoveAll(tmp)
	w := newWriter(tmp)
	if _, err := opts.writeRuntime(w, carried); err != nil {
		return nil, err
	}
	for _, name := range files {
		if owner[name] || strings.HasSuffix(name, ".hpp") || name == "README.md" || isAsmFile(name) {
			continue
		}
		text, err := opts.readExported(name)
		if err != nil {
			return nil, err
		}
		if want, ok := w.texts[name]; !ok || text != want {
			return nil, checkError("%s is not the runtime file Tartarus ships", name)
		}
	}
	return out, nil
}

func isAsmFile(name string) bool {
	return !strings.HasPrefix(name, "arch/") && contract.IsAsmSource(name)
}

// cutAsm puts the exported assembly back into the slices, without its stamp,
// and compares the runtime's assembly and each chooser with the shipped text.
func (opts Options) cutAsm(ver string, carried []*carriedSlice, files []string) error {
	shipped := map[string]string{}
	rt, err := runtimeAsm(lanes.Facts(opts.Lane))
	if err != nil {
		return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	for _, f := range rt {
		shipped[f.name] = f.text
	}
	choosers := map[string]bool{}
	for _, name := range files {
		if !isAsmFile(name) {
			continue
		}
		raw, err := opts.readExported(name)
		if err != nil {
			return err
		}
		stamp, text, _ := strings.Cut(raw, "\n")
		if !strings.Contains(stamp, "@tartarus-export version="+ver+" ") {
			return checkError("%s: line 1 is not the export's stamp", name)
		}
		if strings.HasSuffix(name, "_asm.S") && !strings.HasPrefix(name, AsmDir+"/") {
			choosers[name] = true
			continue
		}
		found := false
		for _, s := range carried {
			copied := append([]carriedFile(nil), s.asm...)
			for i := range copied {
				if copied[i].name != path.Base(name) {
					continue
				}
				if strings.HasPrefix(copied[i].rel, contract.TreeSourcePrefix) && copied[i].text != text {
					return checkError("%s is not the file Tartarus ships", name)
				}
				copied[i].text = text
				found = true
			}
			s.asm = copied
		}
		if !found && shipped[path.Base(name)] != text {
			return checkError("%s is neither a slice's file nor the runtime's", name)
		}
	}
	for name := range choosers {
		raw, err := opts.readExported(name)
		if err != nil {
			return err
		}
		same := false
		for _, g := range opts.asmGroups(ver, carried, rt) {
			if g.chooserName() != name {
				continue
			}
			want, err := g.chooser("/* " + g.stamp + " */\n")
			if err != nil {
				return asmError("%w", err)
			}
			same = same || raw == want
		}
		if !same {
			return checkError("%s does not choose between the files of the export", name)
		}
	}
	return nil
}

// stage lays the export out in dir and returns the plan of its check.
func (opts Options) stage(dir, ver string, own *carriedSlice, deps []*carriedSlice, files, cFiles []string) (exportcheck.Plan, error) {
	var plan exportcheck.Plan
	carried := append(append([]*carriedSlice(nil), deps...), own)
	cxx := contract.IsCxxTier(own.m.EffectiveCompliance())
	// The C99 consumer header is no Tier 0 artifact (CP 5.11, Rule 8.14), and
	// adopted code is judged by its ratchet, not by Layer 1.
	if !opts.inlineC99 && own.m.Mode != contract.ModeAdopted {
		var back []*carriedSlice
		var err error
		if opts.Modular {
			back, err = opts.cutModular(carried, files)
		} else {
			var h, c string
			if h, err = opts.readExported(own.m.Name + ".h"); err == nil {
				if c, err = opts.readExported(own.m.Name + ".c"); err == nil {
					back, err = opts.cutAmalgam(own, deps, h, c)
				}
			}
		}
		if err != nil {
			return plan, err
		}
		if err := opts.cutAsm(ver, back, files); err != nil {
			return plan, err
		}
		if plan.Units, err = stageUnits(filepath.Join(dir, exportcheck.UnitsDir), opts.Lane, back); err != nil {
			return plan, err
		}
	}
	if len(plan.Units) > 0 && !cxx && !laneBuildsOnHost(opts.Lane) {
		// The host's compiler did not see this lane's text; the lane's does.
		if err := opts.copyExport(dir, files); err != nil {
			return plan, err
		}
		plan.Compile = &exportcheck.Compile{Lane: opts.Lane, Unit: own.name}
		for _, f := range cFiles {
			if strings.HasSuffix(f, ".c") {
				plan.Compile.Files = append(plan.Compile.Files, path.Join("export", f))
			}
		}
	}
	if !cxx && laneBuildsOnHost(opts.Lane) {
		var err error
		if plan.Programs, err = opts.stagePrograms(dir, ver, own, deps, files, cFiles); err != nil {
			return plan, err
		}
	}
	raw, err := json.MarshalIndent(plan, "", " ")
	if err != nil {
		return plan, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	return plan, writeUnder(dir, exportcheck.PlanFile, string(raw))
}

func writeUnder(dir, name, text string) error { return newWriter(dir).write(name, text) }

// copyExport puts the exported files into the staged directory.
func (opts Options) copyExport(dir string, files []string) error {
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(opts.OutDir, f))
		if err != nil {
			return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		if err := writeUnder(filepath.Join(dir, "export"), f, string(raw)); err != nil {
			return err
		}
	}
	return nil
}

// laneTests returns the slice's tests that its lane builds.
func laneTests(lane string, m *contract.Manifest) []string {
	var out []string
	for _, t := range m.Tests {
		if m.SourceOnLane(t, lane) {
			out = append(out, t)
		}
	}
	return out
}

// testExtras returns the files, headers of the export apart, that the slice's
// tests include, by the slice that has them.
func testExtras(lane string, own *carriedSlice, carried []*carriedSlice) (map[*carriedSlice][]carriedFile, error) {
	known := map[string]bool{}
	for _, s := range carried {
		for _, f := range s.public {
			known[f.name] = true
		}
	}
	for _, f := range own.private {
		known[f.name] = true
	}
	order := []*carriedSlice{own}
	for _, s := range carried {
		if s.name != own.name {
			order = append(order, s)
		}
	}
	out := map[*carriedSlice][]carriedFile{}
	seen := map[string]bool{}
	// visit follows the includes of text, the file rel of slice from. A name
	// is looked for beside the file first, then in each slice's own folder.
	var visit func(from *carriedSlice, rel, text string)
	visit = func(from *carriedSlice, rel, text string) {
		for _, inc := range includedNames(text) {
			if strings.HasPrefix(inc, "tartarus") {
				continue
			}
			type place struct {
				s   *carriedSlice
				rel string
			}
			places := []place{{from, path.Join(path.Dir(filepath.ToSlash(rel)), inc)}}
			for _, s := range order {
				places = append(places, place{s, path.Clean(inc)})
			}
			for _, p := range places {
				if strings.HasPrefix(p.rel, "../") {
					continue // not a file of this slice
				}
				if known[path.Base(p.rel)] && p.s.carries(p.rel) {
					break
				}
				raw, err := os.ReadFile(filepath.Join(p.s.dir, filepath.FromSlash(p.rel)))
				if err != nil {
					continue
				}
				if id := p.s.name + "/" + p.rel; !seen[id] {
					seen[id] = true
					out[p.s] = append(out[p.s], carriedFile{rel: p.rel, name: path.Base(p.rel), text: string(raw)})
					visit(p.s, p.rel, string(raw))
				}
				break
			}
		}
	}
	for _, t := range laneTests(lane, own.m) {
		raw, err := os.ReadFile(filepath.Join(own.dir, t))
		if err != nil {
			return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		visit(own, t, string(raw))
	}
	return out, nil
}

// carries reports whether rel is a header of the slice that its export has.
func (c *carriedSlice) carries(rel string) bool {
	return slices.ContainsFunc(append(append([]carriedFile(nil), c.public...), c.private...),
		func(f carriedFile) bool { return f.rel == rel })
}

// stageUnits writes one directory for each slice: its exported files, its
// tests and its manifest, reduced to what the export carries. Every file has
// its place in the slice, so the paths in it and in the manifest hold.
func stageUnits(dir, lane string, carried []*carriedSlice) ([]exportcheck.Unit, error) {
	writers := map[string]*fileWriter{}
	for _, s := range carried {
		writers[s.name] = newWriter(filepath.Join(dir, s.name))
	}
	var units []exportcheck.Unit
	digests := map[string]string{}
	for _, s := range carried {
		w := writers[s.name]
		for _, f := range append(append(append(append([]carriedFile(nil), s.public...), s.private...), s.sources...), s.asm...) {
			if strings.HasPrefix(f.rel, contract.TreeSourcePrefix) {
				continue // the image has the arch tree, and cutAsm compared it
			}
			if err := w.write(f.rel, f.text); err != nil {
				return nil, err
			}
		}
		tests := laneTests(lane, s.m)
		for _, t := range tests {
			raw, err := os.ReadFile(filepath.Join(s.dir, t))
			if err != nil {
				return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
			}
			if err := w.write(filepath.ToSlash(filepath.Clean(t)), string(raw)); err != nil {
				return nil, err
			}
		}
		extras, err := testExtras(lane, s, carried)
		if err != nil {
			return nil, err
		}
		for from, list := range extras {
			for _, f := range list {
				if err := writers[from.name].write(f.rel, f.text); err != nil {
					return nil, err
				}
			}
		}
		text, err := unitManifest(s, tests)
		if err != nil {
			return nil, err
		}
		if err := w.write(contract.ManifestFilename, text); err != nil {
			return nil, err
		}
		deps, err := contract.ResolveDeps(s.dir, s.m)
		if err != nil {
			return nil, depRuleError("T-EXPORT-DEPS", err)
		}
		u := exportcheck.Unit{Name: s.name}
		for _, d := range deps {
			u.Deps = append(u.Deps, d.Name)
		}
		units = append(units, u)
	}
	for i := range units {
		u := &units[i]
		h := sha256.New()
		w := writers[u.Name]
		names := append([]string(nil), w.files...)
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(h, "%s %d\n%s", n, len(w.texts[n]), w.texts[n])
		}
		for _, d := range u.Deps {
			fmt.Fprintf(h, "dep %s %s\n", d, digests[d])
		}
		u.Digest = hex.EncodeToString(h.Sum(nil))
		digests[u.Name] = u.Digest
	}
	return units, nil
}

// unitManifest is the slice's own manifest for the files the export carries:
// no proof, benchmark or fuzz entry (none is exported), everything Layer 1
// judges by unchanged. A generated entry stays for the outputs the export
// carries: it says which headers are public.
// The number of amendments stays behind too: nobody amends the copy, and its
// highest value depends on the number of files, of which one lane has fewer.
func unitManifest(s *carriedSlice, tests []string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(s.dir, contract.ManifestFilename))
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	var man map[string]json.RawMessage
	if err := json.Unmarshal(raw, &man); err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-MANIFEST", Err: err}
	}
	set := func(key string, v any) {
		b, _ := json.Marshal(v) // strings and maps of strings always encode
		man[key] = b
	}
	for _, k := range []string{"tree_sources", "formal_models", "benches", "bench_oracle", "spill",
		"negative_probes", "exec_oracle", "clean_room", "size_budget", "legacy_oracle", "proof_gaps", "asm_writes", "max_amendments"} {
		delete(man, k)
	}
	has := map[string]bool{}
	sources := []string{}
	for _, f := range append(append([]carriedFile(nil), s.sources...), s.asm...) {
		if strings.HasPrefix(f.rel, contract.TreeSourcePrefix) {
			continue // the image has the arch tree
		}
		sources = append(sources, f.rel)
		has[f.rel] = true
	}
	for _, h := range append(append([]carriedFile(nil), s.public...), s.private...) {
		has[h.rel] = true
	}
	for _, t := range tests {
		has[filepath.ToSlash(filepath.Clean(t))] = true
	}
	generated := []contract.GeneratedEntry{}
	for _, g := range s.m.Generated {
		var outputs []string
		for _, o := range g.Outputs {
			if has[filepath.ToSlash(filepath.Clean(o))] {
				outputs = append(outputs, o)
			}
		}
		if len(outputs) > 0 {
			g.Outputs = outputs
			generated = append(generated, g)
		}
	}
	delete(man, "generated")
	if len(generated) > 0 {
		set("generated", generated)
	}
	set("sources", sources)
	set("tests", append([]string{}, tests...))
	set("formal_harnesses", []string{})
	// The export is one lane's: the files it carries are one build.
	delete(man, "source_when")
	exits := map[string]int{}
	for t, code := range s.m.TestExit {
		if has[filepath.ToSlash(filepath.Clean(t))] {
			exits[t] = code
		}
	}
	delete(man, "test_exit")
	if len(exits) > 0 {
		set("test_exit", exits)
	}
	out, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-MANIFEST", Err: err}
	}
	return string(out) + "\n", nil
}

// stagePrograms lays out the slice's tests beside the export and returns how
// a plain cc builds each: the test, the exported C and the assembly choosers.
// A test may use more than the slice's API. In the amalgamated form it then
// gets the runtime, and a dependency's functions from that dependency's own
// export, as any user of both would.
func (opts Options) stagePrograms(dir, ver string, own *carriedSlice, deps []*carriedSlice, files, cFiles []string) ([]exportcheck.Program, error) {
	carried := append(append([]*carriedSlice(nil), deps...), own)
	if err := opts.copyExport(dir, files); err != nil {
		return nil, err
	}
	args := []string{}
	if opts.Std != "c89" { // C89 text is built as a plain cc reads it
		args = append(args, "-std="+opts.Std)
	}
	if contract.UsesSync(own.m, opts.resolved) {
		args = append(args, "-pthread")
	}
	// The export first: a header's stand-in under tests/ includes the export's.
	args = append(args, "-Iexport", "-Itests")
	tests := newWriter(filepath.Join(dir, "tests"))
	var testText []string
	names := laneTests(opts.Lane, own.m)
	for _, t := range names {
		raw, err := os.ReadFile(filepath.Join(own.dir, t))
		if err != nil {
			return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		if err := tests.write(filepath.ToSlash(filepath.Clean(t)), string(raw)); err != nil {
			return nil, err
		}
		testText = append(testText, string(raw))
	}
	// A test in a folder of its own may write "../aa.h".
	for _, f := range own.public {
		name := f.name
		if !opts.Modular {
			name = own.m.Name + ".h"
		}
		if err := tests.write(f.rel, fmt.Sprintf("#include <%s>\n", name)); err != nil {
			return nil, err
		}
	}
	extras, err := testExtras(opts.Lane, own, carried)
	if err != nil {
		return nil, err
	}
	for _, list := range extras {
		for _, f := range list {
			if err := tests.write(f.rel, f.text); err != nil {
				return nil, err
			}
			testText = append(testText, f.text)
		}
	}
	var link []string
	before := "" // what a test's own includes no longer bring in
	for _, f := range cFiles {
		link = append(link, path.Join("export", f))
	}
	if !opts.Modular {
		more, err := opts.stageAmalgamSupport(dir, ver, own, deps, testText, tests, link)
		if err != nil {
			return nil, err
		}
		args = append(args, "-Ideps", "-Isupport")
		link, before = more.link, more.include
	}
	var out []exportcheck.Program
	for _, t := range names {
		rel := filepath.ToSlash(filepath.Clean(t))
		p := exportcheck.Program{Name: rel, Exit: own.m.TestExit[t]}
		main := path.Join("tests", rel)
		if before != "" {
			with := path.Join(path.Dir(rel), "with_"+path.Base(rel))
			main = path.Join("tests", with)
			if err := tests.write(with, before+fmt.Sprintf("#include %q\n", path.Base(rel))); err != nil {
				return nil, err
			}
		}
		p.Args = append(append(append(p.Args, args...), main), link...)
		out = append(out, p)
	}
	return out, nil
}

// amalgamSupport is what a test of an amalgamated export gets beside it: the
// #include lines its own headers stood for, and the files to build.
type amalgamSupport struct {
	include string
	link    []string
}

// stageAmalgamSupport writes what a test of an amalgamated export needs
// beside it, and returns the build arguments.
func (opts Options) stageAmalgamSupport(dir, ver string, own *carriedSlice, deps []*carriedSlice, testText []string, tests *fileWriter, link []string) (amalgamSupport, error) {
	out := amalgamSupport{link: link, include: "#include \"tartarus.h\"\n"}
	carried := append(append([]*carriedSlice(nil), deps...), own)
	support := newWriter(filepath.Join(dir, "support"))
	runtimeC, err := opts.writeRuntime(support, carried)
	if err != nil {
		return out, err
	}
	printers := callsRuntimePrinters(testText)
	for _, f := range runtimeC {
		if f != "tartarus_rt_assert.c" || printers {
			out.link = append(out.link, path.Join("support", f))
		}
	}
	// A private header the tests include, and a slice's second header, which
	// the amalgamated one contains.
	for _, f := range own.private {
		if err := tests.write(f.rel, f.text); err != nil {
			return out, err
		}
	}
	for _, s := range deps {
		for _, f := range s.public {
			if f.name != s.name+".h" {
				if err := tests.write(f.name, fmt.Sprintf("#include %q\n", s.name+".h")); err != nil {
					return out, err
				}
			}
		}
	}
	used := identsOf(testText...)
	included := map[string]bool{}
	for _, t := range testText {
		for _, n := range includedNames(t) {
			included[n] = true
		}
	}
	inHeader := embeddedInHeader(own, deps)
	linked := map[string]bool{}
	for _, l := range out.link {
		linked[path.Base(l)] = true
	}
	for i, d := range deps {
		need := inHeader[d.name]
		for _, h := range d.public {
			need = need || included[h.name]
		}
		for _, n := range d.api().funcs {
			need = need || used[n]
		}
		if !need {
			continue
		}
		// Its own dependencies come before it in the list.
		theirs := map[string]bool{}
		resolved, err := contract.ResolveDeps(d.dir, d.m)
		if err != nil {
			return out, depRuleError("T-EXPORT-DEPS", err)
		}
		for _, r := range resolved {
			theirs[r.Name] = true
		}
		var sub []*carriedSlice
		for _, o := range deps[:i] {
			if theirs[o.name] {
				sub = append(sub, o)
			}
		}
		o := opts
		o.SliceDir, o.OutDir, o.Restrict, o.inlineC99 = d.dir, filepath.Join(dir, "deps"), false, false
		_, build, err := exportAmalgamated(o, ver, d, sub, nil)
		if err != nil {
			return out, err
		}
		if inHeader[d.name] {
			out.include += fmt.Sprintf("#include %q\n", d.name+".h")
		}
		for _, f := range build {
			// An assembly file two exports share is linked once.
			if !linked[f] {
				linked[f] = true
				out.link = append(out.link, path.Join("deps", f))
			}
		}
	}
	return out, nil
}
