package opencode

import (
	"bytes"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// CP 7.19a: a formal site evaluates its condition once, asserts it on the
// path that reaches the statement (the hot-assert coverage run must reach
// it), then ends the path when it was false (a failed t_assert traps
// natively). The compound statement replaces the whole t_assert statement.
func TestWriteFormalAssertion(t *testing.T) {
	site := sites.Site{CondText: "t_map_put(&m, k, &v) == 0", ID: 0x5f28fbc3}
	var b bytes.Buffer
	writeFormalAssertion(&b, site, FormalAssertHalting)
	want := `{ int t_site_5f28fbc3 = (t_map_put(&m, k, &v) == 0) ? 1 : 0; ` +
		`__CPROVER_assert(t_site_5f28fbc3 != 0, "tartarus-site-5f28fbc3"); __CPROVER_assume(t_site_5f28fbc3 != 0); }`
	if b.String() != want {
		t.Fatalf("halting: got  %s\nwant %s", b.String(), want)
	}
	if n := strings.Count(b.String(), "t_map_put("); n != 1 {
		t.Errorf("halting: condition evaluated %d times, want 1", n)
	}
	if strings.Index(b.String(), "__CPROVER_assert(") > strings.Index(b.String(), "__CPROVER_assume(") {
		t.Error("the assume must follow the assertion")
	}

	var bare bytes.Buffer
	writeFormalAssertion(&bare, site, FormalAssertBare)
	wantBare := `__CPROVER_assert((t_map_put(&m, k, &v) == 0), "tartarus-site-5f28fbc3");`
	if bare.String() != wantBare {
		t.Fatalf("bare: got  %s\nwant %s", bare.String(), wantBare)
	}
	if n := strings.Count(bare.String(), "t_map_put("); n != 1 {
		t.Errorf("bare: condition evaluated %d times, want 1", n)
	}
	if strings.Contains(bare.String(), "__CPROVER_assume") {
		t.Error("bare form must not emit __CPROVER_assume")
	}
}

// TestNativeAssertionKeepsLines (CP 9.13h): only an export wraps a long
// statement. In a gate's build it stays on its line, since a sanitizer names
// the lines of that build; fixture 65 was reported 16 lines too low.
func TestNativeAssertionKeepsLines(t *testing.T) {
	cond := "t_diff_compare_traces(&tr_reference, &tr_candidate, &result) == (t_i32)T_DIFF_ERR_COUNT"
	source := []byte("    t_assert(" + cond + ");\n")
	span := assertRange{Begin: 4, End: len(source) - 1}
	for wrap, want := range map[bool]int{false: 0, true: 2} {
		var b bytes.Buffer
		writeNativeAssertion(&b, span, sites.Site{CondText: cond, ID: 0x5f28fbc3}, source, wrap)
		if got := strings.Count(b.String(), "\n"); got != want {
			t.Errorf("wrap %v: %d line ends inside the statement, want %d:\n%s", wrap, got, want, b.String())
		}
	}
}
