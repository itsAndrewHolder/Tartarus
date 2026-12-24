package gates

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestPrivateRuntimeNames (CP 9.13i): the check knows every function that the
// runtimes of the bare lanes define and no public header declares.
func TestPrivateRuntimeNames(t *testing.T) {
	root := filepath.Join("..", "..")
	var declared []byte
	headers, _ := filepath.Glob(filepath.Join(root, "include", "*.h"))
	for _, h := range headers {
		raw, err := os.ReadFile(h)
		if err != nil {
			t.Fatal(err)
		}
		declared = append(declared, raw...)
	}
	public := map[string]bool{}
	for _, text := range logicalLines(string(declared)) {
		code, _, _ := splitCLine(text, false)
		for _, name := range bareRuntimeRe.FindAllString(code, -1) {
			if !strings.HasPrefix(strings.TrimSpace(text), "*") {
				public[name] = true
			}
		}
	}
	if !maps.Equal(public, publicRuntimeNames) {
		t.Errorf("the headers in include/ declare %v, the list says %v", public, publicRuntimeNames)
	}
	if hits := privateRuntimeNames("int a;\nvoid t_dos_fin\\\nish(int, int);\n"); len(hits) != 1 || hits[0].Line != 2 {
		t.Errorf("a name over two lines: %+v", hits)
	}
	defined := regexp.MustCompile(`(?m)^(?:\.global[ \t]+|\.globl[ \t]+|[a-z][\w \t]*[ \t*])(\w+)[ \t]*(?:\(|$)`)
	var private []string
	for _, pattern := range []string{"arch/dos/*.c", "arch/leon3/*.c", "arch/leon3/*.S"} {
		files, _ := filepath.Glob(filepath.Join(root, pattern))
		if len(files) == 0 {
			t.Fatalf("no file %s", pattern)
		}
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range defined.FindAllSubmatch(raw, -1) {
				name := string(m[1])
				if name == "main" || regexp.MustCompile(`(?m)^static\b[^;{]*\b`+name+`\b`).Match(raw) || regexp.MustCompile(`\b`+name+`\b`).Match(declared) {
					continue
				}
				private = append(private, name)
				if hits := privateRuntimeNames("extern void " + name + "(void);\n"); len(hits) != 1 {
					t.Errorf("%s defines %s, which no public header declares, and a slice may name it", f, name)
				}
			}
		}
	}
	if !slices.Contains(private, "t_dos_finish") || !slices.Contains(private, "t_leon3_finish") {
		t.Errorf("the search for private names finds only %v", private)
	}
	src := "/* t_dos_finish */\nconst char *s = \"t_dos_finish\";\nvoid f(void) { t_dos_irq_disable(); }\nextern void t_leon3_finish(int);\n"
	if hits := privateRuntimeNames(src); len(hits) != 1 || hits[0].Line != 4 {
		t.Errorf("%+v, want line 4 alone", hits)
	}
	if hits := privateRuntimeNames("t_d\\\nos_finish(0, 1U);\n"); len(hits) != 1 {
		t.Errorf("a name over two lines: %+v", hits)
	}
}

func TestScanSuppressions(t *testing.T) {
	src := "/* @tartarus-file */\n" + // 1
		"int a; /* cppcheck-suppress unreadVariable */\n" + // 2
		"int b; // NOLINT(readability)\n" + // 3
		"  #  pragma GCC diagnostic push\n" + // 4
		"#pragma clang diagnostic ignored \"-Wx\"\n" + // 5
		"#pragma warning(disable: 4996)\n" + // 6
		"const char *s = \"#pragma warning(disable: 1) cppcheck-suppress\";\n" + // 7: data
		"/* multi-line\n" + // 8
		"   NOLINTNEXTLINE */\n" + // 9
		"#pragma pack(1)\n" + // 10: not a suppression
		"char q = '\"'; /* cppcheck-suppress-file x */\n" + // 11
		"__attribute__((no_sanitize(\"address\"))) int f(int *p);\n" + // 12: CP 9.13i, a sanitizer switched off
		"#define RAW __attribute__((__no_sanitize_undefined__))\n" + // 13
		"[[gnu::no_sanitize_thread]] int g(void);\n" + // 14
		"#pragma clang attribute push(__attribute__((annotate(\"x\"))), apply_to = function)\n" + // 15
		"int spare;\n" + // 16
		"__attribute__((disable_sanitizer_instrumentation)) int h(void);\n" + // 17
		"__attribute__((format(printf, 1, 2))) int k(const char *f, ...);\n" + // 18: not a suppression
		"const char *t = \"no_sanitize\"; /* no_sanitize in words */\n" + // 19: data
		"#pra\\\ngma GCC \\\r\ndiagnostic ignored \"-Wx\"\n" + // 20: one line for the compiler
		"%:pragma GCC diagnostic pop\n" + // 23
		"return b[r * cols_NOLINT];\n" + // 24: clang-tidy reads the word in a name
		"const char *u = \"NOLINT\";\n" + // 25: and in a string
		"#pragma GCC system_header\n" + // 26: clang-tidy leaves the file out
		"#pragma clang system_header\n" + // 27
		"__attribute__((no_profile_instrument_function)) int n(void);\n" + // 28: not in the coverage
		"#ifndef __clang_analyzer__\n" + // 29: other code for one tool
		"#if defined(__has_feature) && __has_feature(memory_sanitizer)\n" + // 30
		"#ifdef __SANITIZE_ADDRESS__\n" + // 31
		"#if __has_feature(c_static_assert)\n" + // 32: not a tool
		"#if __has_extension(__memory_sanitizer__)\n" + // 33
		"int f(void) __asm__(\"__msan_default_options\");\n" + // 34: the name stands in a string
		"__lsan_disable();\n" + // 35
		"__asan_poison_memory_region(p, n); __sanitizer_start_switch_fiber(a, b, c);\n" + // 36: these make it see more
		"__asan_poison_memory_region(p, n); __msan_unpoison(p, n);\n" + // 37
		"int input_sanitizer(int x);\n" // 38: a name of the slice
	want := map[int]bool{2: true, 3: true, 4: true, 5: true, 6: true, 9: true, 11: true, 12: true, 13: true, 14: true, 15: true, 17: true, 20: true, 23: true, 24: true, 25: true, 26: true, 27: true, 28: true, 29: true, 30: true, 31: true, 33: true, 34: true, 35: true, 37: true}
	got := map[int]bool{}
	for _, h := range scanSuppressions(src) {
		got[h.Line] = true
	}
	for l := range want {
		if !got[l] {
			t.Errorf("line %d: marker not found", l)
		}
	}
	for l := range got {
		if !want[l] {
			t.Errorf("line %d: false positive", l)
		}
	}
}

// TestForeignLines (CP 9.13i): a #line may name a file of the slice, no other.
func TestForeignLines(t *testing.T) {
	for line, foreign := range map[string]bool{
		"#line 10":                               false,
		"#line 10 \"gram.y\"":                    false,
		"# 10 \"gram.y\" 2 3":                    false,
		"#line 10 \"../gram.y\" /* one up */":    false,
		"  #  line 10 \"/deps/x.h\"":             true,
		"#line 10 \"../../x.h\"":                 true,
		"%:line 10 \"/deps/x.h\"":                true,
		"# 10 \"/opt/tartarus/include/x.h\" 3":   true,
		"#li\\\nne 10 \"/deps/x.h\"":             true,
		"#line 10 \"\\057deps/x.h\"":             true,
		"#line WHERE":                            true,
		"#/**/line 10 \"/deps/x.h\"":             true,
		"/* a\n#line 10 \"/deps/x.h\"\n*/":       false,
		"const char *s = \"#line 1 '/deps/x'\";": false,
	} {
		if hits := foreignLines("gen/parser.c", line+"\nint x;\n"); (len(hits) == 1) != foreign {
			t.Errorf("%q: %+v, want a finding: %v", line, hits, foreign)
		}
	}
}
