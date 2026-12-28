package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/l5timing"
)

// TestEveryInputAnswers (CP 9.13l): only a run that checked something and came
// to its end holds; a run without an answer never looks like a failure of the
// function, and never like a proof.
func TestEveryInputAnswers(t *testing.T) {
	const success = "** 0 of 7 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n"
	failed := func(lines ...string) cmdResult {
		return cmdResult{ExitCode: 10, Stdout: fmt.Sprintf("/w/s/s.c function s_at\n%s\n** %d of 7 failed\nVERIFICATION FAILED\n", strings.Join(lines, "\n"), max(len(lines), 1))}
	}
	const (
		bounds = "[s_at.array_bounds.1] line 9 array 'table' upper bound in table[(signed long int)i]: FAILURE"
		loop   = "[s_at.unwind.0] line 12 unwinding assertion loop 0: FAILURE"
		other  = "[s_at.array_bounds.1] file /w/s/s.c line 9 array 'table' upper bound in table[(signed long int)i$link1]: FAILURE"
		small  = "[s_at.overflow.1] line 15 arithmetic overflow on unsigned to signed type conversion in (signed char)n: FAILURE"
		real   = "[s_at.overflow.2] line 9 arithmetic overflow on float to unsigned integer type conversion in (unsigned int)v: FAILURE"
		hook   = "[s_at.no-body.board_hook] line 14 no body for callee board_hook: FAILURE"
	)
	for name, c := range map[string]struct {
		res   cmdResult
		holds bool
		steps bool
		fails int
		why   string
	}{
		"holds":            {res: cmdResult{Stdout: success}, holds: true},
		"checked nothing":  {res: cmdResult{Stdout: "** 0 of 0 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n"}, why: "checked nothing"},
		"says nothing":     {res: cmdResult{}, why: "exit code 0"},
		"out of time":      {res: cmdResult{TimedOut: true, Duration: FormalTimeout, Stdout: success}, why: "no answer within"},
		"cut by the check": {res: cmdResult{TimedOut: true, Duration: FormalTimeout / 2}, why: noTimeLeft},
		"out of memory":    {res: cmdResult{Signaled: true, Signal: int(syscall.SIGKILL), ExitCode: 137}, why: "out of memory"},
		"has no more":      {res: cmdResult{ExitCode: 6, Stdout: "SAT checker ran out of memory\nOut of memory\n"}, why: "more memory than its share"},
		"fails":            {res: failed(bounds), fails: 1},
		"a register":       {res: failed("[f.pointer_dereference.1] line 3 dereference failure: invalid integer address in *((t_u32 *)0x40001000ul): FAILURE"), why: "a fixed address at"},
		"fails in a loop":  {res: failed(loop, bounds), fails: 1},
		"needs steps":      {res: failed(loop), steps: true, why: "a loop at s.c:12 needs more steps"},
		"unknown call":     {res: failed(hook), why: "it calls board_hook, which has no body in C"},
		"fails beside it":  {res: failed(hook, bounds), why: "which has no body in C, and then this fails: array"},
		"names no failure": {res: failed(), why: "was not read"},
		"names its file":   {res: failed("[a.assertion.1] line 1 x: SUCCESS", other), fails: 1},
		"odd line":         {res: failed(small, "[s_at.new.1] somewhere else: FAILURE"), why: "was not read"},
		"integers convert": {res: failed(small), holds: true},
		"a real does not":  {res: failed(small, real), fails: 1},
	} {
		a := readAnswer(c.res)
		if a.holds != c.holds || a.steps != c.steps || len(a.failed) != c.fails || !strings.Contains(a.why, c.why) || (c.why == "") != (a.why == "") {
			t.Errorf("%s: %+v", name, a)
		}
		if c.fails == 1 && (a.failed[0].line != 9 || a.failed[0].file != "/w/s/s.c") {
			t.Errorf("%s: the failure is at %s:%d", name, a.failed[0].file, a.failed[0].line)
		}
	}
}

// TestEveryInputSettles (CP 9.13l): a function is proved for every input only
// when each backend's code is, and a failure never counts as reached.
// A run that the check itself cut short is no answer, so it cannot contradict the
// stored proof of the same program; one that had the whole limit can.
func TestEveryInputAudit(t *testing.T) {
	for name, c := range map[string]struct {
		res    cmdResult
		audits int
	}{
		"no time left":   {cmdResult{TimedOut: true, Duration: FormalTimeout / 2}, 0},
		"no memory left": {cmdResult{ExitCode: 6, Stdout: "Out of memory\n"}, 0},
		"killed":         {cmdResult{Signaled: true, Signal: int(syscall.SIGKILL), ExitCode: 137}, 0},
		"the whole time": {cmdResult{TimedOut: true, Duration: FormalTimeout}, 1},
		"fails":          {cmdResult{ExitCode: 10}, 1},
	} {
		s := NewProofSessionAudit(&ProofCacheInput{ImageID: testImageA}, 100)
		auditAnswer(&proofRun{scope: &proofScope{s: s}, key: strings.Repeat("b", 64), step: "every-input", audited: true}, c.res)
		if a := s.Audits(); len(a) != c.audits || c.audits == 1 && a[0].Match {
			t.Errorf("%s: %+v", name, a)
		}
	}
}

// What the store keeps of a program is small and gives the same answer: the logs
// of the 85 programs of t_os were 25 MB, more than one check is sent, and its
// written proofs ran again at every close.
func TestEveryInputKeepsLittle(t *testing.T) {
	var log strings.Builder
	log.WriteString("** Results:\nt_x.c function t_x\n")
	for i := range 3000 {
		fmt.Fprintf(&log, "[t_x.pointer_dereference.%d] line 9 dereference failure: pointer NULL in *p: SUCCESS\n", i+1)
	}
	log.WriteString("\n** 0 of 3000 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n")
	full := cmdResult{Stdout: log.String()}
	kept := withoutProved(full)
	if n := len(kept.Stdout); n > 200 {
		t.Errorf("the store keeps %d of %d bytes", n, len(full.Stdout))
	}
	if a, b := readAnswer(full), readAnswer(kept); !a.holds || !b.holds {
		t.Errorf("the answers are %+v and %+v", a, b)
	}
	if none := withoutProved(cmdResult{Stdout: "** 0 of 0 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n"}); readAnswer(none).holds {
		t.Error("a program without a property holds")
	}
}

func TestEveryInputSettles(t *testing.T) {
	e := &everyInput{variants: []backendVariant{{label: "a.c"}, {label: "b.c"}}}
	holds := inputAnswer{ran: true, holds: true}
	silent := inputAnswer{ran: true, why: "no answer within 30s"}
	start := inputAnswer{ran: true, partly: true, why: "every argument holds, but only in the start state"}
	fails := inputAnswer{ran: true, why: "it fails: s.c", finding: &diag.Diagnostic{File: "s.c", Line: 3}}
	for name, c := range map[string]struct {
		why     [2]string
		answers [2]inputAnswer
		reached bool
		state   string
		says    string
	}{
		"both hold":            {answers: [2]inputAnswer{holds, holds}, state: diag.ProvedEveryInput},
		"one has no answer":    {answers: [2]inputAnswer{holds, silent}, state: diag.ProvedNothing, says: "no answer within 30s (backend b.c)"},
		"none, but reached":    {answers: [2]inputAnswer{silent, silent}, reached: true, state: diag.ProvedTestValues, says: "no answer within 30s"},
		"one is assembly":      {answers: [2]inputAnswer{holds, {}}, why: [2]string{"", "its body is assembly"}, state: diag.ProvedNothing, says: "its body is assembly (backend b.c)"},
		"start state only":     {answers: [2]inputAnswer{start, start}, state: diag.ProvedTestValues, says: start.why},
		"start state on one":   {answers: [2]inputAnswer{holds, start}, state: diag.ProvedTestValues, says: start.why + " (backend b.c)"},
		"start state, silence": {answers: [2]inputAnswer{start, silent}, state: diag.ProvedNothing, says: silent.why + " (backend b.c)"},
		"no reason given":      {answers: [2]inputAnswer{{ran: true}, {ran: true}}, state: diag.ProvedNothing, says: "the prover gave no answer"},
		"fails":                {answers: [2]inputAnswer{fails, fails}, reached: true, state: diag.ProvedNothing, says: "it fails: s.c"},
		"fails after silence":  {answers: [2]inputAnswer{silent, fails}, reached: true, state: diag.ProvedNothing, says: "it fails: s.c (backend b.c)"},
		"start state and fail": {answers: [2]inputAnswer{start, fails}, state: diag.ProvedNothing, says: "it fails: s.c (backend b.c)"},
	} {
		calls := []*calledFunc{{why: c.why[0]}, {why: c.why[1], variant: 1}}
		if state, why := e.settle(calls, c.answers[:], c.reached); state != c.state || why != c.says {
			t.Errorf("%s: %s, %q; want %s, %q", name, state, why, c.state, c.says)
		}
	}
	long := &everyInput{variants: []backendVariant{{label: "pair.c+posix.c+open.c+read.c"}, {label: "pair.c+none.c"}, {label: ""}}}
	for label, want := range map[string]string{"pair.c+posix.c+open.c+read.c": "pair.c, posix.c and 2 more", "pair.c+none.c": "pair.c, none.c", "": ""} {
		if got := long.shortLabel(label); got != want {
			t.Errorf("%q is called %q, want %q", label, got, want)
		}
	}
	long.variants = long.variants[:2]
	if got := long.shortLabel("pair.c+none.c"); got != "none.c" {
		t.Errorf("a source of every backend is named: %q", got)
	}
	// One finding for both backends has no label; two places are two findings.
	other := inputAnswer{finding: &diag.Diagnostic{File: "b.c", Line: 4, Message: "b"}}
	if got := e.findings([]inputAnswer{fails, fails}); len(got) != 1 || got[0].Message != "" {
		t.Errorf("the same place twice: %+v", got)
	}
	if got := e.findings([]inputAnswer{fails, other}); len(got) != 2 || got[1].Message != "b.c: b" {
		t.Errorf("two places: %+v", got)
	}
}

// TestTracedValue (CP 9.13l): the value is the last one that the program's
// main gave the variable, never one of the function under proof.
func TestTracedValue(t *testing.T) {
	trace := `State 20 file s_at.every_input.c function main line 9 thread 0
----------------------------------------------------
  i=16u (00000000 00000000 00000000 00010000)

State 21 file s_at.every_input.c function main line 10 thread 0
----------------------------------------------------
  out=((struct s_pair *)NULL) (00000000)

State 22 file s_at.every_input.c function main line 11 thread 0
----------------------------------------------------
  p={ .first=3u, .second=40ul } ({ 00000011, 00101000 })

State 23 file s_at.every_input.c function main line 12 thread 0
----------------------------------------------------
  at=&tartarus_object!0@1 (00000010)

State 25 file s.c function s_at line 4 thread 0
----------------------------------------------------
  i=99u (00000000)
`
	for name, want := range map[string]string{"i": "16", "out": "NULL", "p": "{ .first=3, .second=40 }", "at": "an object", "gone": ""} {
		if got := tracedValue(trace, "s_at.every_input.c", name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// everyInputSlice is accountSlice's slice, with the runtime of the repository.
func everyInputSlice(t *testing.T) (string, *contract.Manifest) {
	t.Helper()
	start := processStart // the package's tests take longer than one check may
	processStart = time.Now()
	t.Cleanup(func() { processStart = start })
	t.Setenv("TARTARUS_INCLUDE_DIR", filepath.Join("..", "..", "include"))
	m := &contract.Manifest{SchemaVersion: 1, Triage: "tartarus_core", Env: "freestanding", CBMCUnwind: 4}
	return accountSlice(t, m), m
}

// everyInputTools stand in for the two tools of these proofs. The lint tool
// gives exports to --exports and an empty list to every other question.
func everyInputTools(t *testing.T, exports, prover string) {
	t.Helper()
	dir := t.TempDir()
	if !strings.Contains(prover, "--cover") {
		// A harness has to reach something: s_gone has no body, so it counts for no proof.
		prover = proverReaches(true, "s_gone") + prover
	}
	for tool, script := range map[string]string{
		"goto-cc":       "exit 0\n",
		"tartarus-lint": "case \"$*\" in *--exports*)\n" + exports + "\nexit;; esac\necho '[]'\n",
		"cbmc":          "last=; for a; do case \"$a\" in --*) ;; *.c) last=$a;; esac; done\n" + prover + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// proverReaches answers the question what an input reaches: these functions, and
// with end the end of main.
func proverReaches(end bool, functions ...string) string {
	list, said := "echo 'Property tartarus_l5_program.coverage.1:'; echo 'Property tartarus_l5_last_line.coverage.1:'", ""
	answer := map[bool]string{true: "SATISFIED", false: "FAILED"}[end]
	for _, f := range functions {
		list += "; echo 'Property " + f + ".coverage.1:'"
		said += "; echo '[" + f + ".coverage.1] file s.c line 1 function " + f + " block 1 (lines s.c:1): SATISFIED'"
	}
	return "case \"$*\" in *--show-properties*) " + list + "; exit 0;; *--cover*) echo '[tartarus_l5_last_line.coverage.1] file r.c line 5 function tartarus_l5_last_line block 1 (lines r.c:9): " + answer + "'" + said + "; exit 0;; esac\n"
}

// proverHolds is the answer of a prover that proved something of its program.
const proverHolds = `echo "$last function main"; echo "[main.assertion.1] line 1 x: SUCCESS"; echo "** 0 of 1 failed (1 iterations)"; echo "VERIFICATION SUCCESSFUL"`

// everyInputFacts is an answer of tartarus-lint --exports about accountSlice's
// slice with these functions; %[1]s is the slice's folder.
const everyInputFacts = `{"declared":[
 {"name":"s_one","file":"%[1]s/s.h","line":1,"returns":true,"params":[]},
 {"name":"s_two","file":"%[1]s/s.h","line":2,"returns":true,"params":[{"name":"i","type":"t_u32","kind":"value"}]},
 {"name":"s_fill","file":"%[1]s/s.h","line":3,"returns":false,"params":[{"name":"out","type":"s_pair_t","kind":"object"}]},
 {"name":"s_read","file":"%[1]s/s.h","line":4,"returns":true,"params":[{"name":"p","type":"s_pair_t","kind":"object"}]},
 {"name":"s_text","file":"%[1]s/s.h","line":5,"returns":true,"params":[{"name":"s","type":"","kind":"","why":"points to text"}]},
 {"name":"s_gone","file":"%[1]s/s.h","line":6,"returns":true,"params":[]}],
"objects":[{"name":"s_own","file":"%[1]s/s.c","through":"%[1]s/s.c","given":true,"types":["t_u32"]}],
"defined":[
 {"name":"s_one","file":"%[1]s/s.c","line":1,"params":[],"duties":[]},
 {"name":"s_two","file":"%[1]s/s.c","in":"%[1]s/s.c","line":5,"params":[{"name":"at","first":"","array":false,"calls":[]}],"duties":[{"line":7,"condition":"at < (t_u32)16","text":"at < S_COUNT"}]},
 {"name":"s_fill","file":"%[1]s/s.c","line":9,"params":[{"name":"out","first":"","array":false,"calls":[{"function":"s_put","argument":0,"whole":true,"first":true}]}],"duties":[]},
 {"name":"s_put","file":"%[1]s/s.c","line":12,"params":[{"name":"o","first":"writes","array":false,"calls":[]}],"duties":[]},
 {"name":"s_read","file":"%[1]s/s.c","line":15,"params":[{"name":"p","first":"reads","array":false,"calls":[]}],"duties":[]},
 {"name":"s_text","file":"%[1]s/s.c","line":20,"params":[{"name":"s","first":"reads","array":true,"calls":[]}],"duties":[]}],
"unread":[]}`

// TestEveryInputCountsAddUp (CP 9.13l): each exported function stands in one of
// the three groups, whatever the prover says; a program of its own is built for
// those that can have one, and the duties of the caller hold in it.
func TestEveryInputCountsAddUp(t *testing.T) {
	const holds = proverHolds
	const bad = `echo "s/s.c function s_two"; echo "[s_two.array_bounds.1] line 8 array 'table' upper bound in table[at]: FAILURE"; echo "** 1 of 1 failed (1 iterations)"; echo "VERIFICATION FAILED"; exit 10`
	duty := "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	for name, c := range map[string]struct {
		prover string
		want   [3]int
		status string
	}{
		"all hold":     {holds, [3]int{3, 0, 3}, diag.StatusFail},
		"one reached":  {proverReaches(true, "s_text") + holds, [3]int{3, 1, 2}, diag.StatusFail},
		"one fails":    {"case \"$last\" in *s_two.every_input.c) " + bad + ";; esac\n" + holds, [3]int{2, 0, 4}, diag.StatusFail},
		"no answer":    {"case \"$last\" in *every_input.c) echo no; exit 6;; esac\n" + holds, [3]int{0, 0, 6}, diag.StatusFail},
		"empty duties": {"case \"$last\" in *.duties.c) " + holds + "; exit 0;; esac\n" + holds, [3]int{2, 0, 4}, diag.StatusFail},
	} {
		t.Run(name, func(t *testing.T) {
			dir, m := everyInputSlice(t)
			programs := t.TempDir()
			prover := "case \"$last\" in *every_input.c) cp \"$last\" " + programs + ";; esac\n"
			if name != "empty duties" {
				prover += duty
			}
			everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", prover+c.prover)
			out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
			f := out.Gate.Functions
			if f == nil {
				t.Fatalf("no numbers: %+v", out)
			}
			if f.Exported != 6 || f.EveryInput+f.TestValues+f.NotAtAll != f.Exported || [3]int{f.EveryInput, f.TestValues, f.NotAtAll} != c.want || len(f.Gaps) != f.TestValues+f.NotAtAll {
				t.Errorf("%+v, want %v", f, c.want)
			}
			if out.Gate.Status != c.status {
				t.Errorf("status %q (%s), want %q: %+v", out.Gate.Status, out.Gate.Summary, c.status, out.Diags)
			}
			if fails := slices.ContainsFunc(out.Diags, func(d diag.Diagnostic) bool {
				return d.RuleID == everyInputRule && d.File == "s.c" && d.Line == 8
			}); fails != (name == "one fails") {
				t.Errorf("findings: %+v", out.Diags)
			}
			// Each function without a proof is a finding, once (CP 9.13m).
			for _, g := range f.Gaps {
				n := 0
				for _, d := range out.Diags {
					if strings.Contains(d.Message, g.Function+" ") {
						n++
					}
				}
				if want := map[bool]int{true: 1}[g.Proved == diag.ProvedNothing]; n != want {
					t.Errorf("%s has %d findings, want %d", g.Function, n, want)
				}
			}
			// A duty is listed where something is proved under it.
			if listed := slices.Contains(f.Duties, diag.CallerDuty{Function: "s_two", File: "s.c", Line: 7, Condition: "at < S_COUNT"}); listed != (c.want[0] == 3) || len(f.Duties) > 1 {
				t.Errorf("duties: %+v", f.Duties)
			}
			for _, gap := range [][2]string{{"s_read", "p points to an object that the function reads"}, {"s_text", "s points to text"}, {"s_gone", "no C source of the slice defines it"}} {
				proved := diag.ProvedNothing
				if gap[0] == "s_text" && name == "one reached" {
					proved = diag.ProvedTestValues
				}
				if !slices.Contains(f.Gaps, diag.FunctionGap{Function: gap[0], Proved: proved, Why: gap[1]}) {
					t.Errorf("no gap %q in %+v", gap, f.Gaps)
				}
			}
			for file, parts := range map[string][]string{
				"s_one":  {"(void)s_one();"},
				"s_two":  {"t_u32 at;", "__CPROVER_assume((at < (t_u32)16) ? 1 : 0);", "(void)s_two(at);"},
				"s_fill": {"s_pair_t tartarus_object;", "out = 0;", "\n    s_fill(out);"},
			} {
				raw, err := os.ReadFile(filepath.Join(programs, file+".every_input.c"))
				if err != nil && (file != "s_two" || name != "empty duties") {
					t.Errorf("no program calls %s: %v", file, err)
				}
				for _, part := range parts {
					if err == nil && !strings.Contains(string(raw), part) {
						t.Errorf("%s: no %q in\n%s", file, part, raw)
					}
				}
			}
			for _, file := range []string{"s_read", "s_text", "s_gone"} {
				if _, err := os.Stat(filepath.Join(programs, file+".every_input.c")); err == nil {
					t.Errorf("a program calls %s", file)
				}
			}
		})
	}
}

// TestNoHarnessNeedsAProof (CP 9.13l): a concurrent hosted slice without a
// harness has only the programs that L5 makes; where none of them proves
// anything, the gate says skipped and not pass.
func TestNoHarnessNeedsAProof(t *testing.T) {
	const open = "case \"$last\" in *every_input.c) echo no; exit 6;; esac\n"
	for name, c := range map[string]struct{ tier, prover, status, summary string }{
		"something":         {"c99_strict", proverHolds, diag.StatusPass, "no formal_harnesses; 2 of 6"},
		"nothing":           {"c99_strict", open + proverHolds, diag.StatusSkipped, noHarnessSkip},
		"something, Tier 0": {"portable", proverHolds, diag.StatusFail, "no proof reaches an exported function"},
		"nothing, Tier 0":   {"portable", open + proverHolds, diag.StatusFail, "no proof reaches an exported function"},
	} {
		dir, m := everyInputSlice(t)
		m.Env, m.Concurrency, m.Compliance = "hosted", "concurrent", c.tier
		everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", c.prover)
		out := proofPlan(m).concluded(proofGate, func() gateOutput { return (&CBMCVerifier{}).Verify(context.Background(), dir, m) })
		if out.Gate.Status != c.status || !strings.HasPrefix(out.Gate.Summary, c.summary) || out.Gate.Functions == nil || out.Gate.Functions.Exported != 6 {
			t.Errorf("%s: %s (%s) %+v", name, out.Gate.Status, out.Gate.Summary, out.Diags)
		}
	}
}

// TestMeasurementIsNoPass (CP 9.19): with TARTARUS_L5_ONLY_PROGRAM a check
// proves one program and asks nothing about the functions, so its report must
// not say that L5-cbmc passed. A program that fails stays a failure.
func TestMeasurementIsNoPass(t *testing.T) {
	const fails = `echo "$last function main"; echo "[main.assertion.1] line 1 x: FAILURE"; echo "** 1 of 1 failed (1 iterations)"; echo "VERIFICATION FAILED"; exit 10`
	for name, c := range map[string]struct{ only, prover, status, summary, timed string }{
		"list":               {"list", proverHolds, diag.StatusSkipped, "measurement only: listed ", "listed"},
		"one that holds":     {"", proverHolds, diag.StatusSkipped, "measurement only: ", diag.StatusPass},
		"one that fails":     {"", fails, diag.StatusFail, "VERIFICATION FAILED", diag.StatusFail},
		"one that is no one": {"formal_none.c@default", proverHolds, diag.StatusFail, "no L5 program matches ", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir, m := everyInputSlice(t)
			everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", c.prover)
			timing := filepath.Join(t.TempDir(), "timing.jsonl")
			t.Setenv(l5timing.FileEnv, timing)
			if c.only == "" {
				p := l5Names(m)[0]
				c.only = p.harness + "@" + p.backend
			}
			t.Setenv(envcfg.L5OnlyProgramEnv, c.only)
			plan := proofPlan(m)
			out := plan.concluded(proofGate, func() gateOutput { return (&CBMCVerifier{}).Verify(context.Background(), dir, m) })
			if out.Gate.Status != c.status || !strings.HasPrefix(out.Gate.Summary, c.summary) || out.Gate.Functions != nil {
				t.Errorf("%s (%s) %+v", out.Gate.Status, out.Gate.Summary, out.Diags)
			}
			if told := len(notRun([]diag.GateResult{out.Gate}, map[string]gatePlan{proofGate: plan})) == 1; told != (c.status == diag.StatusSkipped) {
				t.Errorf("the top of the report says that the gate did not run: %v", told)
			}
			// scripts/measure-assert-forms.sh reads the verdict here.
			raw, err := os.ReadFile(timing)
			if c.timed != "" && (err != nil || !strings.Contains(string(raw), `"status":"`+c.timed+`"`)) {
				t.Errorf("no %q in the timing file: %s %v", c.timed, raw, err)
			}
		})
	}
}

// TestLentObjects (CP 9.13l): which object of the slice an argument may name.
func TestLentObjects(t *testing.T) {
	t.Setenv("TARTARUS_INCLUDE_DIR", "/rt")
	own := staticObject{Name: "own", File: "/s/a.c", Through: "/s/a.c", Given: true, Types: []string{"struct pair", "unsigned int"}}
	home, other, dep, run := own, own, own, own
	home.Given = false
	other.File, other.Through = "/s/b.c", "/s/b.c"
	dep.File, dep.Given = "/d/d.h", false
	run.File = "/rt/tartarus.h"
	for name, c := range map[string]struct {
		o      staticObject
		gives  bool
		object string
		want   string
	}{
		"its address is given":              {own, true, "unsigned int", "own"},
		"a character is a part":             {own, true, "unsigned char", "own"},
		"of another type":                   {own, true, "double", ""},
		"no function gives an address":      {own, false, "unsigned int", ""},
		"nothing takes its address":         {home, true, "unsigned int", ""},
		"of a source that is not linked":    {other, true, "unsigned int", ""},
		"a header of a dependency names it": {dep, false, "unsigned int", "own"},
		"of the runtime":                    {run, true, "unsigned int", ""},
	} {
		e := &everyInput{facts: exportFacts{Objects: []staticObject{c.o}, Gives: c.gives}}
		if got := e.lent(c.object, []string{"/s/a.c"}); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// TestEveryInputNeedsTheExports (CP 9.13l): when nobody can say which functions
// the slice exports, the gate fails; without a proof (--no-formal) it says so.
func TestEveryInputNeedsTheExports(t *testing.T) {
	dir, m := everyInputSlice(t)
	for name, answer := range map[string]string{
		"killed":  "kill -9 $$",
		"silent":  "exit 0",
		"rubbish": "echo '{\"declared\":'",
		"unread":  "echo '{\"declared\":[],\"defined\":[],\"unread\":[\"" + dir + "/s.h\"]}'",
	} {
		everyInputTools(t, answer, proverHolds)
		if out := (&CBMCVerifier{}).Verify(context.Background(), dir, m); out.Gate.Status != diag.StatusFail || len(out.Diags) == 0 {
			t.Errorf("%s: %+v", name, out)
		}
		out := functionProofs(context.Background(), dir, m, nil, deferredProof.concluded(proofGate, nil))
		if out.Gate.Status != diag.StatusSkipped || out.Gate.Functions != nil || len(out.Gate.Notes) != 1 {
			t.Errorf("%s, no proof asked for: %+v", name, out.Gate)
		}
	}
}

// TestEveryInputLeavesTheCheckItsTime (CP 9.13l): what the check has no time
// for is not proved, and that answer is not kept.
func TestEveryInputLeavesTheCheckItsTime(t *testing.T) {
	dir, m := everyInputSlice(t)
	processStart = time.Now().Add(-24 * time.Hour)
	everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", proverHolds)
	ctx, interrupted := trackCacheInterruption(context.Background())
	out := (&CBMCVerifier{}).Verify(ctx, dir, m)
	if f := out.Gate.Functions; f == nil || f.EveryInput != 0 || f.NotAtAll != 6 || !strings.Contains(f.Gaps[0].Why, noTimeLeft) {
		t.Errorf("%+v", f)
	}
	timeless := slices.DeleteFunc(slices.Clone(out.Diags), func(d diag.Diagnostic) bool {
		return d.RuleID != unreachedRule || !strings.Contains(d.Message, noTimeLeft)
	})
	if out.Gate.Status != diag.StatusFail || len(timeless) == 0 || !interrupted.Load() {
		t.Errorf("status %s, kept %v: want a failure that names the time, and nothing kept: %+v", out.Gate.Status, !interrupted.Load(), out.Diags)
	}
}

// TestReachLeavesTheCheckItsTime (CP 9.13m): the same for the question what an
// input reaches. The proofs hold at once, and only that question is cut short.
func TestReachLeavesTheCheckItsTime(t *testing.T) {
	const slow = `case "$*" in *every-input*--show-properties*) ;; *every-input*--property*) exec sleep 9;; esac` + "\n"
	dir, m := everyInputSlice(t)
	processStart = time.Now().Add(everyInputReserve + 3*time.Second - envcfg.SandboxTimeout())
	everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", slow+proverReaches(true, "s_one")+proverHolds)
	ctx, interrupted := trackCacheInterruption(context.Background())
	out := (&CBMCVerifier{}).Verify(ctx, dir, m)
	asked := slices.ContainsFunc(out.Gate.Functions.Gaps, func(g diag.FunctionGap) bool {
		return strings.Contains(g.Why, "whether an input comes back from it is open") && strings.Contains(g.Why, noTimeLeft)
	})
	if !asked || !interrupted.Load() {
		t.Errorf("asked %v, kept %v: want a question without time, and nothing kept: %+v", asked, !interrupted.Load(), out.Gate.Functions.Gaps)
	}
}

// TestDutiesLeaveTheCheckItsTime (CP 9.13m): and for the question whether the
// duties of a function allow any input.
func TestDutiesLeaveTheCheckItsTime(t *testing.T) {
	const slow = `case "$last" in *.duties.c) exec sleep 9;; esac` + "\n"
	dir, m := everyInputSlice(t)
	processStart = time.Now().Add(everyInputReserve + 3*time.Second - envcfg.SandboxTimeout())
	everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", slow+proverReaches(true, "s_one")+proverHolds)
	ctx, interrupted := trackCacheInterruption(context.Background())
	out := (&CBMCVerifier{}).Verify(ctx, dir, m)
	asked := slices.ContainsFunc(out.Gate.Functions.Gaps, func(g diag.FunctionGap) bool {
		return strings.Contains(g.Why, "about its duties") && strings.Contains(g.Why, noTimeLeft)
	})
	if !asked || !interrupted.Load() {
		t.Errorf("asked %v, kept %v: want a question without time, and nothing kept: %+v", asked, !interrupted.Load(), out.Gate.Functions.Gaps)
	}
}

// TestOnlyChanceIsNotKept (CP 9.13m): the share of the memory is part of the key, so
// a function that needs more is a result to keep. A prover that the kernel ended,
// because of what ran beside it, is not.
func TestOnlyChanceIsNotKept(t *testing.T) {
	for _, c := range []struct {
		does, why string
		kept      bool
	}{
		{"echo 'Out of memory' >&2; exit 6", overItsShare, true},
		{"kill -9 $$", "the prover ran out of memory", false},
	} {
		dir, m := everyInputSlice(t)
		everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", `case "$last $*" in *.duties.c\ *) ;; *every-input*) `+c.does+`;; esac`+"\n"+proverReaches(true, "s_one")+proverHolds)
		ctx, interrupted := trackCacheInterruption(context.Background())
		out := (&CBMCVerifier{}).Verify(ctx, dir, m)
		said := slices.ContainsFunc(out.Gate.Functions.Gaps, func(g diag.FunctionGap) bool { return strings.Contains(g.Why, c.why) })
		if !said || interrupted.Load() == c.kept {
			t.Errorf("%s: said %v, kept %v: %+v", c.does, said, !interrupted.Load(), out.Gate.Functions.Gaps)
		}
	}
}

// TestMemoryLimit (CP 9.13l): a prover that wants more memory than its share
// hears so from the system; the kernel never has to kill it.
func TestMemoryLimit(t *testing.T) {
	limited := runCmd(withMemoryLimit(context.Background(), 64<<20), CompileTimeout, nil, "", "sh", "-c", `ulimit -v; echo "$@"`, "sh", "a b", "$c")
	if got := strings.Split(strings.TrimSpace(limited.Stdout), "\n"); !slices.Equal(got, []string{"65536", "a b $c"}) {
		t.Errorf("with a limit: %q %q", got, limited.Stderr)
	}
	if free := runCmd(context.Background(), CompileTimeout, nil, "", "sh", "-c", "ulimit -v"); strings.TrimSpace(free.Stdout) == "65536" {
		t.Errorf("the limit outlives its context: %q", free.Stdout)
	}
}
