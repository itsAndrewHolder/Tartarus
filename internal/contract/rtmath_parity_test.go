package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CP 5.11: the five runtime math helpers have one definition, in
// core/t_rtmath/t_rtmath.c, each marked @tartarus-inline; tartarus.h carries
// only their prototypes (no static inline copy, no dual-mode switch). The
// zero-call guarantee for C99/C++ consumers moved to the export tests
// (internal/export TestInlineParity/no_extra_calls, TestHppConsumer).
func TestRTMathSingleDefinition(t *testing.T) {
	core, err := os.ReadFile(filepath.Join("..", "..", "core", "t_rtmath", "t_rtmath.c"))
	if err != nil {
		t.Fatal(err)
	}
	hdr, err := os.ReadFile(filepath.Join("..", "..", "include", "tartarus.h"))
	if err != nil {
		t.Fatal(err)
	}
	// Code only: the header comment may say what the export does.
	var code strings.Builder
	for _, line := range strings.Split(string(hdr), "\n") {
		if l := strings.TrimSpace(line); !strings.HasPrefix(l, "/*") && !strings.HasPrefix(l, "*") {
			code.WriteString(line + "\n")
		}
	}
	for _, banned := range []string{"static inline", "__STDC_VERSION__", "TARTARUS_NO_INLINE_RTMATH", "TARTARUS_RTMATH_INLINE"} {
		if strings.Contains(code.String(), banned) {
			t.Errorf("tartarus.h still carries %q", banned)
		}
	}
	for _, sig := range []string{
		"t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)",
		"t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)",
		"t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)",
		"t_u32 t_rotl_u32(t_u32 x, t_u32 n)",
		"t_u32 t_rotr_u32(t_u32 x, t_u32 n)",
		"t_u32 t_popcnt_u32(t_u32 x)",
	} {
		if !strings.Contains(string(hdr), sig+";") {
			t.Errorf("tartarus.h lacks the prototype %s;", sig)
		}
		i := strings.Index(string(core), "\n"+sig+"\n{")
		if i < 0 {
			t.Fatalf("t_rtmath.c lacks the definition %s", sig)
		}
		before := string(core[:i])
		if j := strings.LastIndex(before, "/* @tartarus-inline */"); j < 0 || strings.Contains(before[j:], "}") {
			t.Errorf("%s is not marked @tartarus-inline", sig)
		}
	}
}

// CP 6.2: the eight wire primitives are declared for consumers in
// include/tartarus_wire.h (which tartarus.h includes), repeated only in the
// slice header t_rtmath.h (the public API that scopes the 8.7
// disapplication, as for the five helpers above), and defined once in
// core/t_rtmath/t_rtmath.c, each marked @tartarus-inline and @tartarus-hot.
func TestWireSingleDeclaration(t *testing.T) {
	read := func(parts ...string) string {
		raw, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	core := read("core", "t_rtmath", "t_rtmath.c")
	wire := read("include", "tartarus_wire.h")
	slice := read("core", "t_rtmath", "t_rtmath.h")
	others := map[string]string{"include/tartarus.h": read("include", "tartarus.h")}
	if !strings.Contains(others["include/tartarus.h"], "#include \"tartarus_wire.h\"\n") {
		t.Errorf("tartarus.h does not include tartarus_wire.h")
	}
	for _, sig := range []string{
		"t_u16 t_le16_read(const t_u8 *p)",
		"void t_le16_write(t_u8 *p, t_u16 v)",
		"t_u32 t_le32_read(const t_u8 *p)",
		"void t_le32_write(t_u8 *p, t_u32 v)",
		"t_u16 t_be16_read(const t_u8 *p)",
		"void t_be16_write(t_u8 *p, t_u16 v)",
		"t_u32 t_be32_read(const t_u8 *p)",
		"void t_be32_write(t_u8 *p, t_u32 v)",
	} {
		if n := strings.Count(wire, sig+";"); n != 1 {
			t.Errorf("tartarus_wire.h declares %s %d times, want 1", sig, n)
		}
		if n := strings.Count(slice, sig+";"); n != 1 {
			t.Errorf("t_rtmath.h declares %s %d times, want 1", sig, n)
		}
		for name, src := range others {
			if strings.Contains(src, sig+";") {
				t.Errorf("%s repeats the prototype %s; declare it in tartarus_wire.h and t_rtmath.h only", name, sig)
			}
		}
		if n := strings.Count(core, "\n"+sig+"\n{"); n != 1 {
			t.Fatalf("t_rtmath.c defines %s %d times, want 1", sig, n)
		}
		i := strings.Index(core, "\n"+sig+"\n{")
		if !strings.HasSuffix(core[:i], "\n/* @tartarus-inline */\n/* @tartarus-hot */") {
			t.Errorf("%s is not preceded by the @tartarus-inline and @tartarus-hot markers", sig)
		}
	}
}

// CP 6.3: the five bit primitives are declared once in include/tartarus.h
// and once in the slice header t_rtmath.h, defined once in
// core/t_rtmath/t_rtmath.c and all marked @tartarus-hot. Only t_popcnt_u32
// is also @tartarus-inline: the other four hold a t_assert, and the C99/C++
// export copies inline bodies raw into the consumer header, where the
// slice-private assertion runtime is not declared.
func TestBitSingleDeclaration(t *testing.T) {
	read := func(parts ...string) string {
		raw, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	core := read("core", "t_rtmath", "t_rtmath.c")
	hdr := read("include", "tartarus.h")
	slice := read("core", "t_rtmath", "t_rtmath.h")
	for _, c := range []struct {
		sig    string
		inline bool
	}{
		{"t_u32 t_bits_get_u32(t_u32 x, t_u32 lsb, t_u32 width)", false},
		{"t_u32 t_bits_set_u32(t_u32 x, t_u32 lsb, t_u32 width, t_u32 v)", false},
		{"t_u32 t_clz_u32(t_u32 x)", false},
		{"t_u32 t_ctz_u32(t_u32 x)", false},
		{"t_u32 t_popcnt_u32(t_u32 x)", true},
	} {
		if n := strings.Count(hdr, c.sig+";"); n != 1 {
			t.Errorf("tartarus.h declares %s %d times, want 1", c.sig, n)
		}
		if n := strings.Count(slice, c.sig+";"); n != 1 {
			t.Errorf("t_rtmath.h declares %s %d times, want 1", c.sig, n)
		}
		if n := strings.Count(core, "\n"+c.sig+"\n{"); n != 1 {
			t.Fatalf("t_rtmath.c defines %s %d times, want 1", c.sig, n)
		}
		before := core[:strings.Index(core, "\n"+c.sig+"\n{")]
		want := "\n/* @tartarus-hot */"
		if c.inline {
			want = "\n/* @tartarus-inline */" + want
		}
		if !strings.HasSuffix(before, want) || (!c.inline && strings.HasSuffix(before, "/* @tartarus-inline */\n/* @tartarus-hot */")) {
			t.Errorf("%s: markers before the definition are wrong (want inline=%v, hot)", c.sig, c.inline)
		}
	}
}
