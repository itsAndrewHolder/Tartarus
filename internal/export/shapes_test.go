package export

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

// shape is a small slice of a form that no core has.
type shape struct {
	name    string
	deps    string // "" or a JSON list
	more    string // more manifest fields, each with a comma before it
	sources []string
	test    string // its path; "" is test_<name>.c
	files   map[string]string
}

// put writes and locks the slice under root and returns its directory.
func (s shape) put(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, s.name)
	if s.test == "" {
		s.test = "test_" + s.name + ".c"
	}
	more := s.more
	if s.deps != "" {
		more += `,"deps":` + s.deps
	}
	files := map[string]string{contract.ManifestFilename: fmt.Sprintf(`{"schema_version":2,"name":"%s","mode":"greenfield","triage":"tartarus_core","purpose":"x","env":"hosted",`+
		`"concurrency":"concurrent","memory":"no_alloc","header":"%s.h","sources":["%s"],"tests":["%s"]%s,"unverified_boundary":"none","max_retries":10,"max_amendments":3}`,
		s.name, s.name, strings.Join(s.sources, `","`), s.test, more)}
	for n, text := range s.files {
		if n == s.name+".h" {
			g := strings.ToUpper(s.name) + "_H"
			text = "#ifndef " + g + "\n#define " + g + "\n\n#include \"tartarus.h\"\n\n" + text + "\n#endif /* " + g + " */\n"
		}
		files[n] = text
	}
	for n, text := range files {
		if err := writeUnder(dir, n, text); err != nil {
			t.Fatal(err)
		}
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatalf("manifest of %s: %v", s.name, err)
	}
	lock, err := contract.ComputeLock(dir, m)
	if err == nil {
		err = contract.WriteLock(dir, lock)
	}
	if err != nil {
		t.Fatalf("lock of %s: %v", s.name, err)
	}
	return dir
}

// shapeRun is one export of a shape, with the host's cc in place of the sandbox.
type shapeRun struct {
	out, staged string
	plan        exportcheck.Plan
	err         error
}

func exportShape(t *testing.T, dir, lane string, modular bool, edit func(out string) error) shapeRun {
	t.Helper()
	run := shapeRun{out: t.TempDir(), staged: t.TempDir()}
	_, run.err = Export(Options{SliceDir: dir, OutDir: run.out, Version: "9", Modular: modular, Verify: true, Lane: lane, afterWrite: edit,
		OpenCode: func() (opencode.Overlay, error) { return opencode.Overlay{}, nil },
		Check: func(staged string, plan exportcheck.Plan) (diag.Report, error) {
			run.plan = plan
			rep := diag.Report{Status: diag.StatusPass}
			for _, p := range plan.Programs {
				bin := filepath.Join(run.staged, "test.bin")
				cc := exec.Command("cc", append([]string{"-o", bin}, p.Args...)...)
				cc.Dir = staged
				raw, err := cc.CombinedOutput()
				if err == nil {
					err = exec.Command(bin).Run()
				}
				if err != nil {
					rep.Status = diag.StatusFail
					rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{File: p.Name, RuleID: "TEST", Message: err.Error() + ": " + string(raw)})
				}
			}
			return rep, os.CopyFS(filepath.Join(run.staged, "s"), os.DirFS(staged))
		}})
	return run
}

// unit returns a file of a staged slice.
func (r shapeRun) unit(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.staged, "s", exportcheck.UnitsDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (r shapeRun) has(name string) bool {
	_, err := os.Stat(filepath.Join(r.out, name))
	return err == nil
}

// want checks the outcome: "" is a pass, else the rule and a part of the text.
func (r shapeRun) want(t *testing.T, label, rule, text string) {
	t.Helper()
	var ee *ExportError
	switch {
	case rule == "" && r.err != nil:
		t.Errorf("%s: %v", label, r.err)
	case rule != "" && (!errors.As(r.err, &ee) || ee.RuleID != rule || !strings.Contains(r.err.Error(), text)):
		t.Errorf("%s: %v, want %s with %q", label, r.err, rule, text)
	}
}

// swapIn is an edit of one exported file.
func swapIn(file, from, to string) func(string) error {
	return func(out string) error {
		p := filepath.Join(out, file)
		raw, err := os.ReadFile(p)
		if err == nil && !strings.Contains(string(raw), from) {
			err = fmt.Errorf("%s has no %q", file, from)
		}
		if err != nil {
			return err
		}
		return os.WriteFile(p, []byte(strings.Replace(string(raw), from, to, 1)), 0o600)
	}
}

func mainFor(name, cond string) string {
	return "#include \"" + name + ".h\"\nint main(void)\n{\n    return (" + cond + ") ? 0 : 1;\n}\n"
}

func asmText(machine, symbol, body string) string {
	return "/* @tartarus-asm arch=" + machine + " reason=test symbols=" + symbol + " */\n    .globl " + symbol + "\n" + symbol + ":\n" + body +
		"    .section .note.GNU-stack,\"\",@progbits\n"
}

// TestExportShapes (CP 9.13f): forms of a slice that no core has. Each was
// exported wrongly without a finding, or refused without a reason, once.
func TestExportShapes(t *testing.T) {
	both := []bool{false, true}
	label := func(modular bool) string { return map[bool]string{true: "modular", false: "amalgamated"}[modular] }

	// counter keeps a count in a file-scope static that has the same name in
	// every slice; stepper does the same with a macro.
	counter := func(name string) shape {
		return shape{name: name, sources: []string{name + ".c"}, files: map[string]string{
			name + ".h":           "t_u32 " + name + "_next(void);\n",
			name + ".c":           "#include \"" + name + ".h\"\n\nstatic t_u32 s_count;\n\nt_u32 " + name + "_next(void)\n{\n    s_count = s_count + 1U;\n    return s_count;\n}\n",
			"test_" + name + ".c": mainFor(name, name+"_next() == 1U"),
		}}
	}
	stepper := func(name, step string) shape {
		s := counter(name)
		s.more = `,"compliance":"c99_strict","compliance_reason":"a test of the exporter"`
		s.files[name+".c"] = "#include \"" + name + ".h\"\n\n#ifndef STEP\n#define STEP " + step + "\n#endif\n\nt_u32 " + name + "_next(void)\n{\n    return (t_u32)STEP;\n}\n"
		s.files["test_"+name+".c"] = mainFor(name, name+"_next() == "+step+"U")
		return s
	}
	sum := func(more string) shape {
		return shape{name: "cc", deps: `["../aa","../bb"]`, more: more, sources: []string{"cc.c"}, files: map[string]string{
			"cc.h":      "t_u32 cc_sum(void);\n",
			"cc.c":      "#include \"cc.h\"\n#include \"aa.h\"\n#include \"bb.h\"\n\nt_u32 cc_sum(void)\n{\n    t_u32 a = aa_next();\n    return a + (bb_next() << 8);\n}\n",
			"test_cc.c": mainFor("cc", "cc_sum() != 0U"),
		}}
	}
	t.Run("two_statics_of_one_name", func(t *testing.T) {
		root := t.TempDir()
		counter("aa").put(t, root)
		counter("bb").put(t, root)
		dir := sum("").put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "amalgamated", "T-EXPORT-VERIFY", "s_count")
		exportShape(t, dir, "", true, nil).want(t, "modular", "", "")
	})
	t.Run("two_statics_of_one_name_in_files_of_one_name", func(t *testing.T) {
		root := t.TempDir()
		for _, n := range []string{"aa", "bb"} {
			s := counter(n)
			s.sources = []string{"state.c"}
			s.files["state.c"] = s.files[n+".c"]
			delete(s.files, n+".c")
			s.put(t, root)
		}
		exportShape(t, sum("").put(t, root), "", false, nil).want(t, "amalgamated", "T-EXPORT-VERIFY", "s_count")
	})
	t.Run("two_statics_in_one_declaration", func(t *testing.T) {
		root := t.TempDir()
		for _, n := range []string{"aa", "bb"} {
			s := counter(n)
			s.files[n+".c"] = strings.NewReplacer("static t_u32 s_count;", "static t_u32 "+n+"_x = 0U, s_count;", "return s_count;", "return s_count + "+n+"_x;").Replace(s.files[n+".c"])
			s.put(t, root)
		}
		exportShape(t, sum("").put(t, root), "", false, nil).want(t, "amalgamated", "T-EXPORT-VERIFY", "s_count")
	})
	t.Run("two_anonymous_struct_tables", func(t *testing.T) {
		root := t.TempDir()
		for _, n := range []string{"aa", "bb"} {
			s := counter(n)
			s.files[n+".c"] = "#include \"" + n + ".h\"\n\nstatic const struct { t_u32 a; } " + n + "_t[1] = { { 1U } };\n\nt_u32 " + n + "_next(void)\n{\n    return " + n + "_t[0].a;\n}\n"
			s.put(t, root)
		}
		exportShape(t, sum("").put(t, root), "", false, nil).want(t, "amalgamated", "", "")
	})
	t.Run("static_and_external_of_one_name", func(t *testing.T) {
		// aa.c has its own aa_n and aa_b.c another that the slice shares.
		root := t.TempDir()
		aa := shape{name: "aa", sources: []string{"aa.c", "aa_b.c"}, files: map[string]string{
			"aa.h":      "t_u32 aa_next(void);\nt_u32 aa_other(void);\n",
			"aa_priv.h": "#ifndef AA_PRIV_H\n#define AA_PRIV_H\n#include \"tartarus.h\"\nextern t_u32 aa_n;\n#endif\n",
			"aa.c":      "#include \"aa.h\"\n\nstatic t_u32 aa_n;\n\nt_u32 aa_next(void)\n{\n    aa_n = aa_n + 1U;\n    return aa_n + aa_other();\n}\n",
			"aa_b.c":    "#include \"aa.h\"\n#include \"aa_priv.h\"\n\nt_u32 aa_n;\n\nt_u32 aa_other(void)\n{\n    aa_n = aa_n + 16U;\n    return aa_n;\n}\n",
			"test_aa.c": mainFor("aa", "aa_next() == 17U"),
		}}.put(t, root)
		counter("bb").put(t, root)
		dir := sum("").put(t, root)
		for name, d := range map[string]string{"a dependency": dir, "the slice itself": aa} {
			exportShape(t, d, "", false, nil).want(t, name, "T-EXPORT-VERIFY", "aa_n")
			exportShape(t, d, "", true, nil).want(t, name+" modular", "", "")
		}
	})
	t.Run("assembly_and_static_of_one_name", func(t *testing.T) {
		// The assembly's function has the name of a static of the dependency.
		root := t.TempDir()
		dd := counter("dd")
		dd.files["dd.c"] = "#include \"dd.h\"\n\nstatic t_u32 ee_go(void)\n{\n    return 7U;\n}\n\nt_u32 dd_next(void)\n{\n    return ee_go();\n}\n"
		dd.files["test_dd.c"] = mainFor("dd", "dd_next() == 7U")
		dd.put(t, root)
		dir := shape{name: "ee", deps: `["../dd"]`, sources: []string{"ee.c", "ee_go.x86_64.S"}, files: map[string]string{
			"ee.h":           "t_u32 ee_all(void);\n",
			"ee_priv.h":      "#ifndef EE_PRIV_H\n#define EE_PRIV_H\n#include \"tartarus.h\"\nt_u32 ee_go(void);\n#endif\n",
			"ee.c":           "#include \"ee.h\"\n#include \"ee_priv.h\"\n#include \"dd.h\"\n\nt_u32 ee_all(void)\n{\n    return ee_go() + dd_next();\n}\n",
			"ee_go.x86_64.S": asmText("x86_64", "ee_go", "    movl $1, %eax\n    ret\n"),
			"test_ee.c":      mainFor("ee", "ee_all() != 0U"),
		}}.put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "amalgamated", "T-EXPORT-VERIFY", "ee_go")
		exportShape(t, dir, "", true, nil).want(t, "modular", "", "")
	})
	t.Run("two_macros_of_one_name", func(t *testing.T) {
		root := t.TempDir()
		stepper("aa", "1").put(t, root)
		stepper("bb", "2").put(t, root)
		dir := sum(`,"compliance":"c99_strict","compliance_reason":"a test of the exporter"`).put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "amalgamated", "T-EXPORT-VERIFY", "STEP")
		exportShape(t, dir, "", true, nil).want(t, "modular", "", "")
	})

	t.Run("macro_of_a_dependency_header", func(t *testing.T) {
		const more = `,"compliance":"c99_strict","compliance_reason":"a test of the exporter"`
		root := t.TempDir()
		aa := counter("aa")
		aa.more = more
		aa.files["aa.h"] = "#define AA_MAX 4U\n\n" + aa.files["aa.h"]
		aa.put(t, root)
		bb := counter("bb")
		bb.more = more
		bb.files["bb.c"] = strings.ReplaceAll(bb.files["bb.c"], "s_count", "bb_count")
		cc := sum(more)
		cc.files["cc.c"] = strings.Replace(cc.files["cc.c"], "return a +", "return AA_MAX + a +", 1)
		cc.files["test_cc.c"] = mainFor("cc", "cc_sum() == 261U")
		bb.put(t, root)
		dir := cc.put(t, root)
		for _, modular := range both {
			exportShape(t, dir, "", modular, nil).want(t, label(modular), "", "")
		}
		// bb does not include aa.h, so its AA_MAX is something else.
		bb.files["bb.c"] = strings.ReplaceAll(bb.files["bb.c"], "bb_count", "AA_MAX")
		bb.put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "used without the header", "T-EXPORT-VERIFY", "AA_MAX")
		exportShape(t, dir, "", true, nil).want(t, "used without the header, modular", "", "")
	})
	t.Run("private_header_keeps_its_lines", func(t *testing.T) {
		dir := shape{name: "aa", more: `,"compliance":"c99_strict","compliance_reason":"a test of the exporter"`, sources: []string{"aa.c"}, files: map[string]string{
			"aa.h":      "t_u32 aa_f(void);\n",
			"aa_priv.h": "#ifndef AA_PRIV_H\n#define AA_PRIV_H\n\n#define AA_WIDE 1\n#pragma pack(1)\nstruct aa_rec { t_u8 a; t_u32 b; };\n#pragma pack()\n\n#endif /* AA_PRIV_H */\n",
			"aa.c":      "#include \"aa.h\"\n#include \"aa_priv.h\"\n\nt_u32 aa_f(void)\n{\n#ifdef AA_WIDE\n    return (t_u32)sizeof(struct aa_rec);\n#else\n    return 99U;\n#endif\n}\n",
			"test_aa.c": mainFor("aa", "aa_f() == 5U"),
		}}.put(t, t.TempDir())
		for _, modular := range both {
			exportShape(t, dir, "", modular, nil).want(t, label(modular), "", "")
		}
		exportShape(t, dir, "", false, swapIn("aa.c", "#define AA_WIDE 1\n", "")).want(t, "a macro is gone", "T-EXPORT-VERIFY", "lost this text of aa: aa_priv.h: #define AA_WIDE 1")
		dir = shape{name: "bb", sources: []string{"bb.c"}, files: map[string]string{
			"bb.h":      "t_u32 bb_f(void);\n",
			"bb_priv.h": "#ifndef BB_PRIV_H\n#define BB_PRIV_H\n\n#include <float.h>\n#include \"tartarus.h\"\n\nt_u32 bb_digits(void);\n\n#endif /* BB_PRIV_H */\n",
			"bb.c":      "#include \"bb.h\"\n#include \"bb_priv.h\"\n\nt_u32 bb_digits(void)\n{\n    return (t_u32)DBL_DIG;\n}\n\nt_u32 bb_f(void)\n{\n    return bb_digits();\n}\n",
			"test_bb.c": mainFor("bb", "bb_f() != 0U"),
		}}.put(t, t.TempDir())
		for _, modular := range both {
			exportShape(t, dir, "", modular, nil).want(t, "float.h "+label(modular), "", "")
		}
	})
	t.Run("dependency_gets_internal_linkage", func(t *testing.T) {
		root := t.TempDir()
		shape{name: "aa", more: `,"compliance":"c99_strict","compliance_reason":"a test of the exporter"`, sources: []string{"aa.c", "aa_g.c"}, files: map[string]string{
			"aa.h":      "#ifdef __cplusplus\nextern \"C\" {\n#endif\n\nstruct aa_state { t_u32 n; };\n\nextern struct aa_state aa_g;\nt_u32 aa_next(void);\nt_u32 aa_unused(void);\n\n#ifdef __cplusplus\n}\n#endif\n",
			"aa_priv.h": "#ifndef AA_PRIV_H\n#define AA_PRIV_H\n#include \"tartarus.h\"\n#ifdef __cplusplus\nextern \"C\" {\n#endif\nextern t_u32 (*aa_hook)(void);\n#ifdef __cplusplus\n}\n#endif\n#endif\n",
			"aa_g.c":    "#include \"aa.h\"\n#include \"aa_priv.h\"\n\nstruct aa_state aa_g = { 1U };\nt_u32 (*aa_hook)(void);\n",
			"aa.c":      "#include \"aa.h\"\n#include \"aa_priv.h\"\n\nt_u32 aa_next(void)\n{\n    return (aa_hook == NULL) ? aa_g.n : 0U;\n}\n\nt_u32 aa_unused(void)\n{\n    return 2U;\n}\n",
			"test_aa.c": mainFor("aa", "aa_next() == 1U"),
		}}.put(t, root)
		// The names an object file of the export gives to the linker.
		symbols := func(out string, file string) string {
			o := filepath.Join(t.TempDir(), "x.o")
			raw, err := exec.Command("cc", "-I"+out, "-c", "-o", o, filepath.Join(out, file)).CombinedOutput()
			if err == nil {
				raw, err = exec.Command("nm", "-g", "--defined-only", o).CombinedOutput()
			}
			if err != nil {
				t.Fatalf("%s: %v: %s", file, err, raw)
			}
			var names []string
			for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
				f := strings.Fields(line)
				names = append(names, f[len(f)-1])
			}
			return strings.Join(names, " ")
		}
		dir := shape{name: "cc", more: `,"compliance":"c99_strict","compliance_reason":"a test of the exporter"`, deps: `["../aa"]`, sources: []string{"cc.c"}, files: map[string]string{
			"cc.h":      "t_u32 cc_f(void);\n",
			"cc.c":      "#include \"cc.h\"\n#include \"aa.h\"\n\nt_u32 cc_f(void)\n{\n    return aa_next();\n}\n",
			"test_cc.c": mainFor("cc", "cc_f() == 1U"),
		}}.put(t, root)
		r := exportShape(t, dir, "", false, nil)
		r.want(t, "amalgamated", "", "")
		if got := symbols(r.out, "cc.c"); got != "cc_f" {
			t.Errorf("cc.c gives the linker %q, want cc_f only", got)
		}
		exportShape(t, dir, "", false, swapIn("cc.c", "static t_u32 aa_next(void)\n{", "t_u32 aa_next(void)\n{")).want(t, "a static is gone", "T-EXPORT-VERIFY", "aa_next")
	})
	t.Run("pruned_name_used_for_something_else", func(t *testing.T) {
		root := t.TempDir()
		shape{name: "aa", sources: []string{"aa.c"}, files: map[string]string{
			"aa.h":      "t_u32 aa_next(void);\nt_u32 aa_sum(t_u32 x);\n",
			"aa.c":      "#include \"aa.h\"\n\nstatic t_u32 total(t_u32 x)\n{\n    return x + 1U;\n}\n\nt_u32 aa_next(void)\n{\n    return 1U;\n}\n\nt_u32 aa_sum(t_u32 x)\n{\n    return total(x);\n}\n",
			"test_aa.c": mainFor("aa", "aa_sum(1U) == 2U"),
		}}.put(t, root)
		dir := shape{name: "cc", deps: `["../aa"]`, sources: []string{"cc.c"}, files: map[string]string{
			"cc.h":      "struct cc_s { t_u32 total; };\n\nt_u32 cc_f(void);\n",
			"cc.c":      "#include \"cc.h\"\n#include \"aa.h\"\n\nt_u32 cc_f(void)\n{\n    return aa_next();\n}\n",
			"test_cc.c": mainFor("cc", "cc_f() == 1U"),
		}}.put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "amalgamated", "", "")
	})
	// lone is one slice above Tier 0; each of its forms means something else
	// when its files are only put one after the other.
	const above = `,"compliance":"c99_strict","compliance_reason":"a test of the exporter"`
	lone := func(cond string, files map[string]string) shape {
		s := shape{name: "aa", more: above, sources: []string{"aa.c"}, files: files}
		s.files["aa.h"] = "t_u32 aa_f(void);\n"
		s.files["test_aa.c"] = mainFor("aa", cond)
		return s
	}
	t.Run("header_that_only_sets_a_macro", func(t *testing.T) {
		dir := lone("aa_f() < 9U", map[string]string{
			"aa_cfg.h": "#ifndef AA_WIDE\n#define AA_WIDE 1\n#endif\n",
			"aa.c":     "#include \"aa.h\"\n#include \"aa_cfg.h\"\n\nt_u32 aa_f(void)\n{\n#ifdef AA_WIDE\n    return 1U;\n#else\n    return 2U;\n#endif\n}\n",
		}).put(t, t.TempDir())
		r := exportShape(t, dir, "", false, nil)
		r.want(t, "amalgamated", "", "")
		if raw, _ := os.ReadFile(filepath.Join(r.out, "aa.c")); !strings.Contains(string(raw), "#define AA_WIDE 1") {
			t.Errorf("the macro is gone:\n%s", raw)
		}
	})
	t.Run("text_before_an_include", func(t *testing.T) {
		header := "#ifndef AA_PRIV_H\n#define AA_PRIV_H\n#ifdef AA_WIDE\nenum { AA_N = 1 };\n#else\nenum { AA_N = 2 };\n#endif\n#endif\n"
		body := "\nt_u32 aa_f(void)\n{\n    return (t_u32)AA_N;\n}\n"
		for _, tc := range []struct{ label, source, text string }{
			{"a macro", "#include \"aa.h\"\n#define AA_WIDE 1\n#include \"aa_priv.h\"\n" + body, "AA_WIDE"},
			{"a pragma", "#include \"aa.h\"\n#pragma pack(1)\n#include \"aa_priv.h\"\n#pragma pack()\n" + body, "#pragma pack(1)"},
			{"a condition", "#include \"aa.h\"\n#ifdef __linux__\n#include \"aa_priv.h\"\n#endif\n" + body, "inside a condition"},
		} {
			dir := lone("aa_f() < 9U", map[string]string{"aa_priv.h": header, "aa.c": tc.source}).put(t, t.TempDir())
			exportShape(t, dir, "", false, nil).want(t, tc.label, "T-EXPORT-VERIFY", tc.text)
			exportShape(t, dir, "", true, nil).want(t, tc.label+", modular", "", "")
		}
	})
	t.Run("pragma_that_stays_open", func(t *testing.T) {
		root := t.TempDir()
		aa := lone("aa_f() == 5U", map[string]string{"aa.c": "#include \"aa.h\"\n\n#pragma pack(1)\nstruct aa_rec { t_u8 a; t_u32 b; };\n\nt_u32 aa_f(void)\n{\n    return (t_u32)sizeof(struct aa_rec);\n}\n"})
		exportShape(t, aa.put(t, root), "", false, nil).want(t, "in the last file", "", "")
		dir := shape{name: "cc", more: above, deps: `["../aa"]`, sources: []string{"cc.c"}, files: map[string]string{
			"cc.h":      "t_u32 cc_f(void);\n",
			"cc.c":      "#include \"cc.h\"\n#include \"aa.h\"\n\nstruct cc_rec { t_u8 a; t_u32 b; };\n\nt_u32 cc_f(void)\n{\n    return (aa_f() * 0U) + (t_u32)sizeof(struct cc_rec);\n}\n",
			"test_cc.c": mainFor("cc", "cc_f() != 0U"),
		}}.put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "in a dependency", "T-EXPORT-VERIFY", "#pragma pack(1)")
		pub := lone("aa_f() == 1U", map[string]string{"aa.c": "#include \"aa.h\"\n\nt_u32 aa_f(void)\n{\n    return 1U;\n}\n"})
		pub.files["aa.h"] = "_Pragma(\"pack(1)\")\nt_u32 aa_f(void);\n"
		exportShape(t, pub.put(t, t.TempDir()), "", false, nil).want(t, "in the public header", "T-EXPORT-VERIFY", "aa.h leaves #pragma pack(1) in force")
		aa.files["aa.c"] = strings.Replace(aa.files["aa.c"], "b; };\n", "b; };\n#pragma pack()\n", 1)
		aa.put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "closed again", "", "")
	})
	t.Run("two_slices_that_do_not_meet", func(t *testing.T) {
		for _, tc := range []struct{ label, more, body string }{
			{"a function that returns a function pointer", "", "static t_u32 NN_one(void)\n{\n    return 1U;\n}\n\nstatic t_u32 (*NN_pick(void))(void)\n{\n    return &NN_one;\n}\n\nt_u32 NN_next(void)\n{\n    return NN_pick()();\n}\n"},
			{"a table of function pointers", "", "static t_u32 NN_one(void)\n{\n    return 1U;\n}\n\nstatic t_u32 (*const NN_tab[1])(void) = { &NN_one };\n\nt_u32 NN_next(void)\n{\n    return NN_tab[0]();\n}\n"},
			{"a name in parentheses", "", "static t_u32 (NN_one)(void)\n{\n    return 1U;\n}\n\nt_u32 NN_next(void)\n{\n    return NN_one();\n}\n"},
			{"the mark of the other slice's file", "", "/* --- OTHER.c --- */\n\nt_u32 NN_next(void)\n{\n    return 1U;\n}\n"},
			{"a pragma opened and closed under one condition", above, "#ifdef __linux__\n#pragma pack(push, 1)\n#endif\nstruct NN_s { t_u32 a; };\n#ifdef __linux__\n#pragma pack(pop)\n#endif\n\nt_u32 NN_next(void)\n{\n    return 1U;\n}\n"},
			{"a macro undefined at the end", above, "#define STEP 1U\n\nt_u32 NN_next(void)\n{\n    return STEP;\n}\n\n#undef STEP\n"},
		} {
			root := t.TempDir()
			for _, n := range []string{"aa", "bb"} {
				s := counter(n)
				s.more = tc.more
				s.files[n+".c"] = "#include \"" + n + ".h\"\n\n" + strings.NewReplacer("NN", n, "OTHER", map[string]string{"aa": "bb", "bb": "aa"}[n]).Replace(tc.body)
				s.put(t, root)
			}
			exportShape(t, sum(tc.more).put(t, root), "", false, nil).want(t, tc.label, "", "")
		}
	})
	t.Run("closed_under_a_condition_only", func(t *testing.T) {
		for _, tc := range []struct{ label, first, second, text string }{
			{"a macro", "#define STEP 1U\n#ifdef AA_DEBUG\n#undef STEP\n#endif\n", "#ifndef STEP\n#define STEP 2U\n#endif\n", "STEP"},
			{"a pragma", "#pragma pack(1)\n#ifdef AA_DEBUG\n#pragma pack()\n#endif\n", "", "#pragma pack(1)"},
		} {
			root := t.TempDir()
			for n, lines := range map[string]string{"aa": tc.first, "bb": tc.second} {
				s := counter(n)
				s.more = above
				s.files[n+".c"] = "#include \"" + n + ".h\"\n\n" + lines + "\nt_u32 " + n + "_next(void)\n{\n    return 1U;\n}\n"
				s.put(t, root)
			}
			exportShape(t, sum(above).put(t, root), "", false, nil).want(t, tc.label, "T-EXPORT-VERIFY", tc.text)
		}
	})
	// Two files of one slice that C reads differently when they are one file
	// (compareForms). Every one compiles, and none looks wrong.
	t.Run("another_meaning_in_one_file", func(t *testing.T) {
		const inc, count = "#include \"aa.h\"\n#include \"aa_priv.h\"\n", "\nt_u32 aa_g(void)\n{\n    count = count + 1U;\n    return count;\n}\n"
		const readCount = "\nt_u32 aa_f(void)\n{\n    (void)aa_g();\n    return count;\n}\n"
		const zero, size = "\nt_u32 aa_g(void)\n{\n    return 0U;\n}\n", "\nstruct a1 { t_u8 a; t_u32 b; };\n\nt_u32 aa_f(void)\n{\n    return (aa_g() * 0U) + (t_u32)sizeof(struct a1);\n}\n"
		const number = "\nt_u32 aa_f(void)\n{\n    return (aa_g() * 0U) + (t_u32)AA_N;\n}\n"
		const abs = "static int abs(int v)\n{\n    return (v < 0) ? 0 : v;\n}\n\nt_u32 aa_g(void)\n{\n    return (t_u32)abs(-7);\n}\n"
		for _, tc := range []struct{ label, more, priv, first, second, text string }{
			{"a static name in parentheses", "", "", inc + "\nstatic t_u32 (count);\n" + count, inc + "\nstatic t_u32 count;\n" + readCount, "both have count"},
			{"both in parentheses", "", "", inc + "\nstatic unsigned int (count);\n" + count, inc + "\nstatic unsigned int (count);\n" + readCount, "both have count"},
			{"static through a macro", above, "#define AA_LOCAL static\n", inc + "\nAA_LOCAL t_u32 count;\n" + count, inc + "\nAA_LOCAL t_u32 count;\n" + readCount, "aa_b.c of aa has count as static"},
			{"a static name that a macro makes", above, "#define AA_GLUE(a, b) a##b\n", inc + "\nstatic t_u32 AA_GLUE(aa_, count);\n\nt_u32 aa_g(void)\n{\n    AA_GLUE(aa_, count) = AA_GLUE(aa_, count) + 1U;\n    return AA_GLUE(aa_, count);\n}\n", inc + "\nstatic t_u32 aa_count;\n\nt_u32 aa_f(void)\n{\n    (void)aa_g();\n    return aa_count;\n}\n", "aa_b.c of aa has aa_count as static"},
			{"static in a function through a macro", above, "#ifdef AA_WIDE\n#define AA_KEEP static\n#else\n#define AA_KEEP\n#endif\n", "#include \"aa_cfg.h\"\n" + inc + zero, inc + "\nt_u32 aa_f(void)\n{\n    AA_KEEP t_u32 n;\n    n = 1U;\n    return n + aa_g();\n}\n", "(aa_f)"},
			{"static after an attribute", above, "", inc + "\n__attribute__((aligned(8))) static t_u32 count;\n" + count, inc + "\n__attribute__((aligned(8))) static t_u32 count;\n" + readCount, "both have count"},
			{"a static with a name of the C library", "", "", inc + "\n" + abs, "#include <stdlib.h>\n" + inc + "\nt_u32 aa_f(void)\n{\n    int (*f)(int) = &abs;\n    return (aa_g() * 0U) + (t_u32)f(-5);\n}\n", "aa_b.c of aa has abs as static"},
			{"a shared macro undefined", above, "#define AA_FAST 1\n", inc + "#undef AA_FAST\n" + zero, inc + "\nt_u32 aa_f(void)\n{\n#ifdef AA_FAST\n    return 1U + aa_g();\n#else\n    return 2U + aa_g();\n#endif\n}\n", "(aa_f)"},
			{"a pragma behind a condition", above, "", inc + "\n#pragma pack(1)\nstruct b1 { t_u8 a; t_u32 b; };\n#ifdef AA_TWO\n#pragma pack(2)\n#endif\nstruct b2 { t_u8 a; t_u32 b; };\n#ifdef AA_TWO\n#pragma pack()\n#endif\n" + zero, inc + size, "#pragma pack(1) struct a1"},
			{"a pragma in a function", above, "", inc + "\nt_u32 aa_g(void)\n{\n#pragma pack(1)\n    struct b1 { t_u8 a; t_u32 b; };\n    return (t_u32)sizeof(struct b1);\n}\n", inc + size, "#pragma pack(1) struct a1"},
			{"a header that one file configures", above, "#ifdef AA_WIDE\nenum { AA_N = 1 };\n#else\nenum { AA_N = 2 };\n#endif\n", "#include \"aa_cfg.h\"\n" + inc + zero, inc + number, "in aa.c of aa the compiler reads AA_N"},
			{"assert switched off", above, "", "#define NDEBUG\n#include <assert.h>\n" + inc + "\nt_u32 aa_g(void)\n{\n    assert(1);\n    return 0U;\n}\n", "#include <assert.h>\n" + inc + "\nt_u32 aa_f(void)\n{\n    t_u32 n = 0U;\n    assert((n = n + 1U) != 0U);\n    return n + aa_g();\n}\n", "(aa_f)"},
			{"a macro of a system header", above, "", "#include <float.h>\n" + inc + zero, inc + "#ifndef DBL_DIG\n#define DBL_DIG 6\n#endif\n\nt_u32 aa_f(void)\n{\n    return (t_u32)DBL_DIG + aa_g();\n}\n", "(aa_f)"},
			{"a type with another tag", above, "#ifdef AA_WIDE\ntypedef struct aa_wide_s { t_u32 v[4]; } aa_val_t;\n#else\ntypedef struct aa_small_s { t_u32 v; } aa_val_t;\n#endif\n", "#include \"aa_cfg.h\"\n" + inc + zero, inc + "\nt_u32 aa_f(void)\n{\n    return (t_u32)sizeof(aa_val_t) + aa_g();\n}\n", "the compiler reads aa_val_t"},
			{"a constant of another enum", above, "#ifdef AA_WIDE\nenum aa_wide_e { AA_N = 1 };\n#else\nenum aa_small_e { AA_N = 2 };\n#endif\n", "#include \"aa_cfg.h\"\n" + inc + zero, inc + number, "the compiler reads AA_N"},
			{"a counter", above, "", inc + "\nenum { AA_G_ID = __COUNTER__ };\n" + zero, inc + "\nenum { AA_F_ID = __COUNTER__ };\n\nt_u32 aa_f(void)\n{\n    return (t_u32)AA_F_ID + aa_g();\n}\n", "(AA_F_ID)"},
			{"assert switched off behind a line number", above, "", "#define NDEBUG\n#include <assert.h>\n" + inc + "\n#line 12 \"aa_gram.y\"" + zero, "#include <assert.h>\n" + inc + "\n#line 30 \"aa_lex.l\"\nt_u32 aa_f(void)\n{\n    t_u32 n = 0U;\n    assert((n = n + 1U) != 0U);\n    return n + aa_g();\n}\n", "(aa_f)"},
			{"a newer standard", above, "#define AA_FAST 1\n", inc + "#if defined(__STDC_VERSION__) && (__STDC_VERSION__ >= 199901L)\n#undef AA_FAST\n#endif\n" + zero, inc + "\nt_u32 aa_f(void)\n{\n#ifdef AA_FAST\n    return 1U + aa_g();\n#else\n    return 2U + aa_g();\n#endif\n}\n", "(aa_f)"},
			{"a function of a header with a state", above, "static t_u32 aa_step(void)\n{\n    static t_u32 n;\n    n = n + 1U;\n    return n;\n}\n", inc + "\nt_u32 aa_g(void)\n{\n    return aa_step();\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return (aa_g() * 0U) + aa_step();\n}\n", "has aa_step as static"},
			{"an object of a header", above, "static t_u32 aa_last;\n", inc + "\nt_u32 aa_g(void)\n{\n    return ++aa_last;\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return (aa_g() * 0U) + aa_last;\n}\n", "has aa_last as static"},
			{"an object with a constant member", above, "static struct { const t_u32 max; t_u32 n; } aa_st = { 9U, 0U };\n", inc + "\nt_u32 aa_g(void)\n{\n    return ++aa_st.n;\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return (aa_g() * 0U) + aa_st.n;\n}\n", "has aa_st as static"},
			{"a pointer beside a constant", above, "static const t_u32 aa_k[2] = { 1U, 2U }, *aa_cur = aa_k;\n", inc + "\nt_u32 aa_g(void)\n{\n    return *++aa_cur;\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return (aa_g() * 0U) + *aa_cur;\n}\n", "has aa_cur as static"},
			{"a pointer to a function", above, "static t_u32 (*aa_op)(void);\n", inc + "\nt_u32 aa_g(void)\n{\n    return ((aa_op = &aa_g) == NULL) ? 1U : 0U;\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return (aa_g() * 0U) + ((aa_op == NULL) ? 1U : 2U);\n}\n", "has aa_op as static"},
			{"a static function of a shared header", above, "static t_u32 aa_min(t_u32 a, t_u32 b)\n{\n    static const t_u32 none = 0U;\n    return ((a < b) ? a : b) + none;\n}\n", inc + "\nt_u32 aa_g(void)\n{\n    return aa_min(1U, 2U);\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return aa_min(5U, 3U) + aa_g();\n}\n", ""},
			{"a static table of a shared header", above, "static const t_u32 aa_tab[2] = { 3U, 4U };\n", inc + "\nt_u32 aa_g(void)\n{\n    return aa_tab[0];\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return aa_tab[1] + aa_g();\n}\n", ""},
			{"a constant by its type, and a constant with an address", above, "typedef const t_u32 aa_cu32;\nstatic aa_cu32 aa_tab[2] = { 3U, 4U };\nstatic const t_u32 *const aa_at = &aa_tab[1];\n", inc + "\nt_u32 aa_g(void)\n{\n    return *aa_at;\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return *aa_at + aa_g();\n}\n", ""},
			{"names made from the line number", above, "#define AA_CAT_(a, b) a##b\n#define AA_CAT(a, b) AA_CAT_(a, b)\n#define AA_CHECK(e) enum { AA_CAT(aa_ct_, __LINE__) = 1 / (int)(!!(e)) }\n", inc + zero, inc + "\nAA_CHECK(sizeof(t_u32) == 4U);\nAA_CHECK(sizeof(t_u8) == 1U);\n\nt_u32 aa_f(void)\n{\n    return 1U + aa_g();\n}\n", ""},
			{"a pragma for one loop", above, "", inc + "\nt_u32 aa_g(void)\n{\n    t_u32 i;\n    t_u32 n = 0U;\n#pragma GCC unroll 4\n    for (i = 0U; i < 8U; ++i) {\n        n = n + i;\n    }\n    return n;\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return 1U + aa_g();\n}\n", ""},
			{"saved options", above, "", inc + "#pragma GCC push_options\n#pragma GCC optimize (\"O2\")\n" + zero + "#pragma GCC pop_options\n", inc + "\nt_u32 aa_f(void)\n{\n    return 1U + aa_g();\n}\n", ""},
			{"a constructor", above, "extern t_u32 aa_n;\n", inc + "\nt_u32 aa_n;\n\nstatic void aa_setup(void) __attribute__((constructor));\nstatic void aa_setup(void)\n{\n    aa_n = 9U;\n}\n\nt_u32 aa_g(void)\n{\n    return aa_n;\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return (aa_g() == 9U) ? 1U : 999U;\n}\n", ""},
			{"a constructor behind a macro", above, "#define AA_SETUP __attribute__((constructor)) static\n", inc + "\nstatic t_u32 aa_n;\nAA_SETUP void aa_setup(void)\n{\n    aa_n = 9U;\n}\n\nt_u32 aa_g(void)\n{\n    return aa_n;\n}\n", inc + "\nt_u32 aa_f(void)\n{\n    return (aa_g() == 9U) ? 1U : 999U;\n}\n", ""},
		} {
			t.Run(strings.ReplaceAll(tc.label, " ", "_"), func(t *testing.T) {
				t.Parallel()
				dir := shape{name: "aa", more: tc.more, sources: []string{"aa_b.c", "aa.c"}, files: map[string]string{
					"aa.h":      "t_u32 aa_f(void);\n",
					"aa_cfg.h":  "#ifndef AA_CFG_H\n#define AA_CFG_H\n#define AA_WIDE 1\n#endif\n",
					"aa_priv.h": "#ifndef AA_PRIV_H\n#define AA_PRIV_H\n#include \"tartarus.h\"\n" + tc.priv + "t_u32 aa_g(void);\n#endif\n",
					"aa_b.c":    tc.first,
					"aa.c":      tc.second,
					"test_aa.c": mainFor("aa", "aa_f() != 999U"),
				}}.put(t, t.TempDir())
				rule := "T-EXPORT-VERIFY"
				if tc.text == "" {
					rule = ""
				}
				exportShape(t, dir, "", false, nil).want(t, tc.label, rule, tc.text)
				exportShape(t, dir, "", true, nil).want(t, tc.label+", modular", "", "")
			})
		}
	})
	t.Run("a_slice_with_folders", func(t *testing.T) {
		dir := shape{name: "aa", sources: []string{"src/aa.c", "src/aa_b.c"}, files: map[string]string{
			"aa.h":               "t_u32 aa_f(void);\n",
			"internal/aa_priv.h": "#ifndef AA_PRIV_H\n#define AA_PRIV_H\n#include \"tartarus.h\"\nt_u32 aa_g(void);\n#endif\n",
			"src/aa.c":           "#include \"../aa.h\"\n#include \"../internal/aa_priv.h\"\n\nt_u32 aa_f(void)\n{\n    return aa_g() + 1U;\n}\n",
			"src/aa_b.c":         "#include \"../internal/aa_priv.h\"\n\nt_u32 aa_g(void)\n{\n    return 1U;\n}\n",
			"test_aa.c":          mainFor("aa", "aa_f() == 2U"),
		}}.put(t, t.TempDir())
		exportShape(t, dir, "", false, nil).want(t, "amalgamated", "", "")
		exportShape(t, dir, "", true, nil).want(t, "modular", "", "")
	})
	t.Run("macro_of_a_second_public_header", func(t *testing.T) {
		root := t.TempDir()
		bb := counter("bb")
		bb.more = above + `,"generated":[{"tool":"x","version":"1","inputs":["bb_in.txt"],"outputs":["bb_tab.h"],"command":"x"}]`
		bb.files["bb_in.txt"] = "x\n"
		bb.files["bb_tab.h"] = "#ifndef BB_TAB_H\n#define BB_TAB_H\n#include \"tartarus.h\"\n#define BB_MAX 4U\nt_u32 bb_top(void);\n#endif /* BB_TAB_H */\n"
		bb.files["bb.c"] += "\nt_u32 bb_top(void)\n{\n    return BB_MAX;\n}\n"
		bb.files["bb.c"] = strings.Replace(bb.files["bb.c"], "\"bb.h\"\n", "\"bb.h\"\n#include \"bb_tab.h\"\n", 1)
		bb.put(t, root)
		dir := shape{name: "cc", more: above, deps: `["../bb"]`, sources: []string{"cc.c"}, files: map[string]string{
			"cc.h":      "t_u32 cc_f(void);\n",
			"cc.c":      "#include \"cc.h\"\n#include \"bb_tab.h\"\n\nt_u32 cc_f(void)\n{\n    return bb_top() + BB_MAX;\n}\n",
			"test_cc.c": mainFor("cc", "cc_f() == 8U"),
		}}.put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "amalgamated", "", "")
	})
	t.Run("carriage_returns", func(t *testing.T) {
		s := counter("aa")
		s.files["aa.c"] = strings.ReplaceAll(s.files["aa.c"], "\n", "\r\n")
		dir := s.put(t, t.TempDir())
		for _, modular := range both {
			exportShape(t, dir, "", modular, nil).want(t, label(modular), "", "")
		}
	})

	t.Run("assembly_of_another_lane", func(t *testing.T) {
		dir := shape{name: "aa", sources: []string{"aa.c", "aa_add.x86_64.S"}, files: map[string]string{
			"aa.h":            "t_u32 aa_add(t_u32 a);\nt_u32 aa_twice(t_u32 a);\n",
			"aa.c":            "#include \"aa.h\"\n\nt_u32 aa_twice(t_u32 a)\n{\n    return aa_add(aa_add(a));\n}\n",
			"aa_add.x86_64.S": asmText("x86_64", "aa_add", "    leal 1(%rdi), %eax\n    ret\n"),
			"test_aa.c":       mainFor("aa", "aa_twice(1U) == 3U"),
		}}.put(t, t.TempDir())
		for _, modular := range both {
			exportShape(t, dir, "", modular, nil).want(t, label(modular), "", "")
			for _, lane := range []string{"dos16", "dos32", "win-llp64-mingw", "i386-gcc"} {
				r := exportShape(t, dir, lane, modular, nil)
				r.want(t, lane+" "+label(modular), "T-EXPORT-ASM", "aa_add")
				if left, _ := os.ReadDir(r.out); len(left) > 0 {
					t.Errorf("%s %s: a refused export left %d files", lane, label(modular), len(left))
				}
			}
		}
	})
	t.Run("assembly_of_one_name_in_two_slices", func(t *testing.T) {
		root := t.TempDir()
		dep := func(name, add string) shape {
			return shape{name: name, sources: []string{"add.x86_64.S"}, files: map[string]string{
				name + ".h":           "t_u32 " + name + "_next(void);\n",
				"add.x86_64.S":        asmText("x86_64", name+"_next", "    movl $"+add+", %eax\n    ret\n"),
				"test_" + name + ".c": mainFor(name, name+"_next() != 0U"),
			}}
		}
		dep("aa", "1").put(t, root)
		dep("bb", "2").put(t, root)
		dir := sum("").put(t, root)
		for _, modular := range both {
			exportShape(t, dir, "", modular, nil).want(t, label(modular), "T-EXPORT-ASM", "called add")
		}
	})
	t.Run("assembly_that_calls_assembly", func(t *testing.T) {
		root := t.TempDir()
		shape{name: "dd", sources: []string{"inc.sparc.S"}, files: map[string]string{
			"dd.h": "t_u32 dd_inc(t_u32 a);\n", "inc.sparc.S": asmText("sparc", "dd_inc", "    retl\n    add %o0, 1, %o0\n"),
			"test_dd.c": mainFor("dd", "dd_inc(1U) == 2U"),
		}}.put(t, root)
		dir := shape{name: "ee", deps: `["../dd"]`, sources: []string{"ee.c", "ee.twice.sparc.S", "ee.once.sparc.S"}, files: map[string]string{
			"ee.h":             "t_u32 ee_twice(t_u32 a);\nt_u32 ee_once(t_u32 a);\nt_u32 ee_all(t_u32 a);\n",
			"ee.c":             "#include \"ee.h\"\n#include \"dd.h\"\n\nt_u32 ee_all(t_u32 a)\n{\n    return ee_twice(ee_once(a));\n}\n",
			"ee.twice.sparc.S": asmText("sparc", "ee_twice", "    save %sp, -96, %sp\n    call dd_inc\n    mov %i0, %o0\n    ret\n    restore %o0, 0, %o0\n"),
			"ee.once.sparc.S":  asmText("sparc", "ee_once", "    retl\n    add %o0, 1, %o0\n"),
			"test_ee.c":        mainFor("ee", "ee_all(1U) == 3U"),
		}}.put(t, root)
		for _, modular := range both {
			r := exportShape(t, dir, "sparc-user", modular, nil)
			r.want(t, label(modular), "", "")
			for _, f := range []string{"asm/inc.sparc.S", "inc_asm.S", "ee.twice_asm.S", "ee.once_asm.S"} {
				if !r.has(f) {
					t.Errorf("%s: the export has no %s", label(modular), f)
				}
			}
			if r.plan.Compile == nil || r.plan.Compile.Lane != "sparc-user" || len(r.plan.Compile.Files) == 0 {
				t.Errorf("%s: the lane's compiler does not read the C: %+v", label(modular), r.plan.Compile)
			}
		}
	})
	t.Run("assembly_that_calls_C", func(t *testing.T) {
		root := t.TempDir()
		counter("dd").put(t, root)
		dir := shape{name: "ee", deps: `["../dd"]`, sources: []string{"ee.c", "ee_go.x86_64.S"}, files: map[string]string{
			"ee.h":           "t_u32 ee_go(void);\nt_u32 ee_all(void);\n",
			"ee.c":           "#include \"ee.h\"\n#include \"dd.h\"\n\nt_u32 ee_all(void)\n{\n    return ee_go() + dd_next();\n}\n",
			"ee_go.x86_64.S": asmText("x86_64", "ee_go", "    jmp dd_next\n"),
			"test_ee.c":      mainFor("ee", "ee_all() == 3U"),
		}}.put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "amalgamated", "T-EXPORT-ASM", "dd_next")
		exportShape(t, dir, "", true, nil).want(t, "modular", "", "")
	})
	t.Run("assembly_that_names_C", func(t *testing.T) {
		for _, tc := range []struct{ label, lane, machine, body, name string }{
			{"an address in data", "", "x86_64", "    movq .Lp(%rip), %rax\n    jmp *%rax\n    .section .data.rel.ro,\"aw\"\n.Lp: .quad dd_next\n    .text\n", "dd_next"},
			{"a word of SPARC data", "sparc-user", "sparc", "    sethi %hi(.Lp), %g1\n    ld [%g1 + %lo(.Lp)], %g1\n    jmp %g1\n    nop\n    .section .data.rel.ro,\"aw\"\n.Lp: .word dd_next\n    .text\n", "dd_next"},
			{"a macro", "sparc-user", "sparc", "#define TARGET dd_next\n    mov %o7, %g1\n    call TARGET\n    mov %g1, %o7\n", "dd_next"},
			{"a comment", "", "x86_64", "    movl $1, %eax  # like dd_next\n    ret\n", ""},
			{"a SPARC comment", "sparc-user", "sparc", "    retl  ! like dd_next\n    mov 1, %o0\n", ""},
		} {
			root := t.TempDir()
			counter("dd").put(t, root)
			file := "ee_go." + tc.machine + ".S"
			dir := shape{name: "ee", deps: `["../dd"]`, sources: []string{"ee.c", file}, files: map[string]string{
				"ee.h":      "t_u32 ee_go(void);\nt_u32 ee_all(void);\n",
				"ee.c":      "#include \"ee.h\"\n#include \"dd.h\"\n\nt_u32 ee_all(void)\n{\n    return ee_go() + dd_next();\n}\n",
				file:        asmText(tc.machine, "ee_go", tc.body),
				"test_ee.c": mainFor("ee", "ee_all() != 0U"),
			}}.put(t, root)
			rule := ""
			if tc.name != "" {
				rule = "T-EXPORT-ASM"
			}
			exportShape(t, dir, tc.lane, false, nil).want(t, tc.label, rule, tc.name)
			exportShape(t, dir, tc.lane, true, nil).want(t, tc.label+", modular", "", "")
		}
	})
	t.Run("assembly_of_the_arch_tree", func(t *testing.T) {
		dir := shape{name: "aa", sources: []string{"aa.c"}, files: map[string]string{
			"aa.h": "t_u32 t_cycles_lo(void);\nt_u32 aa_now(void);\n",
			"aa.c": "#include \"aa.h\"\n\nt_u32 aa_now(void)\n{\n    return t_cycles_lo();\n}\n", "test_aa.c": mainFor("aa", "aa_now() == aa_now() || 1"),
		}, more: `,"tree_sources":["arch/linux/t_os_sys.x86_64.S"],"source_when":{"arch/linux/t_os_sys.x86_64.S":{"asm_arch":"x86_64"}}`}.put(t, t.TempDir())
		exportShape(t, dir, "", false, nil).want(t, "as written", "", "")
		exportShape(t, dir, "", false, func(out string) error {
			f, err := os.OpenFile(filepath.Join(out, AsmDir, "t_os_sys.x86_64.S"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			_, werr := f.WriteString("    ret\n")
			return errors.Join(werr, f.Close())
		}).want(t, "edited", "T-EXPORT-VERIFY", "not the file Tartarus ships")
	})

	two := func(between string) shape {
		return shape{name: "aa", sources: []string{"aa.c"}, files: map[string]string{
			"aa.h":      "t_u32 aa_f(t_u32 a);\nt_u32 aa_g(t_u32 a);\n",
			"aa.c":      "#include \"aa.h\"\n\nt_u32 aa_f(t_u32 a)\n{\n    return a;\n}\n\n" + between + "t_u32 aa_g(t_u32 a)\n{\n    return a + 1U;\n}\n",
			"test_aa.c": mainFor("aa", "aa_f(1U) == 1U"),
		}}
	}
	t.Run("comment_like_a_mark", func(t *testing.T) {
		exportShape(t, two("/* --- helpers --- */\n\n").put(t, t.TempDir()), "", false, nil).want(t, "a heading", "", "")
		exportShape(t, two("/* --- aa.c --- */\n\n").put(t, t.TempDir()), "", false, nil).want(t, "the mark itself", "T-EXPORT-VERIFY", "there twice")
	})
	t.Run("text_changed_after_the_export", func(t *testing.T) {
		dir := two("/* two */\n").put(t, t.TempDir())
		swap := func(from, to string) func(string) error { return swapIn("aa.c", from, to) }
		exportShape(t, dir, "", false, swap("t_u32 aa_g(t_u32 a)\n{\n    return a + 1U;\n}\n", "")).want(t, "a function is gone", "T-EXPORT-VERIFY", "lost this text of aa: aa.c: t_u32 aa_g(t_u32 a)")
		r := exportShape(t, dir, "", false, swap("/* two */\n", "// a C99 comment\n/* two */\n"))
		if text := r.unit(t, "aa/aa.c"); !strings.Contains(text, "// a C99 comment") {
			t.Errorf("Layer 1 does not see the added comment:\n%s", text)
		}
	})
	t.Run("tests_in_a_folder", func(t *testing.T) {
		s := two("")
		s.test = "tests/test_aa.c"
		s.files["tests/test_aa.c"] = "#include \"../aa.h\"\n#include \"helper.h\"\n" + strings.TrimPrefix(mainFor("aa", "aa_f(1U) == WANT"), "#include \"aa.h\"\n")
		s.files["tests/helper.h"] = "#ifndef HELPER_H\n#define HELPER_H\nenum { WANT = 1 };\n#endif /* HELPER_H */\n"
		delete(s.files, "test_aa.c")
		dir := s.put(t, t.TempDir())
		for _, modular := range both {
			r := exportShape(t, dir, "", modular, nil)
			r.want(t, label(modular), "", "")
			if len(r.plan.Programs) != 1 {
				t.Errorf("%s: %d tests built", label(modular), len(r.plan.Programs))
			}
		}
	})
	t.Run("function_that_returns_a_struct", func(t *testing.T) {
		root := t.TempDir()
		shape{name: "aa", sources: []string{"aa.c"}, files: map[string]string{
			"aa.h":      "struct aa_pair { t_u32 x; };\n\nstruct aa_pair aa_make(t_u32 a);\n",
			"aa.c":      "#include \"aa.h\"\n\nstruct aa_pair aa_make(t_u32 a)\n{\n    struct aa_pair p;\n    p.x = a;\n    return p;\n}\n",
			"test_aa.c": mainFor("aa", "aa_make(1U).x == 1U"),
		}}.put(t, root)
		dir := shape{name: "cc", deps: `["../aa"]`, sources: []string{"cc.c"}, files: map[string]string{
			"cc.h":      "t_u32 cc_f(void);\n",
			"cc.c":      "#include \"cc.h\"\n#include \"aa.h\"\n\nt_u32 cc_f(void)\n{\n    struct aa_pair p;\n    p = aa_make(3U);\n    return p.x;\n}\n",
			"test_cc.c": mainFor("cc", "cc_f() == 3U"),
		}}.put(t, root)
		exportShape(t, dir, "", false, nil).want(t, "amalgamated", "", "")
	})
	t.Run("static_checks_stay", func(t *testing.T) {
		s := two("")
		s.more = `,"static_checks":[{"expr":"sizeof(t_u32) == 4U","why":"a test of the exporter"}]`
		dir := s.put(t, t.TempDir())
		for _, modular := range both {
			r := exportShape(t, dir, "", modular, nil)
			r.want(t, label(modular), "", "")
			if text := r.unit(t, "aa/"+contract.ManifestFilename); !strings.Contains(text, "sizeof(t_u32) == 4U") {
				t.Errorf("%s: Layer 1 gets no static_checks:\n%s", label(modular), text)
			}
		}
	})
}
