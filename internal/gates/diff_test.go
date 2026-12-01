package gates

import "testing"

func TestExtractDiffLinesAndRunDiffExec(t *testing.T) {
	out := "boot\r\nT_DIFF:step1=10\r\nT_DIFF:step2=-3\r\nT_DOS_EXIT:0\r\n"
	lines := ExtractDiffLines(out)
	if len(lines) != 2 || lines[0] != "T_DIFF:step1=10" || lines[1] != "T_DIFF:step2=-3" {
		t.Fatalf("unexpected diff lines: %+v", lines)
	}

	pass := RunDiffExec([]TraceResult{
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, ExitCode: 0, DiffLines: lines},
		{Gate: "L2-dos", Arch: "dos16", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:step1=10", "T_DIFF:step2=-3"}},
		{Gate: "L3-sparc-leon3", Arch: "sparc32-leon3", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:step1=10", "T_DIFF:step2=-3"}},
	})
	if pass.Gate.Status != "pass" || len(pass.Diags) != 0 {
		t.Fatalf("expected diff pass, got: %+v", pass)
	}

	fail := RunDiffExec([]TraceResult{
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:msb=4"}},
		{Gate: "L3-sparc-leon3", Arch: "sparc32-leon3", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:msb=1"}},
	})
	if fail.Gate.Status != "fail" || len(fail.Diags) != 1 || fail.Diags[0].RuleID != "T-L4-DIFF-DIVERGENCE" {
		t.Fatalf("expected T-L4-DIFF-DIVERGENCE, got: %+v", fail)
	}
}
