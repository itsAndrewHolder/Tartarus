package gates

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// The tests of this file (CP 9.13i) are about what a slice, or a tool's own
// ways, once kept out of a gate's sight: rows of the table in
// docs/v0.4.0/research/verdict-integrity-2026-12-22.md.

// sightOf runs one Layer 1 gate of tier with script in the place of its tool.
func sightOf(t *testing.T, tier, gate, tool, script string) gateOutput {
	t.Helper()
	m := &contract.Manifest{SchemaVersion: 2, Compliance: tier, Triage: "tartarus_core", Env: "hosted"}
	dir := accountSlice(t, m)
	fakeTools(t, func(name string) string {
		if name == tool {
			return script
		}
		return answering
	})
	gs, ds, _, _ := runLayer1WithReports(context.Background(), dir, m, nil)
	i := slices.IndexFunc(gs, func(g diag.GateResult) bool { return g.Name == gate })
	if i < 0 {
		t.Fatalf("%s did not run: %+v", gate, gs)
	}
	return gateOutput{Gate: gs[i], Diags: slices.DeleteFunc(ds, func(d diag.Diagnostic) bool { return d.Gate != gate })}
}

// TestTidyHasNoOptionsOfTheSlice: a .clang-tidy in a C++ slice put colour codes
// into the findings, which then had no place that anyone could read. And the
// findings in a header are asked for, in every tier.
func TestTidyHasNoOptionsOfTheSlice(t *testing.T) {
	for _, tier := range []string{contract.CompliancePortable, contract.ComplianceC99Strict, contract.ComplianceCxx17Strict} {
		out := sightOf(t, tier, "L1-clang-tidy", "clang-tidy-20", answering+`
config=
for a in "$@"; do case $a in --config=*|--config-file=*) config=$a ;; esac; done
[ -n "$config" ] || exit 9
case "$*" in *--config-file=*|*--use-color=false*) ;; *) exit 9 ;; esac
case "$*" in *--header-filter=*) ;; *) exit 9 ;; esac`)
		if out.Gate.Status != diag.StatusPass {
			t.Errorf("%s: %+v", tier, out)
		}
	}
}

// TestTidyComplaintIsHeard: clang-tidy ends with 0 also when it says that it
// left something out.
func TestTidyComplaintIsHeard(t *testing.T) {
	for line, want := range map[string]string{
		"[1/2] Processing file /s/s.c.":       diag.StatusPass,
		"17 warnings generated.":              diag.StatusPass,
		"1 warning generated.":                diag.StatusPass,
		"Suppressed 17 warnings (17 NOLINT).": diag.StatusPass,
		"Use -header-filter=.* to display errors from all non-system headers. Use -system-headers to display errors from system headers as well.": diag.StatusPass,
		"Error parsing /s/.clang-tidy: Invalid argument": diag.StatusFail,
		"LLVM ERROR: out of memory":                      diag.StatusFail,
	} {
		out := sightOf(t, contract.CompliancePortable, "L1-clang-tidy", "clang-tidy-20", answering+"\necho '"+line+"' >&2")
		if out.Gate.Status != want || want == diag.StatusFail && !strings.Contains(out.Diags[0].Message, line) {
			t.Errorf("%q: %+v, want %s", line, out, want)
		}
	}
}

// TestCppcheckRunsOutsideTheSlice: Cppcheck takes misra.py and std.cfg from the
// folder it runs in before its own.
func TestCppcheckRunsOutsideTheSlice(t *testing.T) {
	out := sightOf(t, contract.CompliancePortable, "L1-cppcheck-misra", "cppcheck", answering+`
[ -e s.c ] && exit 9
case "$*" in *--enable=*information*--check-level=exhaustive*--max-configs=*) ;; *) exit 9 ;; esac`)
	if out.Gate.Status != diag.StatusPass {
		t.Errorf("%+v", out)
	}
}

// TestCppcheckSaysWhatItLeftOut: a file without one valid configuration, or
// one that broke off, was not judged. Other notes are no finding.
func TestCppcheckSaysWhatItLeftOut(t *testing.T) {
	for id, want := range map[string]string{
		"noValidConfiguration": diag.StatusFail, "cppcheckLimit": diag.StatusFail,
		"toomanyconfigs": diag.StatusFail, "normalCheckLevelMaxBranches": diag.StatusFail,
		"checkersReport": diag.StatusPass, "missingIncludeSystem": diag.StatusPass,
	} {
		script := strings.Replace(answering, "<errors></errors>", `<errors><error id="`+id+`" severity="information" msg="why"><location file="s.c" line="1" column="1"/></error></errors>`, 1)
		if out := sightOf(t, contract.CompliancePortable, "L1-cppcheck-misra", "cppcheck", script); out.Gate.Status != want || (len(out.Diags) > 0) != (want == diag.StatusFail) {
			t.Errorf("%s: %+v, want %s", id, out, want)
		}
	}
}

// TestClangClFindingHasItsLine: clang-cl names a place as cl does, "s.c(3,5)",
// unless it is asked for clang's own way, which the parser reads.
func TestClangClFindingHasItsLine(t *testing.T) {
	m := accountTiers()["portable"]
	dir := accountSlice(t, m)
	sdk := t.TempDir()
	for _, d := range []string{"crt/include", "sdk/include/ucrt", "sdk/include/um", "sdk/include/shared"} {
		if err := os.MkdirAll(filepath.Join(sdk, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TARTARUS_MSVC_SDK_DIR", sdk)
	onlyTools(t, func(tool string) string {
		if tool != "clang-cl-20" {
			return compiles
		}
		return `case "$*" in *"/clang:-fdiagnostics-format=clang"*) echo "s.c:3:5: error: bad" >&2 ;; *) echo "s.c(3,5): error: bad" >&2 ;; esac; exit 1`
	})
	out := runWindowsLLP64Gate(context.Background(), dir, t.TempDir(), m, nil)
	if !slices.ContainsFunc(out.Diags, func(d diag.Diagnostic) bool { return d.Tool == "clang-cl" && d.File == "s.c" && d.Line == 3 }) {
		t.Errorf("%+v", out)
	}
}

// TestToolBanner: what the doctor takes for a tool's word about itself. The
// MinGW compiler of the image names no version with a dot.
func TestToolBanner(t *testing.T) {
	for said, want := range map[string]bool{
		"x86_64-w64-mingw32-gcc (GCC) 14-win32\nCopyright (C) 2024 Free Software Foundation, Inc.": true,
		"6.6.0 (cbmc-6.6.0)": true, "USAGE: tartarus-lint [options]": true, "": false, "Segmentation fault": false,
	} {
		if toolBanner.MatchString(said) != want {
			t.Errorf("%q: want %v", said, want)
		}
	}
}

// TestCompilerListsWhatItRead (CP 9.13i): the account of a compiler is the list
// that it wrote with -MF. One that says nothing and writes no list has shown
// nothing, and a file of the slice on the list that no gate for text knows is a
// finding, whatever way it came in.
func TestCompilerListsWhatItRead(t *testing.T) {
	const prelude = "\nfiles() { for f; do :; done; echo \"$f\"; }\nlist=\nfor a in \"$@\"; do case $prev in -MF) list=$a ;; esac; prev=$a; done\n[ -n \"$list\" ] || exit 0\n"
	for name, tc := range map[string]struct{ write, want string }{
		"its_file":       {`printf 'x.o: %s /usr/include/stdio.h\n' "$(files "$@")" >"$list"`, ""},
		"no_list":        {`rm -f "$list"`, "no such file"},
		"empty_list":     {`: >"$list"`, "no rule of make"},
		"another_file":   {`printf 'x.o: other.c\n' >"$list"`, "has no s.c"},
		"unknown_file":   {`printf 'x.o: %s hidden.h\n' "$(files "$@")" >"$list"`, "knows that the compiler reads hidden.h"},
		"other_name":     {`: >hidden.h; printf 'x.o: %s /proc/self/root%s/hidden.h\n' "$(files "$@")" "$PWD" >"$list"`, "knows that the compiler reads hidden.h"},
		"other_known":    {`printf 'x.o: %s /proc/self/root%s/s.h\n' "$(files "$@")" "$PWD" >"$list"`, ""},
		"unknown_joined": {`printf 'x.o: %s \\\n my\\ hidden.h\n' "$(files "$@")" >"$list"`, "knows that the compiler reads my hidden.h"},
	} {
		out := sightOf(t, contract.CompliancePortable, "L1-gcc", "gcc", "#!/bin/sh"+prelude+tc.write)
		said := ""
		for _, d := range out.Diags {
			said += d.Message + "\n"
		}
		if (out.Gate.Status == diag.StatusPass) != (tc.want == "") || !strings.Contains(said, tc.want) {
			t.Errorf("%s: %s, want %q: %s", name, out.Gate.Status, tc.want, said)
		}
	}
}

// TestCompileTimeIsForAllFiles (CP 9.13i): each file has a call of its own now,
// and all of them together still have the time that the one call had.
func TestCompileTimeIsForAllFiles(t *testing.T) {
	old := compileLimit
	defer func() { compileLimit = old }()
	const slow = "#!/bin/sh\nwhile [ $# -gt 1 ]; do [ \"$1\" = -MF ] && list=$2; shift; done\necho \"a.o: $1\" >\"$list\"\nsleep 0.1\n"
	for limit, want := range map[time.Duration]string{old: diag.StatusPass, 150 * time.Millisecond: diag.StatusFail} {
		compileLimit = limit
		dir := t.TempDir()
		files := []string{filepath.Join(dir, "a.c"), filepath.Join(dir, "b.c")}
		writeFakeTool(t, dir, "gcc", slow)
		out := newAccount("L1-gcc", dir, planOf([]string{"a.c", "b.c"}, "")).result(func(a *account) verdict {
			return a.compiled(context.Background(), "gcc", filepath.Join(dir, "gcc"), "T-GCC-ERROR", "std=c89", nil, files)
		})
		if out.Gate.Status != want {
			t.Errorf("limit %s: %s, want %s: %+v", limit, out.Gate.Status, want, out.Diags)
		}
	}
}

// TestSanitizerHookIsTheSlices (CP 9.13i): a program that defines one of the
// functions with which a sanitizer lets itself be configured is not judged.
func TestSanitizerHookIsTheSlices(t *testing.T) {
	const hook = `const char *__asan_default_%s(void) { return ""; }` + "\n"
	for name, tc := range map[string]struct {
		text string
		lost bool
	}{
		"none": {"", false}, "options": {fmt.Sprintf(hook, "options"), true}, "suppressions": {fmt.Sprintf(hook, "suppressions"), true},
		"another_name": {"const char *own(void) __asm__(\"__asan_default_options\");\nconst char *own(void) { return \"\"; }\n", true},
		"weak":         {"__attribute__((weak)) " + fmt.Sprintf(hook, "options"), true},
	} {
		dir, _ := writeFiles(t, map[string]string{"p.c": tc.text + "int main(void) { return 0; }\n"})
		bin := filepath.Join(dir, "p")
		if out, err := exec.Command("gcc", "-fsanitize=address", filepath.Join(dir, "p.c"), "-o", bin).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if lost := sanitizerMissing("asan_ubsan", bin); (len(lost) > 0) != tc.lost {
			t.Errorf("%s: %v, want a finding: %v", name, lost, tc.lost)
		}
	}
}

// TestEventsOfAHeaderCount (CP 9.13i): a test whose events are sent by a helper
// in a header of the slice does send events, one that only includes it does not.
func TestEventsOfAHeaderCount(t *testing.T) {
	const direct = "static void say(void)\n{\n    if (1) { t_emit_\\\nu32(1U, 2U); }\n}\nstatic int other(int a) { return a; }\n"
	for name, tc := range map[string]struct {
		helper, test string
		sends        bool
	}{
		"called":      {direct, "int main(void) { say(); return 0; }\n", true},
		"other":       {direct, "int main(void) { return other(0); }\n", false},
		"in_words":    {direct, "/* say() */ int main(void) { return 0; }\n", false},
		"through_two": {direct + "static void twice(void) { say(); say(); }\n", "int main(void) { twice(); return 0; }\n", true},
		"macro":       {"#define SHOW(x) \\\n    t_emit_u32(1U, (x))\n", "int main(void) { SHOW(3U); return 0; }\n", true},
		"macro_idle":  {"#define SHOW(x) t_emit_u32(1U, (x))\n", "int main(void) { return 0; }\n", false},
		"comment":     {"static void say(void) { /* t_emit_u32(1U, 2U); */ }\n", "int main(void) { say(); return 0; }\n", false},
		"attribute":   {"__attribute__((format(printf, 1, 2))) static void\nsay(int a,\n    int b)\n{ t_emit_u32(1U, 2U); }\n", "int main(void) { say(1, 2); return 0; }\n", true},
		"one_line":    {"static int a(void) { return 0; } static void b(void) { t_emit_u32(1U, 2U); }\n", "int main(void) { b(); return 0; }\n", true},
		"one_line_a":  {"static int a(void) { return 0; } static void b(void) { t_emit_u32(1U, 2U); }\n", "int main(void) { return a(); }\n", false},
		"scope":       {"extern \"C\" {\nnamespace n {\ninline void say(void) { t_emit_u32(1U, 2U); }\ninline int x(void) { return 0; }\n}\n}\n", "int main(void) { return n::x(); }\n", false},
		"scope_say":   {"namespace n {\ninline void say(void) { t_emit_u32(1U, 2U); }\n}\n", "int main(void) { n::say(); return 0; }\n", true},
		"declared":    {"static void say(void); static int x(void) { return 0; }\nstatic void say(void) { t_emit_u32(1U, 2U); }\n", "int main(void) { return x(); }\n", false},
		"table":       {direct + "static void (*tab[])(void) = { say };\n", "int main(void) { tab[0](); return 0; }\n", true},
		"table_idle":  {direct + "static void (*tab[])(void) = { say };\nstatic cb one = { say };\n", "int main(void) { return 0; }\n", false},
		"one":         {direct + "static cb one = { say };\n", "int main(void) { one.f(); return 0; }\n", true},
		"class":       {"struct say { say() { t_emit_u32(1U, 2U); } };\n", "int main(void) { return 0; }\n", true},
		"own":         {"", "int main(void) { t_emit_i32(1U, 2); return 0; }\n", true},
	} {
		dir, _ := writeFiles(t, map[string]string{"test_s.c": "#include \"help.h\"\n" + tc.test, "help.h": tc.helper})
		if got := emittingPrograms(dir, &contract.Manifest{Tests: []string{"test_s.c"}}); got["test_s.c"] != tc.sends || got[""] != tc.sends {
			t.Errorf("%s: %v, want %v", name, got, tc.sends)
		}
	}
}

// TestAdoptShowsThatTheSanitizedProgramRan (CP 9.13i): a test_cmd that builds
// the program anew, runs none, or throws its words and its status away, hides
// what the sanitizers found or that they judged nothing.
func TestAdoptShowsThatTheSanitizedProgramRan(t *testing.T) {
	for name, tc := range map[string]struct{ cmd, bad, want string }{
		"runs_it":       {"./test_kv", "", ""},
		"cannot_judge":  {"./test_kv; echo LeakSanitizer has encountered a fatal error. >$(echo $ASAN_OPTIONS | sed s/.*log_path=// | sed s/:.*//).9", "", "could not judge the program"},
		"runs_nothing":  {"true", "", "as it was built with the sanitizers"},
		"builds_it":     {"gcc kv_scan.c test_kv.c -o test_kv && ./test_kv", "", "as it was built with the sanitizers"},
		"throws_it_out": {"./test_kv 2>/dev/null || true", "volatile char *p = malloc(4);\n    p[4] = 1;\n    free((void *)p);", "runtime error: store to address"},
		"throws_a_leak": {"./test_kv >/dev/null 2>&1; true", "char *volatile p = malloc(4);\n    p = NULL;", "detected memory leaks"},
		"throws_a_free": {"./test_kv >/dev/null 2>&1; true", "char *volatile p = malloc(4);\n    free(p);\n    free(p);", "double-free"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "testdata", "adopted_kv"))); err != nil {
				t.Fatal(err)
			}
			edit := func(file, old, new string) {
				raw, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil || !strings.Contains(string(raw), old) {
					t.Fatalf("%s holds no %q: %v", file, old, err)
				}
				if err := os.WriteFile(filepath.Join(dir, file), []byte(strings.Replace(string(raw), old, new, 1)), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			edit("tartarus.json", `"test_cmd": "./test_kv"`, `"test_cmd": "`+tc.cmd+`"`)
			if tc.bad != "" {
				edit("test_kv.c", "int main(void) {\n", "int main(void) {\n    "+tc.bad+"\n")
			}
			rep := RunAdopt(context.Background(), dir, AdoptOptions{})
			i := slices.IndexFunc(rep.Gates, func(g diag.GateResult) bool { return g.Name == "adopt-sanitizers" })
			if i < 0 {
				t.Fatalf("no adopt-sanitizers: %+v", rep.Gates)
			}
			said := ""
			for _, d := range rep.Diagnostics {
				if d.Gate == "adopt-sanitizers" {
					said += d.Message + "\n"
				}
			}
			if (rep.Gates[i].Status == diag.StatusPass) != (tc.want == "") || !strings.Contains(said, tc.want) {
				t.Errorf("%+v, want %q: %s", rep.Gates[i], tc.want, said)
			}
		})
	}
}

// TestProofNamesItsProgram (CP 9.13i): CBMC's word that it verified something
// counts only beside a property that holds in a file that it was given.
func TestProofNamesItsProgram(t *testing.T) {
	args := []string{"--c89", "-I/s", "/s/a.c", "/tmp/w/formal_a.c", "/tmp/w/cbmc-runtime/tartarus_runtime_verify.c"}
	const end = "\n** 0 of 1 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n"
	for said, want := range map[string]bool{
		"/s/a.c function f\n[f.overflow.1] line 3 arithmetic overflow: SUCCESS\n":                                   true,
		"formal_a.c function main\n[main.assertion.1] line 3 x: SUCCESS\n":                                          true,
		"/s/b.c function f\n[f.overflow.1] line 3 arithmetic overflow: SUCCESS\n":                                   false,
		"/s/a.c function f\n<builtin-library-memcpy> function memcpy\n[memcpy.overlap.1] line 1 regions: SUCCESS\n": false,
		"/s/a.c function f\n": false,
		"":                    false,
	} {
		if got := cbmcProvedIn("** Results:\n"+said+end, args); got != want {
			t.Errorf("%q: %v, want %v", said, got, want)
		}
	}
}

// TestProofChecksTheSlice (CP 9.13m): what holds in the runtime, in the model OS or in
// a dependency says nothing of the slice, whatever its files are called. Outside Tier 0
// the one property of t_assert lies in the runtime, so there the call counts.
func TestProofChecksTheSlice(t *testing.T) {
	const (
		end     = "\n** 0 of 1 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n"
		holds   = " function f\n[f.overflow.1] line 3 arithmetic overflow: SUCCESS\n"
		runtime = "/tmp/w/cbmc-runtime/tartarus_runtime_verify.c function t_assert_fail\n[t_assert_fail.assertion.1] line 9 t_assert: SUCCESS\n"
	)
	dir := t.TempDir()
	put := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	slice := filepath.Join(dir, "slice")
	source, harness := put("slice/map.c", "int f(void) { return 1; }\n"), "int main(void) { t_assert(f() == 1); return 0; }\n"
	asserts := put("tmp/cbmc-harness/0-formal_a.c", "#line 1 \""+filepath.Join(slice, "formal_a.c")+"\"\n"+harness)
	silent := put("tmp/cbmc-harness/1-formal_b.c", "#line 1 \""+filepath.Join(slice, "formal_b.c")+"\"\n/* t_assert( */ int main(void) { return 0; }\n")
	dep, inner := filepath.Join(dir, "dep"), filepath.Join(slice, "deps", "d")
	put("dep/map.c", "int g(void) { return 1; }\n")
	put("slice/deps/d/map.c", "int g(void) { return 1; }\n")
	put("slice/map.h", "static int h(void) { return 1; }\n")
	for name, c := range map[string]struct {
		tier, said, harness string
		want                bool
	}{
		"a source":                       {contract.CompliancePortable, source + holds, silent, true},
		"a source by its name":           {contract.CompliancePortable, "map.c" + holds, silent, true},
		"a header":                       {contract.ComplianceC99Strict, filepath.Join(slice, "map.h") + holds, silent, true},
		"the harness":                    {contract.CompliancePortable, filepath.Join(slice, "formal_a.c") + holds, asserts, true},
		"the harness's copy":             {contract.CompliancePortable, asserts + holds, asserts, true},
		"the runtime":                    {contract.CompliancePortable, "", silent, false},
		"a dependency":                   {contract.CompliancePortable, filepath.Join(dep, "map.c") + holds, silent, false},
		"a dependency below the slice":   {contract.CompliancePortable, filepath.Join(inner, "map.c") + holds, silent, false},
		"the model OS":                   {contract.CompliancePortable, "/tmp/w/cbmc-os/tartarus_cbmc_os.c" + holds, silent, false},
		"C99, the harness asserts":       {contract.ComplianceC99Strict, "", asserts, true},
		"C99, a silent harness":          {contract.ComplianceC99Strict, "", silent, false},
		"Tier 0, the runtime's t_assert": {contract.CompliancePortable, "", asserts, false},
	} {
		m := &contract.Manifest{SchemaVersion: 2, Compliance: c.tier, Sources: []string{"map.c"}, FormalHarnesses: []string{"formal_a.c", "formal_b.c"},
			ResolvedDeps: []contract.ResolvedDep{{Name: "dep", Dir: dep}, {Name: "d", Dir: inner}}}
		args := []string{"--c89", "-I" + slice, source, "/tmp/w/cbmc-runtime/tartarus_runtime_verify.c", c.harness}
		if !cbmcProvedIn(runtime+end, args) {
			t.Fatal("the runtime is a file that the prover was given")
		}
		if got := checksTheSlice(runtime+c.said+end, args, slice, m); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// TestReportSaysWhatWasLeftOut (CP 9.13i): `check --fast` names the layers that
// it did not run, and the coverage the C that only other lanes build.
func TestReportSaysWhatWasLeftOut(t *testing.T) {
	m := accountTiers()["portable"]
	dir := accountSlice(t, m)
	fakeTools(t, func(string) string { return answering })
	rep := RunVerifyFast(context.Background(), dir, m, false)
	if len(rep.NotRun) == 0 || rep.NotRun[len(rep.NotRun)-1].Gate != "L0-fast-mode" {
		t.Errorf("not run: %+v", rep.NotRun)
	}
	m.Sources = append(m.Sources, "s_x87.c", "s.x86_64.S")
	if got := uncounted(dir, m, []string{filepath.Join(dir, "s.c")}); !strings.HasSuffix(got, ": s_x87.c") {
		t.Errorf("not counted: %q", got)
	}
	if got := uncounted(dir, m, []string{filepath.Join(dir, "s.c"), filepath.Join(dir, "s_x87.c")}); got != "" {
		t.Errorf("not counted: %q", got)
	}
}

// TestTargetOfTestCmd (CP 9.13i): the program that the sanitizers judge.
func TestTargetOfTestCmd(t *testing.T) {
	for cmd, want := range map[string]string{
		"./test_kv": "test_kv", "./test_kv; true": "test_kv", "build/t -v": "build/t", "LANG=C A=b ./t": "t",
		"cd build && ./t": "build/t", "cd build && make check": "a.out", "cd /x && ./t": "a.out", "../t": "a.out", "make check": "a.out", "": "a.out",
	} {
		if got := inferTargetBinaryRel(cmd); got != want {
			t.Errorf("%q: %q, want %q", cmd, got, want)
		}
	}
}
