package export

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// checkedOnce runs the sandbox check of staged exports, each distinct slice
// once: most exports carry the same few dependencies.
type checkedOnce struct {
	image string
	mu    sync.Mutex
	seen  map[string]bool
	units int
}

func (c *checkedOnce) check(dir string, plan exportcheck.Plan) (diag.Report, error) {
	c.mu.Lock()
	var fresh []exportcheck.Unit
	for _, u := range plan.Units {
		c.units++
		if !c.seen[u.Digest] {
			c.seen[u.Digest] = true
			fresh = append(fresh, u)
		}
	}
	c.mu.Unlock()
	plan.Units = fresh
	raw, err := json.Marshal(plan)
	if err != nil {
		return diag.Report{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, exportcheck.PlanFile), raw, 0o644); err != nil {
		return diag.Report{}, err
	}
	if len(plan.Units)+len(plan.Programs) == 0 {
		return diag.Report{Status: diag.StatusPass}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return SandboxCheck(ctx, c.image, dir)
}

// TestExportEveryCore (CP 9.13f): export accepts every slice in core/ in both
// forms, Layer 1 passes on every slice as the export carries it, and the
// slice's tests pass when a plain cc builds them from the exported files.
// Two slices of testdata add t_hot_assert statements (TestReleaseHotpath
// checks the --release-hotpath form the same way) and a tier above Tier 0,
// whose files carry the non-portable banner.
func TestExportEveryCore(t *testing.T) {
	image := requireImage(t)
	manifests, err := filepath.Glob(filepath.Join("..", "..", "core", "*", "tartarus.json"))
	if err != nil || len(manifests) < 32 {
		t.Fatalf("%d manifests under core/ (%v)", len(manifests), err)
	}
	for _, d := range []string{"hot_assert", "tier1_lp64_ok"} {
		manifests = append(manifests, filepath.Join("..", "..", "testdata", d, "tartarus.json"))
	}
	once := &checkedOnce{image: image, seen: map[string]bool{}}
	for _, mf := range manifests {
		dir := filepath.Dir(mf)
		for _, modular := range []bool{false, true} {
			form := "amalgamated"
			if modular {
				form = "modular"
			}
			t.Run(filepath.Base(dir)+"/"+form, func(t *testing.T) {
				t.Parallel()
				out := t.TempDir()
				res, err := Export(Options{
					SliceDir: dir, OutDir: out, Version: version.Number, Modular: modular, Verify: true,
					OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir), Check: once.check,
				})
				if err != nil {
					t.Fatal(findingsText(err, res))
				}
				if !res.Verified || !res.Checked || res.CheckedSlices == 0 || res.CheckedTests == 0 {
					t.Fatalf("verified %v, checked %v: %d slices, %d tests", res.Verified, res.Checked, res.CheckedSlices, res.CheckedTests)
				}
				var files []string
				err = filepath.WalkDir(out, func(p string, d os.DirEntry, err error) error {
					if err == nil && d.Name() == "evidence" {
						return filepath.SkipDir // the build's records, no part of the export
					}
					if err == nil && !d.IsDir() {
						rel, _ := filepath.Rel(out, p)
						files = append(files, filepath.ToSlash(rel))
					}
					return err
				})
				want := slices.Clone(res.Files)
				slices.Sort(want)
				slices.Sort(files)
				if err != nil || !slices.Equal(files, want) {
					t.Errorf("only in the folder: %v; only in the result: %v (%v)", without(files, want), without(want, files), err)
				}
			})
		}
	}
	t.Cleanup(func() { t.Logf("%d slices carried, %d distinct", once.units, len(once.seen)) })
}

// without returns the names of a that b does not have.
func without(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(n string) bool { return slices.Contains(b, n) })
}

func findingsText(err error, res Result) string {
	var b strings.Builder
	b.WriteString(err.Error())
	for i, f := range res.Findings {
		if i == 12 {
			b.WriteString("\n...")
			break
		}
		b.WriteString("\n  " + f.File + ": " + f.RuleID + ": " + f.Message)
	}
	return b.String()
}

// sandboxCheck is the CLI's check of a staged export.
func sandboxCheck(t *testing.T) func(string, exportcheck.Plan) (diag.Report, error) {
	t.Helper()
	image := requireImage(t)
	return func(staged string, _ exportcheck.Plan) (diag.Report, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		return SandboxCheck(ctx, image, staged)
	}
}

// TestExportOtherLanes (CP 9.13f): the host cannot build for these lanes, so
// the lane's own compiler reads the exported C. t_page_shared brings assembly
// from two slices and the arch tree; the Windows lanes have no assembly. The
// seeded line is an error only where int has 16 bits.
func TestExportOtherLanes(t *testing.T) {
	const wideInt = "\ntypedef char t_sort_wide_int[(sizeof(int) == 2U) ? -1 : 1];\n"
	for _, l := range lanes.All() {
		if l.Name == lanes.LaneAnalysis || laneBuildsOnHost(l.Name) {
			continue
		}
		core := "t_page_shared"
		if l.AsmArch == "" {
			core = "t_sort"
		}
		dir := filepath.Join("..", "..", "core", core)
		for _, modular := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/modular=%v", l.Name, modular), func(t *testing.T) {
				t.Parallel()
				res, err := Export(Options{
					SliceDir: dir, OutDir: t.TempDir(), Version: version.Number, Modular: modular, Verify: true, Lane: l.Name,
					OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir), Check: sandboxCheck(t),
				})
				if err != nil {
					t.Fatal(findingsText(err, res))
				}
				if res.CompiledFiles == 0 || res.CompiledBy == "" {
					t.Errorf("the compiler of the lane read no file")
				}
			})
		}
	}
	t.Run("seeded", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join("..", "..", "core", "t_sort")
		res, err := Export(Options{
			SliceDir: dir, OutDir: t.TempDir(), Version: version.Number, Modular: true, Verify: true, Lane: lanes.LaneDOS16,
			OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir), Check: sandboxCheck(t),
			afterWrite: func(out string) error {
				p := filepath.Join(out, "t_sort.c")
				raw, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				return os.WriteFile(p, append(raw, wideInt...), 0o600)
			},
		})
		if err == nil || !strings.Contains(findingsText(err, res), "the compiler of lane dos16 refuses the exported file") {
			t.Errorf("export: %v, want a finding of the lane's compiler", findingsText(errors.Join(err, errors.New("-")), res))
		}
	})
}

// TestExportCheckFinds (CP 9.13f): a fault that only the exported text has is
// a finding of the export, in both forms.
func TestExportCheckFinds(t *testing.T) {
	dir := filepath.Join("..", "..", "core", "t_sort")
	add := func(name, text string) func(string) error {
		return func(out string) error {
			f, err := os.OpenFile(filepath.Join(out, name), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			_, werr := f.WriteString(text)
			return errors.Join(werr, f.Close())
		}
	}
	swap := func(name, from, to string) func(string) error {
		return func(out string) error {
			p := filepath.Join(out, name)
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if strings.Count(string(raw), from) == 0 {
				return errors.New(name + " has no " + from)
			}
			return os.WriteFile(p, []byte(strings.Replace(string(raw), from, to, 1)), 0o644)
		}
	}
	// Only clang-tidy reports this one, and only a header has it.
	const inHeader = "enum { T_SORT_EXTRA = (int)sizeof(sizeof(int)) };\n\n"
	const violation = "\nint t_sort_extra(int n)\n{\n    goto out;\nout:\n    return n;\n}\n"
	for _, tc := range []struct {
		name    string
		modular bool
		edit    func(string) error
		want    string // a rule of a finding, or text of the error
	}{
		{"lint_amalgamated", false, add("t_sort.c", violation), "T-L1-"},
		{"lint_modular", true, add("t_sort.c", violation), "T-L1-"},
		{"tidy_header_amalgamated", false, swap("t_sort.h", "#endif /* TARTARUS_EXPORT_T_SORT_H */", inHeader+"#endif /* TARTARUS_EXPORT_T_SORT_H */"), "t_sort.h: T-CLANG-TIDY-bugprone-sizeof-expression"},
		{"tidy_header_modular", true, swap("t_sort.h", "\n#endif", "\n"+inHeader+"#endif"), "t_sort.h: T-CLANG-TIDY-bugprone-sizeof-expression"},
		{"header_amalgamated", false, swap("t_sort.h", "#include <limits.h>", "#include <limits.h>\n#include <stdint.h>"), "the include guard is not the export's"},
		{"runtime_amalgamated", false, swap("t_sort.c", "site=00000000", "site=11111111"), "text that Tartarus does not ship"},
		{"runtime_modular", true, add("tartarus_rt.c", "\n"), "not the runtime file Tartarus ships"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res, err := Export(Options{
				SliceDir: dir, OutDir: t.TempDir(), Version: version.Number, Modular: tc.modular, Verify: true,
				OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir), afterWrite: tc.edit,
				Check: sandboxCheck(t),
			})
			var ee *ExportError
			if !errors.As(err, &ee) || ee.RuleID != "T-EXPORT-VERIFY" {
				t.Fatalf("export error %v, want T-EXPORT-VERIFY", err)
			}
			if text := findingsText(err, res); !strings.Contains(text, tc.want) {
				t.Errorf("findings do not name %q:\n%s", tc.want, text)
			} else {
				t.Log(strings.SplitN(text, "\n", 2)[0])
			}
		})
	}
}

// TestExportAsmLane (CP 9.13f): a lane without a version of an assembly
// function the export calls is refused by name before a file is written, a
// lane that has one gets the files and the chooser, and a DOS lane its .asm.
func TestExportAsmLane(t *testing.T) {
	asm := func(name string) carriedFile {
		return carriedFile{rel: name, name: name, text: "/* @tartarus-asm arch=any reason=test symbols=x_add,x_sub */\n"}
	}
	texts := []string{"int x_add(int a);\nint x_twice(int a)\n{\n    return x_add(x_add(a));\n}\n"}
	for _, tc := range []struct {
		lane  string
		asm   []carriedFile
		texts []string
		want  []string // nil: refused
	}{
		{"x86_64-gcc", []carriedFile{asm("x.x86_64.S"), asm("x.sparc.S")}, texts, []string{"asm/x.x86_64.S", "asm/x.sparc.S", "x_asm.S"}},
		{"i386-gcc", []carriedFile{asm("x.x86_64.S")}, texts, nil},
		{"win-llp64-mingw", []carriedFile{asm("x.x86_64.S")}, texts, nil},
		{"dos16", []carriedFile{asm("x.dos16.asm")}, texts, []string{"x.dos16.asm"}},
		{"dos16", []carriedFile{asm("x.dos32.asm")}, texts, nil}, // the other convention
		{"i386-gcc", []carriedFile{asm("x.x86_64.S")}, []string{"int x_twice(int a);\n"}, []string{}},
	} {
		got := []string{}
		own := &carriedSlice{name: "x", lock: "l", asm: tc.asm}
		opts := Options{Lane: tc.lane}
		pick, err := opts.pickAsm("v", []*carriedSlice{own}, tc.texts)
		var build []string
		if err == nil {
			build, err = opts.writeAsm(pick, func(name, text string) error {
				if first, _, _ := strings.Cut(text, "\n"); !strings.Contains(first, "@tartarus-export version=v slice=x lock=l") {
					t.Errorf("%s: line 1 of %s has no stamp: %s", tc.lane, name, first)
				}
				got = append(got, name)
				return nil
			})
		}
		var ee *ExportError
		if tc.want == nil {
			if !errors.As(err, &ee) || ee.RuleID != "T-EXPORT-ASM" || !strings.Contains(err.Error(), "x_add") || len(got) > 0 {
				t.Errorf("%s: %v after writing %v, want T-EXPORT-ASM naming x_add", tc.lane, err, got)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tc.want) || (len(build) == 1) != slices.Contains(got, "x_asm.S") {
			t.Errorf("%s: wrote %v, builds %v (%v), want %v", tc.lane, got, build, err, tc.want)
		}
	}
	t.Run("real_core", func(t *testing.T) {
		dir, out := filepath.Join("..", "..", "core", "t_atomic"), t.TempDir()
		for _, modular := range []bool{false, true} {
			_, err := Export(Options{
				SliceDir: dir, OutDir: out, Version: version.Number, Modular: modular, Lane: "win-llp64-mingw",
				OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir),
			})
			var ee *ExportError
			if left, _ := os.ReadDir(out); !errors.As(err, &ee) || ee.RuleID != "T-EXPORT-ASM" || len(left) > 0 {
				t.Errorf("t_atomic for win-llp64-mingw (modular %v): %v, %d files left", modular, err, len(left))
			}
		}
	})
}

// TestRuntimeCopiesAreStatic (CP 9.13f): the amalgamation's copy of the
// secure wipe is the text of include/tartarus_runtime.c made static, the body
// that TestSecureZeroU32Proof proves.
func TestRuntimeCopiesAreStatic(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "include", "tartarus_runtime.c"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	from := strings.Index(src, "void t_secure_zero_u32(")
	if from < 0 {
		t.Fatal("no t_secure_zero_u32 in include/tartarus_runtime.c")
	}
	body := src[from : from+strings.Index(src[from:], "\n}\n")+3]
	section, err := runtimeSection("x86_64-gcc", nil, "void f(void) { t_secure_zero_u32(p, 1U); }")
	if err != nil || !strings.Contains(section, "static "+body) {
		t.Errorf("the runtime section has no static copy equal to include/tartarus_runtime.c (%v):\n%s", err, section)
	}
}

// TestExportAsmChooser (CP 9.13f): the file that chooses the assembly of an
// export takes the right machine under each compiler of the image, assembles
// there, and stops with a message naming the machines under any other.
func TestExportAsmChooser(t *testing.T) {
	image := requireImage(t)
	dir := filepath.Join("..", "..", "core", "t_threads")
	out := t.TempDir()
	if _, err := Export(Options{
		SliceDir: dir, OutDir: out, Version: version.Number, Modular: true, Verify: true,
		OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir),
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(out, 0o755); err != nil {
		t.Fatal(err)
	}
	var script strings.Builder
	script.WriteString("cd /export || exit 9\n")
	for _, c := range []struct{ machine, cc string }{
		{"x86_64", "cc"},
		{"x86_64", "clang-20"},
		{"i386", "cc -m32"},
		{"sparc", "sparc64-linux-gnu-gcc -m32 -mcpu=v8"},
		{"sparc64", "sparc64-linux-gnu-gcc -m64"},
	} {
		for _, stem := range []string{"t_atomic", "t_os_sys"} {
			script.WriteString("n=$(" + c.cc + " -E " + stem + "_asm.S | grep -c '^# 1 \"\\(\\./\\)*asm/" + stem + "." + c.machine + ".S\"') && [ \"$n\" = 1 ] && " +
				c.cc + " -c " + stem + "_asm.S -o /tmp/x.o || { echo 'FAILED: " + c.cc + " " + stem + "'; exit 1; }\n")
		}
	}
	script.WriteString("clang-20 --target=aarch64-linux-gnu -c t_atomic_asm.S -o /tmp/x.o 2>&1 | grep 'error: \"t_atomic has no assembly for this machine; it has: ' || { echo 'FAILED: unknown machine'; exit 1; }\n")
	script.WriteString("echo chooser-ok\n")
	name := "tartarus-chooser-" + strconv.Itoa(os.Getpid())
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	args := append(docker.ContainerRunArgs(), "--name", name, "--network=none", "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--cpus=1", "--memory=512m", "--memory-swap=512m", "--pids-limit=64",
		"--tmpfs", "/tmp:rw,nosuid,nodev,size=32m,mode=1777", "-v", out+":/export:ro", image, "timeout", "80", "sh", "-c", script.String())
	raw, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil || !strings.HasSuffix(strings.TrimSpace(string(raw)), "chooser-ok") {
		t.Fatalf("%v\n%s", err, raw)
	}
	t.Logf("%s", raw)
}
