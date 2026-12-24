package gates

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestMergeProgramOutputs (CP 7.13b): one program's result is returned
// unchanged; several fold into one gate whose diagnostics carry the
// program's name; no program selected skips the gate.
func TestMergeProgramOutputs(t *testing.T) {
	one := gateOutput{Gate: diag.GateResult{Name: "L4-gcc-O2", Status: statusRan, Summary: "ok", DurationMs: 7}}
	if got := mergeProgramOutputs("L4-gcc-O2", []testProgram{{}}, []gateOutput{one}); !reflect.DeepEqual(got, one) {
		t.Fatalf("one program changed: %+v", got.Gate)
	}
	lone := mergeProgramOutputs("L2-dos", []testProgram{{label: "test_a.c"}}, []gateOutput{{
		Gate:  diag.GateResult{Name: "L2-dos", Status: diag.StatusFail, Summary: "dos16 exited 1"},
		Diags: []diag.Diagnostic{{Message: "boom"}},
	}})
	if lone.Gate.Summary != "test_a.c: dos16 exited 1" || lone.Diags[0].Message != "[test_a.c] boom" {
		t.Fatalf("lone labelled program: %+v", lone)
	}
	if got := mergeProgramOutputs("L2-dos", nil, nil); len(got.seen) != 0 || planOf([]string{"program:a"}, "").concluded("L2-dos", func() gateOutput { return got }).Gate.Status != diag.StatusFail {
		t.Fatalf("no program: %+v", got)
	}
	progs := []testProgram{{label: "test_a.c"}, {label: "test_b.c", exit: 3, declared: true}}
	fail := gateOutput{
		Gate:     diag.GateResult{Name: "L4-gcc-O2", Status: diag.StatusFail, Summary: "exited 1, test_exit expects 3", DurationMs: 5},
		Diags:    []diag.Diagnostic{testExitDiagnostic("L4-gcc-O2", "gcc", progs[1], 1, "")},
		RunClass: diag.FaultTestFailure,
	}
	got := mergeProgramOutputs("L4-gcc-O2", progs, []gateOutput{one, fail})
	if got.Gate.Status != diag.StatusFail || got.RunClass != diag.FaultTestFailure || got.Gate.DurationMs != 12 {
		t.Fatalf("merged fail: %+v", got)
	}
	if !strings.HasPrefix(got.Gate.Summary, "1 of 2 test programs failed: test_b.c: exited 1") {
		t.Errorf("summary %q", got.Gate.Summary)
	}
	if len(got.Diags) != 1 || got.Diags[0].RuleID != "T-TEST-EXIT" || got.Diags[0].File != "test_b.c" ||
		!strings.HasPrefix(got.Diags[0].Message, "[test_b.c] Test program test_b.c ended with status 1; test_exit expects 3.") {
		t.Errorf("diags %+v", got.Diags)
	}
	pass := mergeProgramOutputs("L4-gcc-O2", progs, []gateOutput{one, one})
	if pass.Gate.Status != statusRan || pass.Gate.Summary != "2 test programs: test_a.c: ok; test_b.c: ok" {
		t.Errorf("merged pass: %+v", pass.Gate)
	}
	if testExitMismatch(progs[0], 1) || !testExitMismatch(progs[1], 0) || testExitMismatch(progs[1], 3) {
		t.Error("testExitMismatch: only a declared status can mismatch")
	}
}

// TestRunDiffExecPrograms (CP 7.13b): traces compare only within their
// program; a program that ran on one lane is compared with nothing, not
// with another program; a divergence names its program.
func TestRunDiffExecPrograms(t *testing.T) {
	t.Setenv("TARTARUS_CORE_BIN", filepath.Join(t.TempDir(), "absent"))
	same := []string{"T_DIFF:a=1"}
	ok := RunDiffExec([]TraceResult{
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, DiffLines: same, Program: "test_a.c"},
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, ExitCode: 3, DiffLines: []string{"T_DIFF:s=3"}, Program: "test_b.c"},
		{Gate: "L2-dos", Arch: "dos16", Ran: true, DiffLines: same, Program: "test_a.c"},
		{Gate: "L3-sparc-user", Arch: "sparc32", Ran: true, ExitCode: 3, DiffLines: []string{"T_DIFF:s=3"}, Program: "test_b.c"},
	}, nil)
	if ok.Gate.Status != statusRan || len(ok.Diags) != 0 {
		t.Fatalf("per-program diff: %+v", ok)
	}
	if !strings.Contains(ok.Gate.Summary, "test_a.c:") || !strings.Contains(ok.Gate.Summary, "test_b.c:") {
		t.Errorf("summary names no program: %q", ok.Gate.Summary)
	}
	lone := RunDiffExec([]TraceResult{
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, DiffLines: same, Program: "test_a.c"},
		{Gate: "L2-dos", Arch: "dos16", Ran: true, DiffLines: same, Program: "test_a.c"},
		{Gate: "L3-sparc-user", Arch: "sparc32", Ran: true, ExitCode: 3, DiffLines: []string{"T_DIFF:s=3"}, Program: "test_b.c"},
	}, nil)
	if lone.Gate.Status != statusRan || !strings.Contains(lone.Gate.Summary, "compared with nothing") {
		t.Errorf("lone program: %+v", lone.Gate)
	}
	bad := RunDiffExec([]TraceResult{
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, DiffLines: same, Program: "test_a.c"},
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, ExitCode: 3, DiffLines: []string{"T_DIFF:s=3"}, Program: "test_b.c"},
		{Gate: "L3-sparc-user", Arch: "sparc32", Ran: true, ExitCode: 3, DiffLines: []string{"T_DIFF:s=4"}, Program: "test_b.c"},
	}, nil)
	if bad.Gate.Status != diag.StatusFail || len(bad.Diags) != 1 || !strings.HasPrefix(bad.Diags[0].Message, "[test_b.c] ") {
		t.Errorf("divergence: %+v", bad)
	}
}

// TestGateTestPrograms (CP 7.13b): the gates' view of the fixture: labelled
// absolute paths, the halting program only on posix lanes, and one
// unlabelled program (the files and names of before) for a one-test slice.
func TestGateTestPrograms(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "test_programs_ok")
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	posix := testPrograms(dir, m, lanes.LaneX8664GCC)
	if len(posix) != 2 || posix[0].label != "test_tp.c" || posix[1].label != "test_tp_halt.c" ||
		posix[1].exit != 3 || !posix[1].declared || posix[1].tests[0] != filepath.Join(dir, "test_tp_halt.c") {
		t.Fatalf("x86_64-gcc programs: %+v", posix)
	}
	if dos := testPrograms(dir, m, lanes.LaneDOS16); len(dos) != 1 || dos[0].label != "test_tp.c" {
		t.Fatalf("dos16 programs: %+v", dos)
	}
	if got := selectedTestPaths(dir, m, lanes.LaneWinLLP64MinGW); len(got) != 1 {
		t.Errorf("mingw tests: %v", got)
	}
	single := &contract.Manifest{SchemaVersion: 2, Mode: contract.ModeGreenfield, Tests: []string{"test_x.c"}}
	if p := testPrograms("/s", single, lanes.LaneX8664GCC); len(p) != 1 || p[0].label != "" || p[0].declared || progSuffix(0) != "" {
		t.Errorf("single program: %+v", p)
	}
}
