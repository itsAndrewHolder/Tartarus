package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
)

// TestNoFormalNeverPasses (CP 7.12a): check --no-formal is never a pass and
// exits non-zero even when every gate the runner returns passes; it writes
// no attempt, bypasses the gate cache (so nothing is stored or replayed),
// sends the flag to the runner, and refuses the combinations it cannot mean.
func TestNoFormalNeverPasses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "t_os")
	if out, err := exec.Command("cp", "-a", "../../core/t_os", dir).CombinedOutput(); err != nil {
		t.Fatalf("copy slice: %v %s", err, out)
	}
	stateBefore, _ := os.ReadFile(filepath.Join(dir, contract.StateFilename))

	var gotArgs []string
	var gotBypass bool
	calls := 0
	origEnsure, origRun := ensureImage, runCheckGatesFn
	t.Cleanup(func() { ensureImage, runCheckGatesFn = origEnsure, origRun })
	ensureImage = func(context.Context, string, io.Writer) error { return nil }
	runCheckGatesFn = func(_ context.Context, _ string, _ string, m *contract.Manifest, _ []docker.DepMount, args []string, bypass bool) (diag.Report, error) {
		calls++
		gotArgs, gotBypass = args, bypass
		// A runner that ignored the flag and proved everything: the host
		// must still refuse to call it a pass.
		return diag.Report{Status: diag.StatusPass, Phase: diag.PhaseVerify, Slice: m.Name, Gates: []diag.GateResult{
			{Name: "L1-tartarus-lint", Status: diag.StatusPass},
			{Name: "L5-cbmc", Status: diag.StatusPass, Summary: "VERIFICATION SUCCESSFUL"},
		}}, nil
	}

	stdout := os.Stdout
	devnull, _ := os.Open(os.DevNull)
	os.Stdout = devnull
	code := cmdCheck([]string{dir, "--no-formal", "--json", "--image", "tartarus:test"})
	os.Stdout = stdout
	devnull.Close()

	if code == 0 {
		t.Fatal("check --no-formal exited 0")
	}
	if calls != 1 || !slices.Contains(gotArgs, "--no-formal") || gotArgs[0] != "verify" {
		t.Fatalf("runner args %v (calls %d): want verify ... --no-formal", gotArgs, calls)
	}
	if !gotBypass {
		t.Fatal("--no-formal must bypass the gate cache (no read, no store)")
	}
	stateAfter, _ := os.ReadFile(filepath.Join(dir, contract.StateFilename))
	if string(stateAfter) != string(stateBefore) {
		t.Fatalf("--no-formal wrote the state file:\n%s", stateAfter)
	}

	rep := diag.Report{Status: diag.StatusPass, Gates: []diag.GateResult{{Name: "L5-cbmc", Status: diag.StatusPass,
		AssertProperties: map[string]diag.AssertProperty{"aaaaaaaa": {Status: diag.StatusPass}}}}}
	deferNoFormal(&rep)
	if rep.Status == diag.StatusPass || rep.Gates[0].Status != diag.StatusSkipped || rep.Gates[0].Summary != gates.NoFormalSummary || rep.Gates[0].AssertProperties != nil {
		t.Fatalf("deferNoFormal left a pass: %+v", rep)
	}
	rep = diag.Report{Status: diag.StatusPass}
	deferNoFormal(&rep)
	if rep.Status != diag.StatusSkipped || len(rep.Gates) != 1 || rep.Gates[0].Name != "L5-cbmc" {
		t.Fatalf("a report without L5 must gain a deferred L5: %+v", rep)
	}

	for _, bad := range [][]string{
		{dir, "--no-formal", "--phase", "contract"},
		{dir, "--no-formal", "--only", "L5-cbmc"},
		{dir, "--no-formal", "--only", "L2-dos"},
		{dir, "--no-formal", "--fast"},
	} {
		if got := cmdCheck(bad); got != 2 {
			t.Errorf("cmdCheck(%v) = %d, want 2 (usage error)", bad, got)
		}
	}
	if calls != 1 {
		t.Fatalf("a refused combination reached the runner (%d calls)", calls)
	}
}
