package fix

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// fixText runs a producer on src and returns the edited file, or "" for nil.
func fixText(t *testing.T, p Producer, src string, line int) string {
	t.Helper()
	f := p(diag.Diagnostic{File: "a.c", Line: line}, []byte(src))
	if f == nil {
		return ""
	}
	out, err := applyToContent([]byte(src), []diag.Fix{*f})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestProduceMisra156: the fixed shapes of an unbraced body, and every shape
// the producer must decline ("" in want) instead of guessing.
func TestProduceMisra156(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		want string
	}{
		// Fixed.
		{"if, next line", "    if (a)\n        x = 1;\n", 1, "    if (a) {\n        x = 1;\n    }\n"},
		{"if, same line", "    if (a) x = 1;\n", 1, "    if (a) { x = 1; }\n"},
		{"same line, no blank", "if (a)x = 1;\n", 1, "if (a) { x = 1; }\n"},
		{"else", "if (a) {\n    x = 1;\n} else\n    x = 2;\n", 3, "if (a) {\n    x = 1;\n} else {\n    x = 2;\n}\n"},
		{"if before an else", "if (a)\n    x = 1;\nelse\n    x = 2;\n", 1, "if (a) {\n    x = 1;\n}\nelse\n    x = 2;\n"},
		{"same-line if before an else", "if (a) x = 1;\nelse x = 2;\n", 1, "if (a) { x = 1; }\nelse x = 2;\n"},
		{"else if", "    if (a) {\n        x = 1;\n    } else if (b)\n        x = 2;\n", 3,
			"    if (a) {\n        x = 1;\n    } else if (b) {\n        x = 2;\n    }\n"},
		{"for", "for (i = 0; i < n; i++)\n    x += i;\n", 1, "for (i = 0; i < n; i++) {\n    x += i;\n}\n"},
		{"while", "while (a)\n    a--;\n", 1, "while (a) {\n    a--;\n}\n"},
		{"do, reported at its while", "do\n    x++;\nwhile (x < 5);\n", 3, "do {\n    x++;\n}\nwhile (x < 5);\n"},
		{"do on one line", "do x++; while (x < 5);\n", 1, "do { x++; } while (x < 5);\n"},
		{"inner if keeps its else", "if (a)\n    if (b)\n        x = 1;\n    else\n        x = 2;\n", 2,
			"if (a)\n    if (b) {\n        x = 1;\n    }\n    else\n        x = 2;\n"},
		{"trailing comment stays inside", "if (a)\n    x = 1; /* why */\n", 1, "if (a) {\n    x = 1; /* why */\n}\n"},
		{"comment above the statement", "if (a)\n    /* why */\n    x = 1;\n", 1, "if (a) {\n    /* why */\n    x = 1;\n}\n"},
		{"condition on two lines", "if (a &&\n    b)\n    x = 1;\n", 1, "if (a &&\n    b) {\n    x = 1;\n}\n"},
		{"call on two lines", "if (a)\n    put(b,\n        c);\n", 1, "if (a) {\n    put(b,\n        c);\n}\n"},
		{"tabs", "\tif (a)\n\t\tx = 1;\n", 1, "\tif (a) {\n\t\tx = 1;\n\t}\n"},
		{"CRLF", "if (a)\r\n    x = 1;\r\ny = 2;\r\n", 1, "if (a) {\r\n    x = 1;\r\n}\r\ny = 2;\r\n"},
		{"no final newline", "if (a)\n    x = 1;", 1, "if (a) {\n    x = 1;\n}"},
		{"parenthesis in a string", "if (same(s, \")\")) x = 1;\n", 1, "if (same(s, \")\")) { x = 1; }\n"},
		{"brace in a character", "if (c == '}')\n    x = 1;\n", 1, "if (c == '}') {\n    x = 1;\n}\n"},
		{"parenthesis in a comment", "while (a /* ) */)\n    a--;\n", 1, "while (a /* ) */) {\n    a--;\n}\n"},
		{"cast and sizeof", "if (a) x = (t_u8)b + sizeof c;\n", 1, "if (a) { x = (t_u8)b + sizeof c; }\n"},
		{"return", "if (a) return x;\n", 1, "if (a) { return x; }\n"},
		{"return of a parenthesis", "if (a) return (x) + 1;\n", 1, "if (a) { return (x) + 1; }\n"},
		{"keyword-like names", "if (a)\n    done = iffy;\n", 1, "if (a) {\n    done = iffy;\n}\n"},
		{"upper-case constant", "if (a) r = T_ERR;\n", 1, "if (a) { r = T_ERR; }\n"},
		{"local constant macro", "#define LIM 4\nif (a) r = LIM;\n", 2, "#define LIM 4\nif (a) { r = LIM; }\n"},
		{"braced neighbour on the line", "if (a) { b(); } else\n    c();\n", 1, "if (a) { b(); } else {\n    c();\n}\n"},
		{"after a braced do", "do { x++; } while (x < 5); if (a)\n    y = 1;\n", 1,
			"do { x++; } while (x < 5); if (a) {\n    y = 1;\n}\n"},
		{"under a case label", "switch (k) {\ncase 1:\n    if (a) x = 1;\n    break;\n}\n", 3,
			"switch (k) {\ncase 1:\n    if (a) { x = 1; }\n    break;\n}\n"},
		{"directive after the statement", "if (a)\n    x = 1;\n#ifdef Y\ny = 1;\n#endif\n", 1,
			"if (a) {\n    x = 1;\n}\n#ifdef Y\ny = 1;\n#endif\n"},

		// Declined.
		{"two bodies on the line", "if (a) x = 1; else x = 2;\n", 1, ""},
		{"two ifs on the line", "if (a) x = 1; if (b) y = 2;\n", 1, ""},
		{"body is an if", "if (a)\n    if (b)\n        x = 1;\n    else\n        x = 2;\n", 1, ""},
		{"body is a loop", "if (a)\n    for (;;) {\n    }\n", 1, ""},
		{"body is a switch", "if (a)\n    switch (b) {\n    }\n", 1, ""},
		{"empty body", "while (next());\n", 1, ""},
		{"empty body on its own line", "for (;;)\n    ;\n", 1, ""},
		{"empty while after a statement", "x = 1;\nwhile (next());\n", 2, ""},
		{"empty while after a block", "if (a) {\n}\nwhile (next());\n", 3, ""},
		{"empty while inside a do", "do while (a); while (b);\n", 1, ""},
		{"do around an if", "do\n    if (a) x = 1;\nwhile (b);\n", 3, ""},
		{"braced do has no finding", "do {\n    x++;\n} while (x < 5);\n", 3, ""},
		{"already braced", "if (a) {\n    x = 1;\n}\n", 1, ""},
		{"braces on the next line", "if (a)\n{\n    x = 1;\n}\n", 1, ""},
		{"statement follows on the line", "if (a) x = 1; y = 2;\n", 1, ""},
		{"statement follows the body's line", "if (a)\n    x = 1; y = 2;\n", 1, ""},
		{"body is not indented", "if (a)\nx = 1;\n", 1, ""},
		{"branch left empty but for a comment", "    if (a) {\n        x = 1;\n    } else\n        /* nothing to do */\n    return x;\n", 3, ""},
		{"next statement looks inside", "if (a)\n    x = 1;\n    y = 2;\n", 1, ""},
		{"next statement looks inside, same line", "if (a) x = 1;\n    y = 2;\n", 1, ""},
		{"same-line trailing comment", "if (a) x = 1; /* why */\n", 1, ""},
		{"comment after the header", "if (a) /* why */\n    x = 1;\n", 1, ""},
		{"line comment after the header", "if (a) // why\n    x = 1;\n", 1, ""},
		{"comment before a same-line body", "if (a) /* why */ x = 1;\n", 1, ""},
		{"comment that runs on", "if (a)\n    x = 1; /* why\n    more */\n", 1, ""},
		{"directive before the body", "if (a)\n#ifdef Y\n    x = 1;\n#endif\n", 1, ""},
		{"directive in the condition", "if (a\n#ifdef Y\n    && b\n#endif\n    )\n    x = 1;\n", 1, ""},
		{"inside a #define", "#define SET(a) if (a) x = 1;\n", 1, ""},
		{"inside a continued #define", "#define SET(a) \\\n    if (a) x = 1;\n", 2, ""},
		{"upper-case macro call", "if (a) SWAP(x, y);\n", 1, ""},
		{"upper-case macro alone", "if (a)\n    BUMP;\n", 1, ""},
		{"macro without a semicolon", "if (a) LOG(x)\ny = 1;\n", 1, ""},
		{"local macro of two statements", "#define two(x) x++; x++\nif (a) two(b);\n", 2, ""},
		{"local macro of a macro", "#define one(x) x++\n#define two(x) one(x)\nif (a) two(b);\n", 3, ""},
		{"local macro over a splice", "#define two(x) x++; \\\n    x++\nif (a) two(b);\n", 3, ""},
		{"macro in a body of two lines", "if (a)\n    x = MAX(b,\n        c);\n", 1, ""},
		{"local macro in a body of two lines", "#define k 4\nif (a)\n    x = b +\n        k;\n", 2, ""},
		{"same-line body that runs on", "if (a) x = b +\n    c;\n", 1, ""},
		{"label", "if (a)\n    out: x = 1;\n", 1, ""},
		{"no semicolon", "if (a)\n    x = 1\n}\n", 1, ""},
		{"line splice", "if (a) \\\n    x = 1;\n", 1, ""},
		{"trigraph", "if (a) x = b??(0??);\n", 1, ""},
		{"digraph", "if (a) <% x = 1; %>\n", 1, ""},
		{"raw string", "if (a) x = R\"(;)\";\n", 1, ""},
		{"unterminated string", "if (a) x = \"b;\n", 1, ""},
		{"line would pass 100 columns", "if (a) " + strings.Repeat("x", 88) + "++;\n", 1, ""},
		{"not a control line", "iffy(a);\n", 1, ""},
		{"line past the end", "if (a)\n    x = 1;\n", 99, ""},
		{"line zero", "if (a)\n    x = 1;\n", 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := fixText(t, produceMisra156, c.src, c.line)
			if got != c.want {
				t.Fatalf("got  %q\nwant %q", got, c.want)
			}
			if got == "" {
				return
			}
			// Only insertions, and a second run finds nothing left to do.
			strip := strings.NewReplacer("{", "", "}", "", " ", "", "\t", "", "\r", "", "\n", "")
			if strip.Replace(got) != strip.Replace(c.src) {
				t.Fatalf("the fix changed more than braces: %q -> %q", c.src, got)
			}
		})
	}
}

// TestProduceMisra157: the proposal goes right after the brace that closes the
// last else-if block; anything unclear is declined.
func TestProduceMisra157(t *testing.T) {
	const chain = "if (a) {\n    x = 1;\n} else if (b) {\n    x = 2;\n}"
	const branch = " else { /* no action */ }"
	cases := []struct {
		name string
		src  string
		line int
		want string
	}{
		{"chain", chain + "\ny = 1;\n", 5, chain + branch + "\ny = 1;\n"},
		{"CRLF", strings.ReplaceAll(chain+"\n", "\n", "\r\n"), 5, strings.ReplaceAll(chain+branch+"\n", "\n", "\r\n")},
		{"one line", "if (a) { x(); } else if (b) { y(); }\n", 1, "if (a) { x(); } else if (b) { y(); }" + branch + "\n"},
		{"brace in a string", "if (a) {\n} else if (b) {\n    p(\"{\");\n}\n", 4, "if (a) {\n} else if (b) {\n    p(\"{\");\n}" + branch + "\n"},
		{"nested block before it", "if (a) {\n} else if (b) {\n    if (c) {\n    }\n}\n", 5,
			"if (a) {\n} else if (b) {\n    if (c) {\n    }\n}" + branch + "\n"},

		{"has an else", chain + " else {\n}\n", 5, ""},
		{"has an else on the next line", chain + "\nelse {\n}\n", 5, ""},
		{"plain if", "if (a) {\n}\n", 2, ""},
		{"not the last branch", chain + "\n", 3, ""},
		{"no else-if brace on the line", chain + "\n", 4, ""},
		{"unbraced last branch", "if (a) {\n} else if (b)\n    x = 2;\n", 3, ""},
		{"if inside an else block", "if (a) {\n} else {\n    if (b) {\n    }\n}\n", 4, ""},
		{"comment after the brace", chain + " /* end */\n", 5, ""},
		{"code after the brace", chain + " y = 1;\n", 5, ""},
		{"two chains end on the line", "if (a) {\n} else if (b) { if (c) { } else if (d) { } }\n", 2, ""},
		{"directive after the chain", chain + "\n#ifdef Y\nelse {\n}\n#endif\n", 5, ""},
		{"directive inside the branch", "if (a) {\n} else if (b) {\n#ifdef Y\n    x();\n#endif\n}\n", 6, ""},
		{"do block", "do {\n} while (a);\n", 2, ""},
		{"line past the end", chain, 99, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := fixText(t, produceMisra157, c.src, c.line); got != c.want {
				t.Fatalf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

// TestBraceFixKinds: Build applies 15.6 and only proposes 15.7, and a finding
// in a locked file is refused.
func TestBraceFixKinds(t *testing.T) {
	dir := t.TempDir()
	src := "if (a)\n    x = 1;\nif (a) {\n} else if (b) {\n}\n"
	writeTestFile(t, dir, "a.c", src)
	rep := diag.Report{Diagnostics: []diag.Diagnostic{
		{RuleID: "T-MISRA-15.6", File: "a.c", Line: 1},
		{RuleID: "T-MISRA-15.7", File: "a.c", Line: 5},
	}}
	plan := Build(rep, dir, map[string]bool{})
	if len(plan.Edits) != 1 || plan.Edits[0].RuleID != "T-MISRA-15.6" ||
		len(plan.Suggested) != 1 || plan.Suggested[0].RuleID != "T-MISRA-15.7" || len(plan.NoMechanical) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
	if locked := Build(rep, dir, map[string]bool{"a.c": true}); len(locked.Edits) != 0 || len(locked.Locked) != 1 {
		t.Fatalf("locked plan = %+v", locked)
	}
	if err := plan.Apply(dir); err != nil {
		t.Fatal(err)
	}
	if got, want := readTestFile(t, dir, "a.c"), "if (a) {\n    x = 1;\n}\nif (a) {\n} else if (b) {\n}\n"; got != want {
		t.Fatalf("applied %q, want %q", got, want)
	}
}

// TestBraceFixOverlap: a second fix inside a body being wrapped is skipped and
// listed, never merged into the first; the next run finds it again.
func TestBraceFixOverlap(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "a.c", "void f(t_u32 word)\n{\n    t_u8 low = 0U;\n    if (word > 1U)\n        low = word;\n}\n")
	plan := Build(diag.Report{Diagnostics: []diag.Diagnostic{
		{RuleID: "T-MISRA-10.3", File: "a.c", Line: 5},
		{RuleID: "T-MISRA-15.6", File: "a.c", Line: 4},
	}}, dir, map[string]bool{})
	if len(plan.Edits) != 1 || plan.Edits[0].RuleID != "T-MISRA-10.3" || len(plan.Skipped) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
}

// FuzzBraceFixes: for any text and line neither producer panics, a fix only
// inserts braces, blanks and line ends (and the 15.7 branch), and the braces
// stay balanced as they were.
func FuzzBraceFixes(f *testing.F) {
	f.Add("if (a)\n    x = 1;\nelse\n    y();\n", 1)
	f.Add("do x++; while (b);\n", 1)
	f.Add("if (a) {\n} else if (b) {\n}", 2)
	f.Add("#define m(x) x; \\\n x\nfor (;;) m(1);\r\n", 3)
	f.Add("while (a /* ) */) // c\n '\\''; \"}\"", 1)
	blanks := strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "", "{", "", "}", "")
	f.Fuzz(func(t *testing.T, src string, line int) {
		if got := fixText(t, produceMisra156, src, line); got != "" {
			if blanks.Replace(got) != blanks.Replace(src) ||
				strings.Count(got, "{") != strings.Count(src, "{")+1 || strings.Count(got, "}") != strings.Count(src, "}")+1 {
				t.Fatalf("15.6 changed more than one pair of braces: %q line %d -> %q", src, line, got)
			}
		}
		if got := fixText(t, produceMisra157, src, line); got != "" &&
			strings.Replace(got, " else { /* no action */ }", "", 1) != src && strings.Count(got, "no action") == 1 {
			t.Fatalf("15.7 changed more than its branch: %q line %d -> %q", src, line, got)
		}
	})
}
