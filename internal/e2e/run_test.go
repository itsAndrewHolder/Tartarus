package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
)

// CP 7.19b: the E2E run. Independent tests run in parallel; what bounds the
// run is the sandbox containers, so one run-wide semaphore caps them: a slot
// is held by every tartarus invocation (through a wrapper the tests get as
// their binary; one invocation runs its sandboxes one after another) and by
// every container a test starts itself. Waiting for a slot happens before
// the process starts, so it never counts against a sandbox deadline.
//
// TARTARUS_E2E_CONTAINERS sets the cap: default 2 (Andrew 2026-12-12, CP
// 7.19b: 1239 s to 752 s, same verdicts), at most maxSandboxSlots of the host
// budget (1 on a host too small to split). Above 1 the island and the memory
// budget are split between the slots, so the caps of all live sandboxes
// still fit what scripts/host-bounded.sh allows; 1 keeps the full sandbox.
//
// Shared fixtures (core slices and fixtures that more than one test copies)
// are copied once into the run directory, read-only, with their committed
// locks; tests copy from there, so every test sees the same snapshot even if
// the tree changes during the run.

// ContainersEnv sets the run's sandbox cap; DefaultSlots applies when unset.
const (
	ContainersEnv = "TARTARUS_E2E_CONTAINERS"
	DefaultSlots  = 2
)

// minSlotCPUs and minSlotMemory are the smallest sandbox a split slot gets.
const (
	minSlotCPUs         = 4
	minSlotMemory int64 = 4 << 30
)

var e2eRun struct {
	dir      string // run directory (removed by TestMain)
	slots    string // slot lock files
	n        int    // slot count
	bin      string // slot wrapper around TARTARUS_BIN
	fixtures string // shared fixtures, at their repo-relative paths
}

// sharedFixtures are copied once per run (CP 7.19b): each is copied by more
// than one test.
var sharedFixtures = []string{
	"core/t_os", "core/t_u64", "core/t_f64",
	"core/t_page", "core/t_page_policy", "core/t_spill",
	"core/t_cscan", "core/t_json", "core/t_sha256", "core/t_lock",
	"examples/ringbuf", "testdata/negprobe_ok",
}

// maxSandboxSlots is the most sandboxes the host budget holds at once, each
// at least minSlotCPUs and minSlotMemory; never below 1.
func maxSandboxSlots(b envcfg.Budget) int {
	n := b.CPUs / minSlotCPUs
	if b.MemoryBytes > 0 {
		if m := int((b.MemoryBytes - envcfg.HostScopeMemory) / minSlotMemory); m < n {
			n = m
		}
	}
	return max(n, 1)
}

// sandboxSlots reads the cap: default DefaultSlots, clamped to [1, max].
func sandboxSlots(v string, maxSlots int) (int, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return min(DefaultSlots, max(maxSlots, 1)), nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s=%q: want a positive count", ContainersEnv, v)
	}
	return min(n, maxSlots), nil
}

// setupE2ERun prepares the run when TARTARUS_E2E=1; it is a no-op otherwise.
func setupE2ERun() error {
	if os.Getenv("TARTARUS_E2E") != "1" {
		return nil
	}
	budget := envcfg.HostBudget()
	maxN := maxSandboxSlots(budget)
	n, err := sandboxSlots(os.Getenv(ContainersEnv), maxN)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("flock"); err != nil {
		return fmt.Errorf("the E2E sandbox cap needs flock(1) (util-linux): %w", err)
	}
	parent, prefix := os.Getenv("TARTARUS_CACHE_DIR"), "e2e-"
	if parent == "" {
		// Outside make verify-run: a run-* directory, swept by check's tidy if
		// a killed run leaves it (never the RAM-backed temp dir).
		parent, prefix = gates.RunCacheRoot(), "run-e2e-"
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(parent, prefix)
	if err != nil {
		return err
	}
	e2eRun.dir, e2eRun.n = dir, n
	e2eRun.slots = filepath.Join(dir, "slots")
	if err := os.MkdirAll(e2eRun.slots, 0o755); err != nil {
		return err
	}
	if strings.ContainsAny(dir, "'\n") {
		return fmt.Errorf("run directory %q has a quote or newline", dir)
	}

	if n > 1 {
		// Split the island and the memory budget between the slots, never
		// above a size already asked for.
		res := envcfg.SandboxResources()
		cpus := min(res.CPUs, budget.CPUs/n)
		mem := res.MemoryBytes
		if budget.MemoryBytes > 0 {
			mem = min(mem, (budget.MemoryBytes-envcfg.HostScopeMemory)/int64(n))
		}
		if err := os.Setenv(envcfg.SandboxCPUsEnv, strconv.Itoa(cpus)); err != nil {
			return err
		}
		if err := os.Setenv(envcfg.SandboxMemoryEnv, strconv.FormatInt(mem, 10)); err != nil {
			return err
		}
	}
	res := envcfg.SandboxResources()
	fmt.Fprintf(os.Stderr, "e2e: %d sandbox slot(s) (max %d on this host, %s), sandbox %d CPUs, %s; run dir %s\n",
		n, maxN, ContainersEnv, res.CPUs, envcfg.FormatMemory(res.MemoryBytes), dir)

	binPath := os.Getenv("TARTARUS_BIN")
	if binPath == "" {
		binPath = "../../bin/tartarus"
	}
	absBin, err := filepath.Abs(binPath)
	if err != nil {
		return err
	}
	if e2eRun.bin, err = slotWrapper(absBin, "tartarus"); err != nil {
		return err
	}

	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	root := filepath.Clean(filepath.Join(wd, "..", ".."))
	e2eRun.fixtures = filepath.Join(dir, "fixtures")
	for _, rel := range sharedFixtures {
		if err := snapshotFixture(filepath.Join(root, filepath.FromSlash(rel)), filepath.Join(e2eRun.fixtures, filepath.FromSlash(rel))); err != nil {
			return fmt.Errorf("shared fixture %s: %w", rel, err)
		}
	}
	return nil
}

// teardownE2ERun removes the run directory.
func teardownE2ERun() {
	if e2eRun.dir != "" {
		_ = filepath.WalkDir(e2eRun.dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
		_ = os.RemoveAll(e2eRun.dir)
	}
}

// slotWrapper writes an executable that takes a sandbox slot and then
// becomes real (exec), so the slot is held until real and every process
// that inherits the lock exits.
func slotWrapper(real, name string) (string, error) {
	if strings.ContainsAny(real, "'\n") {
		return "", fmt.Errorf("binary path %q has a quote or newline", real)
	}
	wdir := filepath.Join(e2eRun.dir, "bin", name)
	if err := os.MkdirAll(wdir, 0o755); err != nil {
		return "", err
	}
	// One slot: block on it (the kernel hands it over at once). More: one
	// waiter at a time (the queue lock) polls the slots every 50 ms; a
	// coarser poll cost about 3% of the suite in hand-off gaps.
	script := "#!/bin/sh\n" +
		"# CP 7.19b: take one E2E sandbox slot, then run the real binary.\n"
	if e2eRun.n == 1 {
		script += "exec 9>'" + e2eRun.slots + "/slot0'\n" +
			"flock 9\n" +
			"exec '" + real + "' \"$@\"\n"
	} else {
		script += "exec 8>'" + filepath.Join(e2eRun.slots, "queue") + "'\n" +
			"flock 8\n" +
			"while :; do\n" +
			"  i=0\n" +
			"  while [ \"$i\" -lt " + strconv.Itoa(e2eRun.n) + " ]; do\n" +
			"    exec 9>'" + e2eRun.slots + "'/slot$i\n" +
			"    if flock -n 9; then exec 8>&-; exec '" + real + "' \"$@\"; fi\n" +
			"    exec 9>&-\n" +
			"    i=$((i+1))\n" +
			"  done\n" +
			"  sleep 0.05\n" +
			"done\n"
	}
	w := filepath.Join(wdir, name)
	if err := os.WriteFile(w, []byte(script), 0o755); err != nil {
		return "", err
	}
	return w, nil
}

// acquireSlot takes one sandbox slot for a container the test starts itself
// (or a command that starts one outside the wrapper) and returns its release.
// Without a run (no TARTARUS_E2E setup) it takes nothing.
func acquireSlot(t *testing.T) func() {
	t.Helper()
	if e2eRun.slots == "" {
		return func() {}
	}
	if e2eRun.n == 1 {
		f, err := os.OpenFile(filepath.Join(e2eRun.slots, "slot0"), os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		return func() { _ = f.Close() }
	}
	q, err := os.OpenFile(filepath.Join(e2eRun.slots, "queue"), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err := syscall.Flock(int(q.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	for {
		for i := 0; i < e2eRun.n; i++ {
			f, err := os.OpenFile(filepath.Join(e2eRun.slots, "slot"+strconv.Itoa(i)), os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
				return func() { _ = f.Close() }
			}
			_ = f.Close()
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// snapshotFixture copies src (lock and ratchet kept, state dropped) to dst
// with read-only files.
func snapshotFixture(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if d.Name() == contract.StateFilename {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o444)
	})
}

// fixture returns the path a test copies a repo fixture from: the run's
// shared snapshot when it holds rel, else the repo path.
func fixture(root string, rel ...string) string {
	r := filepath.ToSlash(filepath.Join(rel...))
	if e2eRun.fixtures != "" {
		for _, s := range sharedFixtures {
			if r == s || strings.HasPrefix(r, s+"/") {
				return filepath.Join(e2eRun.fixtures, filepath.FromSlash(r))
			}
		}
	}
	return filepath.Join(root, filepath.FromSlash(r))
}

// TestSlotCap (CP 7.19b) runs six wrapped copies of a probe at once and
// checks the wrapper never lets more than the cap run together, and that a
// cap of 2 does run two at once. No Docker needed.
func TestSlotCap(t *testing.T) {
	if _, err := exec.LookPath("flock"); err != nil {
		t.Skip("flock(1) not installed")
	}
	saved := e2eRun
	t.Cleanup(func() { e2eRun = saved })
	for _, n := range []int{1, 2} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			dir := t.TempDir()
			e2eRun.dir, e2eRun.n = dir, n
			e2eRun.slots = filepath.Join(dir, "slots")
			if err := os.MkdirAll(e2eRun.slots, 0o755); err != nil {
				t.Fatal(err)
			}
			probe := filepath.Join(dir, "probe")
			act := filepath.Join(dir, "active")
			script := "#!/bin/sh\nmkdir -p '" + act + "'\n: > '" + act + "'/$$\n" +
				"ls '" + act + "' | wc -l >> '" + dir + "/seen'\nsleep 0.3\nrm '" + act + "'/$$\n"
			if err := os.WriteFile(probe, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			w, err := slotWrapper(probe, "probe")
			if err != nil {
				t.Fatal(err)
			}
			var cmds []*exec.Cmd
			for i := 0; i < 6; i++ {
				c := exec.Command(w)
				if err := c.Start(); err != nil {
					t.Fatal(err)
				}
				cmds = append(cmds, c)
			}
			// An in-process holder takes a slot too and keeps the cap.
			release := acquireSlot(t)
			release()
			for _, c := range cmds {
				if err := c.Wait(); err != nil {
					t.Fatal(err)
				}
			}
			raw, err := os.ReadFile(filepath.Join(dir, "seen"))
			if err != nil {
				t.Fatal(err)
			}
			peak := 0
			for _, f := range strings.Fields(string(raw)) {
				v, _ := strconv.Atoi(f)
				peak = max(peak, v)
			}
			if peak > n || peak < n {
				t.Fatalf("cap %d: peak %d running together (samples %q)", n, peak, strings.Fields(string(raw)))
			}
		})
	}
}

// TestSandboxSlots (CP 7.19b): the cap's default, its clamp to the host
// budget and the refused values; and the budget's slot count.
func TestSandboxSlots(t *testing.T) {
	for _, c := range []struct {
		v       string
		max     int
		want    int
		wantErr bool
	}{
		{"", 3, 2, false}, {"", 1, 1, false}, {"1", 3, 1, false}, {"3", 3, 3, false},
		{"9", 3, 3, false}, {" 2 ", 3, 2, false}, {"0", 3, 0, true}, {"-1", 3, 0, true}, {"x", 3, 0, true},
	} {
		got, err := sandboxSlots(c.v, c.max)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("sandboxSlots(%q, %d) = %d, %v; want %d, err %v", c.v, c.max, got, err, c.want, c.wantErr)
		}
	}
	for _, c := range []struct {
		cpus int
		mem  int64
		want int
	}{
		{12, 17 << 30, 3}, // this host: 12-CPU island, 27 GiB less the 10 GiB reserve
		{4, 8 << 30, 1},   // a small CI runner keeps one full sandbox
		{16, 0, 4},        // memory unknown: CPUs decide
		{2, 64 << 30, 1},
	} {
		if got := maxSandboxSlots(envcfg.Budget{CPUs: c.cpus, MemoryBytes: c.mem}); got != c.want {
			t.Errorf("maxSandboxSlots(%d CPUs, %d B) = %d, want %d", c.cpus, c.mem, got, c.want)
		}
	}
}
