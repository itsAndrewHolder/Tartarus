package gates

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

func TestOSLeakCount(t *testing.T) {
	cases := []struct {
		name  string
		out   string
		want  int
		found bool
	}{
		{"empty", "", 0, false},
		{"only the marker", "T_OS_LEAK:2\n", 2, true},
		{"no trailing newline", "boot ok\nT_OS_LEAK:3", 3, true},
		{"serial crlf", "T_OS_LEAK:1\r\n", 1, true},
		{"serial cr only, max handles", "T_OS_LEAK:13\r\n", 13, true},
		{"surrounding spaces and cr", "  T_OS_LEAK:4  \r\n", 4, true},
		{"last matching line wins", "T_OS_LEAK:1\nT_OS_LEAK:7\nT_OS_LEAK:2\n", 2, true},
		{"a later non-matching line does not clear it", "T_OS_LEAK:2\nT_OS_LEAK:nope\n", 2, true},
		{"zero is never printed, so never read", "T_OS_LEAK:0\n", 0, false},
		{"a padded count is not the marker", "T_OS_LEAK:01\n", 0, false},
		{"not a number", "T_OS_LEAK:x\n", 0, false},
		{"space after the colon", "T_OS_LEAK: 2\n", 0, false},
		{"trailing text", "T_OS_LEAK:2 extra\n", 0, false},
		{"text before the marker (runtime-markers rule 1)", "note T_OS_LEAK:2\n", 2, true},
		{"marker on stderr after other lines", "assertion failed\nT_OS_LEAK:2\n", 2, true},
	}
	for _, c := range cases {
		n, found := osLeakCount(c.out)
		if n != c.want || found != c.found {
			t.Errorf("%s: osLeakCount(%q) = (%d, %v), want (%d, %v)", c.name, c.out, n, found, c.want, c.found)
		}
	}
}

func TestHandleLeakDiagnostic(t *testing.T) {
	cases := []struct {
		name     string
		out      string
		declared int
		want     bool
	}{
		{"clean run, nothing declared", "all good\n", 0, false},
		{"declared and matched", "T_OS_LEAK:2\n", 2, false},
		{"leak with nothing declared", "T_OS_LEAK:2\n", 0, true},
		{"printed more than declared", "T_OS_LEAK:3\n", 1, true},
		{"printed fewer than declared", "T_OS_LEAK:1\n", 3, true},
		{"declared but no marker printed", "all good\n", 2, true},
	}
	for _, c := range cases {
		d := handleLeakDiagnostic("L4-asan-ubsan", "clang-20", "test_x.c", c.out, c.declared)
		if (d != nil) != c.want {
			t.Fatalf("%s: handleLeakDiagnostic = %v, want diagnostic: %v", c.name, d, c.want)
		}
		if d == nil {
			continue
		}
		if d.RuleID != "T-L4-HANDLE-LEAK" || d.Severity != "error" || d.Gate != "L4-asan-ubsan" || d.File != "test_x.c" {
			t.Errorf("%s: unexpected diagnostic %+v", c.name, d)
		}
		if !strings.Contains(d.Message, "test_x.c") || !strings.Contains(d.Message, "open_at_halt") {
			t.Errorf("%s: message must name the program and the declaration: %q", c.name, d.Message)
		}
	}
	d := handleLeakDiagnostic("L4-asan-ubsan", "clang-20", "test_x.c", "T_OS_LEAK:2\n", 0)
	if d == nil || d.Message != "test_x.c ended with 2 t_os handle(s) still open: t_os_halt closed them (T_OS_LEAK:2); declared open_at_halt 0" {
		t.Fatalf("message = %#v", d)
	}
}

func TestJudgeKernelProgramHandleLeak(t *testing.T) {
	row, ok := lanes.Get("sparc64-kernel")
	if !ok {
		t.Skip("no sparc64-kernel lane registered in this tree")
	}
	m := &contract.Manifest{}
	prog := testProgram{label: "test_x.c", exit: 0}

	out, _ := judgeKernelProgram(m, row, prog, kernelProgResult{output: "hello\nT_OS_LEAK:2\n", exit: 0})
	if out.Gate.Status != diag.StatusFail || len(out.Diags) != 1 || out.Diags[0].RuleID != "T-L4-HANDLE-LEAK" {
		t.Fatalf("undeclared leak: got %+v", out)
	}
	if out.RunClass != diag.FaultTestFailure {
		t.Errorf("run class = %q, want %q", out.RunClass, diag.FaultTestFailure)
	}

	prog.openAtHalt = 2
	out, _ = judgeKernelProgram(m, row, prog, kernelProgResult{output: "T_OS_LEAK:2\n", exit: 0})
	if out.Gate.Status != diag.StatusPass || len(out.Diags) != 0 {
		t.Fatalf("declared 2 and printed 2: got %+v", out)
	}

	out, _ = judgeKernelProgram(m, row, prog, kernelProgResult{output: "no marker\n", exit: 0})
	if out.Gate.Status != diag.StatusFail || len(out.Diags) != 1 || out.Diags[0].RuleID != "T-L4-HANDLE-LEAK" {
		t.Fatalf("declared 2 but no marker: got %+v", out)
	}

	// A declared test_exit that is not met keeps T-TEST-EXIT: the leak judge
	// runs only for a run whose exit already matched.
	bad := testProgram{label: "test_x.c", exit: 0, declared: true}
	out, _ = judgeKernelProgram(m, row, bad, kernelProgResult{output: "T_OS_LEAK:2\n", exit: 3})
	if len(out.Diags) != 1 || out.Diags[0].RuleID != "T-TEST-EXIT" {
		t.Fatalf("exit mismatch must stay T-TEST-EXIT: got %+v", out)
	}
}

// CP 8.21a: the goto-cc pipeline (a slice that reaches assembly, such as
// t_os's posix bindings) keeps each cbmc option's value with its option.
func TestSplitAsmCBMCArgsValues(t *testing.T) {
	args := append([]string{"--c89", "-D__CPROVER__", "-Iinc", "--unwind", "34", "--bounds-check", "a.c"}, l5BalanceArgs...)
	args = append(args, "--object-bits", "12", "h.c", "--unwindset", "f.0:3")
	front, checks, inputs := splitAsmCBMCArgs(args)
	wantFront := []string{"-std=c89", "-D__CPROVER__", "-Iinc", "-Dmain=tartarus_l5_program"}
	wantChecks := []string{"--unwind", "34", "--bounds-check", "--function", "tartarus_l5_entry",
		"--object-bits", "12", "--unwindset", "f.0:3"}
	if strings.Join(front, " ") != strings.Join(wantFront, " ") {
		t.Errorf("front = %v, want %v", front, wantFront)
	}
	if strings.Join(checks, " ") != strings.Join(wantChecks, " ") {
		t.Errorf("checks = %v, want %v", checks, wantChecks)
	}
	if strings.Join(inputs, " ") != "a.c h.c" {
		t.Errorf("inputs = %v, want [a.c h.c]", inputs)
	}
}
