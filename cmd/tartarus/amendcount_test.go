package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

// freshBudget sets the spent amendments of a copied slice: the lock records n
// and the state file is removed. It edits the lock file directly, because
// contract.WriteLock refuses to lower a count.
func freshBudget(t *testing.T, dir string, n int) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, contract.StateFilename)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	lf, err := contract.LoadLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf.SetAmendments(n)
	data, err := json.MarshalIndent(lf, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, contract.LockFilename), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runCommandJSON runs a command that prints one JSON report on stdout.
func runCommandJSON(t *testing.T, cmd func([]string) int, args ...string) (int, diag.Report) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	code := cmd(args)
	os.Stdout = stdout
	w.Close()
	raw, _ := io.ReadAll(r)
	r.Close()
	var rep diag.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatalf("report: %v\n%s", err, raw)
	}
	return code, rep
}

// TestAmendBudgetSurvivesDeletedState (CP 9.13a): on 2026-12-21 a deleted
// .tartarus-state.json reset 94 amendment budgets. With the count in the lock
// a slice at its limit is still refused, before any sandbox runs.
func TestAmendBudgetSurvivesDeletedState(t *testing.T) {
	dir := copyOsCheckSlice(t)
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	freshBudget(t, dir, m.MaxAmendments)
	lockBefore, err := os.ReadFile(filepath.Join(dir, contract.LockFilename))
	if err != nil {
		t.Fatal(err)
	}
	origEnsure, origSandbox := ensureImage, amendSandboxFn
	t.Cleanup(func() { ensureImage, amendSandboxFn = origEnsure, origSandbox })
	ensureImage = func(context.Context, string, io.Writer) error {
		t.Error("a refused amendment asked for the image")
		return nil
	}
	amendSandboxFn = func(context.Context, string, string, []docker.DepMount, ...string) (diag.Report, error) {
		t.Error("a refused amendment ran the sandbox")
		return diag.Report{Status: diag.StatusPass}, nil
	}

	code, rep := runAmendJSON(t, dir)
	if code == 0 || rep.Status != diag.StatusAbortAndEscalate || !hasRule(rep, "T-L0-CIRCUIT-BREAKER") {
		t.Fatalf("want T-L0-CIRCUIT-BREAKER, got exit %d %s: %+v", code, rep.Status, rep.Diagnostics)
	}
	if rep.Amendments != m.MaxAmendments || rep.MaxAmendments != m.MaxAmendments {
		t.Fatalf("report says %d/%d, want %d/%d", rep.Amendments, rep.MaxAmendments, m.MaxAmendments, m.MaxAmendments)
	}
	if !hasRule(rep, "T-L0-STATE") {
		t.Fatalf("want a warning about the missing state file: %+v", rep.Diagnostics)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, contract.LockFilename)); string(after) != string(lockBefore) {
		t.Fatal("a refused amendment changed the lock")
	}

	// A lock that does not parse hides its count: refused, not started over.
	if err := os.WriteFile(filepath.Join(dir, contract.LockFilename), []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, rep := runAmendJSON(t, dir); code == 0 || !hasRule(rep, "T-L0-LOCK") {
		t.Fatalf("want T-L0-LOCK on an unreadable lock, got exit %d: %+v", code, rep.Diagnostics)
	}
}

// TestContractPhaseKeepsAmendmentCount (CP 9.13a): re-running the contract
// phase on a locked slice keeps its count, a first lock records what the state
// file has logged, and an unreadable lock is refused.
func TestContractPhaseKeepsAmendmentCount(t *testing.T) {
	dir := copyOsCheckSlice(t)
	freshBudget(t, dir, 7)
	origEnsure, origSandbox := ensureImage, contractSandboxFn
	t.Cleanup(func() { ensureImage, contractSandboxFn = origEnsure, origSandbox })
	ensureImage = func(context.Context, string, io.Writer) error { return nil }
	contractSandboxFn = func(context.Context, string, string, []docker.DepMount, ...string) (diag.Report, error) {
		return diag.Report{Status: diag.StatusPass, Phase: diag.PhaseContract, Slice: "t_os"}, nil
	}
	lock := filepath.Join(dir, contract.LockFilename)
	relock := func(want int) {
		t.Helper()
		if code, rep := runCommandJSON(t, cmdCheck, dir, "--phase", "contract", "--json", "--image", "tartarus:test"); code != 0 {
			t.Fatalf("contract phase: exit %d: %+v", code, rep.Diagnostics)
		}
		lf, err := contract.LoadLock(dir)
		if err != nil || lf.AmendmentsSpent == nil || *lf.AmendmentsSpent != want {
			t.Fatalf("amendments_spent: %+v %v, want %d", lf, err, want)
		}
	}
	relock(7)

	// A lock from before CP 9.13a, then no lock at all: the count comes from
	// the state file, 0 when that is new too.
	if err := contract.SaveState(dir, &contract.State{Amendments: []contract.Amendment{{Reason: "a"}, {Reason: "b"}, {Reason: "c", Mechanical: true}}}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(lock)
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(string(raw), "  \"amendments_spent\": 7,\n", "", 1)
	if old == string(raw) {
		t.Fatal("the count was not found in the lock")
	}
	if err := os.WriteFile(lock, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	relock(2)
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	relock(2)
	for _, p := range []string{lock, filepath.Join(dir, contract.StateFilename)} {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	relock(0)

	if err := os.WriteFile(lock, []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, rep := runCommandJSON(t, cmdCheck, dir, "--phase", "contract", "--json", "--image", "tartarus:test"); code == 0 || !hasRule(rep, "T-L0-LOCK") {
		t.Fatalf("want T-L0-LOCK on an unreadable lock, got exit %d: %+v", code, rep.Diagnostics)
	}
}

// TestImagePullReportCarriesCount (CP 9.13a): a report that stops at the image
// names the spent count too.
func TestImagePullReportCarriesCount(t *testing.T) {
	dir := copyOsCheckSlice(t)
	freshBudget(t, dir, 11)
	origEnsure := ensureImage
	t.Cleanup(func() { ensureImage = origEnsure })
	ensureImage = func(context.Context, string, io.Writer) error { return errors.New("no such image") }
	for _, phase := range []string{"contract", "verify"} {
		code, rep := runCommandJSON(t, cmdCheck, dir, "--phase", phase, "--json", "--image", "tartarus:test")
		if code == 0 || rep.Amendments != 11 || rep.MaxAmendments == 0 {
			t.Fatalf("%s: exit %d, amendments %d/%d: %+v", phase, code, rep.Amendments, rep.MaxAmendments, rep.Diagnostics)
		}
	}
}

// TestCheckReportsLockedCount (CP 9.13a): check shows the lock's count when
// the state file is gone, here on a slice whose contract has drifted.
func TestCheckReportsLockedCount(t *testing.T) {
	dir := copyOsCheckSlice(t)
	freshBudget(t, dir, 11)
	f, err := os.OpenFile(filepath.Join(dir, "t_os.h"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("/* drift */\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	origEnsure := ensureImage
	t.Cleanup(func() { ensureImage = origEnsure })
	ensureImage = func(context.Context, string, io.Writer) error { return nil }
	code, rep := runCommandJSON(t, cmdCheck, dir, "--json", "--image", "tartarus:test")
	if code == 0 || rep.Amendments != 11 {
		t.Fatalf("exit %d, amendments %d, want a drift failure that counts 11: %+v", code, rep.Amendments, rep.Diagnostics)
	}
}

// TestCommittedLocksCarryCount (CP 9.13a): every contract lock in the tree
// records its spent amendments, within its manifest's limit. A lock without
// the count would let a deleted state file reset the budget again.
func TestCommittedLocksCarryCount(t *testing.T) {
	n := 0
	for _, top := range []string{"core", "examples", "testdata"} {
		err := filepath.WalkDir(filepath.Join("..", "..", top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() != contract.LockFilename {
				return err
			}
			n++
			dir := filepath.Dir(p)
			lf, err := contract.LoadLock(dir)
			if err != nil {
				t.Errorf("%s: %v", dir, err)
				return nil
			}
			if lf.AmendmentsSpent == nil {
				t.Errorf("%s: the lock records no amendments_spent", dir)
				return nil
			}
			raw, err := os.ReadFile(filepath.Join(dir, contract.ManifestFilename))
			if err != nil {
				t.Errorf("%s: %v", dir, err)
				return nil
			}
			var limit struct {
				MaxAmendments *int `json:"max_amendments"`
			}
			if err := json.Unmarshal(raw, &limit); err != nil {
				t.Errorf("%s: %v", dir, err)
				return nil
			}
			most := contract.DefaultMaxAmendments
			if limit.MaxAmendments != nil && *limit.MaxAmendments != 0 {
				most = *limit.MaxAmendments
			}
			if *lf.AmendmentsSpent > most {
				t.Errorf("%s: %d amendments spent, limit %d", strings.TrimPrefix(dir, "../../"), *lf.AmendmentsSpent, most)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if n < 100 {
		t.Fatalf("found %d contract locks, want the tree's 100 or more", n)
	}
}
