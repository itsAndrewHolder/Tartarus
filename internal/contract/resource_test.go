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
	all := "/* @tartarus-resource acquire=a,b release=c release_all=d ok=OK_1,OK_2 key=k\n * optional=b after=is_live count=n */"
	if got, err := ParseResourcePairs(all); err != nil || len(got) != 1 || got[0].Count != "n" ||
		got[0].String() != "acquire=a,b;release=c;release_all=d;ok=OK_1,OK_2;optional=b;after=is_live;key=k" {
		t.Fatalf("every field: got %+v, %v", got, err)
	}
	for tie, want := range map[string]string{"lock": "acquire=a;release=b;lock=x", "object": "acquire=a;release=b;object=x", "key=k object": "acquire=a;release=b;key=k;object=x"} {
		if got, err := ParseResourcePairs("/* @tartarus-resource acquire=a release=b " + tie + "=x */"); err != nil || got[0].String() != want {
			t.Fatalf("%s: got %+v, %v", tie, got, err)
		}
	}
	if got, err := ParseResourcePairs("/* @tartarus-resource keeps=a_push:in,a_set:in */"); err != nil || got[0].String() != "keeps=a_push:in,a_set:in" {
		t.Fatalf("keeps alone: got %+v, %v", got, err)
	}
	if got, err := ParseResourcePairs("/* @tartarus-resource acquire=a release=b lock=x ok=0,OK_ONE */"); err != nil || got[0].String() != "acquire=a;release=b;ok=#0,OK_ONE;lock=x" {
		t.Fatalf("a number: got %+v, %v", got, err)
	}
	for name, c := range map[string]struct{ text, err string }{
		"ok_octal":         {"/* @tartarus-resource acquire=a release=b ok=00 */", "is not a C identifier"},
		"ok_negative":      {"/* @tartarus-resource acquire=a release=b ok=-1 */", "is not a C identifier"},
		"ok_mark":          {"/* @tartarus-resource acquire=a release=b ok=#0 */", "is not a C identifier"},
		"number_elsewhere": {"/* @tartarus-resource acquire=0 release=b */", "is not a C identifier"},
		"no_release":       {"/* @tartarus-resource acquire=a */", "needs acquire= and release="},
		"unknown":          {"/* @tartarus-resource acquire=a release=b owner=c */", `unknown field "owner"`},
		"twice":            {"/* @tartarus-resource acquire=a release=b acquire=c */", "acquire given twice"},
		"bad_name":         {"/* @tartarus-resource acquire=a-b release=c */", "is not a C identifier"},
		"empty_name":       {"/* @tartarus-resource acquire=a,,b release=c */", "is not a C identifier"},
		"trailing":         {"/* @tartarus-resource release=c acquire=a, */", "is not a C identifier"},
		"comma_then_field": {"/* @tartarus-resource acquire=a,\n * release=c */", `acquire: "" is not a C identifier`},
		"no_value":         {"/* @tartarus-resource acquire release=c */", "expected key=value"},
		"count_two":        {"/* @tartarus-resource acquire=a release=b count=c,d */", "count takes one name"},
		"keeps_and_ok":     {"/* @tartarus-resource keeps=a:p ok=b */", "needs acquire= and release="},
		"keeps_no_param":   {"/* @tartarus-resource keeps=a */", "not <function>:<parameter>"},
		"keeps_two_params": {"/* @tartarus-resource keeps=a:b:c */", "not <function>:<parameter>"},
		"colon_elsewhere":  {"/* @tartarus-resource acquire=a:b release=c */", "not a C identifier"},
		"key_two":          {"/* @tartarus-resource acquire=a release=b key=c,d */", "key takes one name"},
		"two_ties":         {"/* @tartarus-resource acquire=a release=b key=c lock=d */", "lock stands alone"},
		"optional_other":   {"/* @tartarus-resource acquire=a release=b optional=c */", "optional: c is not in acquire="},
		"line_comment":     {"// @tartarus-resource acquire=a release=b\n", "outside a block comment"},
		"closed":           {"/* x */ @tartarus-resource acquire=a release=b\n", "outside a block comment"},
		"unterminated":     {"/* @tartarus-resource acquire=a release=b\n", "unterminated comment"},
	} {
		if _, err := ParseResourcePairs(c.text); err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: error = %v, want it to contain %q", name, err, c.err)
		}
	}
}

// The real t_os header declares its files, and the headers are read in order,
// each pair once.
func TestReadResourcePairs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "core", "t_os", "t_os.h"))
	if err != nil {
		t.Fatal(err)
	}
	pairs, err := ParseResourcePairs(string(raw))
	if err != nil || len(pairs) == 0 {
		t.Fatalf("t_os.h: %+v, %v", pairs, err)
	}
	wantAcq := []string{"t_os_open", "t_os_temp_open", "t_os_pipe", "t_os_sock_open", "t_os_sock_accept"}
	if !reflect.DeepEqual(pairs[0].Acquire, wantAcq) || !reflect.DeepEqual(pairs[0].Release, []string{"t_os_close"}) ||
		!reflect.DeepEqual(pairs[0].ReleaseAll, []string{"t_os_fini", "t_os_halt"}) || pairs[0].Count != "t_os_open_count" {
		t.Fatalf("t_os.h pair: %+v", pairs[0])
	}

	dir := t.TempDir()
	own, dep := filepath.Join(dir, "own.h"), filepath.Join(dir, "dep", "dep.h")
	if err := os.Mkdir(filepath.Dir(dep), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() (string, error) {
		got, err := ReadResourcePairs(dir, []string{own, filepath.Join(dir, "none.h"), dep})
		var out []string
		for _, p := range got {
			out = append(out, p.String())
		}
		return strings.Join(out, " "), err
	}
	write(own, "/* @tartarus-resource acquire=o_open release=o_close */\n")
	write(dep, "/* @tartarus-resource acquire=o_open release=o_close */\n/* @tartarus-resource acquire=d_open release=d_close lock=d */\n")
	if got, err := read(); err != nil || got != "acquire=o_open;release=o_close acquire=d_open;release=d_close;lock=d" {
		t.Fatalf("got %s, %v", got, err)
	}
	write(dep, "/* @tartarus-resource acquire=d_open */\n")
	if _, err := read(); err == nil || !strings.Contains(err.Error(), "dep/dep.h: line 1") {
		t.Fatalf("a malformed declaration must be an error naming its header: %v", err)
	}
}

// A field that makes the check milder speaks about functions of its own header
// only; a mention in a comment is no declaration (CP 9.16).
func TestReadResourcePairsOwnWords(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "own.h")
	const pair = "/* @tartarus-resource acquire=o_open,o_peek release=o_close"
	const own = "int o_open(int n);\nint o_peek(int n);\nvoid o_close(int f);\nvoid o_end(void);\nvoid o_store(int f);\n"
	for name, c := range map[string]struct{ text, err string }{
		"own functions":           {pair + " release_all=o_end optional=o_peek after=o_store keeps=o_store:f */\n" + own, ""},
		"foreign release_all":     {pair + " release_all=t_os_fini */\n" + own, "release_all: this file does not declare t_os_fini"},
		"foreign optional":        {"/* @tartarus-resource acquire=o_open,x_peek release=o_close optional=x_peek */\n" + own, "optional: this file does not declare x_peek"},
		"foreign after":           {pair + " after=x_use */\n" + own, "after: this file does not declare x_use"},
		"foreign keeps":           {"/* @tartarus-resource keeps=x_store:f */\n" + own, "keeps: this file does not declare x_store"},
		"named in a comment":      {pair + " after=x_use */\n/* x_use(f) */\n// x_use(f)\n" + own, "after: this file does not declare x_use"},
		"end of another name":     {pair + " after=store */\n" + own, "after: this file does not declare store"},
		"foreign acquirer is all": {"/* @tartarus-resource acquire=x_open release=x_close */\n" + own, ""},
	} {
		if err := os.WriteFile(path, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := ReadResourcePairs(dir, []string{path})
		if (err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: error = %v, want %q", name, err, c.err)
		}
	}
}
