package gates

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// cproverFiles are the toolchain-injected CBMC verification files (CP 5.12,
// CP 6.1). Only L5's private copies may use them.
var cproverFiles = []string{"tartarus_cprover.h", "tartarus_runtime_verify.c"}

// cproverHelpers are the CP 6.1 helpers that exist only in those files.
var cproverHelpers = []string{"t_nondet_u16", "t_nondet_bool", "t_assume", "t_same_object"}

func TestCproverHeaderInjected(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	inc := filepath.Join(root, "include")
	t.Setenv("TARTARUS_INCLUDE_DIR", inc)
	header := filepath.Join(inc, "tartarus_cprover.h")
	includeLine := "#include \"" + filepath.ToSlash(header) + "\"\n"

	t.Run("l5_only", func(t *testing.T) {
		tmp := t.TempDir()
		inputs, err := cbmcRuntimeInputs(tmp)
		if err != nil {
			t.Fatal(err)
		}
		if len(inputs) != 2 || filepath.Base(inputs[1]) != "tartarus_runtime_verify.c" {
			t.Fatalf("runtime inputs %v lack the staged verification source", inputs)
		}
		verify, err := os.ReadFile(inputs[1])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(verify), includeLine) {
			t.Fatalf("staged verification source does not start with the injected header:\n%.200s", verify)
		}
		for _, helper := range append([]string{"t_nondet_u32", "t_nondet_u8"}, cproverHelpers...) {
			if !regexp.MustCompile(`(?m)^[a-z_0-9 ]+\b` + helper + `\(`).Match(verify) {
				t.Errorf("staged verification source defines no %s", helper)
			}
		}

		harness := filepath.Join(root, "core", "t_sha256", "formal_t_sha256.c")
		cxx := filepath.Join(tmp, "formal_cxx.cpp")
		staged, incs, err := cbmcHarnessInputs(tmp, []string{harness, cxx})
		if err != nil {
			t.Fatal(err)
		}
		if want := "-I" + filepath.Dir(harness); len(incs) != 1 || incs[0] != want {
			t.Fatalf("harness include flags %v, want [%s] so sibling headers resolve", incs, want)
		}
		if len(staged) != 2 || staged[1] != cxx {
			t.Fatalf("staged harnesses %v: the C++ harness must pass through", staged)
		}
		if !strings.HasPrefix(staged[0], tmp) {
			t.Fatalf("staged harness %s is outside L5's private directory", staged[0])
		}
		body, err := os.ReadFile(staged[0])
		if err != nil {
			t.Fatal(err)
		}
		original, err := os.ReadFile(harness)
		if err != nil {
			t.Fatal(err)
		}
		want := includeLine + "#line 1 " + strconv.Quote(filepath.ToSlash(harness)) + "\n" + string(original)
		if string(body) != want {
			t.Fatalf("staged harness is not the original behind the injected header and #line:\n%.300s", body)
		}

		// The CP 6.1 helpers are declared and defined nowhere else, and only
		// formal harnesses (formal_*.c, staged by L5 behind the injected
		// header) call them, e.g. t_same_object in core/t_rtmath (CP 6.7).
		declared := regexp.MustCompile(`\b(` + strings.Join(cproverHelpers, "|") + `)\s*\(`)
		for _, dir := range []string{"include", "arch", "core", "examples"} {
			walkC(t, filepath.Join(root, dir), func(path string, src []byte) {
				if base := filepath.Base(path); base == cproverFiles[0] || base == cproverFiles[1] ||
					(strings.HasPrefix(base, "formal_") && strings.HasSuffix(base, ".c")) {
					return
				}
				if hit := declared.Find(src); hit != nil {
					t.Errorf("%s names L5-only helper %q", path, hit)
				}
			})
		}
	})

	t.Run("never_exported", func(t *testing.T) {
		names := regexp.MustCompile(`tartarus_cprover\.h|tartarus_runtime_verify`)
		check := func(path string, src []byte) {
			if loc := names.FindIndex(src); loc != nil {
				t.Errorf("%s names %q", path, src[loc[0]:loc[1]])
			}
		}
		// Exports and forks.
		entries, err := filepath.Glob(filepath.Join(root, "internal", "export", "*.go"))
		if err != nil || len(entries) == 0 {
			t.Fatalf("no export sources found: %v", err)
		}
		for _, path := range entries {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			check(path, src)
		}
		// Lane include paths (DOS and LEON3 among them) and Tier 0 source.
		for _, dir := range []string{"include/lanes", "arch", "core", "examples"} {
			walkC(t, filepath.Join(root, dir), func(path string, src []byte) {
				for _, name := range cproverFiles {
					if filepath.Base(path) == name {
						t.Errorf("%s: verification file inside a lane or Tier 0 tree", path)
					}
				}
				check(path, src)
			})
		}
		for _, name := range []string{"tartarus.h", "tartarus_runtime.c", "tartarus_rt_assert.c", "tartarus_types.h"} {
			src, err := os.ReadFile(filepath.Join(inc, name))
			if err != nil {
				t.Fatal(err)
			}
			check(name, src)
		}
	})

	t.Run("both_dialects", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("gcc not on PATH")
		}
		tmp := t.TempDir()
		use := filepath.Join(tmp, "use.c")
		src := `int use_helpers(void)
{
    unsigned int a = t_nondet_u32();
    unsigned short b = t_nondet_u16();
    unsigned char c = t_nondet_u8();
    int d = t_nondet_bool();
    int same = t_same_object(&a, &b);
    t_assume(d);
    __CPROVER_assume(d);
    __CPROVER_assert(same == 0, "distinct");
    return (int)(a + nondet_uint() + b + nondet_ushort() + c + nondet_uchar()) + same;
}
`
		if err := os.WriteFile(use, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		strict := []string{"-fsyntax-only", "-Wall", "-Wextra", "-Werror", "-pedantic-errors",
			"-Werror=implicit-function-declaration", "-include", header}
		for _, std := range []string{"c89", c23Flag(t, gcc)} {
			out, err := exec.Command(gcc, append([]string{"-std=" + std}, append(strict, use)...)...).CombinedOutput()
			if err != nil {
				t.Errorf("-std=%s: helper prototypes do not resolve: %v\n%s", std, err, out)
			}
		}
		// The plain-typed prototypes match tartarus.h and the definitions on
		// the analysis lane L5 builds with.
		out, err := exec.Command(gcc, append([]string{"-std=c89",
			"-I" + filepath.Join(inc, "lanes", "analysis"), "-I" + inc},
			append(strict, filepath.Join(inc, "tartarus_runtime_verify.c"))...)...).CombinedOutput()
		if err != nil {
			t.Errorf("verification source does not compile against the injected header: %v\n%s", err, out)
		}
	})
}

// c23Flag returns gcc's spelling of C23 (-std=c23 from GCC 14, c2x before).
func c23Flag(t *testing.T, gcc string) string {
	t.Helper()
	cmd := exec.Command(gcc, "-std=c23", "-fsyntax-only", "-x", "c", "-")
	cmd.Stdin = strings.NewReader("int x;\n")
	if cmd.Run() == nil {
		return "c23"
	}
	return "c2x"
}

// walkC calls fn for every C or header file under dir.
func walkC(t *testing.T, dir string, fn func(path string, src []byte)) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch filepath.Ext(path) {
		case ".c", ".h", ".cpp", ".hpp", ".S", ".asm":
		default:
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fn(path, src)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
