package export

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The compiler's own reading of a joined file (CP 9.13f). joinedClash reads
// the text of the files and refuses what must not meet in one translation
// unit. This check reads what the compiler makes of that text: it compares
// every declaration of the joined file, after the preprocessor and with the
// pragmas in force, with the same declaration in the slice's own file, which
// is a translation unit there. What a macro, a condition or a pragma of
// another file changed differs, however it got there. The same holds for the
// system's declarations of the names a file uses. A name that is static in
// one unit and used in another is read from the compiled units.

// readUnit is a translation unit after the preprocessor.
type readUnit struct {
	slice, file string
	items       []readItem                 // of the slices' files
	system      map[string]map[string]bool // what the system's headers declare, by name
	open        string                     // the pragmas in force at its end
}

func (u readUnit) String() string { return u.file + " of " + u.slice }

// readItem is one declaration as the compiler reads it.
type readItem struct {
	text   string   // its tokens, after the pragmas in force
	names  []string // what it declares: functions, objects, types, tags, enumerators
	fn     bool
	header bool // it stands in a header
}

var (
	reAngled   = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*include[ \t]*<([^>\n]+)>`)
	reLineMark = regexp.MustCompile(`^# (\d+) "((?:[^"\\]|\\.)*)"((?: \d)*)$`)
	reCToken   = regexp.MustCompile(cIdent + `|\.?[0-9](?:[eEpP][+-]|[\w.])*|"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|[^\s\w]`)
	reTagged   = regexp.MustCompile(`\b(?:struct|union|enum)\s+(` + cIdent + `)\s*\{`)
	reEnumBody = regexp.MustCompile(`\benum\b[^{};()]*\{([^{}]*)\}`)
	// The forms differ in these words by design, outside a function's body: a
	// dependency's functions become static, --std c99 and --restrict add theirs.
	formWords = nameSet("static", "extern", "inline", "restrict", "__inline", "__inline__", "__restrict", "__restrict__")
)

// typeNames are the names a declaration without a function or object has.
func typeNames(code string) []string {
	out, _ := declarators(strings.TrimPrefix(code, "typedef"))
	for _, m := range reTagged.FindAllStringSubmatch(code, -1) {
		out = append(out, m[1])
	}
	for _, m := range reEnumBody.FindAllStringSubmatch(code, -1) {
		for part := range strings.SplitSeq(m[1], ",") {
			if n := reIdent.FindString(part); n != "" {
				out = append(out, n)
			}
		}
	}
	return out
}

// readItems cuts preprocessed text into its declarations and returns the
// pragmas in force at its end. header says whether an offset is in a header.
func readItems(text string, header func(at int) bool) ([]readItem, string) {
	var out []readItem
	var state pragmas
	for _, it := range splitTopLevel(text) {
		raw := text[it.start:it.end]
		if !strings.HasPrefix(it.code, "#") {
			var words []string
			body := 0
			for _, w := range reCToken.FindAllString(raw, -1) {
				switch w {
				case "{":
					body++
				case "}":
					body--
				}
				if body > 0 || !formWords[w] {
					words = append(words, w)
				}
			}
			names := it.names
			if !it.fn {
				names = append(slices.Clone(names), typeNames(it.code)...)
			}
			if len(words) > 0 && !slices.Equal(words, []string{";"}) {
				out = append(out, readItem{
					text:  strings.TrimSpace(state.inForce() + "\n" + strings.Join(words, " ")),
					names: names, fn: it.fn, header: header(it.start),
				})
			}
		}
		// A pragma acts on what follows it, inside a function too.
		for line := range strings.Lines(raw) {
			state.read(strings.TrimSpace(line))
		}
	}
	return out, state.inForce()
}

// compiler is the host's C compiler for the comparison.
type compiler struct {
	cc    string
	args  []string // before the file
	std   string   // "" is the compiler's default
	slice map[string]string
	// runtimeEnds is the line of a joined file where its first slice starts.
	runtimeEnds int
}

func (c compiler) run(args ...string) (string, error) {
	if c.std != "" {
		args = append([]string{c.std}, args...)
	}
	cmd := exec.Command(c.cc, append(slices.Clone(c.args), args...)...)
	var out, errs strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s: %v: %s", c.cc, err, strings.TrimSpace(errs.String()))
	}
	return out.String(), nil
}

// read preprocesses one C file. c.slice names the slice of each folder: text
// from another folder is the system's, and "" is the runtime's, which has a
// check of its own (the text must be the one Tartarus ships).
func (c compiler) read(path string) (readUnit, error) {
	u := readUnit{slice: c.slice[filepath.Dir(path)], file: filepath.Base(path), system: map[string]map[string]bool{}}
	// A line or file name in the text would differ by design.
	text, err := c.run("-E", "-D__LINE__=0", `-D__FILE__="f"`, path)
	if err != nil {
		return u, err
	}
	var ours, system strings.Builder
	type piece struct {
		at     int
		header bool
	}
	var pieces []piece
	stack, line, started := []string{path}, 1, c.runtimeEnds == 0
	for l := range strings.Lines(text) {
		if m := reLineMark.FindStringSubmatch(strings.TrimRight(l, "\r\n")); m != nil {
			line, _ = strconv.Atoi(m[1])
			switch { // without a flag it is a #line of the same file
			case strings.Contains(m[3], "1"):
				name, err := strconv.Unquote(`"` + m[2] + `"`)
				if err != nil {
					return u, err
				}
				stack = append(stack, filepath.Clean(name))
			case strings.Contains(m[3], "2") && len(stack) > 1:
				stack = stack[:len(stack)-1]
			}
			continue
		}
		inMain := len(stack) == 1
		started = started || (inMain && line >= c.runtimeEnds)
		line++
		slice, carried := c.slice[filepath.Dir(stack[len(stack)-1])]
		switch {
		case !carried:
			system.WriteString(l)
		case slice == "" || (inMain && !started):
		default:
			if n := len(pieces); n == 0 || pieces[n-1].header == inMain {
				pieces = append(pieces, piece{ours.Len(), !inMain})
			}
			ours.WriteString(l)
		}
	}
	u.items, u.open = readItems(ours.String(), func(at int) bool {
		in := false
		for _, p := range pieces {
			if p.at <= at {
				in = p.header
			}
		}
		return in
	})
	items, _ := readItems(system.String(), func(int) bool { return true })
	for _, it := range items {
		for _, n := range it.names {
			if u.system[n] == nil {
				u.system[n] = map[string]bool{}
			}
			u.system[n][it.text] = true
		}
	}
	return u, nil
}

// unitSymbols are the names of one compiled unit.
type unitSymbols struct {
	unit    readUnit
	runtime bool
	all     map[string]bool
	own     map[string]string // the static ones, with nm's letter for the kind
	state   map[string]bool   // the static objects of functions that can change
}

// readSymbols compiles one unit and reads its names.
func (c compiler) readSymbols(path, obj string, u readUnit, runtime bool) (unitSymbols, error) {
	s := unitSymbols{unit: u, runtime: runtime, all: map[string]bool{}, own: map[string]string{}, state: map[string]bool{}}
	// Without -fno-pie a constant that holds an address is not in .rodata.
	if _, err := c.run("-fno-pie", "-c", path, "-o", obj); err != nil {
		return s, err
	}
	raw, err := exec.Command("nm", "-P", obj).Output()
	if err != nil {
		return s, fmt.Errorf("nm: %w", err)
	}
	for line := range strings.Lines(string(raw)) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		// The static n of a function f is n.0 for gcc and f.n for clang.
		if parts := strings.Split(f[0], "."); len(parts) > 1 {
			for _, p := range parts {
				s.state[p] = s.state[p] || f[1] != "r"
			}
			continue
		}
		s.all[f[0]] = true
		if strings.Contains("bdgrst", f[1]) {
			s.own[f[0]] = f[1]
		}
	}
	return s, nil
}

// compareForms refuses an amalgamated export that means something else than
// the files it was joined from.
func (opts Options) compareForms(own *carriedSlice, deps []*carriedSlice) error {
	ioError := func(err error) error { return &ExportError{RuleID: "T-EXPORT-IO", Err: err} }
	unread := func(u any, err error) error {
		return checkError("%v cannot be compared with the joined file: %w", u, err)
	}
	cc := findCompiler("gcc", "clang", "clang-20")
	if cc == "" {
		return &ExportError{RuleID: "T-EXPORT-NO-COMPILER", Err: errors.New("no C compiler (gcc/clang) found in PATH to compare the joined file with its parts")}
	}
	tmp, err := os.MkdirTemp("", "tartarus-export-forms-*")
	if err != nil {
		return ioError(err)
	}
	defer os.RemoveAll(tmp)
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return ioError(err)
	}
	joinedDir, err := filepath.Abs(opts.OutDir)
	if err == nil {
		joinedDir, err = filepath.EvalSymlinks(joinedDir)
	}
	if err != nil {
		return ioError(err)
	}

	// Every slice in a folder of its own, and the runtime in another.
	carried := append(slices.Clone(deps), own)
	runtimeDir, laneDir, stubs := filepath.Join(tmp, "runtime"), filepath.Join(tmp, "lane"), filepath.Join(tmp, "stubs")
	parts := compiler{cc: cc, slice: map[string]string{runtimeDir: "", laneDir: "the lane"},
		args: []string{"-w", "-O0", "-fno-builtin"}}
	joined := parts
	joined.slice = map[string]string{joinedDir: own.name}
	type source struct {
		path    string
		runtime bool
	}
	var sources []source
	system := map[string]bool{}
	for _, c := range carried {
		dir := filepath.Join(tmp, "slices", c.name)
		parts.slice[dir] = c.name
		parts.args = append(parts.args, "-I"+dir)
		for _, f := range c.files() {
			if err := writeUnder(dir, f.name, f.text); err != nil {
				return ioError(err)
			}
			for _, m := range reAngled.FindAllStringSubmatch(f.text, -1) {
				system[m[1]] = true
			}
		}
		for _, f := range c.sources {
			sources = append(sources, source{filepath.Join(dir, f.name), false})
		}
	}
	parts.args = append(parts.args, "-I"+runtimeDir)
	runtimeC, err := opts.writeRuntime(newWriter(runtimeDir), carried)
	if err != nil {
		return err
	}
	for _, f := range runtimeC {
		sources = append(sources, source{filepath.Join(runtimeDir, f), true})
	}
	// <slice>.h has every type of the lane, also those that no unit includes.
	types, err := laneTypeBlocks(opts.Lane)
	if err != nil {
		return err
	}
	if err := writeUnder(laneDir, "types.c", types); err != nil {
		return ioError(err)
	}
	onHost := laneBuildsOnHost(opts.Lane)
	if !onHost {
		// A header of the lane's compiler that the host lacks reads as empty,
		// in both forms.
		rt, err := os.ReadFile(filepath.Join(joinedDir, own.m.Name+".c"))
		if err != nil {
			return ioError(err)
		}
		for _, m := range reAngled.FindAllStringSubmatch(string(rt), -1) {
			system[m[1]] = true
		}
		for h := range system {
			if err := writeUnder(stubs, h, ""); err != nil {
				return ioError(err)
			}
		}
		parts.args = append(parts.args, "-idirafter", stubs)
		joined.args = append(slices.Clone(joined.args), "-idirafter", stubs)
	}

	header, main := filepath.Join(joinedDir, own.m.Name+".h"), filepath.Join(joinedDir, own.m.Name+".c")
	raw, err := os.ReadFile(main)
	if err != nil {
		return ioError(err)
	}
	inMain := joined
	for _, m := range reSectionMark.FindAllStringSubmatchIndex(string(raw), -1) {
		if m[2] >= 0 {
			inMain.runtimeEnds = 1 + strings.Count(string(raw[:m[0]]), "\n")
			break
		}
	}
	// In the export's own standard, and as a plain cc reads it.
	var units []readUnit
	var whole readUnit
	for _, std := range []string{"-std=gnu" + strings.TrimPrefix(opts.Std, "c"), ""} {
		parts.std, joined.std, inMain.std = std, std, std
		api, err := joined.read(header)
		if err != nil {
			return unread(api, err)
		}
		if api.open != "" {
			return checkError("%s.h leaves %s in force, and in the joined file it would reach the runtime: close it, or export with --modular", own.m.Name, api.open)
		}
		if whole, err = inMain.read(main); err != nil {
			return unread(whole, err)
		}
		lane, err := parts.read(filepath.Join(laneDir, "types.c"))
		if err != nil {
			return unread(lane, err)
		}
		units = []readUnit{lane}
		for _, s := range sources {
			if s.runtime {
				continue
			}
			u, err := parts.read(s.path)
			if err != nil {
				return unread(u, err)
			}
			units = append(units, u)
		}
		if err := sameItems(whole, units); err != nil {
			return err
		}
	}
	if !onHost {
		return nil // the names were read from the text (joinedClash)
	}
	parts.std = "-std=gnu" + strings.TrimPrefix(opts.Std, "c")
	symbols := make([]unitSymbols, len(sources))
	for i, s := range sources {
		u := readUnit{slice: "the runtime", file: filepath.Base(s.path)}
		if !s.runtime {
			u = units[1+i]
		}
		if symbols[i], err = parts.readSymbols(s.path, filepath.Join(tmp, "unit.o"), u, s.runtime); err != nil {
			return unread(u, err)
		}
	}
	shipped := map[string]bool{} // a name can come from a macro, so not from the text
	for _, it := range whole.items {
		maps.Copy(shipped, identsOf(it.text))
	}
	return sharedStatics(symbols, shipped)
}

const joinedAdvice = "; the amalgamated form joins the files into one: export with --modular"

// sameItems compares the declarations of the joined file with those of the
// units it was joined from.
func sameItems(joined readUnit, units []readUnit) error {
	inParts, inJoined := map[string]bool{}, map[string]bool{}
	byName := map[string][]readItem{}
	for _, u := range units {
		for _, it := range u.items {
			inParts[it.text] = true
		}
	}
	for _, it := range joined.items {
		inJoined[it.text] = true
		for _, n := range it.names {
			byName[n] = append(byName[n], it)
		}
		if !inParts[it.text] {
			return checkError("the compiler reads a declaration (%s) in the exported file that no file of the slice has: `%s`%s",
				strings.Join(it.names, ", "), firstPart(it.text), joinedAdvice)
		}
	}
	for _, u := range units {
		used := map[string]bool{}
		for _, it := range u.items {
			if inJoined[it.text] {
				maps.Copy(used, identsOf(it.text))
				continue
			}
			if m := reActsAlone.FindStringSubmatch(it.text); m != nil {
				return checkError("%s of %v has the attribute %s and is not in the exported file; export with --modular",
					strings.Join(it.names, ", "), u, m[1])
			}
			// What nothing uses is left out, with every declaration of it;
			// so is a declaration that the definition repeats.
			head := strings.TrimSuffix(it.text, ";")
			repeats := func(o readItem) bool {
				rest, same := strings.CutPrefix(o.text, head)
				return same && rest != "" && strings.Contains("{=", rest[:1])
			}
			for _, n := range it.names {
				if other := byName[n]; len(other) > 0 && !slices.ContainsFunc(other, repeats) {
					return checkError("in %v the compiler reads %s as `%s`, in the exported file as `%s`%s",
						u, n, firstPart(it.text), firstPart(other[0].text), joinedAdvice)
				}
			}
		}
		for _, n := range slices.Sorted(maps.Keys(used)) {
			for text := range u.system[n] {
				if !joined.system[n][text] {
					return checkError("%v uses %s of a system header as `%s`, and the exported file reads that header another way%s",
						u, n, firstPart(text), joinedAdvice)
				}
			}
		}
	}
	return nil
}

// firstPart shortens a declaration for a message.
func firstPart(text string) string {
	const most = 120
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > most {
		return text[:most] + " ..."
	}
	return text
}

// sharedStatics refuses a name that is static in one unit and a symbol of
// another: in one file C gives both the same object or function. Two files of
// the runtime are written to be joined, and what both units have from one
// header may be one, when no unit can tell.
func sharedStatics(units []unitSymbols, shipped map[string]bool) error {
	for i, a := range units {
		for _, n := range slices.Sorted(maps.Keys(a.own)) {
			for j, b := range units {
				if i == j || (a.runtime && b.runtime) || !b.all[n] || !shipped[n] {
					continue
				}
				same := a.constant(n)
				if len(same) > 0 && slices.EqualFunc(same, b.constant(n), func(x, y readItem) bool { return x.text == y.text }) {
					continue
				}
				return checkError("%v has %s as static and %v uses the same name; joined in one file they would share it: rename one, or export with --modular",
					a.unit, n, b.unit)
			}
		}
	}
	return nil
}

func (u readUnit) declares(name string) []readItem {
	return slices.DeleteFunc(slices.Clone(u.items), func(it readItem) bool { return !slices.Contains(it.names, name) })
}

// constant returns the declarations of a static name that all come from a
// header, when the compiled unit has it as a constant or as a function
// without a state of its own; else nothing.
func (s unitSymbols) constant(name string) []readItem {
	items := s.unit.declares(name)
	for _, it := range items {
		if !it.header || (s.own[name] != "r" && s.own[name] != "t") {
			return nil
		}
		for id := range identsOf(it.text) {
			if s.own[name] == "t" && s.state[id] {
				return nil
			}
		}
	}
	return items
}
