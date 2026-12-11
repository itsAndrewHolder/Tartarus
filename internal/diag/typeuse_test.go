package diag

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// writeTree writes files (relative path -> content) under a new directory.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// typeUseHeader is a public header with one typedef per case; the line of
// each `typedef` keyword is in typeUseLines.
const typeUseHeader = `#ifndef X_H
#define X_H
/* t_comment_only_t is mentioned here and nowhere in code. */
typedef struct {
    const unsigned char *ptr;
    unsigned long len;
} t_used_t;

typedef struct {
    int x;
} t_unused_t;

typedef struct {
    int x;
} t_comment_only_t;

typedef struct {
    int x;
} t_copy_only_t;

typedef int (*t_cb_t)(int code);
typedef unsigned long t_word_t, *t_word_ptr_t;
typedef int t_hidden_only_t;
#endif
`

var typeUseLines = map[string]int{
	"t_used_t": 4, "t_unused_t": 9, "t_comment_only_t": 13, "t_copy_only_t": 17,
	"t_cb_t": 21, "t_word_t": 22, "t_hidden_only_t": 23,
}

// TestPublicTypesUsedInTree (Andrew's ruling of 2026-12-11): a public-header
// type counts as used when any C file in the tree names it in code, and a
// type nothing uses is still unused: a comment, a string, the declaration
// itself, the same declaration in a generated copy of the header and a file
// in a hidden or build directory are not uses.
func TestPublicTypesUsedInTree(t *testing.T) {
	root := writeTree(t, map[string]string{
		"include/x.h": typeUseHeader,
		// A generated per-lane copy declares the same types again.
		"include/lanes/l/x.h": typeUseHeader,
		"core/a/a.c": `#include "x.h"
/* t_comment_only_t in a comment */
static const char *g_s = "t_comment_only_t in a string";
unsigned long a_len(t_used_t v, t_cb_t cb)
{
    t_word_t w = 0;
    (void)cb; (void)g_s;
    return v.len + w;
}
`,
		".tartarus/copy/h.c": "t_hidden_only_t g_h; t_unused_t g_u;\n",
		"build/gen.c":        "t_hidden_only_t g_b;\n",
		"docs/notes.md":      "t_unused_t is described here\n",
	})
	var sites []TypeSite
	for _, line := range typeUseLines {
		sites = append(sites, TypeSite{"include/x.h", line})
	}
	// A site that is not inside a typedef, and the body line of one that is.
	sites = append(sites, TypeSite{"include/x.h", 3}, TypeSite{"include/x.h", 6})
	got, err := PublicTypesUsedInTree(root, sites)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"t_used_t": true, "t_cb_t": true,
		"t_unused_t": false, "t_comment_only_t": false, "t_copy_only_t": false, "t_hidden_only_t": false,
		// Two names in one declaration, one of them unused: not silenced.
		"t_word_t": false,
	}
	for name, used := range want {
		if got[TypeSite{"include/x.h", typeUseLines[name]}] != used {
			t.Errorf("%s (line %d): used = %v, want %v", name, typeUseLines[name], !used, used)
		}
	}
	if got[TypeSite{"include/x.h", 3}] {
		t.Error("a line outside every typedef must not count as a used type")
	}
	if !got[TypeSite{"include/x.h", 6}] {
		t.Error("a line inside t_used_t's declaration names that declaration")
	}

	// A missing header is an error, never a silent "used".
	if _, err := PublicTypesUsedInTree(root, []TypeSite{{"include/none.h", 1}}); err == nil {
		t.Error("a site in a file that does not exist must be an error")
	}
}

func TestTypedefNames(t *testing.T) {
	cases := []struct {
		src  string
		want []string
	}{
		{"typedef unsigned long t_u64;", []string{"t_u64"}},
		{"typedef struct tag { int a; struct { int b; } in; } t_s;", []string{"t_s"}},
		{"typedef enum { A, B } t_e;", []string{"t_e"}},
		{"typedef int t_arr[4];", []string{"t_arr"}},
		{"typedef int (*t_fn)(int, char);", []string{"t_fn"}},
		{"typedef int t_fn2(int, char);", []string{"t_fn2"}},
		{"typedef struct s t_a, *t_b;", []string{"t_a", "t_b"}},
		{"typedef int t_x __attribute__((aligned(4)));", nil},
		{"typedef struct { int a; }", nil}, // unterminated
	}
	for _, c := range cases {
		ds := typedefDecls(cTokens(c.src))
		var got []string
		if len(ds) > 0 {
			got = ds[0].names
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: names %v, want %v", c.src, got, c.want)
		}
	}
	// Lines survive comments, literals and continued strings.
	toks := cTokens("/* a\n b */ x // c\n\"s\\\nt\" y\n'\\'' z\n")
	var lines []int
	for _, tk := range toks {
		lines = append(lines, tk.line)
	}
	if want := []int{2, 4, 5}; !reflect.DeepEqual(lines, want) {
		t.Errorf("token lines %v, want %v (%v)", lines, want, toks)
	}
}
