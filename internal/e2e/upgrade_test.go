package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

var (
	bin040Once sync.Once
	bin040Path string
	bin040Err  error
	// bin040Wrapped is bin040Path behind the run's sandbox-slot wrapper.
	bin040Wrapped string
)

// TestMain sets up the E2E run (CP 7.19b: sandbox slots, the binary
// wrapper, shared fixtures; run_test.go) and removes it after the package's
// tests, with the 0.4.0 CLI build directory: that was left in the system
// temp dir (RAM-backed on many hosts) by every e2e run, about 10 MB each
// (found 2026-12-11).
func TestMain(m *testing.M) {
	if err := setupE2ERun(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e run setup:", err)
		teardownE2ERun()
		os.Exit(1)
	}
	code := m.Run()
	teardownE2ERun()
	// Only the directory tartarus040() created (its MkdirTemp prefix).
	if dir := filepath.Dir(bin040Path); bin040Path != "" && strings.HasPrefix(filepath.Base(dir), "tartarus040-") {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}

// tartarus040 builds a 0.4.0-labelled CLI once (CP 3.12: version skew is
// judged against the ldflags-aware main.Version).
func tartarus040(t *testing.T, root string) string {
	t.Helper()
	bin040Once.Do(func() {
		dir, err := os.MkdirTemp("", "tartarus040-*")
		if err != nil {
			bin040Err = err
			return
		}
		bin040Path = filepath.Join(dir, "tartarus040")
		cmd := exec.Command("go", "build", "-ldflags", "-X main.Version=v0.4.0", "-o", bin040Path, "./cmd/tartarus")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			bin040Err = err
			t.Logf("%s", out)
			return
		}
		if e2eRun.perProc {
			// CP 7.19b: its sandboxes take a slot like the main binary's. Only
			// in process mode (CP 8.27b): at container start internal/docker
			// takes the slot, and a wrapper held a second one, idle, for as
			// long as the check queued for its own.
			bin040Wrapped, bin040Err = slotWrapper(bin040Path, "tartarus040")
		}
	})
	if bin040Err != nil {
		t.Fatalf("build 0.4.0 binary: %v", bin040Err)
	}
	if bin040Wrapped != "" {
		return bin040Wrapped
	}
	return bin040Path
}

// ringbufCopy copies examples/ringbuf with its committed v0.3 lock
// (copyDir drops lock files).
func ringbufCopy(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "ringbuf")
	copyDir(t, fixture(root, "examples", "ringbuf"), dir)
	b, err := os.ReadFile(fixture(root, "examples", "ringbuf", contract.LockFilename))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, contract.LockFilename), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func treeHash(t *testing.T, dir string) string {
	t.Helper()
	var names []string
	if err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			names = append(names, p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		b, _ := os.ReadFile(n)
		sum := sha256.Sum256(b)
		h.Write([]byte(n + "\x00" + hex.EncodeToString(sum[:]) + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func runUpgrade(t *testing.T, bin, dir string, extra ...string) (int, string) {
	t.Helper()
	args := append([]string{"upgrade", dir, "--to", "0.4.0"}, extra...)
	out, err := exec.Command(bin, args...).CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, string(out)
}

// TestUpgradeE2E (CP 3.12): on a copy of examples/ringbuf, the dry run writes
// nothing and prints the manifest, stamp and lock changes; --apply migrates
// and re-pins; the copy verifies with a 0.4.0-labelled binary with the
// amendment budget unchanged; a second --apply reports no changes; the v0.3
// slice itself fails T-L0-VERSION-SKEW on that binary first.
func TestUpgradeE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	_, image, root := requireE2E(t)
	bin := tartarus040(t, root)
	dir := ringbufCopy(t, root)

	code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
	if code == 0 {
		t.Fatalf("a v0.3 slice must skew on a 0.4.0 CLI:\n%s", raw)
	}
	assertFinding(t, rep, planted{"L0-version", "T-L0-VERSION-SKEW", "tartarus.json", 0, `^slice ringbuf targets Tartarus .* older than this CLI`})

	h0 := treeHash(t, dir)
	code, out := runUpgrade(t, bin, dir)
	if code != 0 || treeHash(t, dir) != h0 {
		t.Fatalf("dry run must write nothing (exit %d):\n%s", code, out)
	}
	for _, want := range []string{"dry run, nothing written", "manifest tartarus.json", "stamp    ringbuf.c", "lock     .tartarus-lock.json", "+/* @tartarus-file version=0.4.0 schema=2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("dry run lacks %q:\n%s", want, out)
		}
	}
	if code, out = runUpgrade(t, bin, dir, "--apply"); code != 0 {
		t.Fatalf("apply failed:\n%s", out)
	}
	if code, out = runUpgrade(t, bin, dir, "--apply"); code != 0 || !strings.Contains(strings.ToLower(out), "no changes") {
		t.Fatalf("second apply must report no changes:\n%s", out)
	}
	code, rep, raw = runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
	if code != 0 || rep.Status != diag.StatusPass {
		t.Fatalf("upgraded slice must verify with the 0.4.0 binary:\n%s", raw)
	}
	committed, err := contract.LoadLock(fixture(root, "examples", "ringbuf"))
	if err != nil {
		t.Fatal(err)
	}
	if spent := contract.CountAmendments(committed, &contract.State{}).Spent; rep.Amendments != spent {
		t.Fatalf("the upgrade must neither spend nor reset the amendment budget, got %d, committed %d", rep.Amendments, spent)
	}
}

// TestUpgradeRefusesModifiedTest (CP 3.12): a locked test changed beyond its
// stamp line makes upgrade exit non-zero and leave every file untouched.
func TestUpgradeRefusesModifiedTest(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	_, _, root := requireE2E(t)
	bin := tartarus040(t, root)
	dir := ringbufCopy(t, root)
	p := filepath.Join(dir, "test_ringbuf.c")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(b, []byte("/* laundered */\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	h0 := treeHash(t, dir)
	code, out := runUpgrade(t, bin, dir, "--apply")
	if code == 0 || treeHash(t, dir) != h0 {
		t.Fatalf("upgrade must refuse and write nothing (exit %d):\n%s", code, out)
	}
	if !strings.Contains(out, "does not match its lock") {
		t.Fatalf("refusal must say why:\n%s", out)
	}
}

// TestUpgradeStampOnly (CP 3.12): when the header and test change only by
// the stamp line, upgrade re-locks: the new lock verifies, every non-stamp
// byte of each locked file is unchanged, and the state logs one mechanical
// amendment.
func TestUpgradeStampOnly(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	_, _, root := requireE2E(t)
	bin := tartarus040(t, root)
	dir := ringbufCopy(t, root)
	orig := map[string][]byte{}
	for _, f := range []string{"ringbuf.h", "test_ringbuf.c"} {
		orig[f], _ = os.ReadFile(filepath.Join(dir, f))
	}
	if code, out := runUpgrade(t, bin, dir, "--apply"); code != 0 {
		t.Fatalf("apply failed:\n%s", out)
	}
	for f, before := range orig {
		after, _ := os.ReadFile(filepath.Join(dir, f))
		_, rest, _ := strings.Cut(string(before), "\n")
		want := "/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */\n" + rest
		if string(after) != want {
			t.Fatalf("%s must change by exactly its stamp line:\n%s", f, after)
		}
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.VerifyLock(dir, m); err != nil {
		t.Fatalf("re-pinned lock must verify: %v", err)
	}
	st, err := contract.LoadState(dir)
	if err != nil || len(st.Amendments) != 1 || !st.Amendments[0].Mechanical || st.BudgetedAmendments() != 0 {
		t.Fatalf("want one mechanical amendment, got %+v %v", st, err)
	}
}
