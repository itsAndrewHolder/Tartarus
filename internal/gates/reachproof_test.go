package gates

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestReachGoals (CP 9.13m): what the prover is asked for, and when its list of
// places allows no question. It walks past a call of a function without a body, so
// a program whose main is missing would reach its end.
func TestReachGoals(t *testing.T) {
	list := func(names ...string) string {
		var b strings.Builder
		for _, n := range names {
			fmt.Fprintf(&b, "Property %s:\nfile a.c line 1\n\n", n)
		}
		return b.String()
	}
	for name, c := range map[string]struct {
		list, end string
		goals     []string
		ok        bool
	}{
		"c": {list("f.coverage.1", "f.coverage.2", "other.coverage.1", "tartarus_l5_program.coverage.1", "tartarus_l5_reach.coverage.6", "tartarus_l5_last_line.coverage.1"),
			"tartarus_l5_last_line.coverage.1", []string{"f.coverage.1", "tartarus_l5_last_line.coverage.1"}, true},
		"c++": {list("f(unsigned).coverage.1", "tartarus_l5_program().coverage.1", "tartarus_l5_last_line().coverage.1", "tartarus_l5_reach().coverage.4"),
			"tartarus_l5_last_line().coverage.1", []string{"f(unsigned).coverage.1", "tartarus_l5_last_line().coverage.1"}, true},
		"main has no body": {list("f.coverage.1", "tartarus_l5_last_line.coverage.1"), "tartarus_l5_last_line.coverage.1", nil, false},
		"only the entry":   {list("tartarus_l5_program.coverage.1", "tartarus_l5_reach.coverage.2"), "", nil, false},
		"no entry":         {list("tartarus_l5_program.coverage.1"), "", nil, false},
		"nothing":          {"", "", nil, false},
	} {
		goals, end, ok := reachGoals(c.list, []string{"f", "g"})
		if ok != c.ok || end != c.end || ok && !slices.Equal(goals, c.goals) {
			t.Errorf("%s: %q, end %q, %v", name, goals, end, ok)
		}
	}
}

// TestReachCallsTheMain (CP 9.13m, the last review): the entry calls the program's own
// main and waits for its good result. In C++ a main that takes words has another name,
// and the prover walks past a call of a function that has no body.
func TestReachCallsTheMain(t *testing.T) {
	dir := t.TempDir()
	for name, c := range map[string]struct {
		file, text string
		result     int
		want       []string
	}{
		"c":                     {"h.c", "int main(int argc, char **argv) { return 0; }\n", 0, []string{"int tartarus_l5_program();\n", "tartarus_l5_reach(void)\n{\n    if (tartarus_l5_program() == 0) {"}},
		"c, another result":     {"h.c", "int main(void) { return 3; }\n", 3, []string{"if (tartarus_l5_program() == 3) {"}},
		"c++":                   {"h.cpp", "int main() { return 0; }\n", 0, []string{"int tartarus_l5_program();\n", "tartarus_l5_reach()\n{\n    if (tartarus_l5_program() == 0) {"}},
		"c++ with void":         {"h.cpp", "int main( void ) { return 0; }\n", 0, []string{"int tartarus_l5_program();\n"}},
		"c++ with words":        {"h.cpp", "int main(int argc,\n    char *argv[]) { return 0; }\n", 0, []string{"int tartarus_l5_program(int, char **);\n", "if (tartarus_l5_program(count, words) == 0) {"}},
		"c++, words in comment": {"h.cpp", "/* int main(int argc, char **argv) */\nint main() { return 0; }\n", 0, []string{"int tartarus_l5_program();\n"}},
	} {
		path := filepath.Join(dir, c.file)
		if err := os.WriteFile(path, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		got := reachEntryText([]string{"--unwind", "4", path}, c.result)
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: no %q in\n%s", name, want, got)
			}
		}
	}
}

// TestHarnessWithTheMain (CP 9.13m, the last review): a finding names the file that the
// program was made of, also when two have one name, and of several tests the one with
// the main.
func TestHarnessWithTheMain(t *testing.T) {
	dir, tmp := t.TempDir(), t.TempDir()
	const main, helper = "int main(void) { return 0; }\n", "int help(void) { return 0; }\n"
	files := map[string]string{"a/formal_x.c": main, "b/formal_x.c": main, "test_help.c": helper, "test_main.c": main}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	staged := func(names ...string) []string {
		paths := make([]string, len(names))
		for i, n := range names {
			paths[i] = filepath.Join(dir, n)
		}
		out, _, err := cbmcHarnessInputs(t.TempDir(), paths)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	two := &contract.Manifest{FormalHarnesses: []string{"a/formal_x.c", "b/formal_x.c"}}
	for i, want := range two.FormalHarnesses {
		if got := harnessOf([]string{"--c89", filepath.Join(tmp, "s.c"), staged(two.FormalHarnesses...)[i]}, dir, two); got != want {
			t.Errorf("the program of %s: %q", want, got)
		}
	}
	tests := &contract.Manifest{Tests: []string{"test_help.c", "test_main.c"}}
	if got := harnessOf(append([]string{"--c89"}, staged(tests.Tests...)...), dir, tests); got != "test_main.c" {
		t.Errorf("two tests in one program: %q", got)
	}
}

// TestProofHasAnotherGoodResult (CP 9.13m, the last review): a test that stands for a
// harness is held to the result that test_exit gives it, and a C++ function in which
// the prover sees no place is no reason to call a proof empty.
func TestProofHasAnotherGoodResult(t *testing.T) {
	dir, m := everyInputSlice(t)
	m.TestExit = map[string]int{"test_s.c": 3}
	seen := filepath.Join(t.TempDir(), "entry")
	everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", "case \"$*\" in *--cover*) for a; do case \"$a\" in */reach/tartarus_l5_reach.c) cat \"$a\" >>"+seen+";; esac; done;; esac\n"+proverReaches(false)+proverHolds)
	scripted := filepath.Join(strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0], "goto-cc")
	if err := os.WriteFile(scripted, []byte("#!/bin/sh\nfor a; do case \"$a\" in */reach/tartarus_l5_reach.c) cat \"$a\" >>"+seen+";; esac; done\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
	text, err := os.ReadFile(seen)
	if err != nil || !strings.Contains(string(text), "tartarus_l5_program() == 3") {
		t.Errorf("the question does not wait for the result 3: %v\n%s", err, text)
	}
	if !slices.ContainsFunc(out.Diags, func(d diag.Diagnostic) bool {
		return d.RuleID == emptyProofRule && d.File == "test_s.c" && strings.Contains(d.Message, "with the result 3")
	}) {
		t.Errorf("no finding names the result 3: %+v", out.Diags)
	}
	names := []string{"box::drop(box *)"}
	for text, empty := range map[string]bool{
		reachedPrefix + "\n" + reachedEnd + "\n":                       true,
		reachedPrefix + "\n" + reachedBlind + "\n" + reachedEnd + "\n": false,
		reachedPrefix + "\n" + reachedBlind + "\n":                     true,
	} {
		if why := readReach(text).nothing(names, 0); (why != "") != empty {
			t.Errorf("%q: %q, want empty %v", text, why, empty)
		}
	}
}

// TestReachArgv (CP 9.13m): the question is about the program of the proof.
func TestReachArgv(t *testing.T) {
	os := append([]string{"--c89", "-Iinc", "--unwind", "4", "--unwinding-assertions", "a.c"}, l5BalanceArgs...)
	got := strings.Join(reachArgv(append(os, "h.c", "--object-bits", "12"), "w.c"), " ")
	if want := "--c89 -Iinc --unwind 4 a.c h.c --object-bits 12 -Dmain=tartarus_l5_program --function tartarus_l5_reach --cover location w.c"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestReadReach (CP 9.13m): only a whole answer is one.
func TestReadReach(t *testing.T) {
	for text, want := range map[string]reachAnswer{
		"tartarus-reached: f g\ntartarus-last-line: reached\n": {known: true, end: true, functions: []string{"f", "g"}},
		"tartarus-reached: f\n":                                {known: true, functions: []string{"f"}},
		"tartarus-reached: \ntartarus-last-line: reached\n":    {known: true, end: true},
	} {
		if got := readReach(text); got.known != want.known || got.end != want.end || !slices.Equal(got.functions, want.functions) {
			t.Errorf("%q: %+v", text, got)
		}
	}
	for _, text := range []string{"", "VERIFICATION SUCCESSFUL\n", "tartarus-last-line: reached\n"} {
		if got := readReach(text); got.known || got.end || got.why == "" {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

// TestProofsReachSomething (CP 9.13m): a proof that no input finishes fails, one
// without an answer too, and so does a function that no proof reaches.
func TestProofsReachSomething(t *testing.T) {
	const duty = "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	for name, c := range map[string]struct {
		prover string
		rules  map[string]int
	}{
		"three functions unreached": {proverReaches(true, "s_one") + proverHolds, map[string]int{unreachedRule: 3}},
		"no function reached":       {proverReaches(true) + proverHolds, map[string]int{emptyProofRule: 1, unreachedRule: 3}},
		"another failure first":     {proverReaches(true, "s_one") + `case "$last" in *.every_input.c) ;; *) echo "s.c function main"; echo "[main.assertion.1] line 1 x: FAILURE"; echo "** 1 of 1 failed (1 iterations)"; echo "VERIFICATION FAILED"; exit 10;; esac` + "\n" + proverHolds, map[string]int{"T-L5-CBMC": 1}},
		"all reached":               {proverReaches(true, "s_read", "s_text", "s_gone") + proverHolds, map[string]int{unreachedRule: 1}}, // s_gone has no body anywhere
		"the end is not reached":    {proverReaches(false) + proverHolds, map[string]int{emptyProofRule: 4, unreachedRule: 3}},
		"no answer":                 {`case "$*" in *--cover*) echo no; exit 6;; esac` + "\n" + proverHolds, map[string]int{emptyProofRule: 1}}, // the first cause alone
	} {
		t.Run(name, func(t *testing.T) {
			dir, m := everyInputSlice(t)
			everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", duty+c.prover)
			out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
			rules := map[string]int{}
			for _, d := range out.Diags {
				rules[d.RuleID]++
				if d.RuleID == unreachedRule && (d.File != "s.h" || d.Line == 0 || !strings.Contains(d.Hint, "int main(void)")) {
					t.Errorf("the finding helps nobody: %+v", d)
				}
				if d.RuleID == emptyProofRule && d.File == "" {
					t.Errorf("no file: %+v", d)
				}
			}
			if fmt.Sprint(rules) != fmt.Sprint(c.rules) || out.Gate.Status != diag.StatusFail {
				t.Errorf("status %s, findings %v, want %v: %+v", out.Gate.Status, rules, c.rules, out.Diags)
			}
		})
	}
}

// TestProofGapsAreTrue (CP 9.13m): an entry of proof_gaps silences the finding of
// its function only while it is true, and says in the report what covers it.
func TestProofGapsAreTrue(t *testing.T) {
	const duty = "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	good := contract.ProofGap{Function: "s_read", Unseen: contract.UnseenOS, CoveredBy: "test_s.c", Why: "the kernel fills the object"}
	// What the body of a function names decides, not what else is in the slice:
	// the start of a reason chooses it here, and s_text always calls the system.
	bodies := map[string]string{
		"pure":     `"names":["memcpy","strlen","t_rt_halt","t_assert","t_secure_zero","t_model_file","s_put"],`,
		"asserts":  `"names":["t_assert"],`,
		"alone":    `"names":[],`,
		"helper":   `"names":["s_helper"],`,
		"entry":    `"names":["t_os_sys_k_poll"],`,
		"missing":  `"names":["s_gone"],`,
		"threads":  `"names":["pthread_mutex_lock"],`,
		"our lock": `"names":["t_spinlock_lock"],`,
		"object":   `"names":[],"shared":"s_flag",`,
	}
	because := func(unseen, body string) func(*contract.ProofGap) {
		return func(g *contract.ProofGap) { g.Unseen, g.Why = unseen, body+": "+g.Why }
	}
	const system, threads = contract.UnseenOS, contract.UnseenThreads
	for name, c := range map[string]struct {
		edit      func(*contract.ProofGap)
		wrong     string
		unreached int
	}{
		"true":                {func(*contract.ProofGap) {}, "", 2},
		"through a helper":    {because(system, "helper"), "", 2},
		"a kernel entry":      {because(system, "entry"), "", 2},
		"no system call":      {because(system, "alone"), "calls no operating system", 3},
		"a pure function":     {because(system, "pure"), "calls no operating system", 3},
		"it only asserts":     {because(system, "asserts"), "calls no operating system", 3},
		"no body to read":     {func(g *contract.ProofGap) { g.Function = "s_gone" }, "calls no operating system", 3},
		"calls one without":   {because(system, "missing"), "calls no operating system", 3},
		"a system, no thread": {func(g *contract.ProofGap) { g.Unseen = threads }, "nothing that threads share", 3},
		"threads":             {because(threads, "threads"), "", 2},
		"our lock":            {because(threads, "our lock"), "", 2},
		"a shared object":     {because(threads, "object"), "", 2},
		"no thread":           {because(threads, "pure"), "nothing that threads share", 3},
		"a gate":              {func(g *contract.ProofGap) { g.CoveredBy = "L4-diff-exec" }, "", 2},
		"it only compiles":    {func(g *contract.ProofGap) { g.CoveredBy = "L4-gcc-analyzer" }, "L4-gcc-analyzer does not run", 3},
		"it only measures":    {func(g *contract.ProofGap) { g.CoveredBy = "L4-size" }, "L4-size does not run it", 3},
		"another data model":  {func(g *contract.ProofGap) { g.CoveredBy = "L4-win-llp64" }, "L4-win-llp64 does not run it", 3},
		"the manifest itself": {func(g *contract.ProofGap) { g.CoveredBy = "review: tartarus.json" }, "its review is no text", 3},
		"its own source":      {func(g *contract.ProofGap) { g.CoveredBy = "review: s.c, line 15" }, "its review is no text", 3},
		"a review":            {func(g *contract.ProofGap) { g.CoveredBy = "review: review-of-s.md, part 2" }, "", 2},
		"no such review":      {func(g *contract.ProofGap) { g.CoveredBy = "review: review-of-u.md" }, "its review cannot be read", 3},
		"a review, nowhere":   {func(g *contract.ProofGap) { g.CoveredBy = "review: read twice by two of us" }, "its review is no text", 3},
		"a review elsewhere":  {func(g *contract.ProofGap) { g.CoveredBy = "review: ../review-of-s.md" }, "no file of the slice", 3},
		"another's review":    {func(g *contract.ProofGap) { g.CoveredBy = "review: review-of-t.md" }, "review-of-t.md does not name it", 3},
		"proved":              {func(g *contract.ProofGap) { g.Function = "s_one" }, "a proof reaches it", 3},
		"not exported":        {func(g *contract.ProofGap) { g.Function = "s_put" }, "exports no such function", 3},
		"not assembly":        {func(g *contract.ProofGap) { g.Unseen = contract.UnseenAssembly }, "not assembly", 3},
		"an idle gate":        {func(g *contract.ProofGap) { g.CoveredBy = "L3-kernel" }, "does not run for this slice", 3},
		"a gate of no slice":  {func(g *contract.ProofGap) { g.CoveredBy = "L4-tsan" }, "does not run for this slice", 3},
		"it runs no test":     {func(g *contract.ProofGap) { g.CoveredBy = "L4-asm-check" }, "L4-asm-check does not run it", 3},
		"no test calls it":    {func(g *contract.ProofGap) { g.Function, g.CoveredBy = "s_text", "L4-diff-exec" }, "L4-diff-exec does not run it", 3},
		"no such gate":        {func(g *contract.ProofGap) { g.CoveredBy = "L4-nothing" }, "there is no gate L4-nothing", 3},
		"only in a comment":   {func(g *contract.ProofGap) { g.CoveredBy = "test_other.c" }, "does not call it", 3},
		"the test is missing": {func(g *contract.ProofGap) { g.CoveredBy = "test_gone.c" }, "cannot be read", 3},
	} {
		t.Run(name, func(t *testing.T) {
			dir, m := everyInputSlice(t)
			for file, text := range map[string]string{
				"test_s.c":       "int main(void)\n{\n    return s_read(0);\n}\n",
				"test_other.c":   "/* not\n s_read(0) */\nint main(void)\n{\n    return 0; /* s_read */\n}\n",
				"review-of-s.md": "Read on two days: `s_read` copies what the kernel gave.\n",
				"review-of-t.md": "Read on two days: `s_read_all` copies what the kernel gave.\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			entry := good
			c.edit(&entry)
			m.ProofGaps = []contract.ProofGap{entry}
			m.Env = "hosted"
			which, _, _ := strings.Cut(entry.Why, ":")
			facts := strings.Replace(everyInputFacts, `"name":"s_read","file":"%[1]s/s.c",`, `$0`+cmp.Or(bodies[which], `"names":["read"],`), 1)
			facts = strings.Replace(facts, `$0`, `"name":"s_read","file":"%[1]s/s.c",`, 1)
			facts = strings.Replace(facts, `"name":"s_text","file":"%[1]s/s.c",`, `"name":"s_helper","file":"%[1]s/s.c","line":30,"names":["read"],"params":[],"duties":[]},
 {"name":"s_text","file":"%[1]s/s.c","names":["read","pthread_mutex_lock"],`, 1)
			everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(facts, dir)+"\nJ", duty+proverReaches(true, "s_one")+proverHolds)
			out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
			wrong, unreached := "", 0
			for _, d := range out.Diags {
				switch d.RuleID {
				case proofGapRule:
					wrong += d.Message
				case unreachedRule:
					unreached++
				default:
					t.Errorf("another finding: %+v", d)
				}
			}
			if (wrong == "") != (c.wrong == "") || !strings.Contains(wrong, c.wrong) || unreached != c.unreached {
				t.Errorf("wrong entry %q and %d functions unreached, want %q and %d", wrong, unreached, c.wrong, c.unreached)
			}
			covered := slices.ContainsFunc(out.Gate.Functions.Gaps, func(g diag.FunctionGap) bool {
				return g.Function == "s_read" && g.Proved == diag.ProvedNothing && g.CoveredBy == entry.CoveredBy && g.Why == entry.Why
			})
			if covered != (c.wrong == "") {
				t.Errorf("the report says covered %v: %+v", covered, out.Gate.Functions.Gaps)
			}
		})
	}
}

// reachOf answers for the program that the gate makes for fn: whether some input
// comes back from it, and whether some input ends the program inside t_rt_halt.
// It stands before proverReaches, which answers for every other program.
func reachOf(fn string, back, halts bool) string {
	word := map[bool]string{true: "SATISFIED", false: "FAILED"}
	of := `*every-input/` + fn + `-0/*`
	return `case "$*" in ` + of + `--show-properties*) echo 'Property tartarus_l5_program.coverage.1:'; echo 'Property tartarus_l5_last_line.coverage.1:'; echo 'Property t_rt_halt.coverage.1:'; exit 0;; ` +
		of + `--property*) echo '[tartarus_l5_last_line.coverage.1] file r.c line 5 function tartarus_l5_last_line block 1 (lines r.c:9): ` + word[back] + `'; echo '[t_rt_halt.coverage.1] file rt.c line 9 function t_rt_halt block 1 (lines rt.c:9): ` + word[halts] + "'; exit 0;; esac\n"
}

// TestHarnessReachesItsExports: a proof has to reach what the slice exports. A
// function that is the slice's own is not enough, and one that has a program of its
// own is. (Two rows for TestProofsReachSomething, if they are wanted there.)
func TestHarnessReachesItsExports(t *testing.T) {
	const duty = "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	for reached, want := range map[string]int{"s_put": 1, "s_one": 0} {
		dir, m := everyInputSlice(t)
		everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", duty+proverReaches(true, reached)+proverHolds)
		out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
		got := 0
		for _, d := range out.Diags {
			if d.RuleID == emptyProofRule {
				got++
			}
		}
		if got != want {
			t.Errorf("only %s is reached: %d empty proofs, want %d: %+v", reached, got, want, out.Diags)
		}
	}
}

// TestReachNamesInCxx: the lint tool names a C++ function with the types as the
// source has them (tools/tartarus-lint/src/exports.cpp, declare), the prover with
// its own and with underscores (cbmc.out, H13). Only the part before "(" is one name.
//
// Compare that part on both sides, here and in functionProofs, which asks
// slices.Contains(written.reached, d.Name). Two overloads then count together.
func TestReachNamesInCxx(t *testing.T) {
	const list = "Property tartarus_l5_program().coverage.1:\n  file h.cpp line 9 function tartarus_l5_program()\n" +
		"Property tartarus_l5_reach().coverage.4:\n  file r.cpp line 8 function tartarus_l5_reach()\n" +
		"Property tartarus_l5_last_line().coverage.1:\n  file r.cpp line 5 function tartarus_l5_last_line()\n" +
		"Property plain.coverage.1:\nProperty box::half(unsigned_int).coverage.1:\n"
	goals, end, ok := reachGoals(list, []string{"box::half(t_u32)", "plain"})
	want := []string{"plain.coverage.1", "box::half(unsigned_int).coverage.1", "tartarus_l5_last_line().coverage.1"}
	if !ok || end != want[2] || !slices.Equal(goals, want) {
		t.Errorf("%q, end %q, %v; want %q", goals, end, ok, want)
	}
}

// TestEndsTheProgram: a function that ends the program holds for the inputs that
// do so, because nothing fails after the end.
//
// AskReach also asks for the places of t_rt_halt, t_rt_trap,
// t_rt_report_site and the model's _exit. With one reached, the function counts
// as "the tests' values", with that reason. It costs no further run. The ends of
// the C library have no such place: there the call decides, reached or not.
func TestEndsTheProgram(t *testing.T) {
	const duty = "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	const others = "s_read"
	// The first program, in any state of the slice, fails; the one in the state
	// that the program starts with holds.
	const startOnly = `case "$*" in *s_one.every_input.c*--nondet-static*) printf 's.c function s_one\n[s_one.assertion.1] line 2 it is open: FAILURE\n\n** 1 of 1 failed (1 iterations)\nVERIFICATION FAILED\n'; exit 10;; esac` + "\n"
	// What s_one calls, by the start of a row's name.
	calls := map[string]string{
		"it calls exit":             `"names":["exit"],`,
		"a helper of it calls":      `"names":["s_put"],`,
		"it calls what only counts": `"names":["strlen","t_rt_halt"],`,
	}
	for name, c := range map[string]struct {
		prover string
		state  string // "" is every input
		why    string
		empty  bool
	}{
		"it calls exit":                {reachOf("s_one", true, false), diag.ProvedTestValues, "can end the program (exit)", false},
		"a helper of it calls":         {reachOf("s_one", true, false), diag.ProvedTestValues, "can end the program (abort)", false},
		"it calls what only counts":    {reachOf("s_one", true, false), "", "", false},
		"it always comes back":         {reachOf("s_one", true, false), "", "", false},
		"some inputs end the program":  {reachOf("s_one", true, true), diag.ProvedTestValues, "ends the program", false},
		"every input ends the program": {reachOf("s_one", false, true), diag.ProvedNothing, "no input comes back", true},
		"no input comes back, no end":  {reachOf("s_one", false, false), diag.ProvedNothing, "no input comes back", true},
		"no answer":                    {`case "$*" in *--cover*every-input/s_one-0/*) echo no; exit 6;; esac` + "\n", diag.ProvedNothing, "is open", false},
		// In the state that the program starts with. Another state may let it come
		// back, so the second one is no finding.
		"start state, always comes back": {startOnly + reachOf("s_one", true, false), diag.ProvedTestValues, "the state that the program starts with", false},
		"start state, never comes back":  {startOnly + reachOf("s_one", false, true), diag.ProvedNothing, "no input comes back from it in the state", false},
	} {
		dir, m := everyInputSlice(t)
		facts := strings.Replace(everyInputFacts, `{"name":"s_one","file":"%[1]s/s.c",`, `{"name":"s_one","file":"%[1]s/s.c",`+calls[name], 1)
		facts = strings.Replace(facts, `{"name":"s_put","file":"%[1]s/s.c",`, `{"name":"s_put","file":"%[1]s/s.c","names":["abort"],`, 1)
		everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(facts, dir)+"\nJ", duty+c.prover+proverReaches(true, others)+proverHolds)
		out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
		state, why := "", ""
		if f := out.Gate.Functions; f == nil {
			t.Errorf("%s: no numbers", name)
			continue
		} else if i := slices.IndexFunc(f.Gaps, func(g diag.FunctionGap) bool { return g.Function == "s_one" }); i >= 0 {
			state, why = f.Gaps[i].Proved, f.Gaps[i].Why
		}
		if state != c.state || !strings.Contains(why, c.why) {
			t.Errorf("%s: %q because %q, want %q because %q", name, state, why, c.state, c.why)
		}
		empty := slices.ContainsFunc(out.Diags, func(d diag.Diagnostic) bool {
			return d.RuleID == emptyProofRule && strings.HasPrefix(d.Message, "s_one ") && d.Line == 1 && strings.HasSuffix(d.File, "s.c")
		})
		if empty != c.empty {
			t.Errorf("%s: an empty proof %v, want %v: %+v", name, empty, c.empty, out.Diags)
		}
	}
}

// TestReachAudit: a stored answer about what is reached is compared by its words,
// and a run that the check cut short contradicts nothing.
//
// Read from the code on 2026-12-24: askReach calls pending.audit(res) for every
// result. audit() asks only whether the run ended with 0, so another answer
// matches, and a run cut short is a T-CACHE-AUDIT that nobody can explain.
// everyInput.run has auditAnswer for the second.
func TestReachAudit(t *testing.T) {
	if _, err := exec.LookPath("sed"); err != nil {
		t.Skip("no sed")
	}
	fakeProver(t)
	what := filepath.Join(t.TempDir(), "does")
	places := `case "$*" in *--show-properties*) echo 'Property f.coverage.1:'; echo 'Property tartarus_l5_program.coverage.1:'; echo 'Property tartarus_l5_last_line.coverage.1:'; exit 0;; esac`
	say := func(end string) string {
		return `echo '[f.coverage.1] file f.c line 1 function f block 1 (lines f.c:1): SATISFIED'; echo '[tartarus_l5_last_line.coverage.1] file r.c line 5 function tartarus_l5_last_line block 1 (lines r.c:9): ` + end + `'; exit 0`
	}
	body := "#!/bin/sh\ncase \"$1\" in --version) echo 'cbmc 6.6.0 (fake)'; exit 0;; esac\n" + places + "\ncase \"$(cat " + what + ")\" in\n" +
		"  killed) kill -9 $$;;\n  reached) " + say("SATISFIED") + ";;\n  not) " + say("FAILED") + ";;\n  slow) exec sleep 60;;\n  large) echo 'Out of memory' >&2; exit 6;;\n  broken) echo 'segmentation' >&2; exit 134;;\nesac\n"
	path, err := exec.LookPath("cbmc")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	ask := func(t *testing.T, does string, records []ProofRecord, audit int) (reachAnswer, *ProofSession) {
		t.Helper()
		if err := os.WriteFile(what, []byte(does), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		if does == "slow" { // the check's own end
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
		}
		work := t.TempDir()
		file := filepath.Join(work, "f.c")
		if err := os.WriteFile(file, []byte("int f(void) { return 1; }\nint main(void) { return f(); }\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s := NewProofSessionAudit(&ProofCacheInput{ImageID: testImageA, Records: records}, audit)
		scope := newProofScope(withProofSession(ctx, s), "t_demo", []proofRoot{{"l5tmp", work}}, map[string]string{})
		return askReach(withProofScope(ctx, scope), work, []string{"--c89", "--unwind", "4", file}, assembly{}, []string{"f"}, 0, true), s
	}
	a, s := ask(t, "reached", nil, 0)
	records, _ := s.Results()
	if !a.known || !a.end || len(records) != 1 {
		t.Fatalf("the first run: %+v, %d records", a, len(records))
	}
	if a, s := ask(t, "not", records, 0); !a.end || len(s.Audits()) != 0 {
		t.Errorf("the stored answer is not used: %+v", a)
	}
	for does, c := range map[string]struct {
		known, end bool
		audits     int
		match      bool
	}{
		"reached": {true, true, 1, true},
		"not":     {true, false, 1, false}, // another answer to the same question
		"broken":  {false, false, 1, false},
		"slow":    {false, false, 0, false}, // the check's end
		"large":   {false, false, 0, false}, // its share of the memory
		"killed":  {false, false, 0, false}, // the kernel's end, for the same reason
	} {
		a, s := ask(t, does, records, 100)
		audits := s.Audits()
		if a.known != c.known || a.end != c.end || len(audits) != c.audits || len(audits) == 1 && audits[0].Match != c.match {
			t.Errorf("%s: %+v, audits %+v", does, a, audits)
		}
		// A proof that lacked memory is not empty, and the message has to say so.
		if memory := does == "large" || does == "killed"; memory != strings.Contains(a.nothing([]string{"f"}, 0), "TARTARUS_L5_JOBS") || memory != (a.cut && does != "slow") {
			t.Errorf("%s: cut %v, %s", does, a.cut, a.nothing([]string{"f"}, 0))
		}
	}
}

// TestWrittenReachIsAskedAgain (CP 9.13m): "no answer" fails a written proof, so
// one slow run must not fail it at every later check. Only the programs that the
// gate makes, where it is no failure, use such an answer again.
func TestWrittenReachIsAskedAgain(t *testing.T) {
	if _, err := exec.LookPath("sed"); err != nil {
		t.Skip("no sed")
	}
	fakeProver(t)
	wholeShare(t)
	before := FormalTimeout
	FormalTimeout = time.Second
	t.Cleanup(func() { FormalTimeout = before })
	what := filepath.Join(t.TempDir(), "does")
	path, err := exec.LookPath("cbmc")
	if err != nil {
		t.Fatal(err)
	}
	body := `#!/bin/sh
case "$1" in --version) echo 'cbmc 6.6.0 (fake)'; exit 0;; esac
case "$*" in *--show-properties*) echo 'Property f.coverage.1:'; echo 'Property tartarus_l5_program.coverage.1:'; echo 'Property tartarus_l5_last_line.coverage.1:'; exit 0;; esac
case "$(cat ` + what + `)" in spin) while :; do :; done;; esac
echo '[f.coverage.1] file f.c line 1 function f block 1 (lines f.c:1): SATISFIED'
echo '[tartarus_l5_last_line.coverage.1] file r.c line 5 function tartarus_l5_last_line block 1 (lines r.c:9): SATISFIED'
`
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	ask := func(does string, records []ProofRecord, remember bool) (reachAnswer, []ProofRecord) {
		if err := os.WriteFile(what, []byte(does), 0o600); err != nil {
			t.Fatal(err)
		}
		work := t.TempDir()
		file := filepath.Join(work, "f.c")
		if err := os.WriteFile(file, []byte("int f(void) { return 1; }\nint main(void) { return f(); }\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s := NewProofSessionAudit(&ProofCacheInput{ImageID: testImageA, Records: records}, 0)
		scope := newProofScope(withProofSession(context.Background(), s), "t_demo", []proofRoot{{"l5tmp", work}}, map[string]string{})
		a := askReach(withProofScope(context.Background(), scope), work, []string{"--c89", "--unwind", "4", file}, assembly{}, []string{"f"}, 0, remember)
		stored, _ := s.Results()
		return a, stored
	}
	slow, open := ask("spin", nil, true)
	if slow.known || len(open) != 1 {
		t.Fatalf("a generated program: %+v, %d records, want no answer and one record", slow, len(open))
	}
	if again, _ := ask("answers", open, true); again.known {
		t.Errorf("a generated program does not use the stored answer: %+v", again)
	}
	if again, _ := ask("answers", open, false); !again.known || !again.end {
		t.Errorf("a written proof fails from memory: %+v", again)
	}
	if _, kept := ask("spin", nil, false); len(kept) != 0 {
		t.Errorf("a written proof keeps %d answers that did not come", len(kept))
	}
}

// TestProofGapsOnEachBackend (CP 9.13m, the last review): an entry stands for the
// assembly alone. A C model can be reached by a harness, and a function that is C
// on one backend needs its proof there, whatever reason its entry gives.
func TestProofGapsOnEachBackend(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test_s.c"), []byte("int main(void)\n{\n    return s_add(0);\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	body := &definedFunc{Name: "s_add"}
	for name, c := range map[string]struct {
		calls   []*calledFunc
		reached []map[string]bool
		unseen  string
		wrong   string
	}{
		"assembly everywhere":     {[]*calledFunc{{why: asmBody}, {why: asmBody}}, nil, contract.UnseenAssembly, ""},
		"C elsewhere, proved":     {[]*calledFunc{{why: asmBody}, {why: "it takes more than one pointer", def: body}}, []map[string]bool{{}, {"s_add": true}}, contract.UnseenAssembly, ""},
		"C elsewhere, not proved": {[]*calledFunc{{why: asmBody}, {why: "it takes more than one pointer", def: body}}, []map[string]bool{{}, {}}, contract.UnseenAssembly, "no proof reaches its C on the others"},
		"another reason":          {[]*calledFunc{{why: asmBody}, {why: "it takes more than one pointer", def: body}}, []map[string]bool{{}, {}}, contract.UnseenThreads, "it is assembly on some backends"},
		"proved, another reason":  {[]*calledFunc{{why: asmBody}, {why: "it takes more than one pointer", def: body}}, []map[string]bool{{}, {"s_add": true}}, contract.UnseenOS, "it is assembly on some backends"},
		"a C model":               {[]*calledFunc{{why: asmModel, def: body}, {why: asmModel, def: body}}, []map[string]bool{{}, {}}, contract.UnseenAssembly, "C model"},
		"a C model and C":         {[]*calledFunc{{why: asmModel, def: body}, {why: "it takes more than one pointer", def: body}}, []map[string]bool{{}, {}}, contract.UnseenAssembly, "C model"},
		"C everywhere":            {[]*calledFunc{{why: "it takes more than one pointer", def: body}, {why: "it takes more than one pointer", def: body}}, []map[string]bool{{}, {}}, contract.UnseenAssembly, "it is not assembly"},
		"a C model, threads":      {[]*calledFunc{{why: asmModel, def: body}}, []map[string]bool{{}}, contract.UnseenThreads, "C model"},
	} {
		t.Run(name, func(t *testing.T) {
			decl := declaredFunc{Name: "s_add"}
			for i, call := range c.calls {
				call.decl, call.variant = decl, i
			}
			e := &everyInput{gate: proofGate, sliceDir: dir, m: &contract.Manifest{}, facts: exportFacts{Declared: []declaredFunc{decl}}, asm: assembly{syms: []string{"s_add"}}, variants: make([]backendVariant, len(c.calls))}
			e.settleFunction(c.calls, make([]inputAnswer, len(c.calls)), c.reached)
			proofs := &diag.FunctionProofs{Gaps: []diag.FunctionGap{{Function: "s_add", Proved: diag.ProvedNothing}}}
			wrong := e.wrongGap(proofs, c.calls, contract.ProofGap{Function: "s_add", Unseen: c.unseen, CoveredBy: "test_s.c", Why: "the prover sees no assembly"})
			if (wrong == "") != (c.wrong == "") || !strings.Contains(wrong, c.wrong) {
				t.Errorf("wrong entry %q, want %q", wrong, c.wrong)
			}
		})
	}
}

// TestHarnessGetsMoreSteps (CP 9.13m): the loops of a dependency may need more
// steps than the slice's cbmc_unwind. A written proof that fails for that reason
// alone is asked once more, and what that says counts only when it holds.
func TestHarnessGetsMoreSteps(t *testing.T) {
	const duty = "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	const loop = `echo "[u_div.unwind.0] line 7 unwinding assertion loop 0: FAILURE"; `
	const wrong = `echo "[main.assertion.1] line 1 x: FAILURE"; `
	fails := func(when, lines string, n int) string {
		return `case "$last $*" in *.every_input.c*) ;; ` + when + `) echo "$*" >> "$TRIES"; echo "u.c function u_div"; ` + lines +
			fmt.Sprintf(`echo "** %d of 9 failed (1 iterations)"; echo "VERIFICATION FAILED"; exit 10;; esac`, n) + "\n"
	}
	for name, c := range map[string]struct {
		prover string
		unwind int
		tries  int
		line   string // of the one T-L5-CBMC finding, or "" when the proof holds
	}{
		"enough at 70":        {fails(`*"--unwind 6 "*`, loop, 1), 6, 1, ""},
		"a slow first try":    {fails(`*"--unwind 6 "*`, "sleep 0.3; "+loop, 1), 6, 1, ""},
		"no answer with 70":   {fails(`*"--unwind 6 "*`, loop, 1) + `case "$last $*" in *.every_input.c*|*--cover*) ;; *) exec sleep 9;; esac` + "\n", 6, 1, "unwinding assertion loop 0"},
		"not even 70":         {fails(`*`, loop, 1), 6, 2, "unwinding assertion loop 0"},
		"another failure":     {fails(`*`, loop+wrong, 2), 6, 1, "x"},
		"wrong with more":     {fails(`*"--unwind 6 "*`, loop, 1) + fails(`*`, wrong, 1), 6, 2, "x"},
		"70 or more to start": {fails(`*`, loop, 1), 70, 1, "unwinding assertion loop 0"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, m := everyInputSlice(t)
			m.CBMCUnwind = c.unwind
			limit := FormalTimeout
			FormalTimeout = 2 * time.Second // the slow try takes more than a tenth of it
			t.Cleanup(func() { FormalTimeout = limit })
			tries := filepath.Join(t.TempDir(), "tries")
			t.Setenv("TRIES", tries)
			everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ", duty+proverReaches(true, "s_read", "s_text", "s_one")+c.prover+proverHolds)
			out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
			text, _ := os.ReadFile(tries)
			if got := strings.Count(string(text), "\n"); got != c.tries {
				t.Errorf("%d tries failed, want %d:\n%s", got, c.tries, text)
			}
			found := ""
			for _, d := range out.Diags {
				if d.RuleID == "T-L5-CBMC" {
					found += d.Message
				}
			}
			if (found == "") != (c.line == "") || !strings.Contains(found, c.line) {
				t.Errorf("found %q, want %q", found, c.line)
			}
			// The note stands beside every second try, one without an answer too,
			// and the summary gives the steps of the proofs that hold with more.
			notes := strings.Join(out.Gate.Notes, "\n")
			if second := c.unwind == 6 && name != "another failure"; strings.Contains(notes, "cbmc_unwind 6") != second {
				t.Errorf("the notes: %q", out.Gate.Notes)
			}
			if name == "no answer with 70" != strings.Contains(notes, "no answer within 2s") {
				t.Errorf("the notes: %q", out.Gate.Notes)
			}
			if more := name == "enough at 70" || name == "a slow first try" || name == "wrong with more"; strings.Contains(out.Gate.Summary, "unwind=70") != (more && out.Gate.Status != diag.StatusFail) {
				t.Errorf("the summary: %q", out.Gate.Summary)
			}
		})
	}
}

// Several programs share one summary, which says how many took more steps.
func TestSummarySaysTheSteps(t *testing.T) {
	m := &contract.Manifest{CBMCUnwind: 6}
	outs := []gateOutput{{Gate: diag.GateResult{Status: statusRan}, moreSteps: 1}, {Gate: diag.GateResult{Status: statusRan}}, {Gate: diag.GateResult{Status: statusRan}, moreSteps: 1}}
	if got := l5Unwind(m, mergeL5Programs(proofGate, []string{"a", "b", "c"}, outs), 3); got != "6, 70 for 2 of 3" {
		t.Errorf("got %q", got)
	}
	if got := l5Unwind(m, mergeL5Programs(proofGate, []string{"b"}, outs[1:2]), 1); got != "6" {
		t.Errorf("got %q", got)
	}
}

// CP 9.13m: the harness in the hint may not break a rule for harnesses itself. No
// cast gives an enum or a t_bool a value (Rule 10.5), so only a number has one.
func TestSmallestHarnessKeepsTheRules(t *testing.T) {
	var d declaredFunc
	if err := json.Unmarshal([]byte(`{"name":"f","returns":true,"params":[
		{"name":"n","type":"t_u32","kind":"value"},{"name":"on","type":"t_bool","kind":"value"},
		{"name":"how","type":"f_how_t","kind":"value"},{"name":"os","type":"","kind":"object"}]}`), &d); err != nil {
		t.Fatal(err)
	}
	got := smallestHarness("f.h", d)
	for _, want := range []string{
		"    t_u32 n = (t_u32)t_nondet_u32();\n",
		"    t_bool on = t_nondet_bool();\n",
		"    /* f_how_t how: each of its values, chosen by a branch on t_nondet_u32() */\n",
		"    /* os: an object as a caller has it, set up by the functions of the header */\n",
		"t_assert(f(n, on, how, os) == ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the hint lacks %q:\n%s", want, got)
		}
	}
}

// TestCutBuildIsNoTime (CP 9.13m): when the check ends while the prover's program is
// built, the answer is that no time was left, not that the program cannot be built.
func TestCutBuildIsNoTime(t *testing.T) {
	fakeProver(t)
	path, err := exec.LookPath("goto-cc")
	if err != nil {
		t.Fatal(err)
	}
	build := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("#!/bin/sh\ncase \"$1\" in --version) echo 'goto-cc 6.6.0 (fake)'; exit 0;; esac\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	work := t.TempDir()
	file := filepath.Join(work, "f.c")
	if err := os.WriteFile(file, []byte("int f(void) { return 1; }\nint main(void) { return f(); }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--c89", "--unwind", "4", file}
	e := &everyInput{gate: "L5-cbmc", asm: assembly{syms: []string{"f"}}, stage: &l5Stage{sliceDir: work}}
	for _, c := range []struct {
		body, why string
		cut       bool
	}{
		{"exec sleep 60", noTimeLeft, true},
		{"echo 'f.c:1: syntax error' >&2; exit 1", "f.c:1: syntax error", false},
	} {
		build(c.body)
		ask := func(f func(ctx context.Context)) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			f(ctx)
		}
		ask(func(ctx context.Context) {
			if a := askReach(ctx, work, args, assembly{}, []string{"f"}, 0, true); a.known || a.cut != c.cut || !strings.Contains(a.why, c.why) {
				t.Errorf("%s: the reach question: %+v", c.body, a)
			}
		})
		ask(func(ctx context.Context) {
			if a := e.run(ctx, work, args); a.holds || a.cut != c.cut || c.cut && a.why != c.why {
				t.Errorf("%s: a function with every input: %+v", c.body, a)
			}
		})
	}
}
