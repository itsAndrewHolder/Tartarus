package export

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestExportEveryTier (CP 9.13h): a slice of each C tier is exported in its
// own standard, with Layer 1 and its tests, in both forms.
func TestExportEveryTier(t *testing.T) {
	image := requireImage(t)
	once := &checkedOnce{image: image, seen: map[string]bool{}}
	for _, std := range []string{"c99", "c11", "c17", "c23", "gnu11"} {
		for _, modular := range []bool{false, true} {
			t.Run(std+map[bool]string{true: "/modular", false: "/amalgamated"}[modular], func(t *testing.T) {
				t.Parallel()
				dir := lockedCopy(t, filepath.Join("..", "..", "testdata", "dialect_"+std))
				res, err := Export(Options{SliceDir: dir, OutDir: t.TempDir(), Verify: true, Modular: modular,
					OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir), Check: once.check})
				if _, old := compilerFor(std, "gcc", "clang", "clang-20"); old != nil {
					// A host whose compilers are older than the standard.
					if err == nil || !strings.Contains(err.Error(), "knows -std="+std) {
						t.Fatalf("want a refusal that names the standard: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(findingsText(err, res))
				}
				if res.Std != std || !res.Verified || !res.Checked || res.CheckedSlices == 0 || res.CheckedTests == 0 {
					t.Fatalf("std %s, verified %v, checked %v: %d slices, %d tests", res.Std, res.Verified, res.Checked, res.CheckedSlices, res.CheckedTests)
				}
			})
		}
	}
}

// TestExportStdRefuses (CP 9.13h): what must still be refused, now that a
// slice above C89 is no longer held to C89.
func TestExportStdRefuses(t *testing.T) {
	requireImage(t)
	for name, tc := range map[string]struct {
		fixture, std, rule, text string
		seed                     string // appended to the exported C before the check
	}{
		"C99 text in a Tier 0 slice": {"negative/41_dialect_c99_as_tier0", "", "T-EXPORT-IO", "C99 extension", ""},
		"C99 text held to C89":       {"dialect_c99", "c89", "T-EXPORT-VERIFY", "C89 standalone compile failed", ""},
		"a lint finding in C23": {"dialect_c23", "", "T-EXPORT-VERIFY", "T-L1-",
			"\nint d23_extra(int n)\n{\n    goto out;\nout:\n    return n;\n}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := lockedCopy(t, filepath.Join("..", "..", "testdata", tc.fixture))
			opts := Options{SliceDir: dir, OutDir: t.TempDir(), Verify: true, Std: tc.std, Modular: tc.seed != "",
				OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir), Check: sandboxCheck(t)}
			if tc.seed != "" {
				opts.afterWrite = func(out string) error {
					f, err := os.OpenFile(filepath.Join(out, "d23.c"), os.O_APPEND|os.O_WRONLY, 0)
					if err != nil {
						return err
					}
					_, werr := f.WriteString(tc.seed)
					return errors.Join(werr, f.Close())
				}
			}
			res, err := Export(opts)
			var ee *ExportError
			if !errors.As(err, &ee) || ee.RuleID != tc.rule || !strings.Contains(findingsText(err, res), tc.text) {
				t.Fatalf("want %s with %q, got %v", tc.rule, tc.text, err)
			}
		})
	}
}

// TestExportNotChecked (CP 9.13h): an export that nothing looked at says so,
// and one that cannot be checked is refused unless the caller asks for that.
func TestExportNotChecked(t *testing.T) {
	requireImage(t)
	for _, fixture := range []string{"dialect_c99", "kernel_ok"} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()
			dir := lockedCopy(t, filepath.Join("..", "..", "testdata", fixture))
			opts := Options{SliceDir: dir, OutDir: t.TempDir(), Verify: true,
				OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir), Check: sandboxCheck(t)}
			if fixture != "dialect_c99" {
				var ee *ExportError
				if _, err := Export(opts); !errors.As(err, &ee) || ee.RuleID != "T-EXPORT-STD" || !strings.Contains(err.Error(), "kernel") {
					t.Errorf("kernel C cannot be checked on the host: %v", err)
				}
			}
			opts.Verify = false
			res, err := Export(opts)
			if err != nil || res.Verified || res.Checked || !strings.Contains(res.NotChecked, "not checked") {
				t.Errorf("an unchecked export: verified %v, checked %v, %q: %v", res.Verified, res.Checked, res.NotChecked, err)
			}
		})
	}
}

// TestCxxExportCompilesItsC (CP 9.13h; no image): in the export of a C++ slice
// a C file is compiled as C, in the standard of the slice it comes from. A
// C++ compiler takes a // comment that C89 has not, and refuses a conversion
// from void * that C allows.
func TestCxxExportCompilesItsC(t *testing.T) {
	dep := &carriedSlice{m: &contract.Manifest{Compliance: "c99_strict"}, sources: []carriedFile{{name: "dep.c"}}}
	own := cStandard{"c++17", true}
	files := standardsOf([]string{"s.cpp", "tartarus_rt.c", "dep.c"}, own, true, []*carriedSlice{dep})
	if want := []exportedFile{{"s.cpp", own}, {"tartarus_rt.c", cStandard{"c89", true}}, {"dep.c", cStandard{"c99", true}}}; !slices.Equal(files, want) {
		t.Fatalf("standards %v, want %v", files, want)
	}
	for _, c := range []struct{ name, text, want string }{
		{"tartarus_rt.c", "int *f(void *p);\nint *f(void *p) { return p; }\n", ""},
		{"dep.c", "// fine in C99\nint g(void);\nint g(void) { return 1; }\n", ""},
		{"tartarus_rt.c", "// no comment of C89\nint h(void);\nint h(void) { return 1; }\n", "C89 standalone compile failed for tartarus_rt.c"},
	} {
		dir := t.TempDir()
		for name, text := range map[string]string{"s.hpp": "int k();\n", "s.cpp": "#include \"s.hpp\"\nint k() { return 1; }\n", c.name: c.text} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		_, err := verifyExportedBuild(dir, "s.hpp", "", standardsOf([]string{"s.cpp", c.name}, own, true, []*carriedSlice{dep}), false, own)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// TestLaneExportWithoutACheckSaysSo (CP 9.13h; no image): the host cannot
// build this lane's types, and nothing else looks at the files here.
func TestLaneExportWithoutACheckSaysSo(t *testing.T) {
	dir := lockedCopy(t, filepath.Join("..", "..", "testdata", "dialect_c99"))
	res, err := Export(Options{SliceDir: dir, OutDir: t.TempDir(), Verify: true, Lane: lanes.LaneDOS16, OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir)})
	if err != nil || res.Verified || res.Checked || !strings.Contains(res.NotChecked, lanes.LaneDOS16) {
		t.Errorf("verified %v, checked %v, %q: %v", res.Verified, res.Checked, res.NotChecked, err)
	}
}
