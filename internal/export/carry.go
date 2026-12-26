package export

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	tartarus "github.com/itsAndrewHolder/Tartarus"
	"github.com/itsAndrewHolder/Tartarus/arch"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// carriedFile (CP 9.13f) is one file of a slice that an export carries.
type carriedFile struct {
	rel  string // path in the slice, or arch/... for a tree source
	name string // base name: an export is flat
	text string // the text the export starts from (asserts already lowered)
}

// carriedSlice is everything an export takes from one slice.
type carriedSlice struct {
	name    string
	dir     string
	m       *contract.Manifest
	lock    string
	public  []carriedFile // the slice's API: its header and its generated headers, includes first
	private []carriedFile // headers only its sources include, includes first
	sources []carriedFile // the C sources of the export's lane
	asm     []carriedFile // assembly, one file for each machine
	runtime []string      // tartarus*.h files it includes beyond the ones every export carries
	// asmNames are the functions and objects its assembly defines, on any
	// lane: a name the lane has no file for must be refused, not forgotten.
	asmNames map[string]bool
}

// files are the C files of the slice, headers first.
func (c *carriedSlice) files() []carriedFile {
	return append(append(append([]carriedFile(nil), c.public...), c.private...), c.sources...)
}

// baseRuntimeHeaders are the runtime headers every export carries.
var baseRuntimeHeaders = map[string]bool{
	"tartarus.h": true, "tartarus_types.h": true, "tartarus_sys.h": true,
	"tartarus_thread.h": true, "tartarus_sync.h": true, "tartarus_wire.h": true,
}

var reAnyInclude = regexp.MustCompile(`^#[ \t]*include[ \t]*[<"]([^>"]+)[>"]`)

// includedNames returns the names src includes, comments ignored.
func includedNames(src string) []string {
	var out []string
	code := strings.Split(blankCode(src), "\n")
	for i, line := range strings.Split(src, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(code[i]), "#") {
			continue
		}
		if m := reAnyInclude.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

var reQuotedPath = regexp.MustCompile(`(?m)^([ \t]*#[ \t]*include[ \t]*")[^"\n]*/([^"/\n]+)"`)

// flatIncludes writes #include "../internal/x.h" as "x.h" when x.h is one of
// names: an export is one flat directory.
func flatIncludes(text string, names map[string]string) string {
	return reQuotedPath.ReplaceAllStringFunc(text, func(line string) string {
		m := reQuotedPath.FindStringSubmatch(line)
		if names[m[2]] == "" {
			return line
		}
		return m[1] + m[2] + `"`
	})
}

// carry collects what the export takes from one slice for its lane.
func (opts Options) carry(name, dir string, m *contract.Manifest, lock string) (*carriedSlice, error) {
	c := &carriedSlice{name: name, dir: dir, m: m, lock: lock, asmNames: map[string]bool{}}
	facts := lanes.Facts(opts.Lane)
	seen := map[string]bool{}
	runtime := map[string]bool{}
	bases := map[string]string{}
	read := func(rel string) (carriedFile, error) {
		raw, err := opts.readSource(dir, name, rel)
		if err != nil {
			return carriedFile{}, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		f := carriedFile{rel: filepath.ToSlash(filepath.Clean(rel)), name: filepath.Base(rel), text: text}
		if other, ok := bases[f.name]; ok && other != f.rel {
			return f, &ExportError{RuleID: "T-EXPORT-IO", Err: fmt.Errorf("%s: %s and %s have the same file name, and an export is one flat directory", name, other, f.rel)}
		}
		bases[f.name] = f.rel
		return f, nil
	}
	// headersOf adds the slice's own headers that text (the file rel)
	// includes to dst, each after the headers it includes itself.
	var visit func(rel string, dst *[]carriedFile) error
	headersOf := func(rel, text string, dst *[]carriedFile) error {
		for _, inc := range includedNames(text) {
			if strings.HasPrefix(inc, "tartarus") {
				if !baseRuntimeHeaders[inc] && !runtime[inc] {
					runtime[inc] = true
					c.runtime = append(c.runtime, inc)
				}
				continue
			}
			own := filepath.Join(filepath.Dir(rel), inc)
			if st, err := os.Stat(filepath.Join(dir, own)); err != nil || st.IsDir() {
				continue // a dependency's header or the compiler's
			}
			if err := visit(own, dst); err != nil {
				return err
			}
		}
		return nil
	}
	visit = func(rel string, dst *[]carriedFile) error {
		key := filepath.ToSlash(filepath.Clean(rel))
		if seen[key] {
			return nil
		}
		seen[key] = true
		f, err := read(rel)
		if err != nil {
			return err
		}
		if err := headersOf(rel, f.text, dst); err != nil {
			return err
		}
		*dst = append(*dst, f)
		return nil
	}
	for _, h := range append([]string{m.Header}, m.GeneratedHeaders()...) {
		if err := visit(h, &c.public); err != nil {
			return nil, err
		}
	}
	for _, s := range m.AllSources() {
		if !contract.IsAsmSource(s) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, s))
		if err != nil {
			return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		for _, n := range asmDefines(string(raw)) {
			c.asmNames[n] = true
		}
	}
	// CP 6.5: only the backend sources the target lane selects (source_when).
	for _, s := range m.SourcesForLane(opts.Lane) {
		if contract.IsAsmSource(s) {
			if laneAssembles(facts, s) {
				f, err := read(s)
				if err != nil {
					return nil, err
				}
				c.asm = append(c.asm, f)
			}
			continue
		}
		if contract.IsGeneratedHeaderExt(s) {
			continue
		}
		f, err := read(s)
		if err != nil {
			return nil, err
		}
		if err := headersOf(s, f.text, &c.private); err != nil {
			return nil, err
		}
		c.sources = append(c.sources, f)
	}
	for _, d := range opts.resolved {
		h := filepath.Base(d.Manifest.Header)
		if _, own := bases[h]; !own {
			bases[h] = h
		}
	}
	for _, files := range [][]carriedFile{c.public, c.private, c.sources} {
		for i := range files {
			files[i].text = flatIncludes(files[i].text, bases)
		}
	}
	// CP 7.13: the lane's tree sources (arch/), from the arch tree built into
	// Tartarus.
	for _, t := range m.TreeSourcesForLaneFacts(facts) {
		if !laneAssembles(facts, t) {
			continue
		}
		raw, err := contract.TreeSourceBytes(t)
		if err != nil {
			return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		c.asm = append(c.asm, carriedFile{rel: t, name: path.Base(t), text: string(raw)})
	}
	return c, nil
}

// laneAssembles reports whether a build for lane l can use assembly file s:
// a DOS lane reads the .asm file of its convention, every other lane .S files.
func laneAssembles(l lanes.Lane, s string) bool {
	if contract.IsDOSArch(l.AsmArch) {
		return contract.AsmArch(s) == l.AsmArch
	}
	return !strings.HasSuffix(s, ".asm")
}

// runtimeAsm returns the runtime's own assembly for the lane: one file for
// each Linux CPU, empty for a lane that is not Linux.
func runtimeAsm(l lanes.Lane) ([]carriedFile, error) {
	if l.OSBackend != lanes.OSPosix {
		return nil, nil
	}
	names, err := fs.Glob(arch.TreeSources, "linux/*.S")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []carriedFile
	for _, n := range names {
		raw, err := fs.ReadFile(arch.TreeSources, n)
		if err != nil {
			return nil, err
		}
		out = append(out, carriedFile{rel: contract.TreeSourcePrefix + n, name: path.Base(n), text: string(raw)})
	}
	return out, nil
}

// asmMachine is the preprocessor condition under which a compiler builds for
// an assembly arch token, with the calling convention its files are written
// for (Windows passes x86-64 arguments in other registers) and its byte order.
var asmMachine = map[string]string{
	"x86_64":  "defined(__x86_64__) && !defined(__ILP32__) && !defined(_WIN32) && !defined(__CYGWIN__)",
	"i386":    "defined(__i386__) && !defined(_WIN32) && !defined(__CYGWIN__)",
	"sparc":   "defined(__sparc__) && !defined(__arch64__)",
	"sparc64": "defined(__sparc__) && defined(__arch64__)",
	"aarch64": "defined(__aarch64__) && !defined(__ILP32__) && !defined(__AARCH64EB__) && !defined(_WIN32)",
	"riscv64": "defined(__riscv) && (__riscv_xlen == 64)",
	"thumb":   "defined(__thumb__) && !defined(__ARMEB__)",
}

// asmGroup is the assembly of one name, a file for each machine.
type asmGroup struct {
	stem    string // "t_atomic" of t_atomic.x86_64.S
	stamp   string // where it comes from, for line 1 of its files
	files   []carriedFile
	symbols map[string]bool
}

var reAsmSymbols = regexp.MustCompile(`@tartarus-asm\s[^\n]*?symbols=([A-Za-z0-9_,]+)`)

// asmDefines returns the names an assembly file says it defines.
func asmDefines(text string) []string {
	m := reAsmSymbols.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	return strings.Split(m[1], ",")
}

// asmStem is a file's name without its machine: "t_atomic" of
// t_atomic.x86_64.S.
func asmStem(name string) string {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	return strings.TrimSuffix(stem, "."+contract.AsmArch(name))
}

// asmComment is the character that starts a comment in a machine's assembly,
// beside the ones C has.
var asmComment = map[string]string{
	"x86_64": "#", "i386": "#", "riscv64": "#", "sparc": "!", "sparc64": "!", "thumb": "@",
	lanes.AsmArchDOS16: ";", lanes.AsmArchDOS32: ";",
}

// asmNaming are the directives that name a symbol without reaching it. Any
// other directive can hold an address (.word, .quad, .set).
var asmNaming = nameSet(".globl", ".global", ".type", ".size", ".hidden", ".weak", ".local", ".section", ".pushsection", ".file", ".ident")

// asmUses returns the names in the operands of an assembly file: the
// functions and objects that its instructions and its data reach.
func asmUses(f carriedFile) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(blankCode(f.text), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			// A macro can hold the name an instruction reaches.
			if m := reDefine.FindString(strings.TrimSpace(line)); m != "" {
				for _, id := range reIdent.FindAllString(strings.TrimSpace(line)[len(m):], -1) {
					out[id] = true
				}
			}
			continue
		}
		if c := asmComment[contract.AsmArch(f.name)]; c != "" {
			line, _, _ = strings.Cut(line, c)
		}
		for _, stmt := range strings.Split(line, ";") {
			fields := strings.Fields(stmt)
			for len(fields) > 0 && strings.HasSuffix(fields[0], ":") {
				fields = fields[1:]
			}
			if len(fields) < 2 || asmNaming[fields[0]] {
				continue
			}
			for _, id := range reIdent.FindAllString(strings.Join(fields[1:], " "), -1) {
				out[id] = true
			}
		}
	}
	return out
}

// groupAsm groups files by stem, in order of first appearance.
func groupAsm(stamp string, files []carriedFile) []*asmGroup {
	var out []*asmGroup
	byStem := map[string]*asmGroup{}
	for _, f := range files {
		g := byStem[asmStem(f.name)]
		if g == nil {
			g = &asmGroup{stem: asmStem(f.name), stamp: stamp, symbols: map[string]bool{}}
			byStem[g.stem] = g
			out = append(out, g)
		}
		g.files = append(g.files, f)
		for _, s := range asmDefines(f.text) {
			g.symbols[s] = true
		}
	}
	return out
}

// AsmDir is the export's folder for the machines' own assembly files; the
// file beside the C files includes the right one.
const AsmDir = "asm"

// chooserName is the one file of g a build compiles.
func (g *asmGroup) chooserName() string { return g.stem + "_asm.S" }

// chooser is the text of that file: it picks the machine the compiler builds
// for and stops with a clear message when there is none (CP 9.13f).
func (g *asmGroup) chooser(stamp string) (string, error) {
	var b strings.Builder
	b.WriteString(stamp)
	fmt.Fprintf(&b, "/* The assembly of %s: compile this file beside the C files. It takes the\n"+
		" * file of the machine the compiler builds for from %s/. */\n", g.stem, AsmDir)
	word := "#if"
	var machines []string
	for _, f := range g.files {
		a := contract.AsmArch(f.name)
		cond, ok := asmMachine[a]
		if !ok {
			return "", fmt.Errorf("%s: no compiler test for machine %q", f.name, a)
		}
		if strings.HasPrefix(f.rel, contract.TreeSourcePrefix+"linux/") {
			cond = "defined(__linux__) && " + cond
			a = "Linux " + a
		}
		fmt.Fprintf(&b, "%s %s\n#include \"%s/%s\"\n", word, cond, AsmDir, f.name)
		word = "#elif"
		machines = append(machines, a)
	}
	fmt.Fprintf(&b, "#else\n#error \"%s has no assembly for this machine; it has: %s\"\n#endif\n",
		g.stem, strings.Join(machines, ", "))
	return b.String(), nil
}

// identsOf is the set of identifiers in C text, comments and strings ignored.
func identsOf(texts ...string) map[string]bool {
	out := map[string]bool{}
	for _, t := range texts {
		for _, id := range reIdent.FindAllString(blankCode(t), -1) {
			out[id] = true
		}
	}
	return out
}

// asmGroups is the assembly of the slices, then the runtime's.
func (opts Options) asmGroups(ver string, slices []*carriedSlice, rt []carriedFile) []*asmGroup {
	var groups []*asmGroup
	for _, c := range slices {
		groups = append(groups, groupAsm(fmt.Sprintf("@tartarus-export version=%s slice=%s lock=%s", ver, c.name, c.lock), c.asm)...)
	}
	return append(groups, groupAsm(fmt.Sprintf("@tartarus-export version=%s runtime=arch/linux", ver), rt)...)
}

// asmPick is the assembly an export carries.
type asmPick struct {
	groups []*asmGroup
	uses   map[string]bool // what the picked files reach
}

func asmError(format string, args ...any) error {
	return &ExportError{RuleID: "T-EXPORT-ASM", Err: fmt.Errorf(format, args...)}
}

// pickAsm returns the assembly that the exported C uses, and what that
// assembly uses itself. texts is all C the export carries. It refuses a
// function the lane has no version of, before anything is written.
func (opts Options) pickAsm(ver string, carried []*carriedSlice, texts []string) (asmPick, error) {
	pick := asmPick{uses: map[string]bool{}}
	facts := lanes.Facts(opts.Lane)
	rt, err := runtimeAsm(facts)
	if err != nil {
		return pick, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	all := opts.asmGroups(ver, carried, rt)
	used, defined := map[string]bool{}, map[string]bool{}
	for _, t := range texts {
		// A static is the file's own: another file's name can still be assembly.
		inner := map[string]bool{}
		for _, it := range splitTopLevel(t) {
			for _, n := range it.names {
				if it.hasStatic() {
					inner[n] = true
				} else if it.defines() {
					defined[n] = true
				}
			}
		}
		for id := range identsOf(t) {
			used[id] = used[id] || !inner[id]
		}
	}
	needs := func(names map[string]bool) string {
		var out []string
		for s := range names {
			if used[s] && !defined[s] {
				out = append(out, s)
			}
		}
		if len(out) == 0 {
			return ""
		}
		sort.Strings(out)
		return out[0]
	}
	picked := make([]bool, len(all))
	for again := true; again; {
		again = false
		for i, g := range all {
			if picked[i] || needs(g.symbols) == "" {
				continue
			}
			picked[i], again = true, true
			for _, f := range g.files {
				for id := range asmUses(f) {
					pick.uses[id], used[id] = true, true
				}
			}
		}
	}
	byStem := map[string]int{}
	for i, g := range all {
		if !picked[i] {
			continue
		}
		at, seen := byStem[g.stem]
		switch {
		case !seen:
			byStem[g.stem] = len(pick.groups)
			pick.groups = append(pick.groups, g)
		case pick.groups[at].has(g): // the same files, through a second slice
		case g.has(pick.groups[at]):
			pick.groups[at] = g
		default:
			return pick, asmError("two different assembly files of this export are called %s (%s; %s): rename one", g.stem, pick.groups[at].stamp, g.stamp)
		}
	}
	provided := map[string]bool{}
	for _, g := range pick.groups {
		if !slices.ContainsFunc(g.files, func(f carriedFile) bool { return contract.AsmArch(f.name) == facts.AsmArch }) {
			name := needs(g.symbols)
			return pick, asmError("lane %s has no version of %s: it is assembly, and %s has no file for this lane", opts.Lane, name, g.stem)
		}
		for s := range g.symbols {
			provided[s] = true
		}
	}
	for _, c := range carried {
		missing := map[string]bool{}
		for n := range c.asmNames {
			if !provided[n] {
				missing[n] = true
			}
		}
		if name := needs(missing); name != "" {
			return pick, asmError("lane %s has no version of %s: it is assembly, and slice %s has no file for this lane", opts.Lane, name, c.name)
		}
	}
	return pick, nil
}

// has reports whether every file of o is one of g's, text included.
func (g *asmGroup) has(o *asmGroup) bool {
	for _, f := range o.files {
		if !slices.ContainsFunc(g.files, func(m carriedFile) bool { return m.name == f.name && m.text == f.text }) {
			return false
		}
	}
	return true
}

// writeAsm writes the picked files: the machines' own under asm/ and the file
// that chooses one; a DOS lane gets its .asm beside the C. It returns the
// files a build compiles.
func (opts Options) writeAsm(pick asmPick, write func(string, string) error) ([]string, error) {
	var build []string
	for _, g := range pick.groups {
		if contract.IsDOSArch(lanes.Facts(opts.Lane).AsmArch) {
			for _, f := range g.files {
				if err := write(f.name, "; "+g.stamp+"\n"+f.text); err != nil {
					return nil, err
				}
			}
			continue
		}
		stamp := "/* " + g.stamp + " */\n"
		for _, f := range g.files {
			if err := write(path.Join(AsmDir, f.name), stamp+f.text); err != nil {
				return nil, err
			}
		}
		text, err := g.chooser(stamp)
		if err != nil {
			return nil, asmError("%w", err)
		}
		if err := write(g.chooserName(), text); err != nil {
			return nil, err
		}
		build = append(build, g.chooserName())
	}
	return build, nil
}

// definedNames is the set of functions and objects the C texts define.
func definedNames(texts []string) map[string]bool {
	out := map[string]bool{}
	for _, t := range texts {
		for _, it := range splitTopLevel(t) {
			if it.defines() {
				for _, n := range it.names {
					out[n] = true
				}
			}
		}
	}
	return out
}

// defines reports whether an item defines its name: a function body, or an
// object with an initializer.
func (it *cItem) defines() bool {
	if it.declaresType() {
		return false
	}
	return strings.HasSuffix(it.code, "}") || hasTopLevelByte(it.code, '=')
}

func hasTopLevelByte(code string, want byte) bool {
	depth := 0
	for i := 0; i < len(code); i++ {
		switch c := code[i]; c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		default:
			if c == want && depth == 0 {
				return true
			}
		}
	}
	return false
}

// declaredNames returns the functions and objects a declaration section
// names, in order.
func declaredNames(protos string) []string {
	var out []string
	for _, it := range splitTopLevel(protos) {
		out = append(out, it.names...)
	}
	return out
}

// declaresType reports whether an item is a preprocessor line or declares
// only a type, so its name has no linkage.
func (it *cItem) declaresType() bool { return len(it.names) == 0 }

// allIn reports whether set has every name; no name is not in it.
func allIn(names []string, set map[string]bool) bool {
	return len(names) > 0 && !slices.ContainsFunc(names, func(n string) bool { return !set[n] })
}

// makeStatic gives each declaration and definition of a name in internal
// internal linkage: "static " goes before it, and replaces an "extern".
func makeStatic(src string, internal map[string]bool) string {
	var b strings.Builder
	last := 0
	for _, it := range splitTopLevel(src) {
		if !allIn(it.names, internal) || it.hasStatic() {
			continue
		}
		b.WriteString(src[last:it.start])
		b.WriteString("static ")
		last = it.start
		if rest, ok := strings.CutPrefix(it.code, "extern "); ok {
			last = it.end - len(strings.TrimLeft(rest, " "))
		}
	}
	b.WriteString(src[last:])
	return b.String()
}

// withoutItems drops the declarations and definitions of names from src, with
// the comments directly above each.
func withoutItems(src string, names map[string]bool) string {
	return dropItems(src, func(_ int, it *cItem) bool { return it.name != "" && names[it.name] })
}

// onlyItems keeps only the declarations and definitions of names.
func onlyItems(src string, names map[string]bool) string {
	return dropItems(src, func(_ int, it *cItem) bool { return it.name == "" || !names[it.name] })
}

// joint is what an amalgamation knows about all the files it joins.
type joint struct {
	headers map[string]bool // the headers it holds itself: the runtime's and the slices'
	guards  map[string]bool // the include guards that are nothing but guards
}

func newJoint(carried []*carriedSlice) *joint {
	j := &joint{headers: map[string]bool{}, guards: map[string]bool{}}
	for h := range baseRuntimeHeaders {
		j.headers[h] = true
	}
	for _, h := range runtimeHeadersOf(carried) {
		j.headers[h] = true
	}
	used := map[string]bool{}
	for _, c := range carried {
		for i, f := range c.files() {
			header := i < len(c.public)+len(c.private)
			if name, _ := includeGuard(f.text); header {
				j.headers[f.name] = true
				j.guards[name] = true
			}
			for id := range identsOf(joinedText(f.text, header, nil)) {
				used[id] = true
			}
		}
	}
	// #ifndef AA_WIDE, #define AA_WIDE 1 and #endif look like a guard too.
	for id := range used {
		delete(j.guards, id)
	}
	return j
}

var (
	reGuardOpen  = regexp.MustCompile(`^#\s*(?:ifndef\s+|if\s+!\s*defined\s*\(?\s*)(` + cIdent + `)`)
	rePragmaOnce = regexp.MustCompile(`^#\s*pragma\s+once\b`)
	reIfCpp      = regexp.MustCompile(`^#\s*(?:ifdef\s+__cplusplus|if\s+defined\s*\(?\s*__cplusplus\s*\)?)$`)
)

// codeLines returns the lines of blanked text that have code.
func codeLines(code []string) []int {
	var out []int
	for i := range code {
		if strings.TrimSpace(code[i]) != "" {
			out = append(out, i)
		}
	}
	return out
}

// includeGuard returns the name of a header's include guard and its lines:
// the first two lines with code and the last. No guard is "" and nil.
func includeGuard(text string) (string, []int) {
	code := strings.Split(blankCode(text), "\n")
	used := codeLines(code)
	n := len(used)
	if n < 3 {
		return "", nil
	}
	line := func(k int) string { return strings.TrimSpace(code[used[k]]) }
	open, name := reGuardOpen.FindStringSubmatch(line(0)), reDefine.FindStringSubmatch(line(1))
	if open == nil || name == nil || open[1] != name[1] || !strings.HasPrefix(line(n-1), "#endif") {
		return "", nil
	}
	return name[1], []int{used[0], used[1], used[n-1]}
}

// leftOut returns the lines of a slice's file (0 is the first) that an
// amalgamation has once or not at all: the stamp, the #include of a header it
// holds itself and, in a header, the include guard and the extern "C" wrapper.
// Every other line stays: a macro, a pragma or a system header of a private
// header is part of what the sources after it mean. Without a joint every
// #include stays and no include guard does.
func leftOut(text string, header bool, j *joint) map[int]bool {
	out := map[int]bool{}
	lines, code := strings.Split(text, "\n"), strings.Split(blankCode(text), "\n")
	if strings.HasPrefix(strings.TrimSpace(lines[0]), "/* @tartarus-file") {
		out[0] = true
	}
	for i := range code {
		code[i] = strings.TrimSpace(code[i])
		if !strings.HasPrefix(code[i], "#") {
			continue
		}
		if m := reIncludeQuoted.FindStringSubmatch(lines[i]); m != nil && j != nil && j.headers[filepath.Base(m[1])] {
			out[i] = true
		}
		if header && rePragmaOnce.MatchString(code[i]) {
			out[i] = true
		}
	}
	if !header {
		return out
	}
	if name, guard := includeGuard(text); j == nil || j.guards[name] {
		for _, i := range guard {
			out[i] = true
		}
	}
	used := codeLines(code)
	for k := 0; k+2 < len(used); k++ {
		in := strings.TrimSpace(lines[used[k+1]])
		if reIfCpp.MatchString(code[used[k]]) && strings.HasPrefix(code[used[k+2]], "#endif") &&
			(code[used[k+1]] == "}" || (reLinkageBlock.MatchString(in) && strings.HasSuffix(code[used[k+1]], "{"))) {
			out[used[k]], out[used[k+1]], out[used[k+2]] = true, true, true
		}
	}
	return out
}

// joinedText is a slice's file as an amalgamation has it.
func joinedText(text string, header bool, j *joint) string {
	drop := leftOut(text, header, j)
	var out []string
	for i, line := range strings.Split(text, "\n") {
		if !drop[i] {
			out = append(out, line)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// bodyOf is a runtime header or source without what an amalgamation has
// once: the stamp, the include guard and every #include.
func bodyOf(src string) string {
	out := dropItems(src, func(_ int, it *cItem) bool { return strings.HasPrefix(it.code, "#") })
	if first, rest, ok := strings.Cut(out, "\n"); ok && strings.HasPrefix(first, "/* @tartarus-file") {
		out = rest
	}
	return strings.TrimSpace(out)
}

var errNoRuntimeHeader = errors.New("export has no text for this runtime header")

// runtimeHeader returns the text of a runtime header an export carries when
// a slice includes it.
func runtimeHeader(name string) (string, error) {
	switch name {
	case "tartarus_arch.h":
		return TartarusArchH, nil
	case "tartarus_cycles.h":
		return TartarusCyclesH, nil
	case "tartarus_u64opt.h":
		return TartarusU64OptH, nil
	case "tartarus_rt_asm.h":
		return tartarus.RtAsmH, nil
	case "tartarus_os_sys.h":
		return tartarus.OsSysH, nil
	}
	return "", fmt.Errorf("%s: %w", name, errNoRuntimeHeader)
}

// runtimeHeadersOf returns the extra runtime headers the slices include, each once.
func runtimeHeadersOf(slices []*carriedSlice) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range slices {
		for _, h := range c.runtime {
			if !seen[h] {
				seen[h] = true
				out = append(out, h)
			}
		}
	}
	return out
}

// fileWriter writes an export's files and remembers them, each once. A held
// one writes nothing before flush, so an export that is refused while it is put
// together leaves no files. One that fails its check stays in --out.
type fileWriter struct {
	dir   string
	held  bool
	files []string
	texts map[string]string
}

func newWriter(dir string) *fileWriter {
	return &fileWriter{dir: dir, texts: map[string]string{}}
}

func newHeldWriter(dir string) *fileWriter {
	return &fileWriter{dir: dir, held: true, texts: map[string]string{}}
}

func (w *fileWriter) write(name, text string) error {
	if old, ok := w.texts[name]; ok {
		if old != text {
			return &ExportError{RuleID: "T-EXPORT-IO", Err: fmt.Errorf("two different files of this export are called %s", name)}
		}
		return nil
	}
	w.texts[name] = text
	w.files = append(w.files, name)
	if w.held {
		return nil
	}
	return w.put(name)
}

func (w *fileWriter) put(name string) error {
	target := filepath.Join(w.dir, name)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	if err := os.WriteFile(target, []byte(w.texts[name]), 0o644); err != nil {
		return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	return nil
}

// flush writes the files of a held writer.
func (w *fileWriter) flush() error {
	for _, name := range w.files {
		if err := w.put(name); err != nil {
			return err
		}
	}
	return nil
}
