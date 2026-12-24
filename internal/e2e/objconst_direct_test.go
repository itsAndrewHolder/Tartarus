package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// loweredCore is a core as the lanes build it: its own sources in dir/<name>,
// after every use of a typed constant was replaced, beside its dependencies.
type loweredCore struct {
	name  string
	std   string
	files []string
	dirs  []string
}

// lowerCore asks the sandbox for the build copy of the core in dir and writes
// it below work.
func lowerCore(t *testing.T, image, dir, work string) loweredCore {
	t.Helper()
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	deps, err := contract.ResolveDeps(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var mounts []docker.DepMount
	var flags []string
	for _, dep := range deps {
		mounts = append(mounts, docker.DepMount{Name: dep.Name, HostDir: dep.Dir})
		flags = append(flags, "--dep", dep.Name)
	}
	release := acquireProcessSlot(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	overlay, err := export.SandboxAssertionOverlay(ctx, image, dir, mounts, flags)
	release()
	if err != nil {
		t.Fatalf("%s: build copy: %v", m.Name, err)
	}
	std, _ := contract.StdFlag(m)
	out := loweredCore{name: m.Name, std: std}
	write := func(name, from string, files []string) {
		to := filepath.Join(work, m.Name, name)
		if err := os.MkdirAll(to, 0o755); err != nil {
			t.Fatal(err)
		}
		out.dirs = append(out.dirs, filepath.ToSlash(filepath.Join("/w", m.Name, name)))
		for _, file := range files {
			if ext := filepath.Ext(file); ext != ".c" && ext != ".h" {
				continue
			}
			body, lowered := overlay.Sources[name+"/"+file]
			if !lowered {
				if body, err = os.ReadFile(filepath.Join(from, file)); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(to, file), body, 0o644); err != nil {
				t.Fatal(err)
			}
			if from == dir && filepath.Ext(file) == ".c" {
				out.files = append(out.files, filepath.ToSlash(filepath.Join("/w", m.Name, name, file)))
			}
		}
	}
	list := func(from string) []string {
		entries, err := os.ReadDir(from)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			if filepath.Ext(e.Name()) == ".h" {
				names = append(names, e.Name())
			}
		}
		return names
	}
	write(m.Name, dir, append(slices.Clone(m.AllSources()), list(dir)...))
	for _, dep := range deps {
		write(dep.Name, dep.Dir, list(dep.Dir))
	}
	return out
}

// constantsInMemory returns the uses of a named integer constant that are left
// in a build copy, "name (file)", and apart from them the constants that must
// stay in memory: their address is taken, or an assembly file defines them.
func constantsInMemory(r *opencode.ConstReport, asm map[string]bool) (left, kept []string) {
	for _, d := range r.Defs {
		if !d.Internal {
			delete(asm, d.Name) // defined in C, so C knows the value
		}
	}
	for _, u := range r.Uses {
		if u.Addr || (!u.Internal && asm[u.Name]) {
			kept = append(kept, u.Name)
		} else {
			left = append(left, u.Name+" ("+strings.TrimPrefix(u.File, "/w/")+")")
		}
	}
	slices.Sort(left)
	slices.Sort(kept)
	return slices.Compact(left), slices.Compact(kept)
}

// keptInMemory names every constant of the cores that must stay in memory.
var keptInMemory = map[string][]string{
	"t_os":     {"t_os_sys_sa_restorer"}, // an address that assembly defines
	"t_pcheck": {"no_text"},              // a place to point at when there is no text
}

// asmGlobals returns every name that a file of arch/ exports to C.
func asmGlobals(t *testing.T, root string) map[string]bool {
	t.Helper()
	names := make(map[string]bool)
	err := filepath.WalkDir(filepath.Join(root, "arch"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".S" {
			return err
		}
		body, err := os.ReadFile(path)
		for _, name := range opencode.AsmGlobals(body) {
			names[name] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// TestConstantsCostNothingE2E checks the claim of CP 5.12a itself, for every
// core: a named constant costs nothing. In the copy that the lanes build no
// use of one is left, so no program reads it from memory. A constant whose
// address is taken, or that an assembly file defines, stays there (Andrew
// 2026-12-23, CP 9.13j); keptInMemory names both that exist. The sizes of the cores are docs/core-size.json's.
func TestConstantsCostNothingE2E(t *testing.T) {
	t.Parallel()
	_, image, root := requireE2E(t)
	manifests, err := filepath.Glob(filepath.Join(root, "core", "*", "tartarus.json"))
	if err != nil || len(manifests) < 32 {
		t.Fatalf("%d cores found, want all (at least 32): %v", len(manifests), err)
	}
	work := t.TempDir()
	if err := os.Chmod(work, 0o755); err != nil {
		t.Fatal(err)
	}

	// The control: the scan sees every use that is still there, and reads a
	// value written with a cast, a comment and a line break as one line.
	probe := filepath.Join(work, "control")
	if err := os.MkdirAll(probe, 0o755); err != nil {
		t.Fatal(err)
	}
	control := "#include \"tartarus.h\"\nextern const t_u32 K_FAR;\n" +
		"const t_u32 K_SIZE = (t_u32)sizeof(int);\ntypedef t_u32 k_word;\nconst t_u32 K_CAST = (k_word)3U;\n" +
		"static const t_u32 k_near = (t_u32)0xFFFFFFFFUL /* all */\n    >> 4U;\nstatic const t_u32 k_kept = 7U;\n" +
		"t_u32 f(void);\nt_u32 f(void)\n{\n    static const t_u32 k_two = 1U;\n    const t_u32 *p = &k_kept;\n    return K_FAR + k_near + k_two + *p;\n}\n" +
		"t_u32 g(void);\nt_u32 g(void)\n{\n    static const t_u32 k_two = 2U;\n    return k_two;\n}\n"
	control += "static const t_u32 k_body = 9U;\n#include \"body.c\"\n"
	body := "const t_u32 K_MOCK = 8U;\nt_u32 h(void);\nt_u32 h(void)\n{\n    return k_body;\n}\n"
	for name, text := range map[string]string{"control.c": control, "body.c": body} {
		if err := os.WriteFile(filepath.Join(probe, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("another_program", func(t *testing.T) { otherProgramsConstant(t, image) })

	var mu sync.Mutex
	cores := []loweredCore{{name: "control", std: "-std=c89", files: []string{"/w/control/control.c"}}}
	t.Run("lower", func(t *testing.T) {
		for _, manifest := range manifests {
			dir := filepath.Dir(manifest)
			t.Run(filepath.Base(dir), func(t *testing.T) {
				t.Parallel()
				c := lowerCore(t, image, dir, work)
				mu.Lock()
				cores = append(cores, c)
				mu.Unlock()
			})
		}
	})
	if t.Failed() {
		return
	}

	var script strings.Builder
	script.WriteString("set -e\n")
	for _, c := range cores {
		fmt.Fprintf(&script, "tartarus-lint --opencode-consts %s -- -x c %s", strings.Join(c.files, " "), c.std)
		for _, d := range c.dirs {
			script.WriteString(" -I" + d)
		}
		fmt.Fprintf(&script, " -I/opt/tartarus/include/lanes/x86_64-gcc -I/opt/tartarus/include >/tmp/%s.json 2>/tmp/%s.err "+
			"|| { cat /tmp/%s.err; exit 1; }\nprintf '%%s\\t' %s; tr -d '\\n' </tmp/%s.json; echo\n", c.name, c.name, c.name, c.name, c.name)
	}
	asm := asmGlobals(t, root)
	seen := 0
	for _, line := range strings.Split(strings.TrimSpace(objConstDocker(t, image, work, script.String())), "\n") {
		name, body, ok := strings.Cut(line, "\t")
		var report opencode.ConstReport
		if !ok || json.Unmarshal([]byte(body), &report) != nil {
			t.Fatalf("scan: %.300s", line)
		}
		seen++
		left, kept := constantsInMemory(&report, maps.Clone(asm))
		if name == "control" {
			want := []string{"K_FAR (control/control.c)", "k_body (control/control.c)", "k_near (control/control.c)", "k_two (control/control.c)"}
			if !slices.Equal(left, want) || !slices.Equal(kept, []string{"k_kept"}) {
				t.Errorf("control: found %v and kept %v, want %v and [k_kept]", left, kept, want)
			}
			var values []string
			ids := make(map[int]string)
			for _, d := range report.Defs {
				values = append(values, d.Name+"="+d.Literal)
				ids[d.ID] = d.Literal
			}
			if want := []string{"K_SIZE=", "K_CAST=", "k_near=((t_u32)0xFFFFFFFFUL >> 4U)", "k_kept=7U", "k_two=1U", "k_two=2U", "k_body=9U", "K_MOCK="}; !slices.Equal(values, want) {
				t.Errorf("control: values %q, want %q", values, want)
			}
			var two []string
			for _, u := range report.Uses {
				if u.Name == "k_two" {
					two = append(two, ids[u.Def])
				}
			}
			if !slices.Equal(two, []string{"1U", "2U"}) {
				t.Errorf("control: the two k_two are %q", two)
			}
			continue
		}
		for _, l := range left {
			t.Errorf("%s: a named constant is read from memory: %s", name, l)
		}
		if want := keptInMemory[name]; !slices.Equal(kept, want) {
			t.Errorf("%s keeps %v in memory, want %v", name, kept, want)
		}
	}
	if seen != len(cores) {
		t.Fatalf("%d of %d cores scanned", seen, len(cores))
	}
}

// otherProgramsConstant: two test programs of one slice each define a constant
// that its source only declares, one of them through an included file, with
// another value. The build copy keeps the name: neither value stands in for it.
func otherProgramsConstant(t *testing.T, image string) {
	dir := filepath.Join(t.TempDir(), "k_cfg")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	prog := "#include \"k_cfg.h\"\n%s\nint main(void)\n{\n    return (k_cfg_mark(0U) == %sU) ? 0 : 1;\n}\n"
	for name, text := range map[string]string{
		"tartarus.json": `{"schema_version": 1, "tartarus_version": "` + version.Number + `", "name": "k_cfg", "mode": "greenfield",
			"triage": "tartarus_core", "purpose": "a constant with two values", "env": "freestanding", "concurrency": "pure",
			"memory": "no_alloc", "header": "k_cfg.h", "sources": ["k_cfg.c"], "tests": ["test_a.c", "test_b.c"],
			"formal_harnesses": [], "cbmc_unwind": 8, "unverified_boundary": "none"}`,
		"k_cfg.h":  "#ifndef K_CFG_H\n#define K_CFG_H\n#include \"tartarus.h\"\nextern const t_u32 K_CFG;\nt_u32 k_cfg_mark(t_u32 a);\n#endif\n",
		"k_cfg.c":  "#include \"k_cfg.h\"\nstatic const t_u32 k_one = 1U;\nt_u32 k_cfg_mark(t_u32 a)\n{\n    return (a ^ K_CFG) + (k_one - 1U);\n}\n",
		"test_a.c": fmt.Sprintf(prog, "const t_u32 K_CFG = 4U;", "4"),
		"test_b.c": fmt.Sprintf(prog, "#include \"k_mock.c\"", "8"),
		"k_mock.c": "const t_u32 K_CFG = 8U;\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lower := func() string {
		release := acquireProcessSlot(t)
		defer release()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		overlay, err := export.SandboxAssertionOverlay(ctx, image, dir, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return string(overlay.Sources["k_cfg/k_cfg.c"])
	}
	if got := lower(); !strings.Contains(got, "(a ^ K_CFG) + (((t_u32)1U) - 1U)") {
		t.Errorf("two values for K_CFG:\n%s", got)
	}
	// With one value everywhere the name goes.
	if err := os.WriteFile(filepath.Join(dir, "test_b.c"), fmt.Appendf(nil, prog, "extern int unused_b;", "4"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := lower(); !strings.Contains(got, "(a ^ ((t_u32)4U)) + ") {
		t.Errorf("one value for K_CFG:\n%s", got)
	}
}
