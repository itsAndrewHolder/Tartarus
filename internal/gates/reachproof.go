package gates

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// CP 9.13m: a proof says something only of what an input reaches. After a program
// holds, the prover is asked for runs of the same program: one to the end of its
// main, and one into each exported function. CBMC's report of covered lines, which
// CP 9.13l read, also marks a line that no input reaches.

const (
	// reachEntry calls the program's main, renamed to reachProgram.
	reachEntry   = "tartarus_l5_reach"
	reachLast    = "tartarus_l5_last_line"
	reachProgram = "tartarus_l5_program"
	reachStep    = "reached"
	// reachedPrefix and reachedEnd are the lines of a stored answer.
	reachedPrefix = "tartarus-reached: "
	reachedEnd    = "tartarus-last-line: reached"
	reachedMain   = "tartarus-main-line: "
	reachedAsm    = "tartarus-assembly: reached"
	reachedBlind  = "tartarus-no-place: a function"
)

// programEnds are the functions of the prover's runtime and of its model OS that end
// the program. After one of them nothing can fail, so a proof says nothing of an input
// that gets there.
var programEnds = []string{"t_rt_halt", "t_rt_report_site", "t_rt_trap", "_exit"}

// libraryEnds are the functions of the C library that end the program. CBMC has
// bodies of its own for them, and those have no place in its list: whether an input
// gets into one has no answer.
var libraryEnds = []string{"_exit", "_Exit", "abort", "exit", "quick_exit"}

// libraryEnd names the one that the function calls, itself or through a function
// whose body the slice has, or "".
func (e *everyInput) libraryEnd(function string) string {
	end := ""
	e.goesTo(function, func(name string, body *definedFunc) bool {
		if body == nil && slices.Contains(libraryEnds, name) {
			end = name
		}
		return end != ""
	})
	return end
}

// reachWrapper is the entry in C and in C++. Only a main that has returned its good
// result gets to the body of tartarus_l5_last_line, which is therefore the place to
// ask for. The entry's own places are not: in C its closing brace follows any result,
// and in C++ the last one is the branch for another result. The body has a statement
// because the prover sees no place in an empty one in C++. An exit inside main does
// not get there, and a test that stands for a harness and says itself that it failed
// proves nothing.
const reachWrapper = `int tartarus_l5_program(%[2]s);
void tartarus_l5_last_line(%[1]s);
int tartarus_l5_ended;
void tartarus_l5_last_line(%[1]s) { tartarus_l5_ended = 1; }
void tartarus_l5_reach(%[1]s);
void tartarus_l5_reach(%[1]s)
{
%[3]s    if (tartarus_l5_program(%[4]s) == %[5]d) {
        tartarus_l5_last_line();
    }
}
`

// reachEntryText is the entry for the program of args. In C the declaration leaves
// main's parameters open. In C++ they are part of its name, and a call of another
// name would walk past the main, so the sources say whether it takes words.
func reachEntryText(args []string, result int) string {
	params, takes, locals, given := "void", "", "", ""
	if slices.ContainsFunc(args, isCppPath) {
		params = ""
		if slices.ContainsFunc(args, func(arg string) bool {
			_, words := mainIn(arg)
			return words
		}) {
			takes, locals, given = "int, char **", "    int count;\n    char **words;\n", "count, words"
		}
	}
	return fmt.Sprintf(reachWrapper, params, takes, locals, given, result)
}

var mainRe = regexp.MustCompile(`\bmain\s*\(([^()]*)`)

// mainIn reports whether the source file arg has a main, and whether that takes words.
func mainIn(arg string) (has, words bool) {
	if strings.HasPrefix(arg, "-") || !isCSource(arg) && !isCppPath(arg) {
		return false, false
	}
	text, err := os.ReadFile(arg)
	if err != nil {
		return false, false
	}
	var code strings.Builder
	inBlock := false
	for _, line := range logicalLines(string(text)) {
		scanned := scanCLine(line, inBlock)
		inBlock = scanned.inBlock
		code.WriteString(scanned.code + "\n")
	}
	found := mainRe.FindStringSubmatch(code.String())
	if found == nil {
		return false, false
	}
	params := strings.TrimSpace(found[1])
	return true, params != "" && params != "void"
}

// reachAnswer is what some input of a program reaches. Without known, why says
// what stood in the way, and nothing counts as reached.
type reachAnswer struct {
	known     bool
	why       string
	cut       bool // the check's own end stood in the way
	end       bool
	functions []string
	assembly  bool // it reaches the stand-in for a function that is assembly
	blind     bool // the prover has no place for one of the functions (C++)
	line      int  // of the program's main
}

var (
	coverGoalRe   = regexp.MustCompile(`(?m)^Property (\S+)\.coverage\.(\d+):`)
	coverAnswerRe = regexp.MustCompile(`(?m)^\[(\S+)\.coverage\.(\d+)\] .*: (SATISFIED|FAILED)\s*$`)
	mainPlaceRe   = regexp.MustCompile(`(?m)^Property ` + reachProgram + `(?:\([^)\n]*\))?\.coverage\.1:\n\s+file .+ line (\d+) function `)
)

// reachArgv is the question's command line, from that of the proof. A program that
// starts at the model OS's entry starts at ours: the balance check is no input.
func reachArgv(args []string, wrapper string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--unwinding-assertions", l5BalanceArgs[0]: // CBMC takes no --cover beside the first
		case "--function":
			i++
		default:
			out = append(out, args[i])
		}
	}
	return append(out, "-Dmain="+reachProgram, "--function", reachEntry, "--cover", "location", wrapper)
}

// askReach asks which of names, and whether the end of main, some input of the
// program of args reaches. asm has the functions whose bodies are assembly.
// remember: a run without an answer may stand in for the next one. Not for a
// written proof, where no answer is a failure, and a failure is always asked again.
// result is what a good main returns.
func askReach(ctx context.Context, tmpDir string, args []string, asm assembly, names []string, result int, remember bool) reachAnswer {
	work := filepath.Join(tmpDir, "reach")
	if err := os.MkdirAll(work, 0o700); err != nil {
		return reachAnswer{why: err.Error()}
	}
	wrapper := filepath.Join(work, "tartarus_l5_reach.c")
	if slices.ContainsFunc(args, isCppPath) {
		wrapper += "pp"
	}
	if err := os.WriteFile(wrapper, []byte(reachEntryText(args, result)), 0o600); err != nil {
		return reachAnswer{why: err.Error()}
	}
	argv := reachArgv(args, wrapper)
	wanted := slices.Sorted(slices.Values(names))
	bins := []string{"goto-cc", "cbmc"}
	if len(asm.syms) > 0 {
		bins = append(bins, "goto-instrument")
	}
	extra := slices.Concat(asm.key(), []string{"--"}, wanted)
	if len(asm.syms) > 0 {
		extra = append(extra, reachedAsm) // before, the stand-in counted as the function
	}
	scope := proofScopeFrom(ctx).withWork(work)
	res, hit, pending := scope.lookup(ctx, reachStep, "cbmc", bins, work, argv, extra)
	if hit {
		return readReach(res.Stdout)
	}
	var open *proofRun
	if remember && (pending == nil || !pending.audited) {
		if _, hit, open = scope.openRecord(ctx, reachStep, "cbmc", bins, work, argv, extra); hit {
			return reachAnswer{why: noReachAnswer()}
		}
	}
	res, why := runReach(ctx, work, argv, asm, wanted)
	if why == "" || !readAnswer(res).cut {
		pending.auditWords(res)
		open.auditOpen(false) // either answer agrees with one that did not come
	}
	if why != "" {
		if remember {
			scope.keepOpen(ctx, reachStep, "cbmc", bins, work, argv, extra, res)
		}
		return reachAnswer{why: why, cut: readAnswer(res).cut}
	}
	pending.commit(res)
	return readReach(res.Stdout)
}

func noReachAnswer() string { return "no answer within " + FormalTimeout.String() }

// runReach builds the program and asks. The result holds the lines of the answer.
func runReach(ctx context.Context, work string, argv []string, asm assembly, names []string) (cmdResult, string) {
	front, checks, inputs := splitAsmCBMCArgs(argv)
	if len(asm.syms) == 0 {
		front = append(front, proverMacros(front)...) // cbmc made the proof
	}
	program, res := buildGoto(ctx, work, front, inputs, false)
	var assembled []string
	if res.ExitCode != 0 {
		return res, stepWithoutAnswer(res, "goto-cc cannot build it")
	}
	if len(asm.syms) > 0 {
		// The bodies that the next step makes are no code of the slice.
		own := runCmd(ctx, FormalTimeout, nil, work, "cbmc", append(slices.Clone(checks), program, "--show-properties")...)
		if own.ExitCode != 0 {
			return own, stepWithoutAnswer(own, "the prover does not list its places")
		}
		has, _, _ := reachGoals(own.Stdout, names)
		for _, name := range plainNames(names) {
			if slices.Contains(asm.syms, name) && !slices.ContainsFunc(has, func(goal string) bool { return goalFunction(goal) == name }) {
				assembled = append(assembled, name)
			}
		}
		stood := filepath.Join(work, "reach-asm.gb")
		built, problem, err := asm.build(ctx, work, program, stood, front, slices.ContainsFunc(inputs, isCppPath))
		switch {
		case problem != nil:
			return built, problem.at.name + " is assembly: " + problem.why
		case err != nil:
			return built, stepWithoutAnswer(built, err.Error())
		}
		program = stood
	}
	checks = append(checks, program)
	list := runCmd(ctx, FormalTimeout, nil, work, "cbmc", append(slices.Clone(checks), "--show-properties")...)
	if list.ExitCode != 0 {
		return list, stepWithoutAnswer(list, "the prover does not list its places")
	}
	goals, end, ok := reachGoals(list.Stdout, names)
	if !ok {
		return list, "the prover does not see its main"
	}
	for _, goal := range goals {
		checks = append(checks, "--property", goal)
	}
	res = runCmd(ctx, FormalTimeout, nil, work, "cbmc", checks...)
	switch a := readAnswer(res); {
	case a.why == noTimeLeft:
		return res, a.why
	case a.cut:
		return res, a.why + ". Ask again with TARTARUS_L5_JOBS=1, or raise TARTARUS_SANDBOX_MEMORY"
	case res.TimedOut:
		return res, noReachAnswer()
	case res.ExitCode != 0:
		return res, "the prover gives no answer: " + firstLine(res.words(res.Stdout+"\n"+res.Stderr))
	}
	said := map[string]bool{}
	for _, m := range coverAnswerRe.FindAllStringSubmatch(res.Stdout, -1) {
		said[m[1]+".coverage."+m[2]] = m[3] == "SATISFIED"
	}
	var lines strings.Builder
	var reached []string
	assembly := false
	for _, goal := range goals {
		yes, answered := said[goal]
		if !answered {
			res.ExitCode = -1
			return res, "the prover says nothing of " + goal
		}
		switch name := goalFunction(goal); {
		case !yes || goal == end:
		case slices.Contains(assembled, name):
			assembly = true
		default:
			reached = append(reached, name)
		}
	}
	lines.WriteString(reachedPrefix + strings.Join(reached, " ") + "\n")
	if m := mainPlaceRe.FindStringSubmatch(list.Stdout); m != nil {
		lines.WriteString(reachedMain + m[1] + "\n")
	}
	if assembly {
		lines.WriteString(reachedAsm + "\n")
	}
	// The prover lists no place in some C++ bodies, such as one that only deletes.
	if slices.ContainsFunc(argv, isCppPath) && slices.ContainsFunc(plainNames(names), func(name string) bool {
		return !slices.ContainsFunc(goals, func(goal string) bool { return goalFunction(goal) == name })
	}) {
		lines.WriteString(reachedBlind + "\n")
	}
	if said[end] {
		lines.WriteString(reachedEnd + "\n")
	}
	res.Stdout, res.Stderr = lines.String(), ""
	return res, ""
}

// stepWithoutAnswer says why a step before the question gave nothing to ask: the
// check had no time or memory left for it, or what the tool said.
func stepWithoutAnswer(res cmdResult, what string) string {
	if a := readAnswer(res); a.cut {
		return a.why
	}
	return what + ": " + firstLine(res.words(res.Stdout+"\n"+res.Stderr))
}

// reachGoals picks the places to ask for: the first of each named function, and that
// of the wrapper's last line. A function without a body has no place, and the prover
// walks past a call of it: without a place in the program's own main there is no answer.
// That the wrapper calls this main and no other of its name is reachEntryText's part.
func reachGoals(list string, names []string) (goals []string, end string, ok bool) {
	names = plainNames(names)
	for _, m := range coverGoalRe.FindAllStringSubmatch(list, -1) {
		if m[2] != "1" {
			continue
		}
		goal := m[1] + ".coverage.1"
		switch name := plainName(m[1]); {
		case name == reachLast:
			end = goal
		case name == reachProgram:
			ok = true
		case slices.Contains(names, name):
			goals = append(goals, goal)
		}
	}
	return append(goals, end), end, ok && end != ""
}

// goalFunction is the function that a goal lies in.
func goalFunction(goal string) string {
	name, _, _ := strings.Cut(goal, ".coverage.")
	return plainName(name)
}

// plainName is a function's name without the parameters that C++ adds to it.
func plainName(name string) string {
	name, _, _ = strings.Cut(name, "(")
	return name
}

func plainNames(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = plainName(n)
	}
	return out
}

// readReach reads the lines of an answer.
func readReach(output string) reachAnswer {
	first, rest, _ := strings.Cut(output, "\n")
	names, ok := strings.CutPrefix(first, reachedPrefix)
	if !ok {
		return reachAnswer{why: "the answer cannot be read"}
	}
	a := reachAnswer{known: true, functions: strings.Fields(names)}
	for line := range strings.Lines(rest) {
		line = strings.TrimSpace(line)
		if number, ok := strings.CutPrefix(line, reachedMain); ok {
			a.line, _ = strconv.Atoi(number)
		}
		a.end = a.end || line == reachedEnd
		a.assembly = a.assembly || line == reachedAsm
		a.blind = a.blind || line == reachedBlind
	}
	return a
}

const (
	unreachedRule  = "T-L5-UNREACHED"
	emptyProofRule = "T-L5-EMPTY-PROOF"
)

type exportedNamesKey struct{}

// withExportedNames hands the names of the slice's exported functions to the
// written proofs, which ask for them.
func withExportedNames(ctx context.Context, facts exportFacts) context.Context {
	names := make([]string, len(facts.Declared))
	for i, d := range facts.Declared {
		names[i] = d.Name
	}
	return context.WithValue(ctx, exportedNamesKey{}, names)
}

func exportedNames(ctx context.Context) []string {
	names, _ := ctx.Value(exportedNamesKey{}).([]string)
	return names
}

// harnessOf names the harness, or the test that stands for one, whose main the
// program of args has, as the slice does. Of several tests in one program it is the
// one with the main.
func harnessOf(args []string, sliceDir string, m *contract.Manifest) string {
	own := m.FormalHarnesses
	if len(own) == 0 {
		own = m.Tests
	}
	named := ""
	for _, a := range args {
		from := stagedFrom(a)
		at := slices.IndexFunc(own, func(f string) bool { return from == filepath.Join(sliceDir, f) })
		if at < 0 {
			continue
		}
		name := filepath.ToSlash(filepath.Clean(own[at]))
		if has, _ := mainIn(a); has {
			return name
		}
		named = cmp.Or(named, name)
	}
	return named
}

// stagedFrom is the file that arg is L5's copy of (cbmcHarnessInputs), or arg itself.
func stagedFrom(arg string) string {
	if filepath.Base(filepath.Dir(arg)) != "cbmc-harness" {
		return arg
	}
	text, err := os.ReadFile(arg)
	if err != nil {
		return arg
	}
	if from := stagedLineRe.FindSubmatch(text); from != nil {
		if name, err := strconv.Unquote(string(from[1])); err == nil {
			return filepath.Clean(name)
		}
	}
	return arg
}

var stagedLineRe = regexp.MustCompile(`(?m)^#line 1 (".*")$`)

// nothing says why a proof that holds proves nothing, or "". names are the slice's
// exported functions, of which it has to reach one, and result is that of a good main.
func (r reachAnswer) nothing(names []string, result int) string {
	switch {
	case !r.known:
		return "The prover does not say whether an input brings this proof to the end of its main: " + r.why + "."
	case !r.end:
		return fmt.Sprintf("No input brings this proof to the end of its main with the result %d, so it proves nothing.", result)
	case len(names) > 0 && len(r.functions) == 0 && !r.assembly && !r.blind:
		return "No input brings this proof to an exported function of the slice, so it proves nothing about the slice."
	}
	return ""
}

// emptyProof is the finding of such a proof.
func emptyProof(gate, file string, line int, message string) diag.Diagnostic {
	return diag.Diagnostic{
		Gate: gate, Tool: "cbmc", RuleID: emptyProofRule, Severity: "error", File: file, Line: line, Message: message,
		Hint: "Call the slice's functions, assert what they have to answer, return 0, and take back the assumption that no value meets, or the loop or exit before the end. Clamp a value (v & 7U) where an assumption is not needed. Of an assembly function the prover knows only how much it may write: a harness that needs more defines that function itself.",
	}
}

// unreached are the exported functions that no proof reaches, each with the
// smallest harness for it. One that fails for some input has its finding already.
func (e *everyInput) unreached(proofs *diag.FunctionProofs, answers []inputAnswer) []diag.Diagnostic {
	var out []diag.Diagnostic
	for i, d := range e.facts.Declared {
		at := slices.IndexFunc(proofs.Gaps, func(g diag.FunctionGap) bool { return g.Function == d.Name })
		n := len(e.variants)
		if at < 0 || proofs.Gaps[at].Proved != diag.ProvedNothing || proofs.Gaps[at].CoveredBy != "" ||
			slices.ContainsFunc(answers[i*n:(i+1)*n], func(a inputAnswer) bool { return a.finding != nil }) {
			continue
		}
		hint := "Add a harness to formal_harnesses that calls it where it does its work, for example:\n" + smallestHarness(sliceItem(e.sliceDir, cmp.Or(d.Through, d.File)), d)
		if why := proofs.Gaps[at].Why; strings.HasPrefix(why, asmBody) && !strings.HasPrefix(why, asmModel) {
			hint = "No harness can reach assembly. Name it in proof_gaps with \"unseen\": \"assembly\" and what covers it instead, or give the prover a C model of it (formal_models)."
		}
		out = append(out, diag.Diagnostic{
			Gate: e.gate, Tool: "cbmc", RuleID: unreachedRule, Severity: "error",
			File: sliceItem(e.sliceDir, d.File), Line: d.Line,
			Message: fmt.Sprintf("No proof reaches %s (%s).", d.Name, proofs.Gaps[at].Why),
			Hint:    hint,
		})
	}
	return out
}

var numberTypeRe = regexp.MustCompile(`^(?:t_[ui](?:8|16|32|sys)|t_usys|(?:u?int\d+|size)_t|(?:(?:un)?signed )?(?:char|short|int|long|long long))$`)

// smallestHarness is the text of a harness that calls d once: a place to start,
// since what the call has to give back is the author's to say.
func smallestHarness(header string, d declaredFunc) string {
	var vars, args []string
	for i, p := range d.Params {
		name := p.Name
		if name == "" {
			name = "argument_" + strconv.Itoa(i+1)
		}
		args = append(args, name)
		switch {
		case p.Type == "" || p.Kind != "value":
			vars = append(vars, "    /* "+name+": an object as a caller has it, set up by the functions of the header */")
		case p.Type == "t_bool":
			vars = append(vars, "    t_bool "+name+" = t_nondet_bool();")
		case numberTypeRe.MatchString(p.Type):
			vars = append(vars, "    "+p.Type+" "+name+" = ("+p.Type+")t_nondet_u32();")
		default: // no cast gives an enum a value
			vars = append(vars, "    /* "+p.Type+" "+name+": each of its values, chosen by a branch on t_nondet_u32() */")
		}
	}
	call := d.Name + "(" + strings.Join(args, ", ") + ")"
	if d.Returns {
		call = "t_assert(" + call + " == /* what the header promises */)"
	}
	return "#include " + strconv.Quote(header) + "\n\nint main(void)\n{\n" + strings.Join(append(vars, "    "+call+";", "    return 0;"), "\n") + "\n}"
}
