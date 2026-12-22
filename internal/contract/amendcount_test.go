package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setLockedAmendments records n spent amendments in dir's lock, as amend does.
func setLockedAmendments(t *testing.T, dir string, n int) *Lockfile {
	t.Helper()
	lf, err := LoadLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf.SetAmendments(n)
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	return lf
}

func wantLockedAmendments(t *testing.T, dir string, n int) {
	t.Helper()
	lf, err := LoadLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if lf.AmendmentsSpent == nil || *lf.AmendmentsSpent != n {
		t.Fatalf("lock amendments_spent = %v, want %d", lf.AmendmentsSpent, n)
	}
}

// TestAmendmentCountCarried (CP 9.13a): the mechanical re-pins keep the lock's
// amendment count, with the state file deleted too.
func TestAmendmentCountCarried(t *testing.T) {
	t.Run("repin_deps", func(t *testing.T) {
		tmp := t.TempDir()
		dep := makeTestSlice(t, tmp, "dep_b", nil, true)
		dir := makeTestSlice(t, tmp, "slice_a", []string{"../dep_b"}, true)
		setLockedAmendments(t, dir, 5)
		amendTestSlice(t, dep, "#ifndef DEP_B_H\n#define DEP_B_H\nint dep_b_fn(void); /* amended */\n#endif\n", true)
		lf, moved, err := RepinDeps(dir, "dep_b amended its header")
		if err != nil || lf == nil || len(moved) != 1 {
			t.Fatalf("RepinDeps = %v %v %v", lf, moved, err)
		}
		wantLockedAmendments(t, dir, 5)
	})
	t.Run("upgrade", func(t *testing.T) {
		dir := makeTestSlice(t, t.TempDir(), "slice_u", nil, true)
		setLockedAmendments(t, dir, 4)
		m := readFile(t, filepath.Join(dir, ManifestFilename))
		next := strings.Replace(string(m), `"tartarus_version": "0.2.0"`, `"tartarus_version": "0.4.0"`, 1)
		if next == string(m) {
			t.Fatal("the manifest edit did not apply")
		}
		lf, err := Repin(dir, "tartarus upgrade (test)", []FileChange{{Path: ManifestFilename, New: []byte(next)}})
		if err != nil || lf == nil {
			t.Fatalf("Repin = %v %v", lf, err)
		}
		wantLockedAmendments(t, dir, 4)
	})
}

// TestCountAmendments (CP 9.13a): the larger number counts, a state file
// behind the lock is named with both numbers, and the count stays outside the
// digest.
func TestCountAmendments(t *testing.T) {
	logged := func(budgeted, mechanical int) *State {
		st := &State{}
		for range budgeted {
			st.Amendments = append(st.Amendments, Amendment{Reason: "b"})
		}
		for range mechanical {
			st.Amendments = append(st.Amendments, Amendment{Reason: "m", Mechanical: true})
		}
		return st
	}
	locked := func(n int) *Lockfile {
		lf := &Lockfile{}
		lf.SetAmendments(n)
		return lf
	}
	for _, tc := range []struct {
		name  string
		lf    *Lockfile
		st    *State
		spent int
		warn  bool
	}{
		{"no lock", nil, logged(2, 1), 2, false},
		{"lock without the field", &Lockfile{}, logged(2, 0), 2, false},
		{"state file missing", locked(29), &State{}, 29, true},
		{"state file behind", locked(6), logged(1, 3), 6, true},
		{"equal", locked(3), logged(3, 9), 3, false},
		{"lock behind", locked(1), logged(3, 0), 3, false},
		{"both zero", locked(0), &State{}, 0, false},
	} {
		c := CountAmendments(tc.lf, tc.st)
		if c.Spent != tc.spent || (c.Warning() != "") != tc.warn {
			t.Errorf("%s: %+v warning %q, want spent %d, warning %t", tc.name, c, c.Warning(), tc.spent, tc.warn)
		}
	}
	if w := CountAmendments(locked(6), logged(1, 0)).Warning(); !strings.Contains(w, "records 1 ") || !strings.Contains(w, "records 6:") {
		t.Errorf("the warning must name both numbers: %q", w)
	}

	dir := makeTestSlice(t, t.TempDir(), "slice_d", nil, true)
	before, err := LoadLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	after := setLockedAmendments(t, dir, 7)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil || after.LockDigest != before.LockDigest {
		t.Fatalf("the count moved the digest or broke the lock: %v", err)
	}
}

// TestWriteLockKeepsAmendmentCount (CP 9.13a): no writer can lower or drop a
// recorded count, or replace a lock whose count it cannot read.
func TestWriteLockKeepsAmendmentCount(t *testing.T) {
	dir := makeTestSlice(t, t.TempDir(), "slice_w", nil, true)
	lf := setLockedAmendments(t, dir, 3)
	lf.SetAmendments(2)
	if err := WriteLock(dir, lf); err == nil || !strings.Contains(err.Error(), "from 3 to 2") {
		t.Fatalf("a lowered count was written: %v", err)
	}
	lf.AmendmentsSpent = nil
	if err := WriteLock(dir, lf); err == nil || !strings.Contains(err.Error(), "drop amendments_spent (3)") {
		t.Fatalf("a dropped count was written: %v", err)
	}
	wantLockedAmendments(t, dir, 3)
	lf.SetAmendments(-1)
	if err := WriteLock(t.TempDir(), lf); err == nil || !strings.Contains(err.Error(), "negative") {
		t.Fatalf("a negative count was written: %v", err)
	}

	// A write that fails leaves the old lock whole, and no temporary file.
	lf.SetAmendments(4)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	err := WriteLock(dir, lf)
	if cerr := os.Chmod(dir, 0o755); cerr != nil {
		t.Fatal(cerr)
	}
	if err == nil && os.Geteuid() != 0 {
		t.Fatal("the write into a read-only directory passed")
	}
	if err != nil {
		wantLockedAmendments(t, dir, 3)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, LockFilename+".tmp-*")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}

	for _, text := range []string{"{corrupt", `{"amendments_spent": -1}`, `{"amendments_spent": "3"}`} {
		if err := os.WriteFile(filepath.Join(dir, LockFilename), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		lf.SetAmendments(9)
		if err := WriteLock(dir, lf); err == nil || !strings.Contains(err.Error(), "unreadable lock") {
			t.Fatalf("a lock holding %s was replaced: %v", text, err)
		}
	}
}
