package export

import (
	"strings"
	"testing"
)

func TestPruneUnusedStatics(t *testing.T) {
	src := `#include "x.h"

/* === [1/2] Runtime === */

static void t_rt_trap(void);
/* Used only by the unused helper. */
static int helper_leaf(int x)
{
    return x + 1;
}

/* Never referenced. */
static int helper_unused(int x)
{
    return helper_leaf(x) * 2;
}

static const char hex_digits[] = "0123456789abcdef";

static void t_rt_trap(void)
{
    (void)hex_digits[0];
}

/* Recursive but unreferenced. */
static int rec(int n)
{
    return n == 0 ? 0 : rec(n - 1);
}

int api(int x)
{
    t_rt_trap();
    return x;
}
`
	got := pruneUnusedStatics(src, nil)
	for _, gone := range []string{"helper_unused", "helper_leaf", "rec(", "Never referenced", "Used only by"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q survived pruning:\n%s", gone, got)
		}
	}
	for _, kept := range []string{"static void t_rt_trap(void);", "static const char hex_digits[]", "int api(int x)", "/* === [1/2] Runtime === */"} {
		if !strings.Contains(got, kept) {
			t.Errorf("%q was pruned:\n%s", kept, got)
		}
	}
	if pruneUnusedStatics(got, nil) != got {
		t.Error("pruning is not idempotent")
	}
}

func TestPruneStaticDeclarators(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want string
	}{
		{
			name: "live_function_pointer_array",
			src: "static int a(int x, int y) { return x + y; }\n" +
				"static int b(int x, int y) { return x - y; }\n" +
				"static int (*const h[2])(int,int) = {a,b};\n" +
				"int api(void) { return h[0](1, 2); }\n",
		},
		{
			name: "unused_function_pointer_array",
			src: "static int a(int x, int y) { return x + y; }\n" +
				"static int (*const h[1])(int,int) = {a};\n" +
				"int api(void) { return 0; }\n",
			want: "\n\nint api(void) { return 0; }\n",
		},
		{
			name: "unused_knr_definition",
			src: "static int unused(a, b)\nint a;\nint b;\n{ return a + b; }\n" +
				"int api(void) { return 0; }\n",
			want: "\nint api(void) { return 0; }\n",
		},
		{
			name: "macro_trailing_comment",
			src: "#define THING 1 /* retain this comment */\n" +
				"static int unused(void) { return 0; }\n" +
				"int api(void) { return THING; }\n",
			want: "#define THING 1 /* retain this comment */\n\nint api(void) { return THING; }\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.want
			if want == "" {
				want = tc.src
			}
			if got := pruneUnusedStatics(tc.src, nil); got != want {
				t.Fatalf("pruned source = %q, want %q", got, want)
			}
		})
	}
}

// TestDeclarators (CP 9.13f): the names with linkage that one file-scope item
// declares, whatever its form.
// TestSplitAfterAttribute (CP 9.13f): an attribute after f(void) does not make
// the declaration an old-style definition that runs on to the next body.
func TestSplitAfterAttribute(t *testing.T) {
	src := "static void f(void) __attribute__((cold));\ntypedef __typeof__ (nullptr) p_t;\nstatic int n;\nint old(a, b)\nint a;\nint b;\n{\n    return a + b + n;\n}\n"
	var got []string
	for _, it := range splitTopLevel(src) {
		got = append(got, it.name)
	}
	if strings.Join(got, " ") != "f p_t n old" {
		t.Errorf("items %q, want f, p_t, n and old", got)
	}
}

func TestDeclarators(t *testing.T) {
	for _, tc := range []struct {
		src, want string
		fn        bool
	}{
		{"t_u32 f(void);", "f", true},
		{"static t_u32 (n);", "n", false},
		{"static unsigned int ((n))[2], (m) = 1U;", "n m", false},
		{"static struct s *(n);", "n", false},
		{"t_u32 f(t_u32);", "f", true},
		{"static struct s f(t_u32);", "f", true},
		{"unsigned int f(t_u32);", "f", true},
		{"extern t_u32 (f)(t_u32 a);", "f", true},
		{"static t_u32 f(t_u32 a, t_u32 b) { t_u32 c = a, d = b; return c + d; }", "f", true},
		{"static t_u32 a, b[2], *c;", "a b c", false},
		{"static t_u32 a = 0U, b = f(1U, 2U), c;", "a b c", false},
		{"static const t_u8 t[2][3] = { { 1U, 2U }, { 3U } };", "t", false},
		{"struct s { t_u32 x, y; };", "", false},
		{"struct s;", "", false},
		{"struct s { t_u32 x; } o, *p;", "o p", false},
		{"struct s o = { 1U };", "o", false},
		{"struct s f(struct s a);", "f", true},
		{"static const struct { t_u32 a; } t[1] = { { 1U } };", "t", false},
		{"enum e { A, B = 3 };", "", false},
		{"enum e f(void) { return A; }", "f", true},
		{"typedef struct s_s { t_u32 a; } s_t;", "", false},
		{"typedef t_u32 (*fn_t)(void);", "", false},
		{"extern t_u32 (*hook)(void);", "hook", false},
		{"t_u32 (*const table[2])(void) = { f, g };", "table", false},
		{"static t_u32 (f)(void) { return 1U; }", "f", true},
		{"static t_u32 (*pick(void))(void) { return &f; }", "pick", true},
		{"static t_u32 (*(*deep)(t_u32 a))[2];", "deep", false},
		{"extern unsigned long n;", "n", false},
		{"static __attribute__((noinline)) t_u32 f(void) { return 1U; }", "f", true},
		{"t_u32 f(a, b) t_u32 a; t_u32 b; { return a + b; }", "f", true},
		{"#define A(x) x", "", false},
		// CP 9.13h: C11 and C23 types and attributes with parentheses of their own.
		{"typeof(x) y;", "y", false},
		{"static __typeof__ (x) *y, z;", "y z", false},
		{"typeof(x) f(t_u32);", "f", true},
		{"typeof_unqual(x) f(t_u32 a) { return a; }", "f", true},
		{"typedef __typeof__ (nullptr) nullptr_t;", "", false},
		{"_BitInt(24) n = 1;", "n", false},
		{"static _Atomic(t_u32) n;", "n", false},
		{"[[nodiscard]] t_u32 f(t_u32 a);", "f", true},
		{"[[deprecated(\"use g\")]] static t_u32 (n);", "n", false},
		{"alignas(16) static t_u8 b[16];", "b", false},
		{"t_u32 f(void) [[gnu::cold]];", "f", true},
	} {
		items := splitTopLevel(tc.src)
		if len(items) != 1 {
			t.Fatalf("%q: %d items", tc.src, len(items))
		}
		if got := strings.Join(items[0].names, " "); got != tc.want || items[0].fn != tc.fn {
			t.Errorf("%q declares %q (function: %v), want %q (%v)", tc.src, got, items[0].fn, tc.want, tc.fn)
		}
	}
}
