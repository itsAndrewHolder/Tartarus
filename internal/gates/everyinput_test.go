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

// TestReachedFunctions (CP 9.13l): the reached functions are those with a
// reached line, whichever order the report writes its attributes in, and a run
// without a report reaches none.
func TestReachedFunctions(t *testing.T) {
	dir := t.TempDir()
	res := cmdResult{Stdout: "VERIFICATION SUCCESSFUL\n"}
	addReached(&res, dir)
	if got := reachedIn(res.Stdout); got != nil {
		t.Errorf("without a report: %q", got)
	}
	report := `<class><methods>
<method branch-rate="1" line-rate="1 (1/1)" name="s_at" signature="t_u32 (t_u32 i)">
<method name="s_sum" line-rate="0.0714286 (1/14)">
<method branch-rate="1" line-rate="0 (0/8)" name="s_never" signature="void (void)">
<method branch-rate="1" name="s_unknown" signature="void (void)">
</methods></class>`
	if err := os.WriteFile(filepath.Join(dir, "reached.xml"), []byte(report), 0o600); err != nil {
		t.Fatal(err)
	}
	addReached(&res, dir)
	if got := reachedIn(res.Stdout); !slices.Equal(got, []string{"s_at", "s_sum"}) {
		t.Errorf("reached: %q", got)
	}
	if got := reachedIn("[main.assertion.1] line 1 tartarus-reached: s_never: SUCCESS\n"); got != nil {
		t.Errorf("a line of the prover's own: %q", got)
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
	for tool, script := range map[string]string{
		"tartarus-lint": "case \"$*\" in *--exports*)\n" + exports + "\nexit;; esac\necho '[]'\n",
		"cbmc":          "last=; for a; do case \"$a\" in --*) ;; *.c) last=$a;; esac; done\n" + prover + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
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
	// The prover's list of the functions that a proof went through (no store keeps it here).
	const reach = `prev=; for a; do if [ "$prev" = --symex-coverage-report ]; then echo '<method branch-rate="1" line-rate="1 (1/1)" name="s_text">' >"$a"; fi; prev=$a; done` + "\n"
	duty := "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	for name, c := range map[string]struct {
		prover string
		want   [3]int
		status string
	}{
		"all hold":     {holds, [3]int{3, 0, 3}, statusRan},
		"one reached":  {reach + holds, [3]int{3, 1, 2}, statusRan},
		"one fails":    {"case \"$last\" in *s_two.every_input.c) " + bad + ";; esac\n" + holds, [3]int{2, 0, 4}, diag.StatusFail},
		"no answer":    {"case \"$last\" in *every_input.c) echo no; exit 6;; esac\n" + holds, [3]int{0, 0, 6}, statusRan},
		"empty duties": {"case \"$last\" in *.duties.c) " + holds + "; exit 0;; esac\n" + holds, [3]int{2, 0, 4}, statusRan},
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
			}); fails != (c.status == diag.StatusFail) {
				t.Errorf("findings: %+v", out.Diags)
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

// TestCoverageCrash (CP 9.13l): when the prover ends in the middle of its
// coverage report, the proof runs again without the report and says what it says.
func TestCoverageCrash(t *testing.T) {
	const crash = `case "$*" in *--symex-coverage-report*) echo "File: ../src/goto-symex/symex_coverage.cpp:148 function: build_successor_map" >&2; exit 134;; esac` + "\n"
	const wrong = `echo "s/test_s.c function main"; echo "[main.assertion.1] line 4 claim: FAILURE"; echo "** 1 of 1 failed (1 iterations)"; echo "VERIFICATION FAILED"; exit 10`
	for name, c := range map[string]struct{ prover, status string }{
		"holds": {crash + proverHolds, statusRan},
		"fails": {crash + `case "$last" in *every_input.c) ` + proverHolds + "; exit 0;; esac\n" + wrong, diag.StatusFail},
	} {
		dir, m := everyInputSlice(t)
		everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", c.prover)
		out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
		if out.Gate.Status != c.status || out.Gate.Functions == nil || out.Gate.Functions.TestValues != 0 || (len(out.Diags) > 0) != (c.status == diag.StatusFail) {
			t.Errorf("%s: %s (%s) %+v %+v", name, out.Gate.Status, out.Gate.Summary, out.Gate.Functions, out.Diags)
		}
	}
}

// TestNoHarnessNeedsAProof (CP 9.13l): a concurrent hosted slice without a
// harness has only the programs that L5 makes; where none of them proves
// anything, the gate says skipped and not pass.
func TestNoHarnessNeedsAProof(t *testing.T) {
	const open = "case \"$last\" in *every_input.c) echo no; exit 6;; esac\n"
	for name, c := range map[string]struct{ prover, status, summary string }{
		"something": {proverHolds, diag.StatusPass, "no formal_harnesses; 2 of 6"},
		"nothing":   {open + proverHolds, diag.StatusSkipped, noHarnessSkip},
	} {
		dir, m := everyInputSlice(t)
		m.Env, m.Concurrency = "hosted", "concurrent"
		everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", c.prover)
		out := proofPlan(m).concluded(proofGate, func() gateOutput { return (&CBMCVerifier{}).Verify(context.Background(), dir, m) })
		if out.Gate.Status != c.status || !strings.HasPrefix(out.Gate.Summary, c.summary) || out.Gate.Functions == nil || out.Gate.Functions.Exported != 6 {
			t.Errorf("%s: %s (%s) %+v", name, out.Gate.Status, out.Gate.Summary, out.Diags)
		}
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
	if out.Gate.Status == diag.StatusFail || !interrupted.Load() {
		t.Errorf("status %s, kept %v: want no failure and nothing kept", out.Gate.Status, !interrupted.Load())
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
