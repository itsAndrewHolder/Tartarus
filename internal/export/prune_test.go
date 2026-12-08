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
	got := pruneUnusedStatics(src)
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
	if pruneUnusedStatics(got) != got {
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
			if got := pruneUnusedStatics(tc.src); got != want {
				t.Fatalf("pruned source = %q, want %q", got, want)
			}
		})
	}
}
