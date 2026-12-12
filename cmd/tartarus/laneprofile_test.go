package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

func copyOsCheckSlice(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("cp", "-a", "../../core/t_os", "../../core/t_u64", "../../core/t_f64", dir).CombinedOutput(); err != nil {
		t.Fatalf("copy t_os, t_u64 and t_f64: %v %s", err, out)
	}
	return filepath.Join(dir, "t_os")
}

// TestLaneProfileFlag (CP 7.13): check --lane-profile sends the profile's
// os_decl facts to the runner, bypasses the gate cache, writes no attempt
// and no assert_sites.json, names the profile in the report, and refuses
// the combinations it cannot mean or a bad profile.
func TestLaneProfileFlag(t *testing.T) {
	dir := copyOsCheckSlice(t)
	stateBefore, _ := os.ReadFile(filepath.Join(dir, contract.StateFilename))
	sitesBefore, _ := os.ReadFile(filepath.Join(dir, "assert_sites.json"))
	profile, err := filepath.Abs("../../testdata/lane_nodecl_write")
	if err != nil {
		t.Fatal(err)
	}

	var gotArgs []string
	var gotBypass bool
	calls := 0
	origEnsure, origRun := ensureImage, runCheckGatesFn
	t.Cleanup(func() { ensureImage, runCheckGatesFn = origEnsure, origRun })
	ensureImage = func(context.Context, string, io.Writer) error { return nil }
	runCheckGatesFn = func(_ context.Context, _ string, _ string, m *contract.Manifest, _ []docker.DepMount, args []string, bypass bool) (diag.Report, error) {
		calls++
		gotArgs, gotBypass = args, bypass
		return diag.Report{Status: diag.StatusPass, Phase: diag.PhaseVerify, Slice: m.Name, Gates: []diag.GateResult{
			{Name: "L4-diff-exec", Status: diag.StatusPass},
		}}, nil
	}

	out := filepath.Join(t.TempDir(), "report.json")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = f
	code := cmdCheck([]string{dir, "--lane-profile", profile, "--json", "--image", "tartarus:test"})
	os.Stdout = stdout
	f.Close()

	if calls != 1 || gotArgs[0] != "verify" || !slices.Contains(gotArgs, "--lane-profile=os_decl._exit=libc,os_decl.close=libc,os_decl.getpid=libc,os_decl.lseek=libc,os_decl.open=libc,os_decl.read=libc,os_decl.unlink=libc,os_decl.write=thunk") {
		t.Fatalf("runner args %v (calls %d)", gotArgs, calls)
	}
	if !gotBypass {
		t.Fatal("--lane-profile must bypass the gate cache")
	}
	raw, _ := os.ReadFile(out)
	var rep diag.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatalf("report: %v\n%s", err, raw)
	}
	if code != 0 || !strings.HasPrefix(rep.LaneProfile, profile+" (") || !strings.Contains(rep.LaneProfile, "os_decl.write=thunk") {
		t.Fatalf("exit %d, lane_profile %q", code, rep.LaneProfile)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, contract.StateFilename)); string(after) != string(stateBefore) {
		t.Fatal("--lane-profile wrote the state file")
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "assert_sites.json")); string(after) != string(sitesBefore) {
		t.Fatal("--lane-profile rewrote assert_sites.json")
	}

	bad := filepath.Join(t.TempDir(), "bad")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "os_decls.json"), []byte(`{"printf": "thunk"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{dir, "--lane-profile", profile, "--phase", "contract"},
		{dir, "--lane-profile", profile, "--fast"},
		{dir, "--lane-profile", bad},
		{dir, "--lane-profile", t.TempDir()},
	} {
		if got := cmdCheck(args); got != 2 {
			t.Errorf("cmdCheck(%v) = %d, want 2 (usage error)", args, got)
		}
	}
	if calls != 1 {
		t.Fatalf("a refused profile reached the runner (%d calls)", calls)
	}
}
