package gates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

// The prover reads C, so of an assembly function it knows only what we say (CP
// 9.14a): any answer, and any value in what the function may write. How much that is
// stands in its frame. The gate makes a body from it for each assembly function that
// a program calls. Before, the body wrote the first element behind each pointer and
// left the rest as it was, so a proof could rely on memory that the machine changes.

// assembly is what the prover is told of the assembly that a slice links.
type assembly struct {
	// syms are the functions that are assembly on some lane, sorted.
	syms []string
	// frames are what they may write; home says where a missing one is written.
	frames asmframe.Frames
	home   map[string]string
	// kernel are the system calls: behind NULL they write nothing.
	kernel map[string]bool
	// elsewhere are the functions that write where no frame can say, with the place.
	elsewhere map[string]string
}

// asmFrameRule is the rule of a frame that is missing or that does not fit.
const asmFrameRule = "T-L5-ASM-FRAME"

// seamHome is where a frame of Tartarus's own assembly stands.
const seamHome = "internal/osgen/seam.go (this is assembly of Tartarus itself)"

// assemblyOf reads the assembly of a slice, of its dependencies and of the runtime
// that some lane links, with the frames that their owners state.
func assemblyOf(sliceDir string, m *contract.Manifest) assembly {
	a := assembly{syms: asmSymbols(sliceDir, m), frames: asmframe.Frames{}, home: map[string]string{}, kernel: map[string]bool{}, elsewhere: osgen.Unframed()}
	for name, frame := range osgen.Frames() {
		a.kernel[name] = true
		if slices.Contains(a.syms, name) {
			a.frames[name] = frame
		}
	}
	own := func(dir, place string, m *contract.Manifest) {
		for _, name := range asmGlobals(dir, m.AllSources()) {
			a.home[name] = place
			if frame, ok := m.AsmWrites[name]; ok {
				a.frames[name] = frame
			}
		}
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil {
			own(d.Dir, contract.ManifestFilename+" of "+d.Manifest.Name, d.Manifest)
		}
	}
	own(sliceDir, contract.ManifestFilename, m)
	return a
}

// asmGlobals are the functions that the assembly files among srcs define.
func asmGlobals(dir string, srcs []string) []string {
	set := map[string]bool{}
	scanAsmGlobals(set, dir, srcs)
	return slices.Sorted(maps.Keys(set))
}

// standInVersion is part of every proof's key: what the stand-ins do with a frame, and
// which frames are refused, since a stored proof is taken without a look at either.
// TestStandInVersion fails when this file changed and nobody asked whether the number
// has to.
const standInVersion = "stand-ins 2"

// key is what a proof depends on beside its program: which functions get a stand-in,
// and what each may write. The program that the key is made of has neither.
func (a assembly) key() []string {
	if len(a.syms) == 0 {
		return nil
	}
	out := append(slices.Clone(a.syms), standInVersion)
	for _, name := range a.frames.Names() {
		who := name
		if a.kernel[name] {
			who = "the kernel for " + name
		}
		out = append(out, who+" writes "+a.frames[name].String())
	}
	for _, name := range a.syms {
		if where := a.elsewhere[name]; where != "" {
			out = append(out, name+" writes "+where)
		}
	}
	return out
}

// ctype is a type in the prover's symbol table.
type ctype struct {
	ID    string           `json:"id"`
	Named map[string]ctype `json:"namedSub"`
	Sub   []ctype          `json:"sub"`
}

func (t ctype) word(name string) string { return t.Named[name].ID }

// target is what a pointer or an array holds.
func (t ctype) target() ctype {
	if len(t.Sub) == 0 {
		return ctype{ID: "empty"}
	}
	return t.Sub[0]
}

func (t ctype) constant() bool {
	return t.word("#constant") == "1" || t.ID == "array" && t.target().constant()
}

func (t ctype) integer() bool {
	return slices.Contains([]string{"unsignedbv", "signedbv", "c_bool", "c_enum_tag"}, t.ID)
}

// csymbol is one entry of the symbol table.
type csymbol struct {
	Pretty   string `json:"prettyType"`
	Type     ctype  `json:"type"`
	Value    ctype  `json:"value"`
	Location ctype  `json:"location"`
}

type symbolTable map[string]csymbol

// readSymbolTable reads goto-instrument --show-symbol-table --json-ui.
func readSymbolTable(text string) (symbolTable, error) {
	var parts []struct {
		Table symbolTable `json:"symbolTable"`
	}
	if err := json.Unmarshal([]byte(text), &parts); err != nil {
		return nil, fmt.Errorf("the symbol table cannot be read: %w", err)
	}
	for _, p := range parts {
		if len(p.Table) > 0 {
			return p.Table, nil
		}
	}
	return nil, errors.New("the prover shows no symbol table")
}

// further says what memory a value of type t leads to that a frame cannot name: what
// lies behind a pointer inside it, or what a function that it points to does.
func (s symbolTable) further(t ctype, seen map[string]bool) string {
	switch t.ID {
	case "pointer":
		to := t.target()
		switch {
		case to.ID == "code":
			return "the address of a function, which the assembly may call"
		case !to.constant():
			return "a pointer to memory that can be written"
		}
		return s.further(to, seen)
	case "array":
		return s.further(t.target(), seen)
	case "struct_tag", "union_tag":
		tag := t.word("identifier")
		if seen[tag] {
			return ""
		}
		seen[tag] = true
		record, ok := s[tag]
		if !ok || record.Type.word("incomplete") == "1" {
			return "a record whose members the program does not show"
		}
		for _, c := range record.Type.Named["components"].Sub {
			if why := s.further(c.Named["type"], seen); why != "" {
				return why
			}
		}
	}
	return ""
}

// asmParam is one parameter of an assembly function as its header declares it.
type asmParam struct {
	name, text string
	typ        ctype
}

// writable: the function can write through this parameter.
func (p asmParam) writable() bool {
	return p.typ.ID == "pointer" && p.typ.target().ID != "code" && !p.typ.target().constant()
}

// asmFunc is an assembly function that a program calls.
type asmFunc struct {
	name, result string
	params       []asmParam
	file         string // of the declaration
	line         int
}

// splitPretty splits the type of a function, as the prover writes it, into its
// result and its parameters.
func splitPretty(text string) (result string, params []string, ok bool) {
	if !strings.HasSuffix(text, ")") {
		return "", nil, false
	}
	depth, start := 0, -1
	for i := len(text) - 1; i >= 0 && start < 0; i-- {
		switch text[i] {
		case ')':
			depth++
		case '(':
			if depth--; depth == 0 {
				start = i
			}
		}
	}
	if start < 1 || strings.ContainsAny(text[:start], "()") {
		return "", nil, false // it returns a pointer to a function or to an array
	}
	result = strings.TrimSpace(text[:start])
	inside := text[start+1 : len(text)-1]
	from := 0
	for i := 0; i <= len(inside); i++ {
		if i == len(inside) || inside[i] == ',' && depth == 0 {
			if p := strings.TrimSpace(inside[from:i]); p != "" && p != "void" {
				params = append(params, p)
			}
			from = i + 1
			continue
		}
		switch inside[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
	}
	return result, params, true
}

// declare writes a parameter: its type with the name in its place.
func (p asmParam) declare(name string) string {
	if at := strings.Index(p.text, "(*"); at >= 0 {
		return arrayBoundRe.ReplaceAllString(p.text[:at+2]+name+p.text[at+2:], "[$1]")
	}
	return p.text + " " + name
}

// arrayBoundRe is the bound of an array in the prover's words: 3l, 4ul.
var arrayBoundRe = regexp.MustCompile(`\[(\d+)[ul]+\]`)

// called are the assembly functions that the program calls and that have no body in
// it. One that the harness or a C model defines keeps that body.
func (a assembly) called(table symbolTable) ([]asmFunc, *frameProblem) {
	var out []asmFunc
	for _, name := range a.syms {
		sym, ok := table[name]
		if !ok || sym.Type.ID != "code" || sym.Value.ID != "nil" && sym.Value.ID != "" {
			continue
		}
		at := sym.Location
		f := asmFunc{name: name, file: at.word("file")}
		if f.file != "" && !filepath.IsAbs(f.file) {
			f.file = filepath.Join(at.word("working_directory"), f.file)
		}
		f.line, _ = strconv.Atoi(at.word("line"))
		params := sym.Type.Named["parameters"]
		result, texts, ok := splitPretty(sym.Pretty)
		if params.word("ellipsis") == "1" || !ok || len(texts) != len(params.Sub) {
			return nil, &frameProblem{at: f, model: true, why: "its declaration does not say what it takes and gives back in a form that the gate can repeat"}
		}
		f.result = result
		for i, p := range params.Sub {
			f.params = append(f.params, asmParam{name: p.word("#base_name"), text: texts[i], typ: p.Named["type"]})
		}
		out = append(out, f)
	}
	return out, nil
}

// frameProblem is what is wrong with the frame of one function.
type frameProblem struct {
	at  asmFunc
	why string
	// model: no frame can say it, the function needs a C model.
	model bool
	// add is the line that the hint shows.
	add string
}

// check compares a function with its frame.
func (a assembly) check(table symbolTable, f asmFunc) *frameProblem {
	frame := a.frames[f.name]
	named := map[string]asmParam{}
	var missing []string
	for i, p := range f.params {
		label := p.name
		if label == "" {
			label = "parameter " + strconv.Itoa(i+1)
		}
		named[p.name] = p
		inner := p.typ
		if inner.ID == "pointer" && inner.target().ID != "code" {
			inner = inner.target()
		}
		if further := table.further(inner, map[string]bool{}); further != "" {
			return &frameProblem{at: f, model: true, why: fmt.Sprintf("%s (%s) leads to %s", label, p.text, further)}
		}
		if p.writable() && frame[p.name] == "" {
			missing = append(missing, fmt.Sprintf("%s (%s)", label, p.text))
			if p.name == "" {
				return &frameProblem{at: f, why: fmt.Sprintf("it can write behind %s, which has no name in the declaration", missing[0]), add: "a name for each parameter in the declaration, and then its size"}
			}
		}
	}
	if len(missing) > 0 {
		return &frameProblem{at: f, add: a.entry(f, ""), why: fmt.Sprintf("it can write behind %s, and nothing says how much", strings.Join(missing, " and "))}
	}
	for _, name := range frame.Pointers() {
		p, ok := named[name]
		if !ok || !p.writable() {
			return &frameProblem{at: f, add: a.entry(f, name), why: fmt.Sprintf("its frame names %s, which is no pointer that it can write through", name)}
		}
		size, err := asmframe.Parse(frame[name])
		if err != nil {
			return &frameProblem{at: f, add: a.entry(f, name), why: fmt.Sprintf("its frame for %s: %v", name, err)}
		}
		if _, ok := named[asmframe.Word]; ok && size.UsesWord() {
			return &frameProblem{at: f, add: "another name for the parameter " + asmframe.Word + " in the declaration, and then the size with it", why: fmt.Sprintf("the size of %s says %s, which is the size of an address, and a parameter has this name", name, asmframe.Word)}
		}
		values, behind := size.Names()
		for _, v := range values {
			if q, ok := named[v]; !ok || !q.typ.integer() {
				return &frameProblem{at: f, add: a.entry(f, name), why: fmt.Sprintf("the size of %s names %s, which is no integer parameter", name, v)}
			}
		}
		for _, v := range behind {
			if q, ok := named[v]; !ok || q.typ.ID != "pointer" || !q.typ.target().integer() {
				return &frameProblem{at: f, add: a.entry(f, name), why: fmt.Sprintf("the size of %s names *%s, which is no pointer to an integer", name, v)}
			}
		}
	}
	return nil
}

// entry is the frame as it could stand in its home: what is there, and for a pointer
// without a size, or with a wrong one, the integer that follows it, or one element.
func (a assembly) entry(f asmFunc, wrong string) string {
	var parts []string
	for i, p := range f.params {
		if !p.writable() || p.name == "" {
			continue
		}
		size := a.frames[f.name][p.name]
		if size == "" || p.name == wrong {
			size = "1"
			if i+1 < len(f.params) && f.params[i+1].typ.integer() && f.params[i+1].name != "" {
				size = f.params[i+1].name
			}
		}
		parts = append(parts, fmt.Sprintf("%q: %q", p.name, size))
	}
	return fmt.Sprintf(`"asm_writes": {%q: {%s}}`, f.name, strings.Join(parts, ", "))
}

// falseEntries are the functions in asm_writes that no assembly of the slice has.
func (a assembly) falseEntries(gate string, m *contract.Manifest) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, name := range m.AsmWrites.Names() {
		if a.home[name] == contract.ManifestFilename {
			continue
		}
		out = append(out, diag.Diagnostic{
			Gate: gate, Tool: "tartarus", RuleID: asmFrameRule, Severity: "error", File: contract.ManifestFilename,
			Message: fmt.Sprintf("asm_writes names %s, which no assembly file of the slice defines.", name),
			Hint:    "Take the entry back, or give it the name that the assembly file makes global. A dependency states the frames of its own assembly.",
		})
	}
	return out
}

func (a assembly) homeOf(name string) string {
	if place := a.home[name]; place != "" {
		return place
	}
	return seamHome
}

// finding is the problem as the report shows it.
func (a assembly) finding(gate, sliceDir string, p *frameProblem) diag.Diagnostic {
	d := diag.Diagnostic{
		Gate: gate, Tool: "goto-cc", RuleID: asmFrameRule, Severity: "error",
		File: cbmcRelFile(p.at.file, sliceDir), Line: p.at.line,
		Message: fmt.Sprintf("%s is assembly: %s.", p.at.name, p.why),
	}
	if p.model {
		d.Hint = "No size can say what it writes. Give the prover a C model of it (formal_models), or define the function in the harness that calls it."
		return d
	}
	d.Hint = fmt.Sprintf("Say in %s what it writes, for example:\n%s\nA size counts elements (bytes behind a void pointer): a number, an integer parameter, *len for the value behind another pointer, or a sum of products of these. Make a pointer const that the function only reads.", a.homeOf(p.at.name), p.add)
	return d
}

// asmFramesFile holds the stand-ins of one program. It stands beside the runtime's
// copy, so a place in it is no place of the slice.
func asmFramesFile(work string, cpp bool) string {
	name := "tartarus_asm_frames.c"
	if cpp {
		name += "pp"
	}
	return filepath.Join(cbmcRuntimeDir(work), name)
}

// standIn is the body that the prover gets for f. All sizes are worked out before
// anything is written, since one may stand behind a pointer that the function
// writes. The caller's object has to hold the whole frame.
func (a assembly) standIn(f asmFunc) string {
	var b strings.Builder
	params := make([]string, len(f.params))
	for i, p := range f.params {
		params[i] = p.declare(p.spelled(i))
	}
	list := strings.Join(params, ", ")
	if list == "" {
		list = "void"
	}
	fmt.Fprintf(&b, "%s %s(%s)\n{\n", f.result, f.name, list)
	if where := a.elsewhere[f.name]; where != "" {
		fmt.Fprintf(&b, "    __CPROVER_assert(0, \"%s%s writes %s, %s\");\n    __CPROVER_assume(0);\n}\n", frameMark, f.name, where, noFrameSays)
		return b.String()
	}
	if f.result != "void" {
		fmt.Fprintf(&b, "    %s tartarus_answer;\n", f.result)
	}
	frame := a.frames[f.name]
	b.WriteString("    __CPROVER_size_t tartarus_part;\n")
	for _, name := range frame.Pointers() {
		fmt.Fprintf(&b, "    __CPROVER_size_t tartarus_size_%s = 0;\n    int tartarus_fits_%s = 1;\n", name, name)
	}
	for _, name := range frame.Pointers() {
		size, _ := asmframe.Parse(frame[name]) // check has read it
		unit := "sizeof(*" + name + ")"
		if size.Bytes || a.pointsToVoid(f, name) {
			unit = "1"
		}
		for _, product := range size.Sum {
			fmt.Fprintf(&b, "    tartarus_part = %s;\n", unit)
			for _, factor := range product {
				value := factor.C("__CPROVER_size_t")
				if factor.Behind && a.kernel[f.name] {
					value = "(" + factor.Name + " == 0 ? (__CPROVER_size_t)0 : " + value + ")"
				}
				fmt.Fprintf(&b, "    tartarus_fits_%[1]s = tartarus_fits_%[1]s && !__CPROVER_overflow_mult(tartarus_part, %[2]s);\n    tartarus_part = tartarus_part * %[2]s;\n",
					name, value)
			}
			fmt.Fprintf(&b, "    tartarus_fits_%[1]s = tartarus_fits_%[1]s && !__CPROVER_overflow_plus(tartarus_size_%[1]s, tartarus_part);\n    tartarus_size_%[1]s = tartarus_size_%[1]s + tartarus_part;\n", name)
		}
	}
	for _, name := range frame.Pointers() {
		writes := "!(tartarus_fits_" + name + " && tartarus_size_" + name + " == 0)"
		if a.kernel[f.name] {
			writes = name + " != 0 && " + writes
		}
		fmt.Fprintf(&b, "    if (%[2]s) {\n        __CPROVER_assert(tartarus_fits_%[1]s && __CPROVER_w_ok(%[1]s, tartarus_size_%[1]s), \"%[3]s\");\n        __CPROVER_assume(tartarus_fits_%[1]s && __CPROVER_w_ok(%[1]s, tartarus_size_%[1]s));\n        __CPROVER_havoc_slice((void *)%[1]s, tartarus_size_%[1]s);\n    }\n",
			name, writes, a.frameWords(f, name))
	}
	if f.result != "void" {
		b.WriteString("    return tartarus_answer;\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// spelled is a parameter's name in the stand-in.
func (p asmParam) spelled(i int) string {
	if p.name == "" {
		return "tartarus_unnamed_" + strconv.Itoa(i+1)
	}
	return p.name
}

func (a assembly) pointsToVoid(f asmFunc, name string) bool {
	return slices.ContainsFunc(f.params, func(p asmParam) bool { return p.name == name && p.typ.target().ID == "empty" })
}

// frameWords is the text of the property that an object holds the frame.
func (a assembly) frameWords(f asmFunc, pointer string) string {
	size := a.frames[f.name][pointer]
	switch parsed, _ := asmframe.Parse(size); {
	case parsed.Bytes:
	case a.pointsToVoid(f, pointer):
		size += " " + asmframe.Bytes
	default:
		size += " element(s)"
	}
	return frameMark + f.name + " may write " + size + " behind " + pointer + ", and the object there is smaller"
}

const (
	frameMark   = "assembly frame: "
	noFrameSays = "which no frame can say"
)

// build gives the program from a body for each assembly function that it calls, in
// the program to. front are the front end's options of the sources in it.
func (a assembly) build(ctx context.Context, work, from, to string, front []string, cpp bool) (cmdResult, *frameProblem, error) {
	res := runCmd(ctx, FormalTimeout, nil, work, "goto-instrument", "--show-symbol-table", "--json-ui", from)
	if res.ExitCode != 0 {
		return res, nil, errors.New("goto-instrument shows no symbol table")
	}
	table, err := readSymbolTable(res.Stdout)
	if err != nil {
		return res, nil, err
	}
	called, problem := a.called(table)
	if problem != nil {
		return res, problem, nil
	}
	var headers, bodies, plain []string
	for _, f := range called {
		if problem := a.check(table, f); problem != nil {
			return res, problem, nil
		}
		if len(a.frames[f.name]) == 0 && a.elsewhere[f.name] == "" {
			plain = append(plain, f.name)
			continue
		}
		if !isHeaderPath(f.file) {
			return res, &frameProblem{at: f, add: "a declaration in a header, and there", why: "it is declared in a source file, so the gate cannot repeat its types"}, nil
		}
		if include := "#include " + strconv.Quote(f.file) + "\n"; !slices.Contains(headers, include) {
			headers = append(headers, include)
		}
		bodies = append(bodies, a.standIn(f))
	}
	if len(bodies) > 0 {
		file := asmFramesFile(work, cpp)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return res, nil, err
		}
		text := "/* Generated by L5-cbmc (CP 9.14a): what the prover knows of the assembly. */\n" + strings.Join(headers, "") + "\n" + strings.Join(bodies, "\n")
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			return res, nil, err
		}
		out := to
		if len(plain) > 0 {
			out = strings.TrimSuffix(to, ".gb") + "-frames.gb"
		}
		if res = runCmd(ctx, FormalTimeout, nil, work, "goto-cc", slices.Concat(front, []string{from, file, "-o", out})...); res.ExitCode != 0 {
			return res, nil, errors.New("goto-cc cannot build the stand-ins for the assembly")
		}
		from = out
		if len(plain) == 0 {
			return res, nil, nil
		}
	}
	if len(plain) == 0 {
		plain = a.syms // the program calls none: the tool copies it
	}
	if res = runCmd(ctx, FormalTimeout, nil, work, "goto-instrument", "--generate-function-body", "^("+strings.Join(plain, "|")+")$",
		"--generate-function-body-options", "nondet-return", from, to); res.ExitCode != 0 {
		return res, nil, errors.New("goto-instrument cannot build the stand-ins for the assembly")
	}
	return res, nil, nil
}

func isHeaderPath(p string) bool {
	return slices.Contains([]string{".h", ".hpp", ".hh", ".hxx"}, filepath.Ext(p))
}

// locateFrameFailures gives a frame that does not fit the caller's object the place
// of the call. The property stands in the stand-in, which is no file of the author.
func locateFrameFailures(ctx context.Context, sliceDir, tmpDir string, args []string, diags []diag.Diagnostic) {
	for i := range diags {
		words, ok := framePropertyWords(diags[i].Message)
		if !ok {
			continue
		}
		prop, _, _ := strings.Cut(strings.TrimPrefix(diags[i].Message, "Property "), " ")
		diags[i].Message = words + "."
		diags[i].Hint = "Give the function an object that holds all that it may write, or correct its frame (asm_writes) when it says too much."
		if strings.HasSuffix(words, noFrameSays) {
			diags[i].Hint = "Let the harness define the function with what it does, or leave the call out."
		}
		res := runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", append(asmCheckArgs(tmpDir, args), "--trace", "--property", prop)...)
		if file, line, ok := readTrace(res.Stdout, prop).caller(); ok && !res.TimedOut {
			diags[i].File, diags[i].Line = cbmcRelFile(file, sliceDir), line
		}
	}
}

// framePropertyWords are the words of a failed property that is a frame's.
func framePropertyWords(text string) (string, bool) {
	_, words, ok := strings.Cut(text, frameMark)
	return words, ok
}
