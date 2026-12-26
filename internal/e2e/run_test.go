package e2e

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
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
// TARTARUS_E2E_CONTAINERS sets the cap: default 3 (CP 8.21j: the whole suite
// on one commit, fresh cache each run, alone: 2 slots 811 and 763 s, 3 slots
// 673, 667 and 643 s, the same verdicts in every run; it was 2 from CP 7.19b,
// Andrew 2026-12-12: 1239 s to 752 s), at most envcfg.MaxSandboxSlots of the
// host budget (1 on a host too small to split). Each sandbox has the size a
// check takes (CP 9.13b: the same gate keys, so the run reuses what dogfood
// passed), cut further only when more slots are asked for than that size
// allows, so the caps of all live sandboxes still fit what
// scripts/host-bounded.sh allows.
//
// Shared fixtures (core slices and fixtures that more than one test copies)
// are copied once into the run directory, read-only, with their committed
// locks; tests copy from there, so every test sees the same snapshot even if
// the tree changes during the run.

// CP 7.19d: by default the slot is taken at container start inside
// internal/docker (docker.SandboxSlotDirEnv, set here for this process and
// every tartarus it runs), so a process holds a slot only while one of its
// containers runs and host phases overlap other tests' containers.
// TARTARUS_E2E_SLOT_AT=process restores the CP 7.19b wrapper (a slot around
// each tartarus process), kept for paired measurement.

// ContainersEnv sets the run's sandbox cap; DefaultSlots applies when unset.
const (
	ContainersEnv = "TARTARUS_E2E_CONTAINERS"
	DefaultSlots  = envcfg.DefaultCheckJobs
	SlotAtEnv     = "TARTARUS_E2E_SLOT_AT"
)

var e2eRun struct {
	dir      string // run directory (removed by TestMain)
	slots    string // slot lock files
	n        int    // slot count
	bin      string // slot wrapper around TARTARUS_BIN (process mode only)
	perProc  bool   // CP 7.19b mode: the slot is held around each process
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
	maxN := envcfg.MaxSandboxSlots(budget)
	n, err := sandboxSlots(os.Getenv(ContainersEnv), maxN)
	if err != nil {
		return err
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

	if err := setSandboxSize(n); err != nil {
		return err
	}
	switch at := strings.TrimSpace(os.Getenv(SlotAtEnv)); at {
	case "", "container":
		// internal/docker takes the slot before each sandbox deadline starts.
		if err := os.Setenv(docker.SandboxSlotDirEnv, e2eRun.slots); err != nil {
			return err
		}
		if err := os.Setenv(docker.SandboxSlotsEnv, strconv.Itoa(n)); err != nil {
			return err
		}
	case "process":
		e2eRun.perProc = true
		if _, err := exec.LookPath("flock"); err != nil {
			return fmt.Errorf("the process-mode E2E sandbox cap needs flock(1) (util-linux): %w", err)
		}
		for _, k := range []string{docker.SandboxSlotDirEnv, docker.SandboxSlotsEnv} {
			if err := os.Unsetenv(k); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("%s=%q: want container or process", SlotAtEnv, at)
	}
	res := envcfg.SandboxResources()
	mode := "at container start"
	if e2eRun.perProc {
		mode = "around each tartarus process"
	}
	fmt.Fprintf(os.Stderr, "e2e: %d sandbox slot(s) %s (max %d on this host, %s), sandbox %d CPUs, %s; run dir %s\n",
		n, mode, maxN, ContainersEnv, res.CPUs, envcfg.FormatMemory(res.MemoryBytes), dir)

	binPath := os.Getenv("TARTARUS_BIN")
	if binPath == "" {
		binPath = "../../bin/tartarus"
	}
	absBin, err := filepath.Abs(binPath)
	if err != nil {
		return err
	}
	if e2eRun.perProc {
		if e2eRun.bin, err = slotWrapper(absBin, "tartarus"); err != nil {
			return err
		}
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

// setSandboxSize gives this process and every tartarus it runs the size of
// one of n sandboxes. One slot keeps the size a check takes by itself.
func setSandboxSize(n int) error {
	if n <= 1 {
		return nil
	}
	res := envcfg.SandboxSplit(n)
	if err := os.Setenv(envcfg.SandboxCPUsEnv, strconv.Itoa(res.CPUs)); err != nil {
		return err
	}
	return os.Setenv(envcfg.SandboxMemoryEnv, strconv.FormatInt(res.MemoryBytes, 10))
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
// with a raw `docker run` and returns its release. Without a run (no
// TARTARUS_E2E setup) it takes nothing. A container started through
// internal/docker takes its own slot: use acquireProcessSlot there. Never
// run a child tartarus while holding this slot unless its env drops the
// slot variables (withoutSlotEnv): at a cap of 1 it would wait on itself.
func acquireSlot(t *testing.T) func() {
	t.Helper()
	if e2eRun.slots == "" {
		return func() {}
	}
	release, err := docker.AcquireSlot(context.Background(), e2eRun.slots, e2eRun.n)
	if err != nil {
		t.Fatal(err)
	}
	return release
}

// withoutSlotEnv drops the container-start slot variables from env, for a
// child whose slot the test already holds around the whole process.
func withoutSlotEnv(env []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if strings.HasPrefix(kv, docker.SandboxSlotDirEnv+"=") || strings.HasPrefix(kv, docker.SandboxSlotsEnv+"=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// acquireTwoSlots takes a second share of the computer for the one check that
// needs it, and returns the environment for that check: twice the CPUs and the
// memory, and no slot of its own. A run that has a single slot leaves the check as
// every other one. Only one test may call it: two that hold a slot each would wait
// for each other.
func acquireTwoSlots(t *testing.T) ([]string, func()) {
	t.Helper()
	if e2eRun.slots == "" || e2eRun.perProc || e2eRun.n < 2 {
		return os.Environ(), func() {}
	}
	first := acquireSlot(t)
	second := acquireSlot(t)
	size := envcfg.SandboxResources()
	return append(withoutSlotEnv(os.Environ()),
		fmt.Sprintf("%s=%d", envcfg.SandboxCPUsEnv, 2*size.CPUs),
		fmt.Sprintf("%s=%dm", envcfg.SandboxMemoryEnv, 2*size.MemoryBytes>>20)), func() { second(); first() }
}

// acquireProcessSlot is for a tartarus process run outside the wrapper, or an
// in-process internal/docker call: it takes a slot only in the CP 7.19b
// process mode; at container start (the default) internal/docker takes it,
// and taking one here too would deadlock at a cap of 1.
func acquireProcessSlot(t *testing.T) func() {
	t.Helper()
	if !e2eRun.perProc {
		return func() {}
	}
	return acquireSlot(t)
}

// slotWait is what one tool may wait for its sandbox slot on top of its own limit:
// the tests of this package start together and share three slots.
const slotWait = 20 * time.Minute

// runTool runs one image tool for at most limit, counted from its start in the
// container (internal/docker has a limit of its own, envcfg.SandboxTimeout, which
// starts there too). A clock around docker.RunToolInSandbox measures the queue
// instead, because the slot is taken inside it. A tool that was cut off, or that
// failed and said nothing, fails the test here: a probe would read its empty output
// as "no finding".
func runTool(t *testing.T, limit time.Duration, image, dir string, argv ...string) (string, string, error) {
	t.Helper()
	out, stderr, err := timedTool(limit, image, dir, argv...)
	if cutOff(err) {
		t.Fatalf("not finished %s after its start, or no slot after %s: %v\n%s", limit, slotWait, err, stderr)
	}
	if err != nil && strings.TrimSpace(out) == "" {
		t.Fatalf("no output: %v\n%s", err, stderr)
	}
	return out, stderr, err
}

func timedTool(limit time.Duration, image, dir string, argv ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), slotWait+limit)
	defer cancel()
	timed := append([]string{"timeout", "-k", "5", strconv.Itoa(int(limit / time.Second))}, argv...)
	out, stderr, err := docker.RunToolInSandbox(ctx, image, dir, timed...)
	if err != nil {
		err = fmt.Errorf("%s: %w", argv[0], err)
	}
	return out, stderr, err
}

// cutOff says whether a tool was stopped, by timeout(1) (124, or 137 when it had to
// be killed) or by a deadline on the host. A tool that something else killed, such as
// a lack of memory, ends with 137 too and counts as cut off. The tools the tests run
// have neither number as an exit code of their own.
func cutOff(err error) bool {
	var exit *exec.ExitError
	if errors.As(err, &exit) && (exit.ExitCode() == 124 || exit.ExitCode() == 137) {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded)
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

// TestToolLimit: a tool gets its limit from its own start. One that runs longer
// counts as cut off, one that ends with an error of its own does not, and a wait
// for a slot that is longer than the limit costs the tool nothing.
func TestToolLimit(t *testing.T) {
	_, image, _ := requireE2E(t)
	dir := t.TempDir()
	if _, _, err := timedTool(time.Second, image, dir, "sleep", "20"); !cutOff(err) {
		t.Errorf("a tool past its limit is not reported: %v", err)
	}
	if _, _, err := timedTool(time.Second, image, dir, "sh", "-c", "trap '' TERM; while :; do :; done"); !cutOff(err) {
		t.Errorf("a tool that had to be killed is not reported: %v", err)
	}
	if _, _, err := timedTool(time.Minute, image, dir, "sh", "-c", "exit 1"); err == nil || cutOff(err) {
		t.Errorf("a tool that failed by itself: %v", err)
	}
	if out, _, err := runTool(t, 20*time.Second, image, dir, "sh", "-c", "sleep 3; echo late"); err != nil || strings.TrimSpace(out) != "late" {
		t.Errorf("a tool within its limit: %q %v", out, err)
	}
	slots := t.TempDir()
	t.Setenv(docker.SandboxSlotDirEnv, slots)
	t.Setenv(docker.SandboxSlotsEnv, "1")
	release, err := docker.AcquireSlot(context.Background(), slots, 1)
	if err != nil {
		t.Fatal(err)
	}
	const limit = 2 * time.Second
	freed := time.AfterFunc(2*limit, release)
	defer freed.Stop()
	start := time.Now()
	out, stderr, err := timedTool(limit, image, dir, "echo", "ran")
	if err != nil || strings.TrimSpace(out) != "ran" {
		t.Errorf("the wait counted against the tool: %q %v %s", out, err, stderr)
	}
	if waited := time.Since(start); waited < 2*limit {
		t.Errorf("the tool ran after %s, before its slot was free", waited)
	}
}

// TestSandboxKeyIsTheChecks (CP 9.13b): a check started by hand (or by make
// dogfood) and one this run starts have one gate key, so the run reuses what
// the other passed. The size is set the way setupE2ERun sets it.
func TestSandboxKeyIsTheChecks(t *testing.T) {
	for _, k := range []string{envcfg.SandboxCPUsEnv, envcfg.SandboxMemoryEnv, envcfg.CheckJobsEnv} {
		t.Setenv(k, "")
	}
	dir := filepath.Join("..", "..", "examples", "ringbuf")
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := func() string {
		in, err := gates.NewCacheInput(dir, m, "sha256:one", []string{"verify"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return gates.Key(in, "layer1")
	}
	check := key()
	n, err := sandboxSlots("", envcfg.MaxSandboxSlots(envcfg.HostBudget()))
	if err != nil {
		t.Fatal(err)
	}
	if err := setSandboxSize(n); err != nil {
		t.Fatal(err)
	}
	if n > 1 && os.Getenv(envcfg.SandboxMemoryEnv) == "" {
		t.Fatal("the run set no size")
	}
	if got := key(); got != check {
		t.Errorf("one of %d sandboxes of this run (%+v) has another gate key than a check", n, envcfg.SandboxResources())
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
		{"", 3, 3, false}, {"", 4, 3, false}, {"", 2, 2, false}, {"", 1, 1, false}, {"1", 3, 1, false}, {"3", 3, 3, false},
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
		if got := envcfg.MaxSandboxSlots(envcfg.Budget{CPUs: c.cpus, MemoryBytes: c.mem}); got != c.want {
			t.Errorf("MaxSandboxSlots(%d CPUs, %d B) = %d, want %d", c.cpus, c.mem, got, c.want)
		}
	}
}
