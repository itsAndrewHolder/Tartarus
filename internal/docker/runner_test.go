package docker

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/l5timing"
)

func TestBuildSandboxArgsResourceCapsAndLabels(t *testing.T) {
	sliceDir := t.TempDir()
	depDir := t.TempDir()
	// CP 7.12a: a request above the host is clamped before it reaches Docker.
	t.Setenv(envcfg.SandboxCPUsEnv, "100000")
	t.Setenv(envcfg.SandboxMemoryEnv, "100000g")
	t.Setenv(envcfg.L5JobsEnv, "3")
	t.Setenv(envcfg.L5AssertFormEnv, "bare")
	res := envcfg.SandboxResources()
	if host := envcfg.HostResources(); res.CPUs > host.CPUs || host.MemoryBytes > 0 && res.MemoryBytes > host.MemoryBytes/2 {
		t.Fatalf("resources %+v not clamped to host %+v", res, host)
	}

	args, err := buildSandboxArgs(
		"tartarus-run-test-1",
		"tartarus:dev",
		sliceDir,
		[]DepMount{{Name: "t_json", HostDir: depDir}},
		nil,
		"verify", "--dep=t_json",
	)
	if err != nil {
		t.Fatalf("buildSandboxArgs failed: %v", err)
	}

	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--rm",
		"--init",
		"--name tartarus-run-test-1",
		"--label " + EphemeralLabel,
		"--network=none",
		"--read-only",
		"--cpus=" + strconv.Itoa(res.CPUs),
		"--memory=" + strconv.FormatInt(res.MemoryBytes, 10),
		"--memory-swap=" + strconv.FormatInt(res.MemoryBytes, 10),
		"-e " + envcfg.SandboxCPUsEnv + "=" + strconv.Itoa(res.CPUs),
		"-e " + envcfg.SandboxMemoryEnv + "=" + strconv.FormatInt(res.MemoryBytes, 10),
		"-e " + envcfg.L5JobsEnv + "=3",
		"-e " + envcfg.L5AssertFormEnv + "=bare",
		"--pids-limit=" + DefaultSandboxPidsLimit,
		"--ulimit " + NoCoreDumpUlimit,
		":/workspace/src:ro",
		":/deps/t_json:ro",
		"tartarus:dev tartarus-runner verify --dep=t_json",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in args: %s", want, joined)
		}
	}
}

func TestRunInSandboxCancelsAndRemovesContainer(t *testing.T) {
	fakeRunner(t)
	tmp := t.TempDir()
	fakeDocker := filepath.Join(tmp, "docker")
	script := "#!/bin/sh\nexec sleep 10\n"
	if err := os.WriteFile(fakeDocker, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	origBin := dockerBin
	origTimeout := sandboxTimeout
	origRm := removeContainerFn
	defer func() {
		dockerBin = origBin
		sandboxTimeout = origTimeout
		removeContainerFn = origRm
	}()

	var mu sync.Mutex
	var removed []string
	dockerBin = fakeDocker
	sandboxTimeout = 5 * time.Second
	removeContainerFn = func(cname string) error {
		mu.Lock()
		removed = append(removed, cname)
		mu.Unlock()
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := RunInSandboxRawWithDeps(ctx, "tartarus:dev", "", nil, "doctor")
	if err == nil {
		t.Fatalf("expected cancellation error, got nil")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("expected prompt cancellation, took %s", time.Since(start))
	}

	mu.Lock()
	defer mu.Unlock()
	if len(removed) == 0 || !strings.HasPrefix(removed[0], "tartarus-run-") {
		t.Fatalf("expected removeContainerFn called with tartarus-run-* name, got %v", removed)
	}
}

func TestCleanupOrphanedContainers(t *testing.T) {
	tmp := t.TempDir()
	logFile := filepath.Join(tmp, "rm.log")
	fakeDocker := filepath.Join(tmp, "docker")
	script := `#!/bin/sh
if [ "$1" = "ps" ]; then
  printf 'abc123\ndef456\n'
  exit 0
fi
if [ "$1" = "rm" ]; then
  printf '%s\n' "$*" > "` + logFile + `"
  exit 0
fi
exit 1
`
	if err := os.WriteFile(fakeDocker, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	origBin := dockerBin
	defer func() { dockerBin = origBin }()
	dockerBin = fakeDocker

	count, kept, err := CleanupOrphanedContainers(context.Background())
	if err != nil {
		t.Fatalf("CleanupOrphanedContainers failed: %v", err)
	}
	if count != 2 || kept != 0 {
		t.Fatalf("expected 2 removed containers, got %d", count)
	}
	logged, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(logged)) != "rm -f abc123 def456" {
		t.Fatalf("unexpected docker rm args: %q", string(logged))
	}
}

// TestCleanupScoped (CP 7.17a): cleanup removes only containers whose owner
// process is gone. A live owner (this test process, with its real start
// time) is kept; a dead pid, a reused pid (wrong start time), a missing or a
// malformed owner label, and an owner named as exited are removed.
func TestCleanupScoped(t *testing.T) {
	self := selfOwner()
	if strings.Contains(self, "::") || strings.HasSuffix(self, ":") {
		t.Skip("no /proc start time or PID namespace on this host")
	}
	pid, _, _ := strings.Cut(self, ":")
	// A pid above the kernel's maximum is never alive.
	ns := pidNamespace("self")
	deadOwner := "4194305:12345:" + ns
	exited := "1:999999999"
	cases := []struct {
		name, rows, exited string
		wantRm             string
		wantKept           int
	}{
		{"live_run_kept", "live1 " + self + "\ndead1 " + deadOwner + "\nreused1 " + pid + ":1:" + ns + "\nlegacy1 \nbad1 x:y\n", "",
			"rm -f dead1 reused1 legacy1 bad1", 1},
		{"exited_owner_removed", "live1 " + self + "\nmine1 " + self + "\n", self, "rm -f live1 mine1", 0},
		{"all_live_none_removed", "live1 " + self + "\nlive2 " + self + "\n", exited, "", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			logFile := filepath.Join(tmp, "rm.log")
			rowsFile := filepath.Join(tmp, "rows")
			if err := os.WriteFile(rowsFile, []byte(tc.rows), 0o600); err != nil {
				t.Fatal(err)
			}
			fakeDocker := filepath.Join(tmp, "docker")
			script := "#!/bin/sh\n" +
				"if [ \"$1\" = ps ]; then cat '" + rowsFile + "'; exit 0; fi\n" +
				"if [ \"$1\" = rm ]; then printf '%s\\n' \"$*\" > '" + logFile + "'; exit 0; fi\nexit 1\n"
			if err := os.WriteFile(fakeDocker, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			origBin := dockerBin
			defer func() { dockerBin = origBin }()
			dockerBin = fakeDocker
			var exitedOwners []string
			if tc.exited != "" {
				exitedOwners = append(exitedOwners, tc.exited)
			}
			removed, kept, err := CleanupOrphanedContainers(context.Background(), exitedOwners...)
			if err != nil {
				t.Fatal(err)
			}
			logged, _ := os.ReadFile(logFile)
			if got := strings.TrimSpace(string(logged)); got != tc.wantRm {
				t.Fatalf("docker rm = %q, want %q", got, tc.wantRm)
			}
			if wantRemoved := len(strings.Fields(tc.wantRm)) - 2; tc.wantRm != "" && removed != wantRemoved || tc.wantRm == "" && removed != 0 {
				t.Fatalf("removed %d, rm %q", removed, tc.wantRm)
			}
			if kept != tc.wantKept {
				t.Fatalf("kept %d, want %d", kept, tc.wantKept)
			}
		})
	}
}

func TestNestedOwner(t *testing.T) {
	dir := t.TempDir()
	const ns = "pid:[12345]"
	proc := filepath.Join(dir, "123")
	if err := os.MkdirAll(filepath.Join(proc, "ns"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ns, filepath.Join(proc, "ns/pid")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proc, "status"), []byte("Name: test\nNSpid: 123 7 2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stat := "123 (test name) S " + strings.Repeat("0 ", 18) + "456\n"
	if err := os.WriteFile(filepath.Join(proc, "stat"), []byte(stat), 0600); err != nil {
		t.Fatal(err)
	}
	if !ownerAlive("4194305:12345:"+initialPIDNamespace, ns) {
		t.Fatal("isolated cleanup must keep a host owner it cannot see")
	}
	if !nestedOwnerAlive(dir, "2", "456", ns) || nestedOwnerAlive(dir, "7", "456", ns) ||
		nestedOwnerAlive(dir, "2", "455", ns) || nestedOwnerAlive(dir, "2", "456", "pid:[77]") {
		t.Fatal("nested owner must match namespace, innermost PID and start ticks")
	}
}

// TestSandboxForwardsFormalTimeout checks that TARTARUS_FORMAL_TIMEOUT reaches
// the in-container runner (slow CI runners raise the CBMC limit with it).
func TestSandboxForwardsFormalTimeout(t *testing.T) {
	t.Setenv("TARTARUS_FORMAL_TIMEOUT", "120")
	args, err := buildSandboxArgs("c", "img", t.TempDir(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-e" && args[i+1] == "TARTARUS_FORMAL_TIMEOUT=120" {
			found = true
		}
	}
	if !found {
		t.Fatalf("TARTARUS_FORMAL_TIMEOUT not forwarded: %v", args)
	}
	t.Setenv("TARTARUS_FORMAL_TIMEOUT", "")
	args, err = buildSandboxArgs("c", "img", t.TempDir(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "TARTARUS_FORMAL_TIMEOUT=") {
			t.Fatalf("forwarded an unset override: %v", args)
		}
	}
}

// TestRunInSandboxTimeoutNamesHarness (CP 7.19f): on a sandbox timeout the
// host reads the container's L5 timing file before removing it and names
// the unfinished harness, its backend and its elapsed time in the error.
func TestRunInSandboxTimeoutNamesHarness(t *testing.T) {
	fakeRunner(t)
	tmp := t.TempDir()
	timing := filepath.Join(tmp, "l5-timing.jsonl")
	start := time.Now().Add(-2 * time.Second).UnixMilli()
	for _, r := range []l5timing.Record{
		{ID: 1, Event: l5timing.EventStart, Slice: "t_slow", Harness: "formal_fast.c", Backend: "default", StartMs: start},
		{ID: 2, Event: l5timing.EventStart, Slice: "t_slow", Harness: "formal_slow.c", Backend: "default", StartMs: start},
		{ID: 1, Event: l5timing.EventEnd, Slice: "t_slow", Harness: "formal_fast.c", Backend: "default", StartMs: start, EndMs: start + 5, ElapsedMs: 5, Status: "pass"},
	} {
		if err := l5timing.Append(timing, r); err != nil {
			t.Fatal(err)
		}
	}
	execLog := filepath.Join(tmp, "exec.log")
	fakeDocker := filepath.Join(tmp, "docker")
	script := `#!/bin/sh
if [ "$1" = "exec" ]; then
  printf '%s\n' "$*" > "` + execLog + `"
  exec cat "` + timing + `"
fi
exec sleep 10
`
	if err := os.WriteFile(fakeDocker, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	origBin, origTimeout, origRm := dockerBin, sandboxTimeout, removeContainerFn
	t.Cleanup(func() { dockerBin, sandboxTimeout, removeContainerFn = origBin, origTimeout, origRm })
	dockerBin = fakeDocker
	sandboxTimeout = 500 * time.Millisecond
	var mu sync.Mutex
	var removed []string
	readBeforeRemove := true
	removeContainerFn = func(cname string) error {
		mu.Lock()
		defer mu.Unlock()
		removed = append(removed, cname)
		if _, err := os.Stat(execLog); err != nil {
			readBeforeRemove = false
		}
		return nil
	}

	_, err := RunInSandboxRawWithDeps(context.Background(), "tartarus:dev", "", nil, "verify")
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	msg := err.Error()
	const named = "unfinished L5 harness: formal_slow.c (slice t_slow, backend default) after "
	if !strings.Contains(msg, "timed out after 500ms; "+named) {
		t.Fatalf("timeout error %q does not name the unfinished harness", msg)
	}
	if elapsed, perr := time.ParseDuration(msg[strings.Index(msg, named)+len(named):]); perr != nil || elapsed < 2*time.Second || elapsed > 30*time.Second {
		t.Fatalf("elapsed in %q: %v (%v), want at least the 2s the harness had run", msg, elapsed, perr)
	}
	if strings.Contains(msg, "formal_fast.c") {
		t.Fatalf("finished harness named as unfinished: %q", msg)
	}
	got, _ := os.ReadFile(execLog)
	if !strings.HasPrefix(string(got), "exec tartarus-run-") || !strings.Contains(string(got), " cat "+l5timing.SandboxFile) {
		t.Fatalf("timing file read as %q, want docker exec <container> cat %s", got, l5timing.SandboxFile)
	}
	mu.Lock()
	if len(removed) == 0 || !readBeforeRemove {
		t.Fatalf("container removed %v, timing file read first: %v", removed, readBeforeRemove)
	}
	mu.Unlock()

	// A cancellation is not a timeout: no read, no harness named.
	if err := os.Remove(execLog); err != nil {
		t.Fatal(err)
	}
	sandboxTimeout = 5 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	_, err = RunInSandboxRawWithDeps(ctx, "tartarus:dev", "", nil, "verify")
	if err == nil || strings.Contains(err.Error(), "unfinished") {
		t.Fatalf("cancelled run: %v", err)
	}
	if _, serr := os.Stat(execLog); serr == nil {
		t.Fatal("a cancelled run read the timing file")
	}
}

// TestSandboxLinesOfACutOffRun (CP 9.14a): what the runner said on whole lines of its
// stderr arrives while the sandbox runs, also when the run is cut off, which still
// fails. A line that the end cut stays among the rest.
func TestSandboxLinesOfACutOffRun(t *testing.T) {
	fakeRunner(t)
	tmp := t.TempDir()
	fakeDocker := filepath.Join(tmp, "docker")
	script := `#!/bin/sh
[ "$1" = "exec" ] && exit 1
printf 'keep:one\nother\nkeep:tw' >&2
sleep 0.05
printf 'o\nkeep:half' >&2
[ -e "` + tmp + `/ends" ] && { echo report; exit 0; }
exec sleep 10
`
	if err := os.WriteFile(fakeDocker, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	origBin, origTimeout, origRm := dockerBin, sandboxTimeout, removeContainerFn
	t.Cleanup(func() { dockerBin, sandboxTimeout, removeContainerFn = origBin, origTimeout, origRm })
	dockerBin, sandboxTimeout = fakeDocker, 700*time.Millisecond
	removeContainerFn = func(string) error { return nil }
	var got []string
	take := func(line []byte) bool {
		if !strings.HasPrefix(string(line), "keep:") {
			return false
		}
		got = append(got, string(line))
		return true
	}
	run := func() (string, error) {
		got = nil
		out, err := RunInSandboxWithInput(context.Background(), "tartarus:dev", "", nil, []byte("x"), take, "verify")
		return string(out), err
	}
	want := []string{"keep:one", "keep:two"}
	if out, err := run(); err == nil || !strings.Contains(err.Error(), "timed out after 700ms") || out != "" {
		t.Errorf("a run that is cut off: %q, %v", out, err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("a run that is cut off gave %q, want %q", got, want)
	}
	if err := os.WriteFile(filepath.Join(tmp, "ends"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err != nil || out != "report" || !slices.Equal(got, want) {
		t.Errorf("a run that ends: %q, %v, lines %q", out, err, got)
	}

	var rest bytes.Buffer
	tap := lineTap{take: take, rest: &rest}
	got = nil
	for _, part := range []string{"a\nkee", "p:x\n", "", "b", "\nkeep:"} {
		if n, err := tap.Write([]byte(part)); n != len(part) || err != nil {
			t.Fatalf("write %q: %d, %v", part, n, err)
		}
	}
	tap.end()
	if rest.String() != "a\nb\nkeep:" || !slices.Equal(got, []string{"keep:x"}) {
		t.Errorf("rest %q, taken %q", rest.String(), got)
	}
}
