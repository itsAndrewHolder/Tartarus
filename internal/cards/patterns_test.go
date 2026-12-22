// Package cards holds the standing proofs of finished cards' criteria about the
// whole repo ("X appears nowhere"). Until CP 9.13c only each card's own Verify
// block looked, and that never runs again once the card is closed.
package cards

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const root = "../.."

// files returns the repo files that match any of the patterns. "dir/**.c"
// matches every .c file below dir; any other pattern is a glob.
func files(t *testing.T, min int, patterns ...string) []string {
	t.Helper()
	var out []string
	for _, p := range patterns {
		dir, suffix, deep := strings.Cut(p, "/**")
		if !deep {
			hits, err := filepath.Glob(filepath.Join(root, p))
			if err != nil {
				t.Fatal(err)
			}
			for _, h := range hits {
				rel, _ := filepath.Rel(root, h)
				out = append(out, filepath.ToSlash(rel))
			}
			continue
		}
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && strings.HasPrefix(d.Name(), ".") && d.Name() != ".github" {
				return fs.SkipDir
			}
			if !d.IsDir() && strings.HasSuffix(path, suffix) {
				rel, _ := filepath.Rel(root, path)
				out = append(out, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) < min {
		t.Fatalf("%v match %d files, want at least %d", patterns, len(out), min)
	}
	return out
}

func read(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

type absent struct {
	card    string
	pattern string
	in      []string
	min     int
	// except names the files the criterion itself allows.
	except []string
	// notTests leaves _test.go files out: they build no slice.
	notTests bool
	// example is a line the pattern must catch: the failing example.
	example string
}

// owned is Tartarus's own Tier 0 C.
var owned = []string{"include/**.c", "include/**.h", "arch/**.c", "arch/**.h", "core/**.c", "core/**.h"}

var nowhere = []absent{
	{card: "0.3", pattern: `docker (build|pull|run)|make image|ghcr\.io|TARTARUS_IMAGE`, in: []string{".github/workflows/ci.yml"}, min: 1, example: "        run: make image"},
	{card: "0.7", pattern: `(^|[^v]) make image|[(\x60']make image`, in: []string{"internal/**.go", "cmd/**.go"}, min: 100, except: []string{"internal/docker/runnerbin.go", "internal/cards/patterns_test.go", "internal/misra/coverage_test.go"}, example: "build it (make image)"},
	{card: "0.11", pattern: `\(void\)\s*(putchar|fwrite|fputs|puts|printf)\b`, in: []string{"tools/tartarus-core/main.c", "core/t_cscan/cli/cscan_main.c"}, min: 2, example: "    (void)putchar('\"');"},
	{card: "0.12", pattern: `T_TIER_`, in: []string{"include/**.c", "include/**.h", "core/**.c", "core/**.h", "arch/**.c", "arch/**.h", "examples/**.c", "examples/**.h", "testdata/**.c", "testdata/**.h", "tools/**.c", "tools/**.h", "internal/**.go", "cmd/**.go"}, min: 500, except: []string{"internal/cards/patterns_test.go"}, example: "    T_TIER_ONE = 1,"},
	{card: "4.2 4.6b", pattern: `std=c89`, in: []string{"internal/gates/**.go"}, min: 100, notTests: true, except: []string{
		// The C89 lanes and the C rows of the routing table.
		"internal/gates/build.go", "internal/gates/executil.go", "internal/gates/kernel.go", "internal/gates/layer1.go", "internal/gates/layer3.go", "internal/gates/osdecls.go",
	}, example: `args := []string{"-std=c89"}`},
	{card: "5.1", pattern: `<time\.h>|\bDP-\d|permit`, in: []string{"include/tartarus_cycles*", "arch/*/cycles*", "arch/*/*cycles*"}, min: 3, example: "#include <time.h>"},
	{card: "5.9", pattern: `\bT_STATIC_ASSERT\b`, in: append([]string{"examples/**.c", "examples/**.h", "internal/export/**.go", "tools/tartarus-lint/src/**.cpp", "tools/tartarus-lint/src/**.h"}, owned...), min: 100, example: "T_STATIC_ASSERT(sizeof(t_u32) == 4U, width);"},
	{card: "5.9", pattern: `typedef[^;]*\[[^]]*\?[^]]*-\s*1[^]]*\]|typedef[^;]*\[[^]]*-\s*1[^]]*:[^]]*\]`, in: append([]string{"examples/**.c", "examples/**.h"}, owned...), min: 100, example: "typedef char t_check[(sizeof(int) == 4) ? 1 : -1];"},
	{card: "5.10", pattern: `\bT_ASSERT\b|\bt_assert_fail_at\b`, in: append([]string{"examples/**.c", "examples/**.h", "tools/**.c", "tools/**.cpp", "tools/**.h", "internal/**.go", "cmd/**.go"}, owned...), min: 300, except: []string{
		// The parity test builds the last tree that had the macro.
		"internal/gates/siteassert_test.go", "internal/cards/patterns_test.go",
	}, example: "    T_ASSERT(p != NULL, 7);"},
	{card: "5.10", pattern: `\bt_assert_fail\(`, in: []string{"core/**.c", "core/**.h", "examples/**.c", "examples/**.h"}, min: 80, example: "    t_assert_fail(0x1234U);"},
	{card: "5.10", pattern: `^\s*#\s*define\s+\w+\(`, in: append([]string{"tools/tartarus-core/**.c"}, owned...), min: 100, example: "#define MAX(a, b) ((a) > (b) ? (a) : (b))"},
	{card: "5.11", pattern: `extern\s+"C"|__cplusplus`, in: []string{"include/**.h", "arch/**.h", "core/**.h"}, min: 50, example: `extern "C" {`},
	{card: "5.11", pattern: `TARTARUS_RTMATH_INLINE|TARTARUS_NO_INLINE_RTMATH|__STDC_VERSION__`, in: owned, min: 100, example: "#ifndef TARTARUS_NO_INLINE_RTMATH"},
	{card: "5.11", pattern: `T_EXPORT_UNUSED|#\s*(if|ifdef|elif).*__GNUC__`, in: []string{"internal/export/**.go"}, min: 10, example: "#ifdef __GNUC__"},
	{card: "5.12", pattern: `__CPROVER__|TARTARUS_SYNC_PTHREADS`, in: owned, min: 100, example: "#ifdef __CPROVER__"},
	{card: "5.12", pattern: `Only 2 function-like macros`, in: []string{"internal/**.go", "cmd/**.go", "skills/**.md", "README.md"}, min: 100, except: []string{"internal/cards/patterns_test.go"}, example: "Only 2 function-like macros are allowed"},
	{card: "5.12a", pattern: `^\s*T_\w+\s*=\s*\(t_[ui]\d+\)`, in: append([]string{"examples/**.h"}, owned...), min: 100, example: "    T_MAX = (t_u32)8U,"},
	{card: "6.1", pattern: `^\s*extern\b`, in: []string{"include/*.c", "arch/*/*.c"}, min: 15, example: "extern t_u32 nondet_uint(void);"},
	{card: "6.1", pattern: `^(extern\s+)?[a-z_][a-z_0-9 ]*[ *](t_assume|t_same_object|t_nondet_(u16|bool|u64)|nondet_u(int|short|char))\(`, in: owned, min: 100, except: []string{"include/tartarus_cprover.h", "include/tartarus_runtime_verify.c"}, example: "void t_assume(t_bool cond)"},
	{card: "7.13a", pattern: `sliceAsmPaths|\w*AsmPaths\([^)]*"(x86_64|dos|sparc|i386)"`, in: []string{"internal/gates/**.go"}, min: 100, notTests: true, example: `srcs := laneAsmPaths(dir, m, "sparc")`},
	{card: "7.16", pattern: `<fenv\.h>`, in: append([]string{"examples/**.c", "examples/**.h"}, owned...), min: 100, example: "#include <fenv.h>"},
	{card: "9.6", pattern: `(?i)genmc`, in: []string{"internal/**.go", "cmd/**.go", "tools/tartarus-lint/src/**.cpp", "tools/tartarus-lint/src/**.h", "core/**.c", "core/**.h"}, min: 300, except: []string{"internal/cards/patterns_test.go"}, example: "// GenMC explores the executions"},
	{card: "9.11", pattern: `<sched\.h>|_GNU_SOURCE|#\s*define\s+_[A-Z]|"-D`, in: []string{"core/t_os/**.c", "core/t_os/**.h", "core/t_os/tartarus.json"}, min: 5, example: "#define _GNU_SOURCE"},
}

func matches(re *regexp.Regexp, text string) []int {
	var lines []int
	for i, l := range strings.Split(text, "\n") {
		if re.MatchString(l) {
			lines = append(lines, i+1)
		}
	}
	return lines
}

func TestNowhereInTheRepo(t *testing.T) {
	for _, tc := range nowhere {
		re := regexp.MustCompile(tc.pattern)
		if len(matches(re, tc.example)) != 1 {
			t.Errorf("CP %s: %q does not catch its failing example %q", tc.card, tc.pattern, tc.example)
		}
		for _, f := range files(t, tc.min, tc.in...) {
			if slices.Contains(tc.except, f) || tc.notTests && strings.HasSuffix(f, "_test.go") {
				continue
			}
			for _, n := range matches(re, read(t, f)) {
				t.Errorf("CP %s: %s:%d matches %q", tc.card, f, n, tc.pattern)
			}
		}
		for _, f := range tc.except {
			if f != "internal/cards/patterns_test.go" && len(matches(re, read(t, f))) == 0 {
				t.Errorf("CP %s: %s no longer matches %q: drop the exception", tc.card, f, tc.pattern)
			}
		}
	}
}

// somewhere: text a finished card promised in a file nothing else compares.
func TestPromisedText(t *testing.T) {
	for _, tc := range []struct{ card, file, pattern string }{
		{"4.6c", "docs/foreign-deps.json", `(?s)"cbmc".*--cpp11`},
		{"4.6d", "internal/diag/guide.go", `C\+\+ slices get full Tartarus QC, and Tier 0 portable C89 is the gold path offered, never forced`},
		{"4.6d", "skills/tartarus/SKILL.md", `C\+\+ Tiers.*cxx17_strict`},
		{"5.12", "internal/diag/guide.go", `T-L1-PP-ALLOWLIST`},
		{"6.7", "internal/export/restrict.go", `(?i)not a Tier 0 artifact`},
		{"9.8", "include/tartarus_arch.h", `(?i)the target HAL supplies these hooks`},
	} {
		if !regexp.MustCompile(tc.pattern).MatchString(read(t, tc.file)) {
			t.Errorf("CP %s: %s no longer says %q", tc.card, tc.file, tc.pattern)
		}
	}
	// CP 9.8: three prototypes and nothing else that ends a declaration.
	header := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(read(t, "include/tartarus_arch.h"), "")
	var protos []string
	for _, m := range regexp.MustCompile(`(\w+)\([^()]*\);`).FindAllStringSubmatch(header, -1) {
		protos = append(protos, m[1])
	}
	if want := []string{"t_arch_irq_disable_save", "t_arch_irq_restore", "t_arch_cpu_relax"}; !slices.Equal(protos, want) || strings.Count(header, ";") != len(want) {
		t.Errorf("CP 9.8: tartarus_arch.h declares %v (%d semicolons), want only %v", protos, strings.Count(header, ";"), want)
	}
	// CP 7.21: t_opt depends on t_host and t_str only.
	var m struct{ Deps []string }
	if err := json.Unmarshal([]byte(read(t, "core/t_opt/tartarus.json")), &m); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Deps, []string{"../t_host", "../t_str"}) {
		t.Errorf("CP 7.21: t_opt depends on %v", m.Deps)
	}
	// CP 0.6: a real digest, not the placeholder.
	if d := strings.TrimSpace(read(t, "docker/image.digest")); !regexp.MustCompile(`sha256:[0-9a-f]{64}$`).MatchString(d) {
		t.Errorf("CP 0.6: docker/image.digest is %q", d)
	}
}
