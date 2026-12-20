package contract

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// amendTestSlice rewrites dir's header and re-locks it, logging a budgeted
// amendment as `tartarus amend` does (logIt false: re-lock without a log
// entry, which no tool does and RepinDeps must refuse to follow).
func amendTestSlice(t *testing.T, dir, header string, logIt bool) {
	t.Helper()
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	old, err := LoadLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, m.Header), []byte(header), 0644); err != nil {
		t.Fatal(err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if !logIt {
		return
	}
	st, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.Amendments = append(st.Amendments, Amendment{
		Timestamp: time.Now().UTC().Format(time.RFC3339), Reason: "test amendment",
		PrevDigest: old.LockDigest, NewDigest: lf.LockDigest,
	})
	if err := SaveState(dir, st); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestRepinDeps (CP 8.13): a slice whose own contract is unchanged re-pins a
// dependency that amended, for free and logged; every guard refuses with
// nothing written.
func TestRepinDeps(t *testing.T) {
	t.Run("refresh", func(t *testing.T) {
		tmp := t.TempDir()
		depB := makeTestSlice(t, tmp, "dep_b", nil, true)
		dirA := makeTestSlice(t, tmp, "slice_a", []string{"../dep_b"}, true)
		amendTestSlice(t, depB, "#ifndef DEP_B_H\n#define DEP_B_H\nint dep_b_fn(void); /* amended */\n#endif\n", true)
		mA, _ := LoadManifest(dirA)
		if err := VerifyLock(dirA, mA); err == nil {
			t.Fatal("slice_a should drift after dep_b amended")
		}
		lf, moved, err := RepinDeps(dirA, "dep_b amended its header")
		if err != nil || lf == nil || len(moved) != 1 || moved[0] != "dep_b" {
			t.Fatalf("RepinDeps = %v %v %v", lf, moved, err)
		}
		if err := VerifyLock(dirA, mA); err != nil {
			t.Fatalf("VerifyLock after re-pin: %v", err)
		}
		if lf.DepRefresh == nil || strings.Join(lf.DepRefresh.Moved, ",") != "dep_b" || lf.DepRefresh.PrevLockDigest == "" {
			t.Fatalf("want the lock's dep_refresh record, got %+v", lf.DepRefresh)
		}
		if got, _ := LoadLock(dirA); got.DepRefresh == nil {
			t.Fatal("dep_refresh not written to the lock file")
		}
		st, _ := LoadState(dirA)
		if len(st.Amendments) != 1 || !st.Amendments[0].Mechanical || !st.Amendments[0].DepRefresh ||
			!strings.HasPrefix(st.Amendments[0].Reason, DepRefreshReasonPrefix+"dep_b: ") || st.BudgetedAmendments() != 0 {
			t.Fatalf("want one mechanical dep-refresh amendment, no budget spent: %+v", st.Amendments)
		}
		// Already current: nothing to do, nothing written.
		before := readFile(t, filepath.Join(dirA, StateFilename))
		lockBefore := readFile(t, filepath.Join(dirA, LockFilename))
		if lf, moved, err := RepinDeps(dirA, "again"); err != nil || lf != nil || len(moved) != 0 {
			t.Fatalf("second RepinDeps = %v %v %v", lf, moved, err)
		}
		if !bytes.Equal(before, readFile(t, filepath.Join(dirA, StateFilename))) ||
			!bytes.Equal(lockBefore, readFile(t, filepath.Join(dirA, LockFilename))) {
			t.Fatal("a no-op re-pin wrote the state or the lock")
		}
	})

	refused := func(t *testing.T, dirA, want string) {
		t.Helper()
		lock := readFile(t, filepath.Join(dirA, LockFilename))
		_, _, err := RepinDeps(dirA, "should refuse")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want refusal containing %q, got %v", want, err)
		}
		if !bytes.Equal(lock, readFile(t, filepath.Join(dirA, LockFilename))) {
			t.Fatal("a refused re-pin changed the lock")
		}
		if _, err := os.Stat(filepath.Join(dirA, StateFilename)); err == nil {
			st, _ := LoadState(dirA)
			if len(st.Amendments) != 0 {
				t.Fatalf("a refused re-pin logged %+v", st.Amendments)
			}
		}
	}

	t.Run("own_test_changed", func(t *testing.T) {
		tmp := t.TempDir()
		depB := makeTestSlice(t, tmp, "dep_b", nil, true)
		dirA := makeTestSlice(t, tmp, "slice_a", []string{"../dep_b"}, true)
		amendTestSlice(t, depB, "#ifndef DEP_B_H\n#define DEP_B_H\nint dep_b_fn(void); /* amended */\n#endif\n", true)
		if err := os.WriteFile(filepath.Join(dirA, "test_slice_a.c"), []byte("int main(void) { return 0; }\n"), 0644); err != nil {
			t.Fatal(err)
		}
		refused(t, dirA, "own contract changed")
	})

	t.Run("unlogged_dependency_move", func(t *testing.T) {
		tmp := t.TempDir()
		depB := makeTestSlice(t, tmp, "dep_b", nil, true)
		dirA := makeTestSlice(t, tmp, "slice_a", []string{"../dep_b"}, true)
		amendTestSlice(t, depB, "#ifndef DEP_B_H\n#define DEP_B_H\nint dep_b_fn(void); /* silent */\n#endif\n", false)
		refused(t, dirA, "without a logged amendment chain")
	})

	t.Run("older_rulebook", func(t *testing.T) {
		tmp := t.TempDir()
		depB := makeTestSlice(t, tmp, "dep_b", nil, true)
		dirA := makeTestSlice(t, tmp, "slice_a", []string{"../dep_b"}, true)
		lf, err := LoadLock(dirA)
		if err != nil {
			t.Fatal(err)
		}
		lf.RulebookRev = CurrentRulebookRev - 1
		if err := WriteLock(dirA, lf); err != nil {
			t.Fatal(err)
		}
		amendTestSlice(t, depB, "#ifndef DEP_B_H\n#define DEP_B_H\nint dep_b_fn(void); /* amended */\n#endif\n", true)
		refused(t, dirA, "schema, release or rulebook")
	})

	t.Run("dependency_off_its_lock", func(t *testing.T) {
		tmp := t.TempDir()
		depB := makeTestSlice(t, tmp, "dep_b", nil, true)
		dirA := makeTestSlice(t, tmp, "slice_a", []string{"../dep_b"}, true)
		if err := os.WriteFile(filepath.Join(depB, "dep_b.h"), []byte("/* tampered */\n"), 0644); err != nil {
			t.Fatal(err)
		}
		refused(t, dirA, "does not match its own lock")
	})

	t.Run("bottom_up", func(t *testing.T) {
		tmp := t.TempDir()
		depC := makeTestSlice(t, tmp, "dep_c", nil, true)
		depB := makeTestSlice(t, tmp, "dep_b", []string{"../dep_c"}, true)
		dirA := makeTestSlice(t, tmp, "slice_a", []string{"../dep_b"}, true)
		amendTestSlice(t, depC, "#ifndef DEP_C_H\n#define DEP_C_H\nint dep_c_fn(void); /* amended */\n#endif\n", true)
		// dep_b still pins the old dep_c, so slice_a cannot go first.
		refused(t, dirA, "does not match its own lock")
		if _, moved, err := RepinDeps(depB, "dep_c amended"); err != nil || len(moved) != 1 || moved[0] != "dep_c" {
			t.Fatalf("RepinDeps dep_b = %v %v", moved, err)
		}
		_, moved, err := RepinDeps(dirA, "dep_c amended, dep_b re-pinned")
		if err != nil || strings.Join(moved, ",") != "dep_c,dep_b" {
			t.Fatalf("RepinDeps slice_a = %v %v", moved, err)
		}
		mA, _ := LoadManifest(dirA)
		if err := VerifyLock(dirA, mA); err != nil {
			t.Fatalf("VerifyLock slice_a: %v", err)
		}
	})
}
