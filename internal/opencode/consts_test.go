package opencode

import (
	"bytes"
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
		return ConstDef{Name: name, Type: typ, Literal: lit, Internal: internal, Begin: b, End: e}
	}
	use := func(name string, internal bool, nth int) ConstUse {
		b, e := span(foldSrc, name, nth)
		return ConstUse{Name: name, Internal: internal, Begin: b, End: e}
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
		r.AddrTaken = []string{"K_FILE"}
		out, err := FoldConstants([]ConstFile{{Key: "0:k.c", Body: []byte(foldSrc), Report: r}})
		if err != nil {
			t.Fatal(err)
		}
		got := string(out["0:k.c"])
		if !strings.Contains(got, "static const t_u32 K_FILE = 0xD800UL;") || !strings.Contains(got, "^ K_FILE ^") {
			t.Fatalf("an address-taken constant must keep its storage and uses:\n%s", got)
		}
	})
	t.Run("macro_use_keeps_definition", func(t *testing.T) {
		r := foldReport(t)
		r.Uses = append(r.Uses, ConstUse{Name: "K_BLOCK", Internal: true, Macro: true})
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
		if !MayContainConstObjects([]byte("static const t_u32 K = 1UL;")) || MayContainConstObjects([]byte("const char *s;")) {
			t.Fatal("pre-filter mismatch")
		}
	})
}
