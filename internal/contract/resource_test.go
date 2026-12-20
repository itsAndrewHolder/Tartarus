package contract

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// CP 8.21a: @tartarus-resource declarations, one line or wrapped.
func TestParseResourcePairs(t *testing.T) {
	wrapped := "/*\n * The pair.\n * @tartarus-resource acquire=a_open,\n *     a_temp release=a_close\n *     count=a_count\n */\nint a_open(void);\n"
	got, err := ParseResourcePairs(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	want := []ResourcePair{{Acquire: []string{"a_open", "a_temp"}, Release: []string{"a_close"}, Count: "a_count", Line: 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("wrapped: got %+v, want %+v", got, want)
	}
	two := "/* @tartarus-resource acquire=x release=y */\n/* @tartarus-resource acquire=p release=q */\n"
	if got, err := ParseResourcePairs(two); err != nil || len(got) != 2 || got[1].Line != 2 || got[1].Acquire[0] != "p" {
		t.Fatalf("two: got %+v, %v", got, err)
	}
	if got, err := ParseResourcePairs("int f(void);\n"); err != nil || got != nil {
		t.Fatalf("none: got %+v, %v", got, err)
	}
	for name, c := range map[string]struct{ text, err string }{
		"no_release":       {"/* @tartarus-resource acquire=a */", "needs acquire= and release="},
		"unknown":          {"/* @tartarus-resource acquire=a release=b owner=c */", `unknown field "owner"`},
		"twice":            {"/* @tartarus-resource acquire=a release=b acquire=c */", "acquire given twice"},
		"bad_name":         {"/* @tartarus-resource acquire=a-b release=c */", "is not a C identifier"},
		"empty_name":       {"/* @tartarus-resource acquire=a,,b release=c */", "is not a C identifier"},
		"trailing":         {"/* @tartarus-resource release=c acquire=a, */", "is not a C identifier"},
		"comma_then_field": {"/* @tartarus-resource acquire=a,\n * release=c */", `acquire: "" is not a C identifier`},
		"no_value":         {"/* @tartarus-resource acquire release=c */", "expected key=value"},
		"count_two":        {"/* @tartarus-resource acquire=a release=b count=c,d */", "count names one function"},
		"line_comment":     {"// @tartarus-resource acquire=a release=b\n", "outside a block comment"},
		"closed":           {"/* x */ @tartarus-resource acquire=a release=b\n", "outside a block comment"},
		"unterminated":     {"/* @tartarus-resource acquire=a release=b\n", "unterminated comment"},
	} {
		if _, err := ParseResourcePairs(c.text); err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: error = %v, want it to contain %q", name, err, c.err)
		}
	}
}

// The real t_os header declares its pair, and a slice's own header and its
// dependencies' headers are read in order without duplicates.
func TestResourceFunctions(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "core", "t_os", "t_os.h"))
	if err != nil {
		t.Fatal(err)
	}
	pairs, err := ParseResourcePairs(string(raw))
	if err != nil || len(pairs) != 1 {
		t.Fatalf("t_os.h: %+v, %v", pairs, err)
	}
	wantAcq := []string{"t_os_open", "t_os_temp_open", "t_os_pipe", "t_os_sock_open", "t_os_sock_accept"}
	if !reflect.DeepEqual(pairs[0].Acquire, wantAcq) || !reflect.DeepEqual(pairs[0].Release, []string{"t_os_close"}) ||
		!reflect.DeepEqual(pairs[0].ReleaseAll, []string{"t_os_fini", "t_os_halt"}) || pairs[0].Count != "t_os_open_count" {
		t.Fatalf("t_os.h pair: %+v", pairs[0])
	}

	dir := t.TempDir()
	dep := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "own.h"), []byte("/* @tartarus-resource acquire=o_open release=o_close */\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dep, "dep.h"), []byte("/* @tartarus-resource acquire=d_open,o_open release=d_close release_all=d_fini */\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Manifest{Header: "own.h", ResolvedDeps: []ResolvedDep{{Dir: dep, Manifest: &Manifest{Header: "dep.h"}}}}
	fns, err := m.ResourceFunctions(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := ResourceFunctions{Acquire: []string{"o_open", "d_open"}, Release: []string{"o_close", "d_close"}, ReleaseAll: []string{"d_fini"}}
	if !reflect.DeepEqual(fns, want) {
		t.Fatalf("got %+v, want %+v", fns, want)
	}
	// A name may sit in two lists (a releaser that also releases all).
	if err := os.WriteFile(filepath.Join(dep, "dep.h"), []byte("/* @tartarus-resource acquire=d_open release=d_close,d_fini release_all=d_fini */\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fns, err = m.ResourceFunctions(dir); err != nil || !reflect.DeepEqual(fns.ReleaseAll, []string{"d_fini"}) ||
		!reflect.DeepEqual(fns.Release, []string{"o_close", "d_close", "d_fini"}) {
		t.Fatalf("a name in two lists: %+v, %v", fns, err)
	}
	if err := os.WriteFile(filepath.Join(dep, "dep.h"), []byte("/* @tartarus-resource acquire=d_open */\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ResourceFunctions(dir); err == nil || !strings.Contains(err.Error(), "dep.h") {
		t.Fatalf("a malformed dependency header must be an error naming it: %v", err)
	}
}
