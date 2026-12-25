package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestProofGapsBesideTheProofs: an entry changes nothing but the finding of its own
// function. s_one, s_two and s_fill have a program of their own; s_read, s_text
// and, here, s_gone take what no program can make, and count when a harness
// reaches them. All of them call the system.
func TestProofGapsBesideTheProofs(t *testing.T) {
	const duty = "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	const harnessFails = `case "$*" in *every-input*) ;; *--cover*) ;; *) printf 's.c function s_read\n[s_read.assertion.1] line 15 it is so: FAILURE\n\n** 1 of 1 failed (1 iterations)\nVERIFICATION FAILED\n'; exit 10;; esac` + "\n"
	const oneOpen = `case "$*" in *--cover*) ;; *s_one.every_input.c*) echo 'Out of memory' >&2; exit 6;; esac` + "\n"
	const twoFails = `case "$*" in *--cover*) ;; *s_two.every_input.c*) printf 's.c function s_two\n[s_two.array_bounds.1] line 8 array bounds: FAILURE\n\n** 1 of 1 failed (1 iterations)\nVERIFICATION FAILED\n'; exit 10;; esac` + "\n"
	all := proverReaches(true, "s_read", "s_text")
	entry := func(function string) contract.ProofGap {
		return contract.ProofGap{Function: function, Unseen: contract.UnseenOS, CoveredBy: "test_s.c", Why: "the kernel fills the object"}
	}
	for name, c := range map[string]struct {
		prover  string
		entries []string
		refused []string          // functions whose entry is refused
		left    []string          // functions with T-L5-UNREACHED
		other   []string          // the other rules, sorted
		why     map[string]string // a part of the report's reason, by function
	}{
		"no entry":             {all, nil, nil, []string{"s_gone"}, nil, nil},
		"the one that is open": {all, []string{"s_gone"}, nil, nil, nil, map[string]string{"s_gone": "the kernel fills"}},
		"two of three":         {proverReaches(true, "s_read"), []string{"s_gone", "s_text"}, nil, nil, nil, nil},
		"one of two":           {proverReaches(true, "s_read"), []string{"s_gone"}, nil, []string{"s_text"}, nil, nil},
		// The rows of TestProofGapsAreTrue have a function with a program of its own.
		"a harness reaches it": {all, []string{"s_gone", "s_read"}, []string{"s_read"}, nil, nil, nil},
		// Nobody knows what a failing harness reaches: the entry is neither
		// refused nor needed, and the gate fails with the harness alone.
		"the harness fails": {harnessFails + all, []string{"s_gone", "s_read"}, nil, nil, []string{"T-L5-CBMC"}, nil},
		// The prover can make a program for s_one. That it has no answer
		// is what the card calls slow or hard, and no entry may stand for it: the entry
		// is refused, and the function has its own finding as if there were none.
		"its program has no answer": {oneOpen + all, []string{"s_gone", "s_one"}, []string{"s_one"}, []string{"s_one"}, nil, map[string]string{"s_one": "more memory"}},
		// The same for one that fails; its finding and its reason stay.
		"it fails for an input": {twoFails + all, []string{"s_gone", "s_two"}, []string{"s_two"}, nil, []string{everyInputRule}, map[string]string{"s_two": "it fails"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, m := everyInputSlice(t)
			test := "int main(void)\n{\n    return s_gone(0) + s_one() + s_read(0) + s_text(0) + (int)s_two(0);\n}\n"
			if err := os.WriteFile(filepath.Join(dir, "test_s.c"), []byte(test), 0o600); err != nil {
				t.Fatal(err)
			}
			m.Env = "hosted"
			for _, f := range c.entries {
				m.ProofGaps = append(m.ProofGaps, entry(f))
			}
			facts := strings.ReplaceAll(everyInputFacts, `"params":[{"name":"p","first"`, `"names":["read"],"params":[{"name":"p","first"`)
			facts = strings.ReplaceAll(facts, `"params":[{"name":"s","first"`, `"names":["read"],"params":[{"name":"s","first"`)
			facts = strings.Replace(facts, `"line":6,"returns":true,"params":[]`, `"line":6,"returns":true,"params":[{"name":"s","type":"","kind":"","why":"points to text"}]`, 1)
			facts = strings.Replace(facts, `"defined":[`, `"defined":[
 {"name":"s_gone","file":"%[1]s/s.c","line":25,"names":["read"],"params":[{"name":"s","first":"reads","array":true,"calls":[]}],"duties":[]},`, 1)
			everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(facts, dir)+"\nJ", duty+c.prover+proverHolds)
			out := (&CBMCVerifier{}).Verify(context.Background(), dir, m)
			var refused, left, other []string
			named := func(message string) string {
				for _, f := range []string{"s_one", "s_two", "s_fill", "s_read", "s_text", "s_gone"} {
					if strings.Contains(message, f) {
						return f
					}
				}
				return message
			}
			for _, d := range out.Diags {
				switch d.RuleID {
				case proofGapRule:
					refused = append(refused, named(d.Message))
				case unreachedRule:
					left = append(left, named(d.Message))
				default:
					other = append(other, d.RuleID)
				}
			}
			for _, list := range []*[]string{&refused, &left, &other} {
				slices.Sort(*list)
			}
			if !slices.Equal(refused, c.refused) || !slices.Equal(left, c.left) || !slices.Equal(other, c.other) {
				t.Errorf("refused %q, left %q, other %q; want %q, %q, %q: %+v", refused, left, other, c.refused, c.left, c.other, out.Diags)
			}
			if fails := len(refused)+len(left)+len(other) > 0; (out.Gate.Status == diag.StatusFail) != fails {
				t.Errorf("the gate says %s", out.Gate.Status)
			}
			for _, g := range out.Gate.Functions.Gaps {
				if g.Function == "s_gone" && g.Proved != diag.ProvedNothing {
					t.Errorf("an entry counts as a proof: %+v", g)
				}
				if want := c.why[g.Function]; !strings.Contains(g.Why, want) {
					t.Errorf("%s: the reason is %q, want %q", g.Function, g.Why, want)
				}
			}
		})
	}
}

// TestGapTestCallsIt: a label in a string is no call. Tests print the names of what
// they check, so this is the likely way to a false covered_by.
//
// NamesFunction reads outside strings too.
func TestGapTestCallsIt(t *testing.T) {
	for text, want := range map[string]bool{
		"x = s_read(p);":                    true,
		"f = s_read;":                       true, // through a pointer
		"x = s_read_all(p);":                false,
		"/* s_read(p) */":                   false,
		"/* one\n s_read(p)\n*/ x = 1;":     false,
		"t_emit_u32(\"s_read\", ok);":       false,
		"t_emit_u32(\"s_read\", s_read(p))": true,
	} {
		if got := namesFunction(text, "s_read"); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
