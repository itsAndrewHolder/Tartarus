package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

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
	}, nil)
	if pass.Gate.Status != "pass" || len(pass.Diags) != 0 {
		t.Fatalf("expected diff pass, got: %+v", pass)
	}

	fail := RunDiffExec([]TraceResult{
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:msb=4"}},
		{Gate: "L3-sparc-leon3", Arch: "sparc32-leon3", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:msb=1"}},
	}, nil)
	if fail.Gate.Status != "fail" || len(fail.Diags) != 1 || fail.Diags[0].RuleID != "T-L4-DIFF-DIVERGENCE" {
		t.Fatalf("expected T-L4-DIFF-DIVERGENCE, got: %+v", fail)
	}
}

func TestRunDiffExecIgnoresGateSkip(t *testing.T) {
	t.Setenv("TARTARUS_CORE_BIN", filepath.Join(t.TempDir(), "absent"))
	m := &contract.Manifest{Env: "freestanding", Tests: []string{"first.c", "second.c"}}
	skipped, traces := RunLayer3SPARC64(context.Background(), "", m, nil)
	if skipped.Gate.Status != diag.StatusSkipped {
		t.Fatalf("expected a gate-level SPARC64 skip, got %+v", skipped)
	}
	if out := RunDiffExec(traces, nil); out.Gate.Status != diag.StatusSkipped {
		t.Fatalf("expected a skip when no program ran, got %+v", out)
	}
	traces = append(traces,
		TraceResult{Gate: "L4-gcc-O2", Arch: "linux", Program: "first.c", Ran: true},
		TraceResult{Gate: "L2-dos", Arch: "dos16", Program: "first.c", Ran: true},
		TraceResult{Gate: "L4-gcc-O2", Arch: "linux", Program: "second.c", Ran: true, ExitCode: 3},
		TraceResult{Gate: "L3-kernel", Arch: "sparc64-linux", Program: "second.c", Ran: true, ExitCode: 3},
	)
	out := RunDiffExec(traces, nil)
	if out.Gate.Status != diag.StatusPass || len(out.Diags) != 0 {
		t.Fatalf("expected both programs to match, got %+v", out)
	}
	summary := out.Gate.Summary
	if !strings.HasPrefix(summary, "2 test programs: ") || strings.Contains(summary, "(unlabelled)") ||
		!strings.Contains(summary, "first.c: matched across 2 arch targets") ||
		!strings.Contains(summary, "second.c: matched across 2 arch targets") {
		t.Fatalf("expected only the two programs in the summary, got %q", summary)
	}
}

func TestRunDiffExecWithCoreBinary(t *testing.T) {
	tmp := t.TempDir()
	fakeCore := filepath.Join(tmp, "tartarus-core")
	script := `#!/bin/sh
if [ "$1" != "diff" ]; then
  exit 2
fi
if [ "$2" != "$4" ]; then
  printf '{"match":false,"status":-2,"kind":"exit_code","ref_exit":%s,"cand_exit":%s,"ref_events":0,"cand_events":0,"mismatch_index":0,"ref_event":"","cand_event":""}\n' "$2" "$4"
  exit 1
fi
if cmp -s "$3" "$5"; then
  printf '{"match":true,"status":0,"kind":"ok","ref_exit":0,"cand_exit":0,"ref_events":1,"cand_events":1,"mismatch_index":0,"ref_event":"","cand_event":""}\n'
  exit 0
fi
printf '{"match":false,"status":-4,"kind":"mismatch","ref_exit":0,"cand_exit":0,"ref_events":1,"cand_events":1,"mismatch_index":0,"ref_event":"T_DIFF:msb=4","cand_event":"T_DIFF:msb=1"}\n'
exit 1
`
	if err := os.WriteFile(fakeCore, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TARTARUS_CORE_BIN", fakeCore)

	pass := RunDiffExec([]TraceResult{
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:a=1"}},
		{Gate: "L2-dos", Arch: "dos16", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:a=1"}},
	}, nil)
	if pass.Gate.Status != "pass" || len(pass.Diags) != 0 {
		t.Fatalf("expected core diff pass, got %+v", pass)
	}

	fail := RunDiffExec([]TraceResult{
		{Gate: "L4-gcc-O2", Arch: "linux-x86_64-gcc", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:msb=4"}},
		{Gate: "L3-sparc-leon3", Arch: "sparc32-leon3", Ran: true, ExitCode: 0, DiffLines: []string{"T_DIFF:msb=1"}},
	}, nil)
	if fail.Gate.Status != "fail" || len(fail.Diags) != 1 || fail.Diags[0].Tool != "tartarus-core" {
		t.Fatalf("expected tartarus-core divergence, got %+v", fail)
	}
}
