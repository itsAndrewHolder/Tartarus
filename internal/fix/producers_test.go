package fix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// applyOne applies a single-line fix to its line (1-based byte columns, end
// exclusive) and returns the edited line.
func applyOne(t *testing.T, src string, f *diag.Fix) string {
	t.Helper()
	lines := strings.Split(src, "\n")
	l := lines[f.Range.StartLine-1]
	if f.Range.StartLine != f.Range.EndLine || f.Range.StartCol < 1 || f.Range.EndCol-1 > len(l) {
		t.Fatalf("bad range %+v on %q", f.Range, l)
	}
	return l[:f.Range.StartCol-1] + f.Replacement + l[f.Range.EndCol-1:]
}

// TestProduceMisra103 covers the 10.3 producer: the two fixed shapes and every
// shape it must decline (nil) instead of guessing.
func TestProduceMisra103(t *testing.T) {
	cases := []struct {
		name, body, want string // body is the function body; the finding is on its last line
	}{
		{"cast on assignment", "    t_u8 low;\n    low = word;", "    low = (t_u8)(word);"},
		{"cast on initializer", "    t_u8 low = word;", "    t_u8 low = (t_u8)(word);"},
		{"cast on const initializer", "    const t_u16 h = p->len;", "    const t_u16 h = (t_u16)(p->len);"},
		{"cast of a subscript", "    t_i8 x;\n    x = buf[i];", "    x = (t_i8)(buf[i]);"},
		{"cast of a member chain", "    t_u16 v;\n    v = s.hdr.len;", "    v = (t_u16)(s.hdr.len);"},
		{"declarator list", "    t_u8 a, b;\n    b = word;", "    b = (t_u8)(word);"},
		{"lane-sized target", "    t_usys r;\n    r = n;", "    r = (t_usys)(n);"},
		{"plain type", "    unsigned char c;\n    c = word;", "    c = (unsigned char)(word);"},
		{"literal that fits", "    t_u32 big;\n    big = 5;", "    big = 5U;"},
		{"hex literal that fits", "    t_u16 h;\n    h = 0xFFFF;", "    h = 0xFFFFU;"},
		{"literal too wide", "    t_u8 b;\n    b = 300;", ""},
		{"literal to signed", "    t_i8 s;\n    s = 5;", ""},
		{"octal-looking literal", "    t_u8 b;\n    b = 017;", ""},
		{"two statements", "    t_u8 a;\n    t_u8 b;\n    a = word; b = other;", ""},
		{"comment on the line", "    t_u8 a;\n    a = word; /* low byte */", ""},
		{"compound assignment", "    t_u8 a;\n    a += word;", ""},
		{"shift expression", "    t_u8 a;\n    a = word >> 8U;", ""},
		{"already cast", "    t_u8 a;\n    a = (t_u8)(word);", ""},
		{"call", "    t_u8 a;\n    a = get(word);", ""},
		{"undeclared target", "    low = word;", ""},
		{"declared twice", "    t_u8 a;\n    {\n    t_u16 a;\n    a = word;", ""},
		{"closed sibling block", "    {\n    t_u16 a;\n    a = 1U;\n    }\n    a = word;", ""},
		{"enclosing block", "    t_u8 a;\n    if (word > 1U) {\n    a = word;", "    a = (t_u8)(word);"},
		{"similar name is not a pointer", "    t_u8 a1;\n    t_u8 a;\n    a = word;", "    a = (t_u8)(word);"},
		{"array of that name", "    t_u8 a[4];\n    a = word;", ""},
		{"pointer of that name", "    t_u8 *a;\n    a = word;", ""},
		{"t_bool target", "    t_bool ok;\n    ok = word;", ""},
		{"member target", "    s.low = word;", ""},
		{"comparison", "    t_u8 a;\n    a = word == 1U;", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := "t_u8 f(t_u32 word)\n{\n" + c.body + "\n    return 0U;\n}\n"
			line := strings.Count("t_u8 f(t_u32 word)\n{\n"+c.body, "\n") + 1
			f := produceMisra103(diag.Diagnostic{RuleID: "T-MISRA-10.3", File: "a.c", Line: line}, []byte(src))
			if c.want == "" {
				if f != nil {
					t.Fatalf("want nil, got %+v", f)
				}
				return
			}
			if f == nil {
				t.Fatal("want a fix, got nil")
			}
			if got := applyOne(t, src, f); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
	if produceMisra103(diag.Diagnostic{Line: 99}, []byte("x\n")) != nil {
		t.Fatal("a line past the end must give nil")
	}
}

// TestAttachProducerFixes: every occurrence of a grouped finding is tried;
// a fixed one gets a machine fix, a declined one a none fix with the reason;
// a rule without a producer is untouched; the caller's report is not changed.
func TestAttachProducerFixes(t *testing.T) {
	dir := t.TempDir()
	src := "t_u8 f(t_u32 word, t_u32 other)\n{\n    t_u8 low;\n    t_u8 a;\n    t_u8 b;\n" +
		"    low = word;\n    a = word; b = other;\n    return low;\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "a.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := diag.Report{Diagnostics: []diag.Diagnostic{
		{RuleID: "T-MISRA-10.3", File: "a.c", Line: 6, Occurrences: 3, Related: []diag.Location{
			{File: "a.c", Line: 7, Message: "similar finding"}, {File: "a.c", Line: 7, Message: "similar finding"}}},
		{RuleID: "T-MISRA-10.4", File: "a.c", Line: 6},
	}}
	before := len(rep.Diagnostics[0].Fixes)
	plan := Build(rep, dir, map[string]bool{})
	if len(rep.Diagnostics[0].Fixes) != before {
		t.Fatal("Build modified the caller's report")
	}
	if len(plan.Edits) != 1 || plan.Edits[0].Fix.Replacement != "(t_u8)(word)" || plan.Edits[0].Fix.Range.StartLine != 6 {
		t.Fatalf("edits = %+v", plan.Edits)
	}
	if len(plan.NoMechanical) != 1 || plan.NoMechanical[0].Line != 7 || plan.NoMechanical[0].Reason != NoFixReason ||
		plan.NoMechanical[0].RuleID != "T-MISRA-10.3" {
		t.Fatalf("no-mechanical = %+v", plan.NoMechanical)
	}

	// The same finding in a locked file is refused, never applied.
	locked := Build(rep, dir, map[string]bool{"a.c": true})
	if len(locked.Edits) != 0 || len(locked.Locked) != 1 || locked.Locked[0].RuleID != LockedRuleID {
		t.Fatalf("locked plan = %+v", locked)
	}
}

// TestProducersHaveMachineOrSuggestedRules: a registered producer only runs
// for a rule whose registry FixKind allows a fix, so every producer's rule
// must declare one, or the producer is dead code.
func TestProducersHaveMachineOrSuggestedRules(t *testing.T) {
	for _, id := range ProducerRules() {
		doc, ok := diag.LookupRule(id)
		if !ok || (doc.FixKind != diag.FixKindMachine && doc.FixKind != diag.FixKindSuggested) {
			t.Errorf("producer for %s, but the rule's FixKind is %q", id, doc.FixKind)
		}
	}
}

// TestAttachProducerFixesEveryOccurrence: a group of six findings (one primary,
// five related, as check --all-related reports it) gets six edits.
func TestAttachProducerFixesEveryOccurrence(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("t_u8 f(t_u32 word)\n{\n    t_u8 a;\n")
	for i := 0; i < 6; i++ {
		b.WriteString("    a = word;\n")
	}
	b.WriteString("    return a;\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "a.c"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	d := diag.Diagnostic{RuleID: "T-MISRA-10.3", File: "a.c", Line: 4, Occurrences: 6}
	for line := 5; line <= 9; line++ {
		d.Related = append(d.Related, diag.Location{File: "a.c", Line: line, Message: "similar finding"})
	}
	plan := Build(diag.Report{Diagnostics: []diag.Diagnostic{d}}, dir, map[string]bool{})
	if len(plan.Edits) != 6 || len(plan.NoMechanical) != 0 {
		t.Fatalf("edits %d, no-mechanical %d; want 6 and 0", len(plan.Edits), len(plan.NoMechanical))
	}
}
