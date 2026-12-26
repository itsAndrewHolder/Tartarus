package gates

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/linttool"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

// CP 9.13l: L5-cbmc calls every exported function that a program can call with
// any input, one program per function, beside the written harnesses and never in
// place of one. The report says of each exported function whether the proof
// covers every input, only what a harness or a test gives it, or nothing.

// everyInputItem is the part of the gate's plan that these programs answer.
const everyInputItem = "every input of each exported function, or why not"

// everyInputRule is the finding of a function that fails for some input.
const everyInputRule = "T-L5-EVERY-INPUT"

// everyInputUnwind is the second try for a function whose loops need more steps
// than the slice's cbmc_unwind, which its author chose for the harnesses.
const everyInputUnwind = 70

// everyInputReserve is the end of the check container's time, which no program
// of these may use: what has no answer by then is not proved, and the check
// still ends with a report.
const everyInputReserve = 30 * time.Second

// processStart stands for the start of the check container.
var processStart = time.Now()

const noTimeLeft = "no time was left in this check"

// exportsTopic names the answers of askExports in the invocation's log.
const exportsTopic = "exports"

// exportFacts is what `tartarus-lint --exports` says (tools/tartarus-lint/src/exports.cpp).
type exportFacts struct {
	Declared []declaredFunc `json:"declared"`
	Defined  []definedFunc  `json:"defined"`
	// Unread are the files that do not compile: nothing in them is known.
	Unread []string `json:"unread"`
	// Gives: a function that the slice's callers can call gives them an address,
	// or an object that they can name holds one (Lenders: the files of those).
	Gives   bool           `json:"-"`
	Lenders []string       `json:"lenders"`
	Objects []staticObject `json:"objects"`
}

// staticObject is an object that keeps its value between calls and can change.
type staticObject struct {
	Name    string `json:"name"`
	File    string `json:"file"`
	Through string `json:"through"`
	// Given: something takes its address, or other files know its name.
	Given bool `json:"given"`
	// Types are those of the object and of all its parts.
	Types []string `json:"types"`
}

type declaredFunc struct {
	Name string `json:"name"`
	File string `json:"file"`
	Line int    `json:"line"`
	// Through is the public header that was read: File may be a part of it that
	// does not compile alone.
	Through string `json:"through"`
	Returns bool   `json:"returns"`
	// Gives: a caller can get an address from it.
	Gives  bool `json:"gives"`
	Params []struct {
		Name   string `json:"name"`
		Type   string `json:"type"`
		Object string `json:"object"` // of a pointer: the type it points to, without typedefs
		Kind   string `json:"kind"`
		Why    string `json:"why"`
	} `json:"params"`
	Why string `json:"why"`
}

type definedFunc struct {
	Name   string `json:"name"`
	File   string `json:"file"` // the source that was read
	In     string `json:"in"`   // the file that holds the text: File, or a header
	Line   int    `json:"line"`
	Static bool   `json:"static"`
	// Names are the functions that the body names, also in the tables it reads.
	Names []string `json:"names"`
	// What the prover does not model: an object that another thread or a device
	// can change, one that keeps its first value for a const member, what it
	// passes over in silence, and a floating value that becomes an integer.
	Shared   string `json:"shared"`
	Fixed    string `json:"fixed"`
	Unseen   string `json:"unseen"`
	Converts bool   `json:"converts"`
	Params   []struct {
		Name  string `json:"name"`
		First string `json:"first"`
		Later bool   `json:"later"`
		Array bool   `json:"array"`
		Calls []struct {
			Function string `json:"function"`
			Argument int    `json:"argument"`
			Whole    bool   `json:"whole"`
			First    bool   `json:"first"`
		} `json:"calls"`
	} `json:"params"`
	Duties []struct {
		Line      int    `json:"line"`
		Condition string `json:"condition"` // constants as numbers: the program sees the header alone
		Text      string `json:"text"`      // as the source has it
	} `json:"duties"`
}

// askExports asks tartarus-lint for the functions of the slice's public headers
// and, for a slice in C, for the definitions in every source that a proof links.
func askExports(ctx context.Context, sliceDir string, m *contract.Manifest) (exportFacts, error) {
	var facts exportFacts
	cxx := contract.IsCxxTier(m.EffectiveCompliance())
	var headers []string
	for _, h := range append([]string{m.Header}, m.GeneratedHeaders()...) {
		if h != "" {
			headers = append(headers, filepath.Join(sliceDir, filepath.Clean(h)))
		}
	}
	if headers = uniqueStrings(headers); len(headers) == 0 {
		return facts, nil
	}
	files := slices.Clone(headers)
	flags := cStdArgs(m)
	if cxx {
		flags = append(flags, "-xc++")
	} else {
		for _, v := range backendVariants(m) {
			for _, f := range proofSources(sliceDir, m, v.lane) {
				if filepath.Ext(f) == ".c" {
					files = append(files, f)
				}
			}
		}
	}
	// The headers of the lane that the prover reads: a duty's numbers are its.
	flags = append(flags, cIncludeRuntimeArgsForLane(sliceDir, m, lanes.LaneAnalysis)...)
	flags = append(flags, "-D__CPROVER__")
	out, stderr, err := linttool.Output(linttool.Topic(ctx, exportsTopic), []string{"--exports"}, uniqueStrings(files), flags)
	if err != nil {
		return facts, fmt.Errorf("tartarus-lint --exports: %w: %s", err, strings.TrimSpace(stderr))
	}
	if err := json.Unmarshal(out, &facts); err != nil {
		return facts, fmt.Errorf("tartarus-lint --exports: %w", err)
	}
	for _, h := range headers {
		if slices.Contains(facts.Unread, h) {
			return facts, fmt.Errorf("the public header %s does not compile: %s", filepath.Base(h), strings.TrimSpace(stderr))
		}
	}
	// A public header may only include others, or hold its functions in a part
	// that says nothing without it: what the slice's own files declare counts.
	public := slices.Clone(headers)
	for _, f := range includedFiles(sliceDir, m, headers) {
		public = append(public, filepath.Join(sliceDir, f))
	}
	seen := map[string]bool{}
	var declared []declaredFunc
	for _, d := range facts.Declared {
		if facts.Gives = facts.Gives || d.Gives && !inRuntime(d.File); !slices.Contains(public, filepath.Clean(d.File)) || seen[d.Name] {
			continue
		}
		seen[d.Name] = true
		declared = append(declared, d)
	}
	facts.Declared = declared
	facts.Gives = facts.Gives || slices.ContainsFunc(facts.Lenders, func(file string) bool { return !inRuntime(file) })
	return facts, nil
}

// inRuntime: the runtime's own functions know no object of a slice.
func inRuntime(file string) bool {
	rel, err := filepath.Rel(includeDir(), file)
	return err == nil && filepath.IsLocal(rel)
}

// proofSources are the sources of the slice that a proof on lane links, with
// those of its dependencies and the C models of assembly.
func proofSources(sliceDir string, m *contract.Manifest, lane string) []string {
	return slices.Concat(sliceSourcePaths(sliceDir, m, lane), depSourcePaths(m, lane), formalModelPaths(sliceDir, m, lane))
}

// everyInput is the run of one slice.
type everyInput struct {
	gate     string
	sliceDir string
	m        *contract.Manifest
	facts    exportFacts
	variants []backendVariant
	stage    *l5Stage
	asm      assembly
	// shared are the report's words for each call that took another one's answer.
	shared []string
	// elsewhere is said of a function that is assembly on some backends only:
	// whether its C is proved, or reached by a proof, on every other one.
	elsewhere map[string]bool
}

// asmBody is why no program calls a function that is assembly.
const asmBody = "its body is assembly"

// asmModel is the same of one that the prover has a C model of (formal_models):
// a harness can call it, so it needs no entry of proof_gaps.
const asmModel = asmBody + ", and a proof reads only the C model of it"

// calledFunc is one exported function on one backend: the program that calls
// it, or why there is none.
type calledFunc struct {
	decl    declaredFunc
	def     *definedFunc
	variant int
	why     string
	header  string
	path    string
	// mixed: the function also reads a part of the object that it has not
	// written, so a failure may come from an object that no caller has.
	mixed bool
	// under is what a proof of the function takes for granted beside the
	// duties: with it, no proof covers every input.
	under    string
	converts bool
	// blind names a call that the prover knows by its result type alone.
	blind string
	// locks are the calls that the program gives a body from lockBodies.
	locks []string
}

// blindCallRe are the functions of <threads.h>: CBMC 6.6 has a body for each
// that returns any value and does nothing else.
var blindCallRe = regexp.MustCompile(`^(?:(?:mtx|cnd|thrd|tss)_[a-z]+|call_once)$`)

// lockBodies are the parameters of those that a program defines itself: the call
// succeeds. What then fails is the function's own, and what holds is no proof
// for a call that is refused. A wait is not among them: another thread changes
// the slice's objects before it ends.
var lockBodies = map[string]string{
	"mtx_init": "mtx_t *a, int b", "mtx_lock": "mtx_t *a", "mtx_trylock": "mtx_t *a", "mtx_unlock": "mtx_t *a",
	"mtx_timedlock": "mtx_t *a, const struct timespec *b", "mtx_destroy": "mtx_t *a",
	"cnd_init": "cnd_t *a", "cnd_signal": "cnd_t *a", "cnd_broadcast": "cnd_t *a", "cnd_destroy": "cnd_t *a",
}

// lockBody is the text of one of them.
func lockBody(name string) string {
	if strings.HasSuffix(name, "_destroy") {
		return "void " + name + "(" + lockBodies[name] + ") { }\n"
	}
	return "int " + name + "(" + lockBodies[name] + ") { return thrd_success; }\n"
}

// functionProofs says, for the gate result written of the harnesses and tests,
// what is proved of each exported function, and adds what it finds. Without
// stages the prover did not run, so nothing is.
func functionProofs(ctx context.Context, sliceDir string, m *contract.Manifest, stages *l5StageCache, written gateOutput) gateOutput {
	var facts exportFacts
	var err error
	if stages != nil && stages.exports != nil {
		facts = *stages.exports
	} else {
		facts, err = askExports(ctx, sliceDir, m)
	}
	if err != nil {
		if stages == nil {
			written.Gate.Notes = append(written.Gate.Notes, "the exported functions are not known: "+err.Error())
			return written
		}
		out := cbmcSetupFailure(proofGate, err)
		written.Diags = append(written.Diags, out.Diags...)
		written.Gate.Status, written.Gate.Summary = diag.StatusFail, err.Error()
		return written
	}
	e := &everyInput{gate: proofGate, sliceDir: sliceDir, m: m, facts: facts, variants: backendVariants(m), asm: assemblyOf(sliceDir, m)}
	var calls []*calledFunc
	for _, d := range facts.Declared {
		for v := range e.variants {
			calls = append(calls, e.call(d, v))
		}
	}
	answers := make([]inputAnswer, len(calls))
	nothing := ""
	switch {
	case stages == nil:
		nothing = "L5-cbmc did not run: " + written.Gate.Summary
	case written.Gate.Status != statusRan && written.Gate.Status != diag.StatusFail:
		nothing = "the prover cannot read the slice"
	default:
		if err := e.prove(ctx, stages, calls, answers); err != nil {
			nothing = "the programs could not be built: " + err.Error()
		}
	}
	proofs := &diag.FunctionProofs{Exported: len(facts.Declared)}
	for i, d := range facts.Declared {
		n := len(e.variants)
		state, why := e.settleFunction(calls[i*n:(i+1)*n], answers[i*n:(i+1)*n], written.reachedOn)
		if nothing != "" {
			state, why = diag.ProvedNothing, nothing
		}
		proofs.Add(d.Name, state, why)
		if !slices.ContainsFunc(answers[i*n:(i+1)*n], func(a inputAnswer) bool { return !a.holds && !a.partly }) {
			proofs.Duties = append(proofs.Duties, e.duties(calls[i*n:(i+1)*n])...)
		}
	}
	written.Gate.Functions = proofs
	written.Gate.Notes = append(written.Gate.Notes, e.shared...)
	if wrong := e.asm.falseEntries(e.gate, m); len(wrong) > 0 {
		written.Diags = append(written.Diags, wrong...)
		if written.Gate.Status != diag.StatusFail {
			written.Gate.Status, written.Gate.Summary = diag.StatusFail, "an entry of asm_writes is not true"
		}
	}
	// What a proof that failed would reach is not known: its own finding comes first.
	if nothing == "" && written.asked {
		found, summary := e.coverGaps(proofs, calls), "an entry of proof_gaps is not true"
		if isTier0Manifest(m) {
			if bare := e.unreached(proofs, answers); len(bare) > 0 {
				found, summary = append(found, bare...), "no proof reaches an exported function"
			}
		}
		if len(found) > 0 {
			written.Diags = append(written.Diags, found...)
			if written.Gate.Status != diag.StatusFail {
				written.Gate.Status, written.Gate.Summary = diag.StatusFail, summary
			}
		}
	}
	for i := 0; i < len(calls); i += len(e.variants) {
		if found := e.findings(answers[i : i+len(e.variants)]); len(found) > 0 {
			written.Diags = append(written.Diags, found...)
			if written.Gate.Status != diag.StatusFail {
				written.Gate.Status, written.Gate.Summary = diag.StatusFail, "an exported function fails for some input"
			}
		}
	}
	if nothing == "" {
		written.seen = append(written.seen, everyInputItem)
	}
	if noProofHarness(m) && written.Gate.Status == statusRan {
		if proofs.EveryInput+proofs.TestValues == 0 {
			return gateOutput{Gate: diag.GateResult{
				Name:    proofGate,
				Status:  diag.StatusSkipped,
				Summary: noHarnessSkip, Functions: proofs,
			}}
		}
		written.Gate.Summary = fmt.Sprintf("no formal_harnesses; %d of %d exported functions proved for every input", proofs.EveryInput, proofs.Exported)
	}
	return written
}

// findings are the failures of one function, once per place. A backend is named
// only when another one passes there.
func (e *everyInput) findings(answers []inputAnswer) []diag.Diagnostic {
	var out []diag.Diagnostic
	var backends [][]string
	for v, a := range answers {
		if a.finding == nil {
			continue
		}
		at := slices.IndexFunc(out, func(d diag.Diagnostic) bool { return d.File == a.finding.File && d.Line == a.finding.Line })
		if at < 0 {
			at = len(out)
			out, backends = append(out, *a.finding), append(backends, nil)
		}
		backends[at] = append(backends[at], e.variants[v].label)
	}
	for i := range out {
		if len(backends[i]) < len(answers) {
			out[i].Message = backends[i][0] + ": " + out[i].Message
		}
	}
	return out
}

// call finds out whether a program can call d on a backend with any input.
func (e *everyInput) call(d declaredFunc, variant int) *calledFunc {
	c := &calledFunc{decl: d, variant: variant, why: d.Why, header: sliceItem(e.sliceDir, d.Through)}
	if c.why != "" {
		return c
	}
	lane := e.variants[variant].lane
	sources := proofSources(e.sliceDir, e.m, lane)
	c.def = e.definition(d.Name, sources, "")
	if c.def == nil {
		c.why = "no C source of the slice defines it"
		unread := slices.IndexFunc(e.facts.Unread, func(f string) bool { return slices.Contains(sources, f) })
		switch {
		case unread >= 0:
			c.why = "tartarus-lint cannot read " + filepath.Base(e.facts.Unread[unread])
		case slices.Contains(e.asm.syms, d.Name):
			c.why = asmBody
		case len(e.facts.Unread) > 0:
			c.why = "tartarus-lint cannot read " + filepath.Base(e.facts.Unread[0])
		}
		return c
	}
	if slices.Contains(formalModelPaths(e.sliceDir, e.m, lane), c.def.File) {
		c.why = asmModel
		return c
	}
	objects := 0
	for i, p := range d.Params {
		name := c.param(i)
		switch {
		case p.Kind == "":
			c.why = name + " " + p.Why
			return c
		case p.Kind == "object":
			if objects++; objects > 1 {
				c.why = "it takes more than one pointer"
				return c
			}
			why, mixed := e.fills(c.def, i, sources, nil)
			if why != "" {
				c.why = name + " " + why
				return c
			}
			c.mixed = mixed
			if own := e.lent(p.Object, sources); own != "" {
				c.under = name + " may be the address of " + own + ", which the slice uses itself, and the proof takes another object"
			}
		}
	}
	e.look(c, sources)
	return c
}

// look walks through the functions that c can reach and says what a proof of c
// takes for granted. A call through a pointer reaches only functions that some
// body or table on the way names.
func (e *everyInput) look(c *calledFunc, sources []string) {
	models := formalModelPaths(e.sliceDir, e.m, e.variants[c.variant].lane)
	seen := map[*definedFunc]bool{c.def: true}
	for next := []*definedFunc{c.def}; len(next) > 0; next = next[1:] {
		def := next[0]
		c.converts = c.converts || def.Converts
		if c.under == "" {
			switch {
			case slices.Contains(models, def.File):
				c.under = "it calls " + def.Name + ", whose body is assembly, and the proof reads the C model of it"
			case def.Shared != "":
				c.under = def.Name + " reads " + def.Shared + ", which another thread or a device can change, and the proof takes it for an ordinary object"
			case def.Fixed != "":
				c.under = def.Name + " uses " + def.Fixed + ", which has a const member, so the proof knows only its first value"
			case def.Unseen != "":
				c.under = def.Name + " has something that the prover does not see: " + def.Unseen
			}
		}
		for _, name := range def.Names {
			if c.under == "" && slices.Contains(e.asm.syms, name) {
				c.under = "it calls " + name + ", whose body is assembly, and the proof does not see what that does to the slice's objects"
			}
			to := e.definition(name, sources, def.File)
			if to != nil && !seen[to] {
				seen[to] = true
				next = append(next, to)
			}
			if to != nil || !blindCallRe.MatchString(name) {
				continue
			}
			taken := "it calls " + name + ", of which the prover knows nothing"
			if lockBodies[name] == "" {
				c.blind = taken
			} else if !slices.Contains(c.locks, name) {
				c.locks = append(c.locks, name)
				taken = "it calls " + name + ", and the proof lets each such call succeed"
			}
			if c.under == "" {
				c.under = taken
			}
		}
	}
}

// lent names an object of the slice, or of a slice below it, that a caller can
// have the address of and that a pointer to object can name: one that a header
// names, or one whose address something takes while a function gives addresses.
func (e *everyInput) lent(object string, sources []string) string {
	for _, o := range e.facts.Objects {
		inHeader := o.File != o.Through || filepath.Ext(o.Through) != ".c"
		switch {
		case filepath.Ext(o.Through) == ".c" && !slices.Contains(sources, o.Through), inRuntime(o.File):
		case !inHeader && !(o.Given && e.facts.Gives):
		case strings.HasSuffix(object, "char"), slices.Contains(o.Types, object): // a character is a part of everything
			return o.Name
		}
	}
	return ""
}

// param is the name of a parameter as the definition has it.
func (c *calledFunc) param(i int) string {
	if c.def != nil && i < len(c.def.Params) && c.def.Params[i].Name != "" {
		return c.def.Params[i].Name
	}
	if name := c.decl.Params[i].Name; name != "" {
		return name
	}
	return "argument_" + strconv.Itoa(i+1)
}

// definition finds a function's body among the sources of a backend. caller is
// the file that names it, or "" for an exported function: a static function is
// known in its own file alone.
func (e *everyInput) definition(name string, sources []string, caller string) *definedFunc {
	var found *definedFunc
	for i, def := range e.facts.Defined {
		if def.Name != name || !slices.Contains(sources, def.File) || def.Static && def.File != caller {
			continue
		}
		if found == nil || def.File == caller {
			found = &e.facts.Defined[i]
		}
	}
	return found
}

// fills says why the object that parameter i points to is more than a place
// for the answer: "" when the function writes to it before it reads it. The
// object that the program gives it holds any value, so a reader that is taken
// for a filler can only fail a proof, never pass one; mixed says that it may be
// one, since it reads some part before it writes that part.
func (e *everyInput) fills(def *definedFunc, i int, sources, above []string) (why string, mixed bool) {
	const reads = "points to an object that the function reads"
	const array = "points to more than one object, or is kept"
	place := fmt.Sprintf("%s#%d", def.Name, i)
	if i >= len(def.Params) || slices.Contains(above, place) {
		return reads, true
	}
	p := def.Params[i]
	switch {
	case p.Array:
		return array, true
	case p.First == "reads":
		return reads, true
	}
	mixed = p.Later
	for _, call := range p.Calls {
		callee := e.definition(call.Function, sources, def.File)
		if callee == nil {
			if call.First || call.Whole {
				return "is handed to " + call.Function + ", which is in no C source of the slice", true
			}
			mixed = true
			continue
		}
		why, readsPart := e.fills(callee, call.Argument, sources, append(above, place))
		if why != "" && call.First || why == array && call.Whole {
			return why, true
		}
		mixed = mixed || why != "" || readsPart
	}
	return "", mixed
}

// program is the text that calls the function once: each value is a variable
// that nothing sets, which the prover takes as any value of its type, and the
// pointer is NULL or names an object with any content. The caller's duties hold
// first. With open, the program says instead that nothing is left of the inputs.
func (c *calledFunc) program(open bool) string {
	var vars, set, args []string
	for i, p := range c.decl.Params {
		name := c.param(i)
		args = append(args, name)
		if p.Kind == "object" {
			vars = append(vars, p.Type+" tartarus_object;", "int tartarus_null;", p.Type+" *"+name+" = &tartarus_object;")
			set = append(set, "if (tartarus_null != 0) {\n        "+name+" = 0;\n    }")
			continue
		}
		vars = append(vars, p.Type+" "+name+";")
	}
	for _, duty := range c.def.Duties {
		set = append(set, assumePrefix+duty.Condition+") ? 1 : 0);")
	}
	last := c.decl.Name + "(" + strings.Join(args, ", ") + ");"
	if c.decl.Returns {
		last = "(void)" + last
	}
	if open {
		last = `__CPROVER_assert(0, "the duties allow an input");`
	}
	bodies := ""
	if len(c.locks) > 0 {
		bodies = "#include <threads.h>\n"
		for _, name := range c.locks {
			bodies += lockBody(name)
		}
	}
	// A macro of the header may have the function's name and call another one.
	return fmt.Sprintf("/* Generated by L5-cbmc (CP 9.13l): %s with any input. */\n%s#include %s\n#undef %s\n%s\nint main(void)\n{\n    %s\n    return 0;\n}\n",
		c.decl.Name, cproverIncludeLine(), strconv.Quote(c.header), c.decl.Name, bodies, strings.Join(append(append(vars, set...), last), "\n    "))
}

// assumePrefix starts the line of a duty in a program.
const assumePrefix = "__CPROVER_assume(("

// dutyAt is the source line of the duty that stands on a line of the program.
func (c *calledFunc) dutyAt(line int) (int, bool) {
	n := -1
	for i, text := range strings.Split(c.program(false), "\n") {
		if strings.HasPrefix(strings.TrimSpace(text), assumePrefix) {
			if n++; i+1 == line && n < len(c.def.Duties) {
				return c.def.Duties[n].Line, true
			}
		}
	}
	return 0, false
}

// inputAnswer is what the prover says of one program.
type inputAnswer struct {
	// ran: the program ran, or another backend's run is this one's too.
	ran   bool
	holds bool
	// partly: every argument holds, but only under what why says.
	partly  bool
	cut     bool // the check's own end or the memory stood in the way
	why     string
	finding *diag.Diagnostic
}

// prove runs the program of every call that has one.
func (e *everyInput) prove(ctx context.Context, stages *l5StageCache, calls []*calledFunc, answers []inputAnswer) error {
	var run []int
	for i, c := range calls {
		if c.why == "" {
			run = append(run, i)
		}
	}
	if len(run) == 0 {
		return nil
	}
	st, err := stages.get(ctx, opencode.FormalAssertHalting)
	if err != nil {
		return err
	}
	e.stage = st
	dir := filepath.Join(st.tmpDir, "every-input")
	for _, i := range run {
		c := calls[i]
		work := filepath.Join(dir, fmt.Sprintf("%s-%d", c.decl.Name, c.variant))
		if err := os.MkdirAll(work, 0o700); err != nil {
			return err
		}
		c.path = filepath.Join(work, c.decl.Name+".every_input.c")
		if err := os.WriteFile(c.path, []byte(c.program(false)), 0o600); err != nil {
			return err
		}
	}
	// A function that reaches no source of a backend is proved on the first one
	// for all of them, as a harness is (CP 7.12a).
	var first, groups []int
	var files [][]string
	for _, i := range run {
		if calls[i].variant == 0 {
			groups = append(groups, i)
			files = append(files, []string{calls[i].path})
		}
	}
	same := map[string]bool{}
	if len(e.variants) > 1 && envcfg.L5SkipUnreached() && len(files) > 0 {
		reaches, doubt := l5Reaching(files, st.variantInputs, includeDirsOf(st.variantArgs[0]))
		for g, i := range groups {
			same[calls[i].decl.Name] = doubt == "" && !reaches[g]
		}
	}
	for _, i := range run {
		if calls[i].variant == 0 || !same[calls[i].decl.Name] {
			first = append(first, i)
		}
	}
	// A function without an answer within the formal timeout is not proved, and
	// that is a result to keep. One that the check had no time for is not, nor one
	// whose prover the kernel ended.
	runCtx, _ := trackCacheInterruption(withProofScope(ctx, st.scope))
	runCtx, cancel := context.WithDeadline(runCtx, everyInputEnd())
	defer cancel()
	defer func() {
		if ctx.Err() != nil || slices.ContainsFunc(answers, inputAnswer.byChance) {
			markCacheInterruption(ctx)
		}
	}()
	sandbox := envcfg.SandboxResources()
	jobs := envcfg.L5Jobs(len(first), sandbox)
	runCtx = withMemoryLimit(runCtx, max(sandbox.MemoryBytes-everyInputSpare, everyInputSpare)/int64(jobs))
	ask := func(i int) {
		c := calls[i]
		program := l5Program{harness: "every input of " + c.decl.Name, backend: l5Backend(e.variants[c.variant]), form: string(st.form)}
		timeL5Program(e.m.Name, program, func() (gateOutput, string) {
			answers[i] = e.ask(runCtx, c)
			word := "open" // for the timing file alone
			if answers[i].holds {
				word = statusRan
			}
			return gateOutput{Gate: diag.GateResult{Status: word}}, ""
		})
	}
	e.askAll(runCtx, calls, first, answers, jobs, ask, func(i int) (programShape, error) {
		return shapeOf(runCtx, e.stage.sliceDir, filepath.Dir(calls[i].path), e.programArgs(calls[i]), e.m)
	})
	for i, c := range calls {
		if c.why == "" && !answers[i].ran {
			answers[i] = answers[i-c.variant]
		}
	}
	return nil
}

// askAll asks the calls of run, or gives them the answer of an equal one (CP 9.14a). The
// first call of each function is asked in any case, so it only waits for its own program:
// the comparison runs beside it, on the processors that the proofs leave free. All other
// calls wait for the comparison.
func (e *everyInput) askAll(ctx context.Context, calls []*calledFunc, run []int, answers []inputAnswer, jobs int, ask func(i int), shape func(i int) (programShape, error)) {
	var heads, rest []int
	backends := map[string]int{}
	for _, i := range run {
		if backends[calls[i].decl.Name]++; backends[calls[i].decl.Name] == 1 {
			heads = append(heads, i)
		} else {
			rest = append(rest, i)
		}
	}
	if len(rest) == 0 || !envcfg.L5SkipUnreached() {
		each(slices.Concat(heads, rest), jobs, ask)
		return
	}
	built, release := make([]chan struct{}, len(calls)), make([]func(), len(calls))
	for _, i := range run {
		built[i] = make(chan struct{})
		release[i] = sync.OnceFunc(func() { close(built[i]) })
		if backends[calls[i].decl.Name] < 2 {
			release[i]()
		}
	}
	cpus := make(chan struct{}, compareJobs(jobs))
	var from []int
	compared := make(chan struct{})
	go func() {
		defer close(compared)
		compare := slices.DeleteFunc(slices.Concat(heads, rest), func(i int) bool { return backends[calls[i].decl.Name] < 2 })
		from = e.shareCalls(calls, sameDigests(ctx, len(calls), compare, cpus, func(i int) string { return calls[i].decl.Name }, func(i int) (programShape, error) {
			defer release[i]() // the proof goes on with what is built here
			return shape(i)
		}))
	}()
	each(slices.Concat(heads, rest), jobs, func(i int) {
		<-built[i]
		if !slices.Contains(heads, i) {
			if <-compared; from[i] != i {
				return
			}
		}
		cpus <- struct{}{}
		defer func() { <-cpus }()
		ask(i)
	})
	e.askShared(calls, rest, from, answers, jobs, ask)
}

// shareCalls says for each call which one is asked for it: the first of the same function
// whose program has the same digest, or itself; "" is a program that nothing is known of.
// The answer also holds what the gate read in the backend's sources, so that has to be
// the same too.
func (e *everyInput) shareCalls(calls []*calledFunc, digests []string) []int {
	from := make([]int, len(calls))
	first := map[string]int{}
	for i, c := range calls {
		from[i] = i
		if digests[i] == "" {
			continue
		}
		same := digestOf(c.decl.Name, digests[i], c.under, c.blind, fmt.Sprint(c.mixed, c.converts), fmt.Sprintf("%q", c.def.Duties),
			fmt.Sprintf("%q", includeDirsOf(e.stage.variantArgs[c.variant])))
		if at, ok := first[same]; ok {
			from[i] = at
		} else {
			first[same] = i
		}
	}
	return from
}

// askShared gives each call of run that is not asked for itself the answer of call
// from[i], which has one: a proof, or that the prover needs more than its share of the
// memory, which it does for the same program again. After any other answer the call is
// asked too: a failure is found on each backend, and a run that ended at its time limit
// may end otherwise.
func (e *everyInput) askShared(calls []*calledFunc, run, from []int, answers []inputAnswer, jobs int, ask func(i int)) {
	var open []int
	for _, i := range run {
		switch a := answers[from[i]]; {
		case from[i] == i:
		case a.holds || a.partly || a.cut && !a.byChance():
			answers[i] = a
			e.shared = append(e.shared, fmt.Sprintf("every input of %s: the answer with backend %s stands for %s too, where the prover sees the same program",
				calls[i].decl.Name, l5Backend(e.variants[calls[from[i]].variant]), l5Backend(e.variants[calls[i].variant])))
		default:
			open = append(open, i)
		}
	}
	each(open, jobs, ask)
}

// programArgs is the prover's command line for the program of one call.
func (e *everyInput) programArgs(c *calledFunc) []string {
	args := append(slices.Clone(e.stage.variantArgs[c.variant]), c.path, "--no-self-loops-to-assumptions")
	if c.converts {
		args = append(args, conversionCheck)
	}
	return args
}

// overItsShare is the reason of a run that its share of the memory stopped. The
// key of a kept result holds the memory and the number of programs side by side, so
// the next check with the same ones would get the same answer.
const overItsShare = "the prover needs more memory than its share"

// byChance says that another run of the same check may answer otherwise.
func (a inputAnswer) byChance() bool {
	return a.why == noTimeLeft || a.cut && !strings.Contains(a.why, overItsShare)
}

// everyInputSpare is the part of the container's memory that these programs do
// not share: the runner's own.
const everyInputSpare int64 = 256 << 20

// everyInputEnd is when the last of these programs has to stop.
func everyInputEnd() time.Time { return processStart.Add(envcfg.SandboxTimeout() - everyInputReserve) }

func includeDirsOf(args []string) []string {
	var dirs []string
	for _, a := range args {
		if dir, ok := strings.CutPrefix(a, "-I"); ok {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// ask runs the program of one call, in up to three ways. All objects that keep
// their value between calls start with any value; when that fails, with the one
// that the program starts with. A loop that is not at its end gets more steps.
func (e *everyInput) ask(ctx context.Context, c *calledFunc) inputAnswer {
	if !time.Now().Before(everyInputEnd()) {
		return inputAnswer{ran: true, why: noTimeLeft}
	}
	work := filepath.Dir(c.path)
	defer dropGoto(work)
	args := e.programArgs(c)
	if len(c.def.Duties) > 0 {
		if why, cut := e.empty(ctx, c, work); why != "" {
			return inputAnswer{ran: true, why: why, cut: cut}
		}
	}
	try := func(args []string) proverAnswer {
		a := e.run(ctx, work, args)
		if a.steps && e.m.EffectiveCBMCUnwind() < everyInputUnwind {
			args = slices.Clone(args)
			args[slices.Index(args, "--unwind")+1] = strconv.Itoa(everyInputUnwind)
			a = e.run(ctx, work, args)
		}
		a.args = args
		return a
	}
	a := try(append(slices.Clone(args), "--nondet-static"))
	if a.holds {
		// Nothing fails after the end of the program, so a proof needs an input that
		// comes back from the call (CP 9.13m).
		reach := askReach(ctx, work, a.args, e.asm, programEnds, 0, true)
		if !reach.known {
			return inputAnswer{ran: true, cut: reach.cut, why: "it holds, but whether an input comes back from it is open: " + reach.why}
		}
		if !reach.end {
			empty := emptyProof(e.gate, e.place(cmp.Or(c.def.In, c.def.File)), c.def.Line, c.decl.Name+" comes back for no input, so a proof of it says nothing.")
			return inputAnswer{ran: true, why: "no input comes back from it", finding: &empty}
		}
		if len(reach.functions) > 0 {
			return inputAnswer{ran: true, partly: true, why: "it holds, but some input ends the program (" + strings.Join(reach.functions, ", ") + "), and nothing can fail after that"}
		}
		if end := e.libraryEnd(c.decl.Name); end != "" {
			return inputAnswer{ran: true, partly: true, why: "it holds, but it can end the program (" + end + "), and the prover does not say for which input"}
		}
	}
	if a.holds && c.under != "" {
		return inputAnswer{ran: true, partly: true, why: "every argument holds, but " + c.under}
	}
	if a.holds {
		return inputAnswer{ran: true, holds: true}
	}
	if a.failed == nil {
		return inputAnswer{ran: true, cut: a.cut, why: a.why, finding: a.finding}
	}
	b := try(args)
	switch {
	case b.holds:
		// Another state may let it come back: no finding, and no proof.
		switch reach := askReach(ctx, work, b.args, e.asm, nil, 0, true); {
		case !reach.known:
			return inputAnswer{ran: true, cut: reach.cut, why: "it holds in the state that the program starts with, but whether an input comes back from it is open: " + reach.why}
		case !reach.end:
			return inputAnswer{ran: true, why: "no input comes back from it in the state that the program starts with, and in others it can fail"}
		}
		return inputAnswer{ran: true, partly: true, why: "every argument holds, but only in the state that the program starts with"}
	case b.failed == nil:
		return inputAnswer{ran: true, cut: b.cut, why: b.why}
	}
	finding := e.finding(ctx, c, work, b)
	if c.blind != "" { // what fails may come from that call, as with one that has no body
		return inputAnswer{ran: true, why: finding.Message + " This may come from a call: " + c.blind}
	}
	if c.mixed {
		return inputAnswer{ran: true, why: finding.Message + " The function also reads the object that it fills, so this one may be none that a caller has"}
	}
	return inputAnswer{ran: true, why: "it fails: " + finding.Message, finding: &finding}
}

// empty asks whether the duties leave the function any input: a proof under a
// condition that nothing meets proves nothing. cut says that the check's own end or
// its memory stopped the question.
func (e *everyInput) empty(ctx context.Context, c *calledFunc, work string) (why string, cut bool) {
	path := filepath.Join(work, c.decl.Name+".duties.c")
	if err := os.WriteFile(path, []byte(c.program(true)), 0o600); err != nil {
		return err.Error(), false
	}
	args := append(cbmcStdArgs(e.m), "-D__CPROVER__")
	for _, dir := range includeDirsOf(e.stage.variantArgs[c.variant]) {
		args = append(args, "-I"+dir)
	}
	res := runCmd(ctx, FormalTimeout, nil, work, "cbmc", append(args, path)...)
	switch {
	case res.ExitCode == 10 && strings.Contains(res.Stdout, "the duties allow an input: FAILURE"):
		return "", false
	case res.ExitCode == 0 && strings.Contains(res.Stdout, "VERIFICATION SUCCESSFUL"):
		return "its duties allow no input at all", false
	}
	if a := readAnswer(res); a.cut {
		return "the prover gives no answer about its duties: " + a.why, true
	}
	return "the prover gives no answer about its duties", false
}

// proverAnswer is what one run of the prover says. Without holds and failed,
// why says what stood in the way; steps means that only loops did, and cut that
// the check's own end or its share of the memory stopped the run.
type proverAnswer struct {
	// finding is what stood in the way when it is the author's to repair.
	finding *diag.Diagnostic
	holds   bool
	steps   bool
	cut     bool
	why     string
	failed  []failedProperty
	args    []string
}

// failedProperty is one line of CBMC's results, with the file above it.
type failedProperty struct {
	name, file, text string
	line             int
}

func (e *everyInput) run(ctx context.Context, work string, args []string) proverAnswer {
	const step = "every-input"
	scope := proofScopeFrom(ctx).withWork(work)
	asm := e.asm
	bins := []string{"cbmc"}
	if len(asm.syms) > 0 {
		bins = []string{"goto-cc", "goto-instrument", "cbmc"}
	}
	res, hit, pending := scope.lookup(ctx, step, "cbmc", bins, work, args, asm.key())
	var open *proofRun
	if !hit && (pending == nil || !pending.audited) {
		res, hit, open = scope.openRecord(ctx, step, "cbmc", bins, work, args, asm.key())
	}
	if !hit {
		if len(asm.syms) > 0 {
			var fail *gateOutput
			if res, fail = runCBMCWithAsm(ctx, e.gate, e.stage.sliceDir, work, e.stage.stdLabel, args, asm, false); fail != nil {
				auditAnswer(pending, res)
				if a := readAnswer(res); a.cut { // the check's end, while the program was built
					return a
				}
				a := proverAnswer{why: "the prover cannot read its program: " + fail.Gate.Summary}
				if len(fail.Diags) > 0 && fail.Diags[0].RuleID == asmFrameRule {
					a.finding = &fail.Diags[0]
				}
				return a
			}
		} else {
			res = runCmd(ctx, FormalTimeout, nil, work, "cbmc", args...)
		}
		auditAnswer(pending, res)
		if a := readAnswer(res); !a.cut {
			open.auditOpen(len(a.failed) > 0)
		}
		scope.keepOpen(ctx, step, "cbmc", bins, work, args, asm.key(), res)
	}
	a := readAnswer(res)
	if a.holds && res.ExitCode == 0 {
		pending.commit(withoutProved(res))
	}
	return a
}

// auditAnswer compares a stored proof with the same run made again. One that the
// check's own end or its share of the memory cut short says nothing about it.
func auditAnswer(stored *proofRun, res cmdResult) {
	if !readAnswer(res).cut {
		stored.audit(res)
	}
}

// withoutProved is a run without the line of each property that holds, which
// readAnswer does not read. What one check may be sent of a slice's stored proofs
// has a limit, and the full logs of a slice with many programs are over it: they
// would keep its written proofs out. A reader that needs those lines needs a new
// name for the step "every-input", or a stored proof counts as none.
func withoutProved(res cmdResult) cmdResult {
	lines := strings.Split(res.Stdout, "\n")
	res.Stdout = strings.Join(slices.DeleteFunc(lines, func(line string) bool {
		return strings.HasPrefix(line, "[") && strings.HasSuffix(line, ": SUCCESS")
	}), "\n")
	return res
}

// conversionCheck asks for the conversions that change a value. Between integers
// C defines them, so only those of a floating value count: conversionRe is the
// text of the others.
const conversionCheck = "--conversion-check"

var conversionRe = regexp.MustCompile(`^arithmetic overflow on (?:un)?signed to .* type conversion`)

// openPropertyRe are the properties that say that the prover did not see the
// end: a loop or a recursion with too few steps, and a call of a function
// without a body, whose effects it then does not know.
var openPropertyRe = regexp.MustCompile(`\.(unwind|recursion|no-body)\b(?:\.(\S+))?`)

// fixedAddressRe is the text of a failure that says only that the prover knows
// nothing of a number used as an address: a device's register, as a rule.
var fixedAddressRe = regexp.MustCompile(`^dereference failure: invalid integer address\b`)

// readAnswer reads a run's results.
func readAnswer(res cmdResult) proverAnswer {
	combined := res.Stdout + "\n" + res.Stderr
	switch {
	case res.TimedOut && res.Duration < FormalTimeout:
		return proverAnswer{why: noTimeLeft, cut: true}
	case res.TimedOut:
		return proverAnswer{why: fmt.Sprintf("no answer within %s", FormalTimeout)}
	case res.Signaled && res.Signal == int(syscall.SIGKILL):
		return proverAnswer{why: "the prover ran out of memory", cut: true}
	case res.ExitCode != 0 && res.ExitCode != 10 && strings.Contains(combined, "ut of memory"):
		return proverAnswer{why: overItsShare, cut: true}
	case res.ExitCode == 0 && strings.Contains(combined, "VERIFICATION SUCCESSFUL"):
		if m := cbmcCheckedRe.FindStringSubmatch(combined); m != nil && strings.Trim(m[1], "0") != "" {
			return proverAnswer{holds: true}
		}
		return proverAnswer{why: "the prover checked nothing"}
	case res.ExitCode != 10:
		reason, ok := detectCBMCFrontendSkip(combined, "", "")
		if !ok {
			reason = "cbmc ended with exit code " + strconv.Itoa(res.ExitCode)
		}
		return proverAnswer{why: "the prover cannot read its program: " + reason}
	}
	var loops, bodies, address string
	integers, read := false, 0
	var failed []failedProperty
	file := ""
	for _, line := range strings.Split(combined, "\n") {
		if m := cbmcFuncHeaderRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			file = m[1]
			continue
		}
		m := cbmcPropFailRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		read++
		at := file
		if m[2] != "" {
			at = m[2]
		}
		if open := openPropertyRe.FindStringSubmatch(m[1]); open != nil {
			if open[1] == "no-body" {
				bodies = "it calls " + open[2] + ", which has no body in C"
			} else if loops == "" {
				loops = "a loop at " + filepath.Base(at) + ":" + m[3] + " needs more steps than the proof takes"
			}
			continue
		}
		if conversionRe.MatchString(m[4]) {
			integers = true
			continue
		}
		if fixedAddressRe.MatchString(m[4]) {
			address = "it uses a fixed address at " + filepath.Base(at) + ":" + m[3] + ", of which the prover knows nothing"
			continue
		}
		number, _ := strconv.Atoi(m[3])
		failed = append(failed, failedProperty{name: m[1], file: at, line: number, text: strings.TrimSpace(m[4])})
	}
	switch {
	case bodies != "" && len(failed) > 0: // it may come from the unknown call
		return proverAnswer{why: fmt.Sprintf("%s, and then this fails: %s at %s:%d", bodies, failed[0].text, filepath.Base(failed[0].file), failed[0].line)}
	case bodies != "":
		return proverAnswer{why: bodies}
	case len(failed) > 0:
		return proverAnswer{failed: failed}
	case address != "":
		return proverAnswer{why: address}
	case loops != "":
		return proverAnswer{why: loops, steps: true}
	}
	if m := cbmcFailedRe.FindStringSubmatch(combined); m == nil || m[1] != strconv.Itoa(read) {
		return proverAnswer{why: "the prover names a failure that was not read"}
	}
	switch {
	case integers:
		return proverAnswer{holds: true}
	}
	return proverAnswer{why: "the prover names no property that fails"}
}

// finding asks for the runs that fail and reports the shortest: where, and with
// which arguments.
func (e *everyInput) finding(ctx context.Context, c *calledFunc, work string, a proverAnswer) diag.Diagnostic {
	d := diag.Diagnostic{
		Gate: e.gate, Tool: "cbmc", RuleID: everyInputRule, Severity: "error",
		Hint: "Handle the value (NULL always), or state the duty of the caller: a t_assert at the start of the function that speaks only of its parameters. A function that needs another call first asks its own state and answers with a status.",
	}
	args := append(slices.Clone(a.args), "--trace")
	if len(e.asm.syms) > 0 {
		args = asmCheckArgs(work, args)
	}
	res := runCmd(ctx, FormalTimeout, nil, work, "cbmc", args...)
	worst, trace := a.failed[0], cbmcTrace{}
	for _, p := range a.failed {
		t := readTrace(res.Stdout, p.name)
		if t.steps != "" && (trace.steps == "" || strings.Count(t.steps, "\nState ") < strings.Count(trace.steps, "\nState ")) {
			worst, trace = p, t
		}
	}
	var values []string
	for i := range c.decl.Params {
		if value := tracedValue(trace.steps, filepath.Base(c.path), c.param(i)); value != "" {
			values = append(values, c.param(i)+" = "+value)
		}
	}
	with := "for some input"
	if len(values) > 0 {
		with = "for " + strings.Join(values, ", ")
	} else if len(c.decl.Params) == 0 {
		with = "when it is called"
	}
	d.File, d.Line = worst.file, worst.line
	text := worst.text
	if filepath.Base(d.File) == filepath.Base(c.path) { // a duty that fails in itself
		if line, ok := c.dutyAt(d.Line); ok {
			d.File, d.Line = c.def.In, line
		}
	}
	if m := cbmcSiteRe.FindStringSubmatch(text); m != nil {
		if site, ok := e.stage.m.AssertSites.Sites[m[1]]; ok {
			d.File, d.Line, d.Column = site.File, site.Line, site.Column
			text = "the assertion (" + site.CondText + ") is false"
		}
	} else if words, ok := framePropertyWords(text); ok {
		text = words
	} else if strings.HasPrefix(worst.name, "t_assert_fail.assertion.") {
		text = "an assertion is false"
		if file, line, ok := trace.caller(); ok {
			d.File, d.Line = file, line
		}
	}
	d.File = e.place(d.File)
	if !e.owns(d.File) { // in the runtime or a dependency: the slice's call is what its author can change
		if file, line, ok := trace.last(func(path string) bool { return e.owns(e.place(path)) }); ok {
			if filepath.Base(d.File) != filepath.Base(asmFramesFile("", false)) { // nobody's file
				text += fmt.Sprintf(" at %s:%d", d.File, d.Line)
			}
			d.File, d.Line, d.Column = e.place(file), line, 0
		}
	}
	d.Message = fmt.Sprintf("%s fails %s: %s.", c.decl.Name, with, text)
	return d
}

// cbmcSiteRe is the name of an assertion of a Tier 0 slice in a property.
var cbmcSiteRe = regexp.MustCompile(`tartarus-site-([0-9a-f]{8})`)

// cbmcSuffixRe is a number as CBMC writes it, with the suffix of its type.
var cbmcSuffixRe = regexp.MustCompile(`\b(\d+)[ul]+\b`)

// tracedValue is the last value that the program's main gave a variable.
func tracedValue(trace, program, name string) string {
	value, here := "", false
	for _, line := range strings.Split(trace, "\n") {
		if strings.HasPrefix(line, "State ") {
			here = strings.Contains(line, program+" function main ")
			continue
		}
		if rest, ok := strings.CutPrefix(line, "  "+name+"="); ok && here {
			if i := strings.LastIndex(rest, " ("); i >= 0 {
				rest = rest[:i]
			}
			value = rest
		}
	}
	switch {
	case strings.HasSuffix(value, "NULL)"):
		return "NULL"
	case strings.HasPrefix(value, "&"):
		return "an object"
	}
	return cbmcSuffixRe.ReplaceAllString(value, "$1")
}

// place names a file as the slice does, or by its dependency's folder.
func (e *everyInput) place(path string) string {
	if !filepath.IsAbs(path) {
		return strings.TrimPrefix(path, e.m.Name+"/")
	}
	if rel := cbmcRelFile(path, e.stage.sliceDir); !filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path))
}

// owns: the slice's folder holds the file that place names.
func (e *everyInput) owns(placed string) bool {
	info, err := os.Stat(filepath.Join(e.sliceDir, placed))
	return !filepath.IsAbs(placed) && err == nil && info.Mode().IsRegular()
}

// settleFunction settles one function, given what the written proofs reach on each
// backend. One that is assembly on some backends is outside every proof there, and
// an entry of proof_gaps can stand for those, not for the others.
func (e *everyInput) settleFunction(calls []*calledFunc, answers []inputAnswer, reachedOn []map[string]bool) (state, why string) {
	var inC []*calledFunc
	var answersInC []inputAnswer
	reached, assembly := true, false
	for i, c := range calls {
		// What a harness defines itself is no function of the slice.
		if c.def == nil {
			assembly, reached = assembly || c.why == asmBody, reached && c.why == asmBody
			continue
		}
		inC, answersInC = append(inC, c), append(answersInC, answers[i])
		reached = reached && c.variant < len(reachedOn) && reachedOn[c.variant][plainName(c.decl.Name)]
	}
	reached = reached && len(inC) > 0
	if assembly && len(inC) > 0 {
		state, _ := e.settle(inC, answersInC, reached)
		if e.elsewhere == nil {
			e.elsewhere = map[string]bool{}
		}
		e.elsewhere[calls[0].decl.Name] = state != diag.ProvedNothing
	}
	return e.settle(calls, answers, reached && !assembly)
}

// settle folds a function's answers on all backends: every input only when
// each backend's own C code holds for it.
func (e *everyInput) settle(calls []*calledFunc, answers []inputAnswer, reached bool) (state, why string) {
	const holds, partly, open, fails = 0, 1, 2, 3
	worst, same, label := holds, true, ""
	for i, c := range calls {
		weight, reason := open, c.why
		switch a := answers[i]; {
		case c.why != "":
		case a.finding != nil:
			weight, reason = fails, a.why
		case a.holds:
			weight = holds
		case a.partly:
			weight, reason = partly, a.why
		case a.why != "":
			reason = a.why
		default:
			reason = "the prover gave no answer"
		}
		same = same && (i == 0 || reason == why)
		if weight > worst {
			worst, why, label = weight, reason, e.variants[c.variant].label
		}
	}
	if !same && label != "" {
		why += " (backend " + e.shortLabel(label) + ")"
	}
	switch {
	case worst == holds:
		return diag.ProvedEveryInput, ""
	case worst == partly || worst == open && reached:
		return diag.ProvedTestValues, why
	}
	return diag.ProvedNothing, why
}

// shortLabel names a backend by the sources that not every backend has: the
// first two of them.
func (e *everyInput) shortLabel(label string) string {
	own := slices.DeleteFunc(strings.Split(label, "+"), func(file string) bool {
		return !slices.ContainsFunc(e.variants, func(v backendVariant) bool { return !slices.Contains(strings.Split(v.label, "+"), file) })
	})
	switch {
	case len(own) == 0:
		return label
	case len(own) > 2:
		return strings.Join(own[:2], ", ") + " and " + strconv.Itoa(len(own)-2) + " more"
	}
	return strings.Join(own, ", ")
}

// duties lists what the callers of a function have to keep, at the first place
// that asks for it. One text can mean two numbers on two backends: the list then
// has both, with the numbers.
func (e *everyInput) duties(calls []*calledFunc) []diag.CallerDuty {
	var out []diag.CallerDuty
	numbers := map[string]string{}
	for _, c := range calls {
		if c.def == nil || c.why != "" {
			continue
		}
		for _, duty := range c.def.Duties {
			d := diag.CallerDuty{Function: c.decl.Name, File: sliceItem(e.sliceDir, c.def.In), Line: duty.Line, Condition: duty.Text}
			switch before, known := numbers[duty.Text]; {
			case !known:
				numbers[duty.Text] = duty.Condition
			case before == duty.Condition:
				continue
			default:
				d.Condition = duty.Text + ", which is " + duty.Condition + " in this file"
				if slices.ContainsFunc(out, func(o diag.CallerDuty) bool { return o.Condition == d.Condition }) {
					continue
				}
			}
			out = append(out, d)
		}
	}
	return out
}
