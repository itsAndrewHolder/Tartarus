package hotproof

import (
	"slices"
	"testing"
)

func TestCallGraphFailsClosed(t *testing.T) {
	src := `#include "x.h"
static t_u32 g(t_u32 x) { t_hot_assert(x < 5U); return x; }
static t_u32 (*const tbl[1])(t_u32) = { g };
static t_u32 h(t_u32 x) { return x; }
t_u32 f(const t_u8 *p) { return tbl[0](p[0]) + h(1U); }
t_u32 k(t_u32 x) { t_u32 (*op)(t_u32) = h; return op(x); }
`
	graph := CallGraph([]string{src})
	if got := Reaching(graph, []string{"f"}, "g"); !slices.Equal(got, []string{"f"}) {
		t.Fatalf("f reaches g through a file-scope table; got %v (graph %v)", got, graph)
	}
	if got := Reaching(graph, []string{"k"}, "h"); !slices.Equal(got, []string{"k"}) {
		t.Fatalf("k takes h's address; got %v", got)
	}
}

func TestMutableFileState(t *testing.T) {
	for src, want := range map[string]bool{
		"static t_u32 count;\nt_u32 f(void) { return count; }":                           true,
		"static void (*cb)(void);":                                                       true,
		"static const t_u8 tbl[2] = { 1, 2 };\nt_u32 f(t_u32 x);":                        false,
		"typedef struct s { int a; } s_t;\nstruct q { int b; };":                         false,
		"static const char *names[1] = { \"a\" };":                                       true,
		"static const char *const names[1] = { \"a\" };\nt_u32 f(t_u32 x) { return x; }": false,
	} {
		if got := MutableFileState([]string{src}) != ""; got != want {
			t.Errorf("MutableFileState(%q) = %v, want %v", src, got, want)
		}
	}
}
