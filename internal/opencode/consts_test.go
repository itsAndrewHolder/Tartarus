package opencode

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The report below is the one tartarus-lint --opencode-consts prints for src
// (offsets checked by the test itself).
const foldSrc = `const t_u32 K_WIDE = 0x00FF0000UL;
static const t_u32 K_FILE = 0xD800UL;
static t_u32 pick(t_u32 x)
{
    static const t_u32 K_BLOCK = 0xA5A5A5A5UL;
    return (x & K_WIDE) ^ K_FILE ^ K_BLOCK;
}
`

func span(src, text string, nth int) (int, int) {
	at := -1
	for i := 0; i <= nth; i++ {
		next := strings.Index(src[at+1:], text)
		if next < 0 {
			return -1, -1
		}
		at += next + 1
	}
	return at, at + len(text)
}

func foldReport(t *testing.T) *ConstReport {
	t.Helper()
	def := func(name, typ, lit string, internal bool, decl string) ConstDef {
		b, e := span(foldSrc, decl, 0)
		if b < 0 {
			t.Fatalf("no %q in source", decl)
		}
		id, _ := span(foldSrc, name, 0)
		return ConstDef{Name: name, Type: typ, Literal: lit, Internal: internal, ID: id, Begin: b, End: e}
	}
	use := func(name string, internal bool, nth int) ConstUse {
		b, e := span(foldSrc, name, nth)
		def := -1
		if internal {
			def, _ = span(foldSrc, name, 0)
		}
		return ConstUse{Name: name, Type: "t_u32", Internal: internal, Def: def, Begin: b, End: e}
	}
	return &ConstReport{
		Defs: []ConstDef{
			def("K_WIDE", "t_u32", "0x00FF0000UL", false, "const t_u32 K_WIDE = 0x00FF0000UL;"),
			def("K_FILE", "t_u32", "0xD800UL", true, "static const t_u32 K_FILE = 0xD800UL;"),
			def("K_BLOCK", "t_u32", "0xA5A5A5A5UL", true, "static const t_u32 K_BLOCK = 0xA5A5A5A5UL;"),
		},
		Uses: []ConstUse{use("K_WIDE", false, 1), use("K_FILE", true, 1), use("K_BLOCK", true, 1)},
	}
}

func TestFoldConstants(t *testing.T) {
	t.Run("substitutes_and_blanks", func(t *testing.T) {
		out, err := FoldConstants([]ConstFile{{Key: "0:k.c", Body: []byte(foldSrc), Report: foldReport(t)}})
		if err != nil {
			t.Fatal(err)
		}
		got := string(out["0:k.c"])
		want := "return (x & ((t_u32)0x00FF0000UL)) ^ ((t_u32)0xD800UL) ^ ((t_u32)0xA5A5A5A5UL);"
		if !strings.Contains(got, want) {
			t.Fatalf("uses not substituted:\n%s", got)
		}
		if !strings.Contains(got, "const t_u32 K_WIDE = 0x00FF0000UL;") {
			t.Fatalf("the external definition must stay for other translation units:\n%s", got)
		}
		if strings.Contains(got, "K_FILE") || strings.Contains(got, "K_BLOCK") {
			t.Fatalf("internal definitions with every use folded must be blanked:\n%s", got)
		}
		if bytes.Count(out["0:k.c"], []byte{'\n'}) != strings.Count(foldSrc, "\n") {
			t.Fatal("folding moved line numbers")
		}
	})
	t.Run("address_taken_kept", func(t *testing.T) {
		r := foldReport(t)
		r.Uses[1].Addr = true
		out, err := FoldConstants([]ConstFile{{Key: "0:k.c", Body: []byte(foldSrc), Report: r}})
		if err != nil {
			t.Fatal(err)
		}
		got := string(out["0:k.c"])
		if !strings.Contains(got, "static const t_u32 K_FILE = 0xD800UL;") || !strings.Contains(got, "^ K_FILE ^") {
			t.Fatalf("a constant whose address is taken must keep its storage:\n%s", got)
		}
	})
	t.Run("one_name_in_two_blocks", func(t *testing.T) {
		src := "t_u32 f(void) { static const t_u32 k = 1U; return k; }\nt_u32 g(void) { static const t_u32 k = 2U; return k; }\n" +
			"t_u32 h(void) { static const t_u32 k = sizeof(int); return k; }\n"
		at := func(nth int) int { b, _ := span(src, " k", nth); return b + 1 }
		r := &ConstReport{}
		for i, lit := range []string{"1U", "2U"} {
			b, e := span(src, "static const t_u32 k = "+lit+";", 0)
			r.Defs = append(r.Defs, ConstDef{Name: "k", Type: "t_u32", Literal: lit, Internal: true, ID: at(2 * i), Begin: b, End: e})
		}
		for i := range 3 {
			r.Uses = append(r.Uses, ConstUse{Name: "k", Type: "t_u32", Internal: true, Def: at(2 * i), Begin: at(2*i + 1), End: at(2*i+1) + 1})
		}
		out, err := FoldConstants([]ConstFile{{Key: "0:k.c", Body: []byte(src), Report: r}})
		if err != nil {
			t.Fatal(err)
		}
		got := string(out["0:k.c"])
		for _, want := range []string{"return ((t_u32)1U); }\n", "return ((t_u32)2U); }\n", "k = sizeof(int); return k; }\n"} {
			if !strings.Contains(got, want) {
				t.Errorf("no %q in\n%s", want, got)
			}
		}
	})
	t.Run("external_defined_elsewhere_without_a_value", func(t *testing.T) {
		for name, other := range map[string]*ConstReport{
			"another program's C file": {Defs: []ConstDef{{Name: "K_WIDE", Type: "t_u32"}}},
			"an assembly file":         AsmReport([]byte("    .text\n    .globl other, K_WIDE\n")),
		} {
			out, err := FoldConstants([]ConstFile{{Key: "0:k.c", Body: []byte(foldSrc), Report: foldReport(t)}, {Key: "0:b", Report: other}})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out["0:k.c"]), "(x & K_WIDE) ^ ((t_u32)0xD800UL)") {
				t.Errorf("%s: K_WIDE must stay a name:\n%s", name, out["0:k.c"])
			}
		}
	})
	t.Run("external_under_another_type_name", func(t *testing.T) {
		r := foldReport(t)
		r.Uses[0].Type = "unsigned int"
		out, err := FoldConstants([]ConstFile{{Key: "0:k.c", Body: []byte(foldSrc), Report: r}})
		if err != nil || !strings.Contains(string(out["0:k.c"]), "(x & K_WIDE)") {
			t.Fatalf("the use may not know the definition's type (%v):\n%s", err, out["0:k.c"])
		}
	})
	t.Run("macro_use_keeps_definition", func(t *testing.T) {
		r := foldReport(t)
		r.Uses = append(r.Uses, ConstUse{Name: "K_BLOCK", Type: "t_u32", Internal: true, Def: r.Defs[2].ID, Macro: true})
		out, err := FoldConstants([]ConstFile{{Key: "0:k.c", Body: []byte(foldSrc), Report: r}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out["0:k.c"]), "static const t_u32 K_BLOCK = 0xA5A5A5A5UL;") {
			t.Fatal("a definition with an unfoldable use must stay")
		}
	})
	t.Run("conflicting_external_values", func(t *testing.T) {
		a := foldReport(t)
		b := foldReport(t)
		b.Defs[0].Literal = "0x1UL"
		out, err := FoldConstants([]ConstFile{
			{Key: "0:a.c", Body: []byte(foldSrc), Report: a},
			{Key: "1:b.c", Body: []byte(foldSrc), Report: b},
		})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out["0:a.c"]), "((t_u32)0x00FF0000UL)") {
			t.Fatal("a name defined with two values must not be folded")
		}
	})
	t.Run("bad_range_rejected", func(t *testing.T) {
		r := foldReport(t)
		r.Uses[0].Begin++
		if _, err := FoldConstants([]ConstFile{{Key: "0:k.c", Body: []byte(foldSrc), Report: r}}); err == nil {
			t.Fatal("a use range that does not spell the name must be an error")
		}
	})
	t.Run("prefilter", func(t *testing.T) {
		if !MayContainConstObjects([]byte("static const t_u32 K = 1UL;")) || !MayContainConstObjects([]byte("const t_q15 K = (t_q15)1;")) || MayContainConstObjects([]byte("const char *s;")) {
			t.Fatal("pre-filter mismatch")
		}
	})
}

// TestFoldedText: a constant that is a number under a cast to its own type
// gets no second cast; every other literal keeps the cast.
func TestFoldedText(t *testing.T) {
	for _, tc := range []struct{ typ, literal, want string }{
		{"t_u32", "4095U", "((t_u32)4095U)"},
		{"t_u32", "((t_u32)0xFFFFFFFFUL)", "((t_u32)0xFFFFFFFFUL)"},
		{"t_u8", "((t_u32)255U)", "((t_u8)((t_u32)255U))"},
		{"t_u8", "((t_u8)1U + 1U)", "((t_u8)((t_u8)1U + 1U))"},
	} {
		if got := foldedText(&ConstDef{Type: tc.typ, Literal: tc.literal}); got != tc.want {
			t.Errorf("%s %s: got %s, want %s", tc.typ, tc.literal, got, tc.want)
		}
	}
}

// TestWrapLongLines: a long line breaks at the outermost space near its end,
// never inside a literal; the text without its white space stays the same.
func TestWrapLongLines(t *testing.T) {
	cond := "    if ((l->undo_len > 3U) || ((l->free_head != ((t_u32)0xFFFFFFFFUL)) && (l->free_head >= l->high_water))) {"
	str := "    say(\"" + strings.Repeat("word ", 20) + "\");"
	for _, tc := range []struct{ name, in, want string }{
		{"short", "    x = 1;\n", "    x = 1;\n"},
		{"condition", cond, "    if ((l->undo_len > 3U) || ((l->free_head != ((t_u32)0xFFFFFFFFUL)) &&\n" +
			"        (l->free_head >= l->high_water))) {"},
		{"literal", str, str},
		{"directive", "#error " + strings.Repeat("word ", 20), "#error " + strings.Repeat("word ", 20)},
	} {
		got := string(WrapLongLines([]byte(tc.in)))
		if got != tc.want {
			t.Errorf("%s: got\n%s\nwant\n%s", tc.name, got, tc.want)
		}
	}
	words := strings.Repeat("word ", 20)
	for _, stay := range []string{
		strings.Repeat(" ", 130) + "\n", // nothing but spaces
		"#define A \\\n    " + words + "\\\n    " + words + "\nint x;\n",
		"#define B 1 /* it goes\n on */ " + words + "\n",
		"    c = '\"'; say(\"" + words + "\");\n",
		"    /* it's */ say(\"" + words + "\"); /* don't */\n",
		"    say(\"a\\\"" + words + "\");\n",
		"    say(\"a \\\r\n" + words + words + "\");\r\n",
		strings.Repeat("x", 120) + "\n",
	} {
		got := string(WrapLongLines([]byte(stay)))
		if fixedText(got) != fixedText(stay) || (stay[0] == '#' && got != stay) {
			t.Errorf("a literal or a directive changed:\n%s\nfrom\n%s", got, stay)
		}
	}
	for _, crlf := range []string{cond + "\r\n", "\t" + cond + "\n"} {
		if got := string(WrapLongLines([]byte(crlf))); strings.Count(got, "\n") != 2 {
			t.Errorf("not in two lines: %q", got)
		}
	}
	long := "    y = " + strings.Repeat("(a + b) + ", 40) + "c;"
	got := string(WrapLongLines([]byte(long)))
	if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(long), " ") {
		t.Errorf("the text changed: %s", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if len(line) > maxColumns {
			t.Errorf("%d columns: %s", len(line), line)
		}
	}
}

// fixedText is what may not change: the bytes of literals and directives.
func fixedText(s string) string {
	kind := textKinds([]byte(s))
	var b strings.Builder
	for i := range s {
		if kind[i] == textFixed {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// TestWrapEveryCore wraps every C file of the cores at a limit they exceed, by
// putting 60 columns before each line: no literal and no directive changes, and
// the text without white space stays the same.
func TestWrapEveryCore(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "core", "*", "*.[ch]"))
	if err != nil || len(files) < 100 {
		t.Fatalf("%d files (%v)", len(files), err)
	}
	pad := strings.Repeat(" ", 60)
	broken := 0
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, line := range strings.SplitAfter(string(body), "\n") {
			if line != "" && line != "\n" && line[0] != '#' {
				b.WriteString(pad)
			}
			b.WriteString(line)
		}
		wide := b.String()
		got := string(WrapLongLines([]byte(wide)))
		if fixedText(got) != fixedText(wide) || strings.Join(strings.Fields(got), "") != strings.Join(strings.Fields(wide), "") {
			t.Errorf("%s: the text changed", f)
		}
		broken += strings.Count(got, "\n") - strings.Count(wide, "\n")
	}
	if broken < 1000 {
		t.Errorf("only %d lines were broken", broken)
	}
}

func TestAsmGlobals(t *testing.T) {
	src := "    .text\n    .globl a, b_1 /* c */\n.global d ! limit\n    .data; .globl e; .align 4\n    .weak \"f\"\nglobl: ret\n"
	if got := strings.Join(AsmGlobals([]byte(src)), " "); got != "a b_1 d e f" {
		t.Errorf("got %q", got)
	}
}

func TestIncludesSource(t *testing.T) {
	if !IncludesSource([]byte("int x;\n# include \"mock.c\" /* m */\n")) || IncludesSource([]byte("#include \"a.h\"\n/* b.c */\n")) {
		t.Error("an included .c file is not told from a header")
	}
}
