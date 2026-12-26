package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// A frame is a statement, and the prover believes it. The machine is asked whether it
// is true (CP 9.14a): after a lane gate passed, the tests of the slice run once more,
// and each of the slice's own assembly functions that has a frame gets, for each
// pointer in it, memory that holds the frame alone, with a pattern on both sides. What
// changes in the pattern was written outside the frame. The tests stay what decides
// which calls are made, so this asks about the calls that they make.

// framePassRule is the rule of a frame that the machine does not keep.
const framePassRule = "T-ASM-FRAME"

// framedFile is the generated source, framedTag the start of what it reports.
const (
	framedFile = "tartarus_framed"
	framedTag  = "tartarus_frame_"
)

// framedGates are the gates that ask: one for each lane that runs a program.
var framedGates = []string{dosGate, "L3-sparc-leon3", "L3-sparc-user", sparc64UserGate, kernelGate, "L4-gcc-O2", "L4-clang-O2", "L4-musl"}

// framedLanes are the lanes of a gate by the name that its traces carry; "" is the only
// lane of a gate that has one.
func framedLanes(gate string, m *contract.Manifest) map[string]string {
	out := map[string]string{}
	switch gate {
	case dosGate:
		out[lanes.LaneDOS16], out[lanes.LaneDOS32] = lanes.LaneDOS16, lanes.LaneDOS32
	case kernelGate:
		for _, row := range kernelRows(m) {
			out[row.Kernel.TraceArch] = row.Name
		}
	default:
		if on := lanes.ForGate(gate, false); len(on) == 1 {
			out[""] = on[0]
		}
	}
	return out
}

// framedOn are the functions with a frame whose assembly a lane links, sorted.
func framedOn(sliceDir string, m *contract.Manifest, lane string) []string {
	facts := selectionLane(lane)
	var files, out []string
	for _, s := range m.AllSources() {
		if contract.IsAsmSource(s) && m.SourceOnLaneFacts(s, facts) {
			files = append(files, s)
		}
	}
	for _, name := range asmGlobals(sliceDir, files) {
		if len(m.AsmWrites[name]) > 0 {
			out = append(out, name)
		}
	}
	return out
}

// framedSlice: m is the copy of a slice in which the calls go through the wrappers.
func framedSlice(m *contract.Manifest) bool {
	return len(m.Sources) > 0 && strings.HasPrefix(m.Sources[len(m.Sources)-1], framedFile+".")
}

// framesNoLaneRuns are the notes on assembly with a frame that no lane runs for this
// slice: a file for a CPU whose lanes leave the slice out.
func framesNoLaneRuns(sliceDir string, m *contract.Manifest) []string {
	if len(m.AsmWrites) == 0 {
		return nil
	}
	planners := lanePlanners(sliceDir, m, sdkPresent())
	var run []lanes.Lane
	for _, gate := range framedGates {
		if plan, ok := planners[gate]; !ok || plan().idle {
			continue
		}
		for _, lane := range framedLanes(gate, m) {
			run = append(run, selectionLane(lane))
		}
	}
	var notes []string
	for _, s := range m.AllSources() {
		if !contract.IsAsmSource(s) || slices.ContainsFunc(run, func(l lanes.Lane) bool { return m.SourceOnLaneFacts(s, l) }) {
			continue
		}
		for _, name := range asmGlobals(sliceDir, []string{s}) {
			if len(m.AsmWrites[name]) > 0 {
				notes = append(notes, "frame not tested: "+name+" in "+s+": no lane runs this file for the slice")
			}
		}
	}
	return notes
}

// framedCall is a function of the slice as the wrapper calls it.
type framedCall struct {
	name, result string
	params       []framedParam
	// not says why no wrapper can ask about it; "" when one can.
	not string
}

type framedParam struct{ name, text string }

// cast is the parameter's type: its text without the name.
func (p framedParam) cast() string {
	at := framedNameRe(p.name).FindStringIndex(p.text)
	before, after := p.text[:at[0]], strings.TrimSpace(p.text[at[1]:])
	if strings.HasPrefix(after, "[") {
		return strings.TrimSpace(before) + " *" + after[strings.Index(after, "]")+1:]
	}
	return strings.TrimSpace(before + after)
}

func framedNameRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
}

var framedLastNameRe = regexp.MustCompile(`([A-Za-z_]\w*)\s*(\[[^\]]*\]\s*)*$|\(\s*\*\s*([A-Za-z_]\w*)\s*\)`)

// framedDecl reads the declaration of name in the text of the slice's header.
func framedDecl(header, name string, frame asmframe.Frame) framedCall {
	f := framedCall{name: name}
	unread := func(why string) framedCall {
		return framedCall{name: name, not: why}
	}
	at := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*\(`).FindStringIndex(header)
	if at == nil {
		return unread("the slice header does not declare it as a function")
	}
	start := strings.LastIndexAny(header[:at[0]], ";{}\n") + 1
	for start > 1 && header[start-1] == '\n' { // the result may stand on a line of its own
		line := header[strings.LastIndex(header[:start-1], "\n")+1 : start-1]
		if strings.TrimSpace(line) == "" || strings.ContainsAny(line, "#;{}") || strings.HasSuffix(line, "\\") {
			break
		}
		start = strings.LastIndex(header[:start-1], "\n") + 1
	}
	f.result = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(header[start:at[0]]), "extern "))
	result, params, ok := splitPretty(strings.TrimSpace(f.result + "(" + framedParens(header[at[1]-1:]) + ")"))
	if !ok || result == "" {
		return unread("the gate cannot read its declaration")
	}
	for _, text := range params {
		p := framedParam{text: strings.Join(strings.Fields(text), " ")}
		if m := framedLastNameRe.FindStringSubmatch(p.text); m != nil && len(strings.Fields(strings.NewReplacer("*", " ", "[", " ").Replace(p.text))) > 1 {
			p.name = m[1] + m[3]
		}
		if p.name == "" || p.text == "..." {
			return unread("its declaration does not name every parameter")
		}
		f.params = append(f.params, p)
	}
	moved := 0
	for _, pointer := range frame.Pointers() {
		i := slices.IndexFunc(f.params, func(p framedParam) bool { return p.name == pointer })
		if i < 0 {
			return unread("its declaration has no parameter " + pointer)
		}
		if !framedVolatile(f.params[i]) {
			moved++
		}
	}
	if moved == 0 {
		return unread("it writes through volatile pointers only, and other memory would not be the same to it")
	}
	return f
}

func framedVolatile(p framedParam) bool { return framedNameRe("volatile").MatchString(p.text) }

// framedParens is what stands between the first parenthesis of text and its partner.
func framedParens(text string) string {
	depth := 0
	for i := range len(text) {
		switch text[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return text[1:i]
			}
		}
	}
	return "("
}

// framedHead is what each wrapper uses. The pattern differs from call to call, so a
// write of the value that stands there shows in the next one.
const framedHead = `/* Generated (CP 9.14a): each assembly function with a frame gets memory of its own. */
%s
#define T_FRAMED_MOST 512U
#define T_FRAMED_SIDE 64U
#define T_FRAMED_ROOM (T_FRAMED_MOST + T_FRAMED_SIDE + T_FRAMED_SIDE + 16U)

static size_t t_framed_mul(size_t a, unsigned long b)
{
    if (a == 0U || b == 0UL) {
        return 0U;
    }
    if (a > T_FRAMED_MOST || b > (unsigned long)(T_FRAMED_MOST / a)) {
        return T_FRAMED_MOST + 1U;
    }
    return a * (size_t)b;
}

static size_t t_framed_add(size_t a, size_t b)
{
    return a > T_FRAMED_MOST || b > T_FRAMED_MOST - a ? (size_t)(T_FRAMED_MOST + 1U) : a + b;
}

static unsigned char t_framed_pattern(size_t i, unsigned int turn)
{
    return (unsigned char)(128U + (((unsigned int)i * 37U + turn * 59U) & 127U));
}

static int t_framed_moves(const void *from, size_t size)
{
    return from != 0 && size <= T_FRAMED_MOST;
}

/* The place in room for from's bytes: as far from a multiple of 16 as they are. */
static unsigned char *t_framed_open(unsigned char *room, const void *from, size_t size, unsigned int turn)
{
    size_t i;
    size_t pad = ((size_t)from - (size_t)room) & 15U;
    unsigned char *at = room + T_FRAMED_SIDE + pad;
    for (i = 0U; i < T_FRAMED_ROOM; i++) {
        room[i] = t_framed_pattern(i, turn);
    }
    for (i = 0U; i < size; i++) {
        at[i] = ((const unsigned char *)from)[i];
    }
    return at;
}

/* Gives back what changed: 1 looked at, 2 its last element changed, 4 a write outside. */
static unsigned int t_framed_close(const unsigned char *room, const unsigned char *at, void *to, size_t size, size_t last, unsigned int turn)
{
    size_t i;
    size_t before = (size_t)(at - room);
    unsigned int found = size != 0U ? 1U : 0U;
    for (i = 0U; i < T_FRAMED_ROOM; i++) {
        if ((i < before || i >= before + size) && room[i] != t_framed_pattern(i, turn)) {
            found |= 4U;
        }
    }
    for (i = 0U; i < size; i++) {
        if (((unsigned char *)to)[i] != at[i]) {
            ((unsigned char *)to)[i] = at[i];
            if (i + last >= size) {
                found |= 2U;
            }
        }
    }
    return found;
}

static void t_framed_say(unsigned char *said, const char *tag, unsigned int found)
{
    unsigned int bit;
    for (bit = 1U; bit <= 8U; bit = bit * 2U) {
        if ((found & bit) != 0U && said[bit] == 0U) {
            said[bit] = 1U;
            t_emit_u32(tag, (t_u32)bit);
        }
    }
}
`

// framedPointer is one pointer that a wrapper asks about; its place in the list is the
// number in its tag.
type framedPointer struct{ function, name, size string }

// framedWrapper writes the wrapper of f, t_framed_<name>, which calls the function.
func framedWrapper(f framedCall, frame asmframe.Frame, first int, linkage string) (string, []framedPointer) {
	var b strings.Builder
	var asked []framedPointer
	var texts, args []string
	byName := map[string]framedParam{}
	for _, p := range f.params {
		byName[p.name] = p
		texts = append(texts, p.text)
		arg := p.name
		if frame[p.name] != "" && !framedVolatile(p) {
			arg = "t_at_" + p.name
		}
		args = append(args, arg)
	}
	signature := fmt.Sprintf("%s t_framed_%s(%s)", f.result, f.name, strings.Join(texts, ", "))
	fmt.Fprintf(&b, "\n%s%s;\n%s%s\n{\n", linkage, signature, linkage, signature)
	b.WriteString("    static unsigned int turns = 0U;\n    unsigned int turn = turns;\n    size_t part;\n")
	if f.result != "void" {
		fmt.Fprintf(&b, "    %s answer;\n", f.result)
	}
	var open, size, closing strings.Builder
	for _, name := range frame.Pointers() {
		p := byName[name]
		if framedVolatile(p) {
			continue
		}
		parsed, _ := asmframe.Parse(frame[name]) // the manifest has read it
		unit := "sizeof(*" + name + ")"
		if parsed.Bytes || framedNameRe("void").MatchString(p.text) {
			unit = "1U"
		}
		tag := first + len(asked)
		asked = append(asked, framedPointer{f.name, name, frame[name]})
		fmt.Fprintf(&b, "    static unsigned char t_said_%[1]s[9];\n    unsigned char t_room_%[1]s[T_FRAMED_ROOM];\n    size_t t_size_%[1]s = 0U;\n    %[2]s t_at_%[1]s = %[1]s;\n", name, p.cast())
		for _, product := range parsed.Sum {
			fmt.Fprintf(&size, "    part = %s;\n", unit)
			for _, factor := range product {
				value := factor.C("unsigned long")
				if factor.Behind {
					value = "(" + factor.Name + " == 0 ? (unsigned long)T_FRAMED_ROOM : " + value + ")"
				}
				fmt.Fprintf(&size, "    part = t_framed_mul(part, %s);\n", value)
			}
			fmt.Fprintf(&size, "    t_size_%[1]s = t_framed_add(t_size_%[1]s, part);\n", name)
		}
		fmt.Fprintf(&open, "    if (t_framed_moves(%[1]s, t_size_%[1]s)) {\n        t_at_%[1]s = (%[2]s)(void *)t_framed_open(t_room_%[1]s, %[1]s, t_size_%[1]s, turn);\n    }\n", name, p.cast())
		fmt.Fprintf(&closing, "    if (t_framed_moves(%[1]s, t_size_%[1]s)) {\n", name)
		if strings.Contains(f.result, "*") {
			fmt.Fprintf(&closing, "        if ((const unsigned char *)answer >= (const unsigned char *)t_at_%[1]s && (const unsigned char *)answer <= (const unsigned char *)t_at_%[1]s + t_size_%[1]s) {\n            answer = (%[2]s)(void *)((unsigned char *)%[1]s + ((const unsigned char *)answer - (const unsigned char *)t_at_%[1]s));\n        }\n", name, f.result)
		}
		fmt.Fprintf(&closing, "        t_framed_say(t_said_%[1]s, \"%[2]s%[3]d\", t_framed_close(t_room_%[1]s, (const unsigned char *)t_at_%[1]s, %[1]s, t_size_%[1]s, %[4]s, turn));\n    } else if (%[1]s != 0) {\n        t_framed_say(t_said_%[1]s, \"%[2]s%[3]d\", 8U);\n    }\n", name, framedTag, tag, unit)
	}
	b.WriteString("    turns = turn + 1U;\n" + size.String() + open.String())
	if call := f.name + "(" + strings.Join(args, ", ") + ");\n"; f.result != "void" {
		b.WriteString("    answer = " + call)
	} else {
		b.WriteString("    " + call)
	}
	b.WriteString(closing.String())
	if f.result != "void" {
		b.WriteString("    return answer;\n")
	}
	b.WriteString("}\n")
	return b.String(), asked
}

// framedStage is a copy of the slice in which every call of a framed assembly function
// goes through its wrapper.
type framedStage struct {
	dir   string
	m     *contract.Manifest
	asked []framedPointer
	// not are the functions that no wrapper can ask about, whole or behind one of
	// their pointers, with the reason.
	not map[string]string
}

func stageFramed(under, sliceDir string, m *contract.Manifest, names []string) (framedStage, error) {
	st := framedStage{dir: filepath.Join(under, filepath.Base(sliceDir)), not: map[string]string{}}
	raw, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(m.Header)))
	if err != nil {
		return st, err
	}
	header, _ := stripCommentsKeepLiterals(string(raw), false)
	linkage, ext := "", ".c"
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		linkage = `extern "C" `
		if i := slices.IndexFunc(m.AllSources(), func(s string) bool { return !contract.IsAsmSource(s) }); i >= 0 {
			ext = filepath.Ext(m.AllSources()[i])
		}
	}
	text := fmt.Sprintf(framedHead, "#include \"tartarus.h\"\n#include "+strconv.Quote(filepath.Base(m.Header)))
	var wrapped []string
	for _, name := range names {
		f := framedDecl(header, name, m.AsmWrites[name])
		if f.not != "" {
			st.not[name] = f.not
			continue
		}
		body, asked := framedWrapper(f, m.AsmWrites[name], len(st.asked), linkage)
		text += body
		st.asked = append(st.asked, asked...)
		for _, p := range f.params {
			if m.AsmWrites[name][p.name] != "" && framedVolatile(p) {
				st.not[name] = "behind " + p.name + ", which is volatile, and other memory would not be the same to it"
			}
		}
		wrapped = append(wrapped, name)
	}
	if len(wrapped) == 0 {
		return st, nil
	}
	if err := os.MkdirAll(st.dir, 0o700); err != nil {
		return st, err
	}
	if err := copyDirTree(sliceDir, st.dir); err != nil {
		return st, err
	}
	for _, file := range append(slices.Clone(m.AllSources()), m.Tests...) {
		if contract.IsAsmSource(file) {
			continue
		}
		path := filepath.Join(st.dir, filepath.Clean(file))
		body, err := os.ReadFile(path)
		if err != nil {
			return st, err
		}
		if err := os.WriteFile(path, append([]byte(framedDefines(string(body), wrapped)+"#line 1\n"), body...), 0o600); err != nil {
			return st, err
		}
	}
	if err := os.WriteFile(filepath.Join(st.dir, framedFile+ext), []byte(text), 0o600); err != nil {
		return st, err
	}
	staged := *m
	staged.Sources = append(slices.Clone(m.Sources), framedFile+ext)
	st.m = &staged
	return st, nil
}

// framedDefines sends the calls in body to the wrappers. The C file that defines the
// function for a lane without the assembly keeps its name for it.
func framedDefines(body string, wrapped []string) string {
	code, _ := stripCommentsKeepLiterals(body, false)
	var b strings.Builder
	for _, name := range wrapped {
		if !regexp.MustCompile(`(?m)^[A-Za-z_][\w \t*]*\b` + regexp.QuoteMeta(name) + `\s*\([^;{}]*\)\s*\{`).MatchString(code) {
			fmt.Fprintf(&b, "#define %[1]s t_framed_%[1]s\n", name)
		}
	}
	return b.String()
}

// framedRun runs the gates that want names on the slice in dir.
type framedRun func(dir string, m *contract.Manifest, want gateFilter) ([]diag.GateResult, []diag.Diagnostic, []TraceResult)

// withFrames asks the machine about the frames, on each gate of v that passed and that
// links assembly with one.
func withFrames(a invocationArgs, v VerifyInvocation, run framedRun) VerifyInvocation {
	if len(a.m.AsmWrites) == 0 || a.opts.part != nil {
		return v
	}
	on := map[string]map[string][]string{} // gate, trace name, functions
	var names []string
	for _, g := range v.Gates {
		if g.Status != diag.StatusPass || !slices.Contains(framedGates, g.Name) {
			continue
		}
		for arch, lane := range framedLanes(g.Name, a.m) {
			if fs := framedOn(a.sliceDir, a.m, lane); len(fs) > 0 {
				if on[g.Name] == nil {
					on[g.Name] = map[string][]string{}
				}
				on[g.Name][arch] = fs
				names = append(names, fs...)
			}
		}
	}
	if len(on) == 0 {
		return v
	}
	slices.Sort(names)
	names = slices.Compact(names)
	fail := func(gate, message, hint string) {
		for i := range v.Gates {
			if v.Gates[i].Name == gate && v.Gates[i].Status == diag.StatusPass {
				v.Gates[i].Status, v.Gates[i].Summary = diag.StatusFail, "the frame of an assembly function does not hold"
			}
		}
		v.Diags = append(v.Diags, diag.Diagnostic{
			Gate: gate, Tool: "tartarus-runner", RuleID: framePassRule, Severity: "error",
			File: contract.ManifestFilename, Message: message, Hint: hint, FaultClass: diag.FaultContract,
		})
	}
	setup := func(err error) VerifyInvocation {
		for _, gate := range framedGates {
			if on[gate] != nil {
				fail(gate, "The frames in asm_writes could not be asked about: "+err.Error()+".", "Correct what the message names; a frame that nothing has asked about is not taken as true.")
			}
		}
		return v
	}
	under, err := mkdirTempFixed("tartarus-framed")
	if err != nil {
		return setup(err)
	}
	defer os.RemoveAll(under)
	st, err := stageFramed(under, a.sliceDir, a.m, names)
	if err != nil {
		return setup(err)
	}
	var gates []diag.GateResult
	var diags []diag.Diagnostic
	var traces []TraceResult
	if st.m != nil {
		gates, diags, traces = run(st.dir, st.m, func(gate string) bool { return on[gate] != nil })
	}
	for i := range v.Gates {
		gate := v.Gates[i].Name
		if on[gate] == nil {
			continue
		}
		outside := false
		answers := framedAnswers(gate, on[gate], traces, st)
		for _, ans := range answers {
			if ans.found&4 != 0 {
				outside = true
				p := st.asked[ans.pointer]
				fail(gate, fmt.Sprintf("%s writes outside its frame%s: asm_writes says %s behind %s.", p.function, onArch(ans.arch), p.size, p.name),
					"State all that the function may write behind this pointer. A proof that uses the frame as it stands relies on memory that the machine changes. A function that compares this pointer with another one into the same object cannot be asked this way: give the prover a C model of it (formal_models) in place of the frame.")
			}
		}
		at := slices.IndexFunc(gates, func(g diag.GateResult) bool { return g.Name == gate })
		switch {
		case outside || st.m == nil:
		case at < 0:
			fail(gate, "The tests did not run a second time with memory of its own for each assembly function.", "Run the gate again; a frame that nothing has asked about is not taken as true.")
		case gates[at].Status != diag.StatusPass || slices.ContainsFunc(diags, func(d diag.Diagnostic) bool { return d.Gate == gate }):
			fail(gate, "The tests pass, and they fail when each assembly function gets memory that holds its frame alone: "+framedFirst(gate, gates[at], diags),
				"The function reads more behind the pointer than its frame holds, keeps the pointer, or compares it with another one. State a size that holds all that it uses; where no size can say it, give the prover a C model (formal_models) in place of the frame.")
		}
		if v.Gates[i].Status == diag.StatusPass {
			v.Gates[i].Notes = append(v.Gates[i].Notes, framedNotes(answers, on[gate], st)...)
		}
	}
	return v
}

func onArch(arch string) string {
	if arch == "" {
		return ""
	}
	return " on " + arch
}

// framedFirst is the first thing that a gate says of its failure.
func framedFirst(gate string, g diag.GateResult, diags []diag.Diagnostic) string {
	for _, d := range diags {
		if d.Gate == gate {
			return d.Message
		}
	}
	return g.Summary
}

// framedAnswer is what the tests showed of one pointer on one lane.
type framedAnswer struct {
	arch    string
	pointer int
	found   int
}

func framedAnswers(gate string, on map[string][]string, traces []TraceResult, st framedStage) []framedAnswer {
	var out []framedAnswer
	for _, arch := range sortedKeys(on) {
		for i, p := range st.asked {
			if !slices.Contains(on[arch], p.function) {
				continue
			}
			ans := framedAnswer{arch: arch, pointer: i}
			prefix := "T_DIFF:" + framedTag + strconv.Itoa(i) + "="
			for _, tr := range traces {
				if tr.Gate != gate || arch != "" && tr.Arch != arch {
					continue
				}
				for _, line := range tr.DiffLines {
					if value, ok := strings.CutPrefix(line, prefix); ok {
						bit, _ := strconv.ParseInt(value, 0, 32)
						ans.found |= int(bit)
					}
				}
			}
			out = append(out, ans)
		}
	}
	return out
}

func sortedKeys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// framedNotes say which frames the tests showed on a gate that passed, and which not.
func framedNotes(answers []framedAnswer, on map[string][]string, st framedStage) []string {
	var shown, notes []string
	for _, ans := range answers {
		p := st.asked[ans.pointer]
		what := fmt.Sprintf("%s behind %s%s", p.function, p.name, onArch(ans.arch))
		switch {
		case ans.found&1 == 0 && ans.found&8 != 0:
			notes = append(notes, "frame not tested: "+what+": each call may write more than 512 bytes; add a test with a smaller one")
		case ans.found&1 == 0:
			notes = append(notes, "frame not tested: "+what+": no test calls it with something to write there")
		case ans.found&2 == 0:
			shown = append(shown, what+" (its last element never changed)")
		default:
			shown = append(shown, what)
		}
	}
	for _, arch := range sortedKeys(on) {
		for _, name := range on[arch] {
			if why := st.not[name]; why != "" {
				notes = append(notes, "frame not tested: "+name+onArch(arch)+": "+why)
			}
		}
	}
	if len(shown) > 0 {
		notes = append([]string{"frames that the tests kept to: " + strings.Join(shown, ", ")}, notes...)
	}
	return notes
}
