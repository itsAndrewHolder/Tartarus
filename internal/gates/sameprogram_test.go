package gates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

// TestProgramContent (CP 9.14a): two programs with the same content are one to the
// prover. A type, a first value, an instruction or its place makes them differ; what no
// function of the program names does not.
func TestProgramContent(t *testing.T) {
	const functions = `[{"program": "goto-instrument"}, {"functions": [
	{"name": "main", "isBodyAvailable": true, "instructions": [{"instruction": "        // 7 file a.c line 3\n        CALL f(x)\n", "operands": [{"id": "symbol", "namedSub": {"identifier": {"id": "f"}}}, {"id": "x"}]}]},
	{"name": "f", "isBodyAvailable": true, "instructions": [{"instruction": "        // 9 file a.c line 9\n        RETURN 1\n", "operands": [{"id": "constant"}]}]},
	{"name": "gone", "isBodyAvailable": false}]}]`
	const symbols = `[{"symbolTable": {"main": {"type": "code"}, "f": {"type": "code"}, "x": {"type": {"id": "struct_tag", "identifier": "tag-s"}, "value": "1"},
	"tag-s": {"type": "two words"}, "gone": {"type": "code"}, "other": {"value": "4"}, "__CPROVER_architecture_word_size": {"value": "64"}}}]`
	content := func(t *testing.T, f, s string) string {
		t.Helper()
		out, err := programContent(printedPlaceJSON.ReplaceAll([]byte(f), []byte("$1")), []byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return digestOf(out...)
	}
	base := content(t, functions, symbols)
	for name, c := range map[string]struct {
		in, old, now string
		same         bool
	}{
		"another number of the same place": {"f", "// 9 file", "// 12 file", true},
		"a function without a body":        {"f", `{"name": "gone", "isBodyAvailable": false}`, `{"name": "left", "isBodyAvailable": false}`, true},
		"an object that nothing names":     {"s", `"value": "4"`, `"value": "5"`, true},
		"another place":                    {"f", "line 9", "line 10", false},
		"another instruction":              {"f", "RETURN 1", "RETURN 2", false},
		"another operand":                  {"f", `{"id": "constant"}`, `{"id": "nondet"}`, false},
		"another first value":              {"s", `"value": "1"`, `"value": "2"`, false},
		"another type behind a tag":        {"s", "two words", "three words", false},
		"another machine":                  {"s", `"value": "64"`, `"value": "32"`, false},
		"a function has no symbol":         {"s", `"f": {"type": "code"}, `, "", false},
	} {
		f, s := functions, symbols
		text := &f
		if c.in == "s" {
			text = &s
		}
		if strings.Count(*text, c.old) != 1 {
			t.Fatalf("%s: %q does not stand there once", name, c.old)
		}
		*text = strings.Replace(*text, c.old, c.now, 1)
		if got := content(t, f, s) == base; got != c.same {
			t.Errorf("%s: the same program = %t, want %t", name, got, c.same)
		}
	}
	// The number is left out at the start of an instruction alone: a text of the
	// program that looks like one stays.
	if a, b := `{"instruction": "  // 1 x", "value": "// 1 x"}`, `{"instruction": "  // 2 x", "value": "// 2 x"}`; string(printedPlaceJSON.ReplaceAll([]byte(a), []byte("$1"))) == string(printedPlaceJSON.ReplaceAll([]byte(b), []byte("$1"))) {
		t.Error("two texts of the program count as one")
	}
	for name, in := range map[string][2]string{
		"no functions":               {`[]`, symbols},
		"no symbols":                 {functions, `[]`},
		"no answer":                  {"", symbols},
		"a body without a statement": {`[{"functions": [{"name": "main", "isBodyAvailable": true}]}]`, symbols},
	} {
		if out, err := programContent([]byte(in[0]), []byte(in[1])); err == nil {
			t.Errorf("%s: no doubt, but %v", name, out)
		}
	}
}

// TestShareProofs (CP 9.14a): who takes whose answer.
func TestShareProofs(t *testing.T) {
	p := func(group, variant int) l5Program { return l5Program{group: group, variant: variant} }
	two := []l5Program{p(0, 0), p(1, 0), p(0, 1), p(1, 1), p(0, 2), p(1, 2)}
	for name, c := range map[string]struct {
		programs []l5Program
		digests  []string
		stored   []int
		want     []int
	}{
		"equal ones":                            {two, []string{"a", "b", "a", "c", "a", "d"}, nil, []int{0, 1, 0, 3, 0, 5}},
		"nothing is known of two":               {two, []string{"", "b", "", "c", "", "d"}, nil, []int{0, 1, 2, 3, 4, 5}},
		"another harness is another program":    {two, []string{"a", "a", "b", "c", "d", "e"}, nil, []int{0, 1, 2, 3, 4, 5}},
		"each backend keeps a program that ran": {two, []string{"a", "b", "a", "b", "a", "c"}, nil, []int{0, 1, 2, 1, 0, 5}},
		"a stored proof stands for the rest":    {two, []string{"a", "b", "a", "c", "a", "d"}, []int{2}, []int{2, 1, 2, 3, 2, 5}},
		"a stored proof is its own":             {two, []string{"a", "b", "a", "c", "a", "d"}, []int{0, 2}, []int{0, 1, 2, 3, 0, 5}},
	} {
		stored := make([]bool, len(c.programs))
		for _, i := range c.stored {
			stored[i] = true
		}
		if got := shareProofs(c.programs, c.digests, stored); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// TestRunShared (CP 9.14a): the answer comes from the program that is the same, with
// the functions that it reached. A proof that fails, or that has something to say, stands
// for no other.
func TestRunShared(t *testing.T) {
	programs := []l5Program{
		{label: "a h", harness: "h.c", backend: "a", group: 0, variant: 0}, {label: "b h", harness: "h.c", backend: "b", group: 0, variant: 1},
		{label: "c h", harness: "h.c", backend: "c", group: 0, variant: 2},
	}
	for name, c := range map[string]struct {
		second gateOutput // of program 1, for which program 2 waits
		ran    []int
		status string
	}{
		"it passed":            {gateOutput{Gate: diag.GateResult{Status: statusRan}, asked: true, reached: []string{"only_b"}, moreSteps: 1}, []int{0, 1}, statusRan},
		"it failed":            {gateOutput{Gate: diag.GateResult{Status: diag.StatusFail}, asked: true}, []int{0, 1, 2}, diag.StatusFail},
		"it was not looked at": {gateOutput{Gate: diag.GateResult{Status: diag.StatusSkipped}, asked: true}, []int{0, 1, 2}, diag.StatusSkipped},
		"it passed with a finding": {gateOutput{Gate: diag.GateResult{Status: statusRan}, asked: true, Diags: []diag.Diagnostic{{Message: "x"}}},
			[]int{0, 1, 2}, statusRan},
	} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			var ran []int
			out := (&CBMCVerifier{}).runShared("s", programs, []int{0, 1, 1}, 2, func(i int) (gateOutput, string) {
				mu.Lock()
				ran = append(ran, i)
				mu.Unlock()
				if i == 1 {
					return c.second.ran(proofItem("h.c", "b")), ""
				}
				return gateOutput{Gate: diag.GateResult{Status: statusRan, AssertProperties: map[string]diag.AssertProperty{"s": {Instances: 1, Status: diag.StatusPass}}},
					asked: true, reached: []string{fmt.Sprintf("only_%d", i)}}.ran(proofItem("h.c", programs[i].backend)), ""
			})
			slices.Sort(ran)
			if !slices.Equal(ran, c.ran) || out.Gate.Status != c.status {
				t.Fatalf("ran %v with %s, want %v with %s", ran, out.Gate.Status, c.ran, c.status)
			}
			if len(c.ran) == 3 {
				return
			}
			if !out.reachedOn[2]["only_b"] || out.reachedOn[2]["only_0"] || out.moreSteps != 2 {
				t.Errorf("the answer is not that of the equal program: %v, %d", out.reachedOn, out.moreSteps)
			}
			if !slices.Contains(out.seen, proofItem("h.c", "c")) || out.Gate.AssertProperties["s"].Instances != 1 {
				t.Errorf("seen %v, assertions %v", out.seen, out.Gate.AssertProperties)
			}
			if want := "h.c: the proof with backend b stands for c too"; !slices.ContainsFunc(out.Gate.Notes, func(n string) bool { return strings.HasPrefix(n, want) }) {
				t.Errorf("without %q: %v", want, out.Gate.Notes)
			}
		})
	}
}

// sharedCallsOf is a function f on three backends whose calls the edits change.
func sharedCallsOf(edits ...func(c []*calledFunc)) (*everyInput, []*calledFunc) {
	e := &everyInput{variants: []backendVariant{{label: "a"}, {label: "b"}, {label: "c"}},
		stage: &l5Stage{variantArgs: [][]string{{"-I/one"}, {"-I/one"}, {"-I/one"}}}}
	var calls []*calledFunc
	for v := range e.variants {
		calls = append(calls, &calledFunc{decl: declaredFunc{Name: "f"}, def: &definedFunc{Name: "f"}, variant: v})
	}
	for _, edit := range edits {
		edit(calls)
	}
	return e, calls
}

// TestShareCalls (CP 9.14a): one generated program stands for an equal one of the same
// function, and only where the gate says the same of both beside the program.
func TestShareCalls(t *testing.T) {
	duty := definedFunc{Name: "f"}
	if err := json.Unmarshal([]byte(`{"duties": [{"line": 4, "condition": "n < 8", "text": "n < N"}]}`), &duty); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		digests []string
		edit    func(c []*calledFunc)
		want    []int
	}{
		"equal ones":                    {[]string{"x", "x", "x"}, nil, []int{0, 0, 0}},
		"the second pair":               {[]string{"y", "x", "x"}, nil, []int{0, 1, 1}},
		"nothing is known":              {[]string{"", "", ""}, nil, []int{0, 1, 2}},
		"another function":              {[]string{"x", "x", "x"}, func(c []*calledFunc) { c[1].decl.Name = "g" }, []int{0, 1, 0}},
		"what the proof takes for true": {[]string{"x", "x", "x"}, func(c []*calledFunc) { c[1].under = "it calls g" }, []int{0, 1, 0}},
		"a call without a body":         {[]string{"x", "x", "x"}, func(c []*calledFunc) { c[1].blind = "it calls g" }, []int{0, 1, 0}},
		"an object that it also reads":  {[]string{"x", "x", "x"}, func(c []*calledFunc) { c[1].mixed = true }, []int{0, 1, 0}},
		"a floating value":              {[]string{"x", "x", "x"}, func(c []*calledFunc) { c[1].converts = true }, []int{0, 1, 0}},
		"a duty":                        {[]string{"x", "x", "x"}, func(c []*calledFunc) { c[1].def = &duty }, []int{0, 1, 0}},
	} {
		if c.edit == nil {
			c.edit = func([]*calledFunc) {}
		}
		e, calls := sharedCallsOf(c.edit)
		if got := e.shareCalls(calls, c.digests); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	e, calls := sharedCallsOf()
	e.stage.variantArgs[1] = []string{"-I/two"} // the duties are asked with these headers
	if got := e.shareCalls(calls, []string{"x", "x", "x"}); !slices.Equal(got, []int{0, 1, 0}) {
		t.Errorf("other headers: %v", got)
	}
}

// TestAskShared (CP 9.14a): a proof is taken, and the report says from where; so is that
// the prover needs more memory. After a failure, a run without an answer or one that the
// check cut short, each backend is asked itself.
func TestAskShared(t *testing.T) {
	for name, c := range map[string]struct {
		first inputAnswer
		ran   []int
	}{
		"it holds":           {inputAnswer{ran: true, holds: true}, nil},
		"it holds in part":   {inputAnswer{ran: true, partly: true, why: "but"}, nil},
		"it fails":           {inputAnswer{ran: true, why: "it fails", finding: &diag.Diagnostic{}}, []int{1}},
		"there is no answer": {inputAnswer{ran: true, why: "no answer within 3m30s"}, []int{1}},
		"over its memory":    {inputAnswer{ran: true, cut: true, why: overItsShare}, nil},
		"there was no time":  {inputAnswer{ran: true, why: noTimeLeft}, []int{1}},
		"it was cut short":   {inputAnswer{ran: true, cut: true, why: "the check ended"}, []int{1}},
		"it was not asked":   {inputAnswer{}, []int{1}},
	} {
		e, calls := sharedCallsOf()
		answers := []inputAnswer{c.first, {}, {}}
		var ran []int
		e.askShared(calls, []int{0, 1, 2}, []int{0, 0, 2}, answers, 1, func(i int) {
			answers[i] = c.first
			ran = append(ran, i)
		})
		if !slices.Equal(ran, c.ran) || answers[1] != c.first {
			t.Errorf("%s: asked %v, want %v; the answer is %+v", name, ran, c.ran, answers[1])
		}
		want := []string{"every input of f: the answer with backend a stands for b too, where the prover sees the same program"}
		if len(c.ran) > 0 {
			want = nil
		}
		if !slices.Equal(e.shared, want) {
			t.Errorf("%s: the report says %q", name, e.shared)
		}
	}
}

// TestAskAll (CP 9.14a): the first call of each function is asked as soon as its own
// program is built, while the others are still compared; each call is asked once, or
// takes the answer of an equal one.
func TestAskAll(t *testing.T) {
	t.Setenv(envcfg.L5SkipUnreachedEnv, "")
	t.Setenv(envcfg.SandboxCPUsEnv, "2")
	for _, places := range []string{"", "1"} {
		t.Setenv(envcfg.L5JobsEnv, places)
		e, _ := sharedCallsOf()
		var calls []*calledFunc
		var run []int
		for _, name := range []string{"f", "g"} {
			for v := range e.variants {
				run = append(run, len(calls))
				calls = append(calls, &calledFunc{decl: declaredFunc{Name: name}, def: &definedFunc{Name: name}, variant: v})
			}
		}
		run = append(run, len(calls)) // a function that one backend alone has is not compared
		calls = append(calls, &calledFunc{decl: declaredFunc{Name: "h"}, def: &definedFunc{Name: "h"}})
		answers := make([]inputAnswer, len(calls))
		built, asked := make([]atomic.Bool, len(calls)), make([]atomic.Int32, len(calls))
		heads := make(chan struct{})
		var left atomic.Int32
		left.Store(3)
		var early atomic.Bool
		e.askAll(context.Background(), calls, run, answers, 1, func(i int) {
			if calls[i].decl.Name != "h" && !built[i].Load() {
				early.Store(true)
			}
			asked[i].Add(1)
			answers[i] = inputAnswer{ran: true, holds: true}
			if left.Add(-1) == 0 {
				close(heads)
			}
		}, func(i int) (programShape, error) {
			if i == 1 && places == "" { // it keeps one of the two processors
				select {
				case <-heads:
				case <-time.After(20 * time.Second):
					t.Error("the first call of a function waits until the others are compared")
				}
			}
			time.Sleep(20 * time.Millisecond) // long enough to see a call that does not wait
			built[i].Store(true)
			return programShape{}, errors.New("nothing is known of it")
		})
		if early.Load() {
			t.Error("a call was asked before its own program was built")
		}
		for i := range calls {
			if asked[i].Load() != 1 {
				t.Errorf("%s on backend %d: asked %d times", calls[i].decl.Name, calls[i].variant, asked[i].Load())
			}
		}
	}
}

// TestCompareJobs (CP 9.14a): the comparison uses each processor of the sandbox, unless
// the user asked for a number of programs.
func TestCompareJobs(t *testing.T) {
	t.Setenv(envcfg.L5JobsEnv, "")
	t.Setenv(envcfg.SandboxCPUsEnv, "2")
	if got, want := compareJobs(1), envcfg.SandboxResources().CPUs; got != want || compareJobs(want+3) != want+3 {
		t.Errorf("%d at once with %d processors", got, want)
	}
	t.Setenv(envcfg.L5JobsEnv, "1")
	if got := compareJobs(1); got != 1 {
		t.Errorf("%d at once where the user asked for 1", got)
	}
}
