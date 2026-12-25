package gates

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// The tests of this file are the failing examples of CP 9.13h, one for each row
// of docs/v0.4.0/research/guard-holes-2026-12-22.md: a check that passed
// although its tool failed, found nothing to read or compared nothing.

// fakeTool puts one shell script in PATH under the tool's name.
func fakeTool(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	writeFakeTool(t, dir, name, "#!/bin/sh\n"+script+"\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Row 2.
func TestCppcheckWithoutResultFails(t *testing.T) {
	m := &contract.Manifest{Name: "s", Header: "s.h", Sources: []string{"s.c"}, Compliance: contract.CompliancePortable}
	for name, script := range map[string]string{
		"silent":  "exit 0",
		"rubbish": "echo hello >&2; exit 0",
		"cut":     `echo '<?xml version="1.0"?><results version="2"><errors>' >&2; exit 0`,
	} {
		t.Run(name, func(t *testing.T) {
			fakeTool(t, "cppcheck", script)
			out := layer1Gate("L1-cppcheck-misra", t.TempDir(), m, func(a *account) verdict { return runL1Cppcheck(context.Background(), a, m, []string{"s.c"}) })
			if out.Gate.Status != diag.StatusFail || len(out.Diags) != 1 || out.Diags[0].RuleID != "T-CPPCHECK-PARSE" {
				t.Errorf("gate %s, findings %+v", out.Gate.Status, out.Diags)
			}
		})
	}
}

// TestCppcheckFailsBesideADroppedFinding (CP 9.13m): a finding that a harness may
// have explains no exit code.
func TestCppcheckFailsBesideADroppedFinding(t *testing.T) {
	m := &contract.Manifest{Name: "s", Header: "s.h", Sources: []string{"s.c"}, FormalHarnesses: []string{"formal.c"}, Compliance: contract.CompliancePortable}
	finding := strings.Replace(answering, "<errors></errors>", `<errors><error id="uninitvar" severity="error" msg="why"><location file="formal.c" line="1" column="1"/></error></errors>`, 1)
	for exit, want := range map[string]string{"exit 0": "", "exit 3": "T-CPPCHECK-ERROR"} {
		dir, _ := writeFiles(t, map[string]string{"s.h": "", "s.c": "", "formal.c": ""})
		fakeTool(t, "cppcheck", finding+"\n"+exit)
		rule := ""
		layer1Gate("L1-cppcheck-misra", dir, m, func(a *account) verdict {
			v := runL1CppcheckOnce(context.Background(), a, m, harnessLabel, []string{filepath.Join(dir, "formal.c")})
			if len(v.diags) > 0 {
				rule = v.diags[0].RuleID
			}
			return v
		})
		if rule != want {
			t.Errorf("%s: %q, want %q", exit, rule, want)
		}
	}
}

// Row 3.
func TestAmendedTestThatOnlyReturnsZeroIsVacuous(t *testing.T) {
	p := filepath.Join(t.TempDir(), "t.c")
	for src, want := range map[string]bool{
		"int main(void) { int result = 0; return result; }\n":                           false,
		"int main(void) { int result = 0; f(); return (result); }\n":                    false,
		"int main(void) { return EXIT_SUCCESS; }\n":                                     false,
		"int main(void) { return 0U; }\n":                                               false,
		"int main(void) { return EXIT_FAILURE; }\n":                                     true,
		"int main(void) { int result = 1; if (f() == 1) result = 0; return result; }\n": true,
		"int main(void) { int bad = 0; if (f() != 1) { bad++; } return bad; }\n":        true,
		"int main(void) { int bad = 0; f(&bad); return bad; }\n":                        true,
		"int main(void) { return f() == 1 ? 0 : 1; }\n":                                 true,
		"int main(void) { return !ok; }\n":                                              true,
		"int main(void) { return -1; }\n":                                               true,
		"int main(void) { return (1); }\n":                                              true,
		"int main(void) { return 0 + 0; }\n":                                            false,
		"int main(void) { return 0 * 1; }\n":                                            false,
		"int main(void) { return !1; }\n":                                               false,
		"int main(void) { return (0, 0); }\n":                                           false,
		"int main(void) { return 0 ? 1 : 0; }\n":                                        false,
		"int main(void) { return '\\0'; }\n":                                            false,
		"int main(void) { return '\\x00'; }\n":                                          false,
		"int main(void) { return 0.0; }\n":                                              false,
		// CP 9.13i: a zero in a cast or an expression.
		"int main(void) { int r = 0; return r + 0; }\n":                             false,
		"int main(void) { int r = 0; return (int)r; }\n":                            false,
		"int main(void) { t_u32 r = 0U; return (int)(r); }\n":                       false,
		"int main(void) { int r = 0; return r ? 1 : 0; }\n":                         false,
		"int main(void) { int r = 0; return (int)EXIT_SUCCESS | r; }\n":             false,
		"int main(void) { t_u32 fails = 0U; fails += run(); return (int)fails; }\n": true,
		"int main(void) { int r = 0; return r + failed(); }\n":                      true,
		"int main(void) { int r = 0; return (int)EXIT_FAILURE; }\n":                 true,
		// A variable in brackets is no cast, whatever its name starts with.
		"int main(void) { int t_fails = 0; t_fails += run(); return (t_fails); }\n": true,
		"int main(void) { int t_fails = 0; run(); return (t_fails); }\n":            false,
	} {
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		if ok, err := testFileLooksNonVacuous(p); err != nil || ok != want {
			t.Errorf("%q: non-vacuous=%v err=%v, want %v", src, ok, err, want)
		}
	}
}

// Row 4.
func TestDiffExecTracesEveryHostedLane(t *testing.T) {
	for _, p := range layer4Profiles() {
		if (strings.HasSuffix(p.Gate, "-O0") || strings.HasSuffix(p.Gate, "-O2")) && !p.RecordTrace {
			t.Errorf("%s records no trace", p.Gate)
		}
	}
}

// Row 4.
func TestDiffExecLoneTraceIsNoPass(t *testing.T) {
	out := planOf([]string{"L4-gcc-O2 on linux", "L4-clang-O2 on linux"}, "").concluded(diffGate, func() gateOutput {
		return RunDiffExec([]TraceResult{{Gate: "L4-gcc-O2", Arch: "linux", Ran: true}}, nil)
	})
	if out.Gate.Status == diag.StatusPass {
		t.Fatalf("passed with nothing compared: %+v", out.Gate)
	}
}

// Row 5: the ratchet refuses a finding by its class, so the wrapper has to
// give one to a tool that did not end well.
func TestKilledToolIsNoStaticFinding(t *testing.T) {
	m := &contract.Manifest{Name: "s", Header: "s.h", Compliance: contract.CompliancePortable}
	for tool, run := range map[string]func(*account) verdict{
		"clang-tidy-20": func(a *account) verdict { return runL1ClangTidy(context.Background(), a, m, nil, "", []string{"s.c"}) },
		"cppcheck":      func(a *account) verdict { return runL1Cppcheck(context.Background(), a, m, []string{"s.c"}) },
	} {
		fakeTool(t, tool, "kill -KILL $$")
		out := layer1Gate("L1-"+tool, t.TempDir(), m, run)
		diag.FillFaultClasses(out.Diags)
		if len(out.Diags) == 0 || slices.ContainsFunc(out.Diags, func(d diag.Diagnostic) bool { return d.FaultClass != diag.FaultInfrastructure }) {
			t.Errorf("%s: findings %+v", tool, out.Diags)
		}
	}
}

// Row 6.
func TestBrownfieldSilentBaselineFails(t *testing.T) {
	dir := t.TempDir()
	bin := writeFakeTool(t, dir, "t.sh", "#!/bin/sh\nexit 0\n")
	m := &contract.Manifest{Name: "s", Mode: "brownfield", Triage: "tartarus_core", Env: "freestanding", Compliance: contract.CompliancePortable}
	rep := diag.Report{Status: diag.StatusPass}
	if out := runBrownfieldContractGate(context.Background(), dir, dir, []builtProgram{{bin: bin}}, m, &rep); out.Gate.Status != diag.StatusFail {
		t.Fatalf("a silent baseline was accepted: %+v", out.Gate)
	}
}

// Row 7.
func TestAdoptAnalyzerKilledFails(t *testing.T) {
	dir, _ := writeFiles(t, map[string]string{
		"tartarus.json":         `{"schema_version":2,"name":"a","mode":"adopted","triage":"adopted","purpose":"p","env":"hosted","concurrency":"pure","memory":"explicit_allocator","adopted":{"compdb":"compile_commands.json","test_cmd":"true"},"unverified_boundary":"all"}`,
		"compile_commands.json": `[{"directory":".","file":"a.c","arguments":["gcc","-c","a.c","-o","a.o"]}]`,
		"a.c":                   "int main(void) { return 0; }\n",
	})
	fakeTool(t, "gcc", `for a in "$@"; do [ "$a" = -fanalyzer ] && kill -KILL $$; done
while [ $# -gt 0 ]; do [ "$1" = -o ] && cp /bin/true "$2"; shift; done; exit 0`)
	rep := RunAdopt(context.Background(), dir, AdoptOptions{})
	for _, g := range rep.Gates {
		if g.Name == "adopt-gcc-analyzer" {
			if g.Status != diag.StatusFail {
				t.Fatalf("killed analyzer: %s %s", g.Status, g.Summary)
			}
			return
		}
	}
	t.Fatalf("stage not reached: %+v %+v", rep.Gates, rep.Diagnostics)
}

// Row 8.
func TestGCCAnalyzerEveryWarningCounts(t *testing.T) {
	m := &contract.Manifest{Name: "s", Compliance: "gnu11_linux", Sources: []string{"a.c"}}
	// The list that the real one writes, so that only what it says can fail it.
	const reads = `while [ $# -gt 1 ]; do [ "$1" = -MF ] && list=$2; shift; done; echo "a.o: $1" >"$list"; `
	for script, want := range map[string]string{
		reads + "exit 0": diag.StatusPass,
		reads + "echo 'a.c:3:5: warning: use of uninitialized value [CWE-457] [-Wanalyzer-use-of-uninitialized-value]' >&2; exit 0": diag.StatusFail,
		reads + "kill -KILL $$": diag.StatusFail,
		"exit 0":                diag.StatusFail, // it names no file that it read
	} {
		fakeTool(t, "gcc", script)
		if out := runL4GCCAnalyzer(context.Background(), t.TempDir(), m, nil); planOf([]string{"a.c"}, "").concluded("L4-gcc-analyzer", func() gateOutput { return out }).Gate.Status != want {
			t.Errorf("%s: %+v", script, out)
		}
	}
}

// Row 9.
func TestLSanCountsEveryReport(t *testing.T) {
	one := "==1==ERROR: LeakSanitizer: detected memory leaks\nSUMMARY: AddressSanitizer: 8 byte(s) leaked in 1 allocation(s).\n"
	many := "==2==ERROR: LeakSanitizer: detected memory leaks\nSUMMARY: AddressSanitizer: 800 byte(s) leaked in 100 allocation(s).\n"
	cut := "==3==ERROR: LeakSanitizer: detected memory leaks\n"
	for out, want := range map[string]int{one: 1, one + many: 101, one + cut: 2, "": 0} {
		if got := ParseLSanLeakCount(out); got != want {
			t.Errorf("%d leaks, want %d in %q", got, want, out)
		}
	}
}

// Rows 14 and 18 (the stack half of thread creation): the lint writes one file
// for each source, and a merge without one of them is a fault.
func TestLintMergeNeedsAFileForEverySource(t *testing.T) {
	m := &contract.Manifest{Name: "s", Header: "s.h", Sources: []string{"a.c", "b.c"},
		Concurrency: "concurrent", Env: "freestanding", Compliance: contract.CompliancePortable}
	all := map[string]string{
		"threadcreate.a.c.json": `{"tu":"a.c","sites":[]}`,
		"threadcreate.b.c.json": `{"tu":"b.c","sites":[]}`,
		"stackgraph.a.c.json":   `{"tu":"a.c","functions":[],"address_taken":[]}`,
		"stackgraph.b.c.json":   `{"tu":"b.c","functions":[],"address_taken":[]}`,
		"lockorder.a.c.json":    `{"tu":"a.c","edges":[]}`,
		"lockorder.b.c.json":    `{"tu":"b.c","edges":[]}`,
	}
	for _, missing := range []string{"", "lockorder.b.c.json", "stackgraph.b.c.json"} {
		out, _ := writeFiles(t, all)
		if missing != "" {
			if err := os.Remove(filepath.Join(out, missing)); err != nil {
				t.Fatal(err)
			}
		}
		ds, _, _ := lintFindings(out, t.TempDir(), m, cmdResult{Stdout: "[]"})
		named := slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return missing != "" && strings.Contains(d.Message, missing) })
		if named != (missing != "") {
			t.Errorf("without %q: %+v", missing, ds)
		}
	}
}

// Row 15.
func TestScanKernelFloatForms(t *testing.T) {
	for _, src := range []string{"a = 1e3;", "a = 1E+3f;", "a = .5;", "a = 2.;", "a = 2.f;",
		"a = 0x1p4;", "a = 0x1.8p-3L;", "a = 0x.8P1;", "a = 1.5;", "a = 3.0i;", "a = 1'0.5;"} {
		if len(scanKernelFloat(src)) != 1 {
			t.Errorf("%q: not seen as floating point", src)
		}
	}
	for _, src := range []string{"a = x1e3;", "a = 0x1e3;", "a = 0x1E+3;", "case 1 ... 5:", "case x ...5:",
		"a = a.b2;", "struct s v = { .x5 = 1 };", "a = 10u;", "a = 0b101;", `s = "1e3"; /* .5 */ // 2.`} {
		if h := scanKernelFloat(src); len(h) != 0 {
			t.Errorf("%q: %+v", src, h)
		}
	}
}

// Row 16.
func TestRedPhaseProgramThatNeverStarted(t *testing.T) {
	dir, _ := writeFiles(t, map[string]string{"noexec": "#!/bin/sh\nexit 1\n"})
	for _, name := range []string{"missing", "noexec"} {
		out := redPhaseProgram(context.Background(), dir, builtProgram{bin: filepath.Join(dir, name)})
		if out.Gate.Status != diag.StatusFail {
			t.Errorf("%s: %s (%s)", name, out.Gate.Status, out.Gate.Summary)
		}
	}
}

// Row 17.
func TestBuildThatNeverRanIsNoCompileFault(t *testing.T) {
	for name, res := range map[string]cmdResult{
		"missing": runCmd(context.Background(), 5*time.Second, nil, "", filepath.Join(t.TempDir(), "cc")),
		"killed":  signalRun(t, "KILL"),
	} {
		if c := buildFaultClass(res); c != diag.FaultInfrastructure {
			t.Errorf("%s: class %q", name, c)
		}
		ds := buildDiags("L4-tysan", "clang-20", "T-L4-TYSAN-COMPILE", res)
		if len(ds) == 0 || ds[len(ds)-1].FaultClass != diag.FaultInfrastructure {
			t.Errorf("%s: finding %+v", name, ds)
		}
	}
	if c := buildFaultClass(runCmd(context.Background(), 5*time.Second, nil, "", "sh", "-c", "exit 1")); c != diag.FaultCompile {
		t.Errorf("a compiler that refuses: class %q", c)
	}
}

// TestUserLaneSourcesAreReadInTheirProgram (CP 9.13h): the C bindings of t_os
// that no lane of this machine builds are read as a user's lane builds them:
// with the file that calls them and without their twins for the C library.
// Read alone, each looked like a function that nobody else uses (rule 8.7).
func TestUserLaneSourcesAreReadInTheirProgram(t *testing.T) {
	dir := filepath.Join("..", "..", "core", "t_os")
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := sliceSourcePaths(dir, m, "")
	runs := cppcheckRuns(dir, m, files)
	read := map[string]bool{}
	user := 0
	for _, r := range runs {
		in := map[string]bool{}
		for _, f := range r.files {
			read[f] = true
			in[filepath.Base(f)] = true
		}
		for f := range in {
			if twin := strings.TrimSuffix(f, "_sys.c") + "_libc.c"; strings.HasSuffix(f, "_sys.c") && in[twin] {
				t.Errorf("run %q reads %s and %s: no lane builds both", r.label, f, twin)
			}
		}
		if strings.HasPrefix(r.label, noLane) {
			user++
			for _, want := range []string{"t_os.c", "t_os_posix.c", "t_os_sys_close_sys.c"} {
				if !in[want] {
					t.Errorf("run %q lacks %s: %v", r.label, want, r.files)
				}
			}
		}
	}
	if user != 1 {
		t.Errorf("%d runs for a user's own lane, want 1", user)
	}
	for _, f := range files {
		if !read[f] {
			t.Errorf("no run reads %s", f)
		}
	}
}
