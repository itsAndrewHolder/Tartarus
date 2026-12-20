package fix

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// words returns n bytes of seven-letter words ("abcdefg abcdefg ..."), the
// last one cut short, never ending in a blank.
func words(n int) string {
	s := strings.Repeat("abcdefg ", n/8+1)[:n]
	if strings.HasSuffix(s, " ") {
		s = s[:n-1] + "x"
	}
	return s
}

// TestProduceLineLen: the comment shapes that are wrapped, and every line the
// producer must decline ("" in want).
func TestProduceLineLen(t *testing.T) {
	w88, w96 := words(88), words(96)
	long := w96 + " tail end"
	cases := []struct {
		name string
		src  string
		line int
		want string
	}{
		// Wrapped.
		{"whole comment", "/* " + long + " */\nint x;\n", 1, "/* " + w96 + "\n * tail end */\nint x;\n"},
		{"indented", "    /* " + w88 + " tail end */\n", 1, "    /* " + w88 + "\n     * tail end */\n"},
		{"first line, starred", "/* " + long + "\n * more */\n", 1, "/* " + w96 + "\n * tail end\n * more */\n"},
		{"first line, plain", "/* " + long + "\n   more */\n", 1, "/* " + w96 + "\n   tail end\n   more */\n"},
		{"first line, blank line next", "/* " + long + "\n\n   more */\n", 1, "/* " + w96 + "\n   tail end\n\n   more */\n"},
		{"first line, closer next", "/* " + long + "\n */\n", 1, "/* " + w96 + "\n * tail end\n */\n"},
		{"middle line, starred", "/* a\n * " + long + "\n */\n", 2, "/* a\n * " + w96 + "\n * tail end\n */\n"},
		{"middle line, plain", "/* a\n   " + long + "\n   b */\n", 2, "/* a\n   " + w96 + "\n   tail end\n   b */\n"},
		{"middle line at column one", "/*\n" + long + "\n*/\n", 2, "/*\n" + w96 + "\ntail end\n*/\n"},
		{"last line", "/* a\n * " + long + " */\n", 2, "/* a\n * " + w96 + "\n * tail end */\n"},
		{"closer alone on the new line", "/* a\n * " + w96 + " */\n", 2, "/* a\n * " + w96 + "\n */\n"},
		{"list item", "/* a\n * - " + words(94) + " tail\n */\n", 2, "/* a\n * - " + words(94) + "\n *   tail\n */\n"},
		{"doc opener", "/** " + words(95) + " tail */\n", 1, "/** " + words(95) + "\n * tail */\n"},
		{"two breaks", "/* " + w96 + " " + w96 + " tail */\n", 1, "/* " + w96 + "\n * " + w96 + "\n * tail */\n"},
		{"tabs", "\t/* " + long + " */\n", 1, "\t/* " + w96[:87] + "\n\t * " + w96[88:] + " tail end */\n"},
		{"CRLF", "/* " + long + " */\r\nint x;\r\n", 1, "/* " + w96 + "\r\n * tail end */\r\nint x;\r\n"},
		{"no final newline", "/* " + long + " */", 1, "/* " + w96 + "\n * tail end */"},
		{"trailing blanks go", "/* a\n * " + long + "  \n */\n", 2, "/* a\n * " + w96 + "\n * tail end\n */\n"},
		{"two blanks after a sentence", "/* " + words(90) + ".  Then more text */\n", 1, "/* " + words(90) + ".\n * Then more text */\n"},
		{"quotes and code in the comment", "/* " + words(85) + " \"a b\" /* if (x) { y; } */\n", 1, "/* " + words(85) + " \"a b\" /*\n * if (x) { y; } */\n"},
		{"not after a backslash", "/* " + w88 + " abcd\\ tail */\n", 1, "/* " + w88 + "\n * abcd\\ tail */\n"},
		{"after code on an earlier line", "int x; /* a\n        * " + w88 + " tail */\n", 2, "int x; /* a\n        * " + w88 + "\n        * tail */\n"},
		{"SAFETY right above its cast", "/* SAFETY: " + w88 + " tail */\np = (t_u8 *)q;\nx = 1;\n", 1,
			"/* SAFETY: " + w88 + "\n * tail */\np = (t_u8 *)q;\nx = 1;\n"},

		// Declined.
		{"code", "int f(int " + strings.ReplaceAll(w96, " ", ", int ") + ");\n", 1, ""},
		{"string", "const char *s = \"" + long + "\";\n", 1, ""},
		{"comment marks in a string", "const char *s =\n\"/* " + long + " */\";\n", 2, ""},
		{"comment after code", "int x; /* " + long + " */\n", 1, ""},
		{"code after the comment", "/* " + long + " */ int x;\n", 1, ""},
		{"code after the last line", "/* a\n * " + long + " */ int x;\n", 2, ""},
		{"two comments", "/* " + w88 + " */ /* tail end */\n", 1, ""},
		{"line comment", "// " + long + "\n", 1, ""},
		{"directive", "#define X \\\n  " + long + "\n", 2, ""},
		{"comment after a directive", "#endif /* " + long + " */\n", 1, ""},
		{"directive's comment runs on", "#define X /* a\n * " + long + " */ 1\n", 2, ""},
		{"directive after the comment", "/* " + long + " */ #define X 1\n", 1, ""},
		{"no blank", "/* " + strings.Repeat("x", 104) + " */\n", 1, ""},
		{"no blank in the rest", "/* a " + strings.Repeat("x", 104) + " */\n", 1, ""},
		{"blank only before the text", "/* a\n *  " + strings.Repeat("x", 104) + "\n */\n", 2, ""},
		{"blank at column 101 only", "/* a\n" + strings.Repeat("x", 100) + " b */\n", 2, ""},
		{"stamp", "/* @tartarus-file schema=2 " + long + " */\n", 1, ""},
		{"tool comment, later line", "/* @tartarus-resource a\n * " + long + " */\n", 2, ""},
		{"suppression", "/* cppcheck-suppress x " + long + " */\n", 1, ""},
		{"table", "/* a\n * | " + long + " |\n */\n", 2, ""},
		{"aligned columns", "/* a\n * x    " + long + "\n */\n", 2, ""},
		{"tab inside", "/* a\n * x\t" + long + "\n */\n", 2, ""},
		{"ruler", "/* ---- " + long + " */\n", 1, ""},
		{"star without a blank", "/* a\n **" + long + "\n */\n", 2, ""},
		{"SAFETY two lines above its cast", "/* SAFETY: " + long + "\n * more */\np = (t_u8 *)q;\n", 1, ""},
		{"line under a SAFETY", "/* SAFETY: a\n * " + long + " */\np = q + 1;\n", 2, ""},
		{"SAFETY of two breaks", "/* SAFETY: " + w88 + " " + w96 + " tail */\np = (t_u8 *)q;\n", 1, ""},
		{"trigraph in the file", "/* " + long + " */\nint x = '??/n';\n", 1, ""},
		{"unterminated", "/* " + long + "\n", 1, ""},
		{"100 columns", "/* a\n" + words(100) + "\n*/\n", 2, ""},
		{"trailing blanks only", "/* a\n" + words(90) + strings.Repeat(" ", 20) + "\n*/\n", 2, ""},
		{"line past the end", "/* " + long + " */\n", 99, ""},
		{"line zero", "/* " + long + " */\n", 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := fixText(t, produceLineLen, c.src, c.line)
			if got != c.want {
				t.Fatalf("got  %q\nwant %q", got, c.want)
			}
			if got != "" {
				checkWrap(t, c.src, got, c.line)
			}
		})
	}
}

// checkWrap proves a wrap harmless: the same code tokens, the same comments but
// for blanks and stars, every other line as it was, and no new line over the
// limit.
func checkWrap(t *testing.T, src, got string, line int) {
	t.Helper()
	was, ok1 := lexBraces([]byte(src))
	now, ok2 := lexBraces([]byte(got))
	if !ok1 || !ok2 || len(was.toks) != len(now.toks) || len(was.comments) != len(now.comments) {
		t.Fatalf("tokens or comments changed: %q -> %q", src, got)
	}
	for i := range was.toks {
		if was.toks[i].text != now.toks[i].text {
			t.Fatalf("token %q became %q", was.toks[i].text, now.toks[i].text)
		}
	}
	strip := strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "", "*", "")
	for i := range was.comments {
		if strip.Replace(was.comments[i].text) != strip.Replace(now.comments[i].text) {
			t.Fatalf("comment words changed: %q -> %q", was.comments[i].text, now.comments[i].text)
		}
	}
	old, all := strings.Split(src, "\n"), strings.Split(got, "\n")
	added := len(all) - len(old)
	if added < 1 {
		t.Fatalf("no line added: %q -> %q", src, got)
	}
	for i := range old {
		switch {
		case i < line-1 && all[i] != old[i], i > line-1 && all[i+added] != old[i]:
			t.Fatalf("line %d changed: %q -> %q", i+1, src, got)
		}
	}
	for i := line - 1; i < line+added; i++ {
		if n := len(strings.TrimSuffix(all[i], "\r")); n > maxFixedLine {
			t.Fatalf("line %d still has %d columns: %q", i+1, n, got)
		}
	}
}

// TestLineLenTwoLines: two long lines of one comment, reported as one grouped
// finding, are both wrapped in one run; a code line beside them is listed.
func TestLineLenTwoLines(t *testing.T) {
	dir := t.TempDir()
	long := words(96) + " tail"
	code := "int f(int " + strings.ReplaceAll(words(96), " ", ", int ") + ");\n"
	writeTestFile(t, dir, "a.c", "/* "+long+"\n * "+long+" */\n"+code)
	rep := diag.Report{Diagnostics: []diag.Diagnostic{{RuleID: "T-L1-LINE-LEN", File: "a.c", Line: 1,
		Related: []diag.Location{{File: "a.c", Line: 2}, {File: "a.c", Line: 3}}}}}
	plan := Build(rep, dir, map[string]bool{})
	if len(plan.Edits) != 2 || len(plan.Skipped) != 0 || len(plan.NoMechanical) != 1 || plan.NoMechanical[0].Line != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	if locked := Build(rep, dir, map[string]bool{"a.c": true}); len(locked.Edits) != 0 || len(locked.Locked) != 2 {
		t.Fatalf("locked plan = %+v", locked)
	}
	if err := plan.Apply(dir); err != nil {
		t.Fatal(err)
	}
	half := words(96) + "\n * tail"
	if got, want := readTestFile(t, dir, "a.c"), "/* "+half+"\n * "+half+" */\n"+code; got != want {
		t.Fatalf("applied %q, want %q", got, want)
	}
}

// FuzzLineLen: for any text and line the producer does not panic, and a fix
// passes checkWrap.
func FuzzLineLen(f *testing.F) {
	long := words(96) + " tail"
	f.Add("/* "+long+" */\nint x;\n", 1)
	f.Add("x; /* a\n\t * - "+long+" "+long+" */ y;\r\n", 2)
	f.Add("/*! "+long+"\\ * / *\n\n  b */\n#if 1 /* c */\n", 1)
	f.Add("/*\n*  */ \"/*\" "+long+"\n/* "+long+".  a */", 2)
	f.Fuzz(func(t *testing.T, src string, line int) {
		if got := fixText(t, produceLineLen, src, line); got != "" {
			checkWrap(t, src, got, line)
		}
	})
}
