//go:build linux

package docker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// quietEnv is a test environment for hostWork.register: getenv reads env,
// setenv records into it (never the test process's own environment).
func quietEnv(env map[string]string) (func(string) string, func(string, string) error) {
	return func(k string) string { return env[k] }, func(k, v string) error { env[k] = v; return nil }
}

// tryLock reports whether an exclusive lock on path is free right now (a new
// open file description, so it conflicts with this process's own locks).
func tryLock(t *testing.T, path string) bool {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return true
	}
	if err != syscall.EWOULDBLOCK {
		t.Fatalf("flock %s: %v", path, err)
	}
	return false
}

// holdGate takes the quiet gate the way a timing step does and returns its release.
func holdGate(t *testing.T, dir string) func() {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, hostGateLock), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	return func() { _ = f.Close() }
}

func TestHostWorkRegisters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "stamps")
	env := map[string]string{StampDirEnv: dir}
	get, set := quietEnv(env)
	var h hostWork
	if err := h.register(context.Background(), get, set, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.work.Close() })
	if tryLock(t, filepath.Join(dir, hostWorkLock)) {
		t.Fatal("no shared registration on host-work.lock: a timing step would not wait for this process")
	}
	if !tryLock(t, filepath.Join(dir, hostGateLock)) {
		t.Fatal("the quiet gate is still held after registering: every new registration would wait")
	}
	if got, want := env[HostWorkFDEnv], strconv.Itoa(int(h.work.Fd())); got != want {
		t.Fatalf("%s = %q, want the registration's descriptor %q", HostWorkFDEnv, got, want)
	}
	first := h.work
	if err := h.register(context.Background(), get, set, &bytes.Buffer{}); err != nil || h.work != first {
		t.Fatalf("a second call registered again (err %v)", err)
	}
	// CP 8.21l: children inherit the registration, as a shell's do: one that
	// outlives this process stays registered, and a run-alone.sh run by one
	// can reach the lock it names.
	child := exec.Command("sh", "-c", `[ "/proc/self/fd/$1" -ef "$2" ]`, "sh", env[HostWorkFDEnv], filepath.Join(dir, hostWorkLock))
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("a child cannot reach the registration's descriptor %s (%v): %s", env[HostWorkFDEnv], err, out)
	}
}

// TestQuietSeconds: decimal with leading zeros, as host-quiet.sh reads it,
// and capped so a huge value cannot overflow a time.Duration (CP 8.21l).
func TestQuietSeconds(t *testing.T) {
	for _, c := range []struct {
		v    string
		want int
	}{{"", 7}, {"0", 0}, {"060", 60}, {"7200", 7200}, {"99999999999999999999999", math.MaxInt32}, {"9223372037", math.MaxInt32}} {
		got, err := quietSeconds(func(string) string { return c.v }, QuietWaitEnv, 7)
		if err != nil || got != c.want {
			t.Errorf("quietSeconds(%q) = %d, %v; want %d", c.v, got, err, c.want)
		}
	}
	for _, v := range []string{"10s", "-1", " 5", "+5", "0x10"} {
		if _, err := quietSeconds(func(string) string { return v }, QuietWaitEnv, 7); err == nil {
			t.Errorf("quietSeconds(%q) took a value that is not whole seconds", v)
		}
	}
}

func TestHostWorkInsideRegistration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "stamps")
	release := holdGate(t, dir)
	defer release()
	get, set := quietEnv(map[string]string{StampDirEnv: dir, HostWorkFDEnv: "9", QuietWaitEnv: "1"})
	var h hostWork
	if err := h.register(context.Background(), get, set, &bytes.Buffer{}); err != nil {
		t.Fatalf("work inside a registration waited for the gate: %v", err)
	}
	if h.work != nil {
		t.Fatal("work inside a registration took one of its own")
	}
}

func TestHostWorkWaitsForTimingStep(t *testing.T) {
	t.Run("gives_up_loudly", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "stamps")
		release := holdGate(t, dir)
		defer release()
		get, set := quietEnv(map[string]string{StampDirEnv: dir, QuietWaitEnv: "1", QuietNoteEnv: "1"})
		var h hostWork
		var stderr bytes.Buffer
		err := h.register(context.Background(), get, set, &stderr)
		if err == nil || !strings.Contains(err.Error(), "a timing step still held the quiet gate after 1s") {
			t.Fatalf("register while a timing step held the gate: err %v", err)
		}
		if !strings.Contains(stderr.String(), "tartarus: waiting for a timing step to finish (quiet mode, at most 1s)") {
			t.Fatalf("no waiting line: %q", stderr.String())
		}
		if h.covered || h.work != nil {
			t.Fatal("a failed wait left the process marked registered")
		}
	})
	t.Run("goes_on_when_it_ends", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "stamps")
		release := holdGate(t, dir)
		get, set := quietEnv(map[string]string{StampDirEnv: dir, QuietWaitEnv: "30", QuietNoteEnv: "1"})
		var h hostWork
		var stderr bytes.Buffer
		done := make(chan error, 1)
		go func() { done <- h.register(context.Background(), get, set, &stderr) }()
		time.Sleep(1500 * time.Millisecond)
		select {
		case err := <-done:
			t.Fatalf("registered while a timing step held the gate (err %v)", err)
		default:
		}
		release()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("still waiting 20s after the timing step ended")
		}
		t.Cleanup(func() { _ = h.work.Close() })
		if !strings.Contains(stderr.String(), "tartarus: still waiting for a timing step to finish (1s of 30s)") {
			t.Fatalf("no progress line: %q", stderr.String())
		}
	})
	t.Run("ends_with_its_context", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "stamps")
		release := holdGate(t, dir)
		defer release()
		get, set := quietEnv(map[string]string{StampDirEnv: dir})
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		var h hostWork
		if err := h.register(ctx, get, set, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), context.DeadlineExceeded.Error()) {
			t.Fatalf("register past its context: err %v", err)
		}
	})
}

func TestHostWorkRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"no_place", map[string]string{}, "neither TARTARUS_STAMP_DIR nor HOME is set"},
		{"bad_wait", map[string]string{StampDirEnv: "x", QuietWaitEnv: "10s"}, "whole seconds"},
		{"bad_note", map[string]string{StampDirEnv: "x", QuietNoteEnv: "-1"}, "whole seconds"},
	} {
		t.Run(c.name, func(t *testing.T) {
			get, set := quietEnv(c.env)
			var h hostWork
			if err := h.register(context.Background(), get, set, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
		})
	}
}

// TestHostWorkLockDirMatchesScripts: the binary and the scripts must lock the
// same files, or a timing step would not see the binary's work.
func TestHostWorkLockDirMatchesScripts(t *testing.T) {
	script := filepath.Join(scripttest.Stage(t, "../..", "scripts"), "scripts", "trailing-verify.sh")
	home := t.TempDir()
	for _, stamp := range []string{"", filepath.Join(t.TempDir(), "elsewhere")} {
		cmd := exec.Command("bash", script, "timing-lock")
		cmd.Env = append(os.Environ(), "HOME="+home, StampDirEnv+"="+stamp)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("trailing-verify.sh timing-lock (%s=%q): %v", StampDirEnv, stamp, err)
		}
		want := filepath.Dir(strings.TrimSpace(string(out)))
		got, err := QuietStampDir(func(k string) string {
			return map[string]string{"HOME": home, StampDirEnv: stamp}[k]
		})
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s=%q: the binary locks in %s, the scripts in %s", StampDirEnv, stamp, got, want)
		}
	}
}

// TestHostWorkRunAloneWaits: the real scripts/run-alone.sh waits for a
// process the binary registered, and runs once it ends.
func TestHostWorkRunAloneWaits(t *testing.T) {
	if _, err := exec.LookPath("flock"); err != nil {
		t.Fatal("flock(1) (util-linux) is required: quiet mode and run-alone.sh need it")
	}
	runAlone := filepath.Join(scripttest.Stage(t, "../..", "scripts"), "scripts", "run-alone.sh")
	work := t.TempDir()
	stamps := filepath.Join(work, "stamps")
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, HostWorkFDEnv+"=") && !strings.HasPrefix(kv, StampDirEnv+"=") &&
			!strings.HasPrefix(kv, QuietWaitEnv+"=") && !strings.HasPrefix(kv, QuietNoteEnv+"=") {
			env = append(env, kv)
		}
	}
	env = append(env, StampDirEnv+"="+stamps)
	helper := exec.Command(os.Args[0]) // TestMain runs hostWorkHelper
	helper.Env = append(env, hostWorkHelperEnv+"="+work)
	var helperOut bytes.Buffer
	helper.Stdout, helper.Stderr = &helperOut, &helperOut
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = helper.Process.Kill(); _ = helper.Wait() })
	for i := 0; ; i++ {
		if _, err := os.Stat(filepath.Join(work, "registered")); err == nil {
			break
		}
		if i == 600 {
			t.Fatalf("the helper never registered: %s", helperOut.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	step := func(wait string) (string, error) {
		cmd := exec.Command("bash", runAlone, "QuietStep", "--", "sh", "-c", "echo '--- PASS: QuietStep (0.00s)'")
		cmd.Env = append(env, QuietWaitEnv+"="+wait, QuietNoteEnv+"=1")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := step("1")
	if err == nil || !strings.Contains(out, "still running after 1s (timing step not started): FAILED") {
		t.Fatalf("run-alone.sh did not wait for the binary's registered work (err %v): %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(work, "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := helper.Wait(); err != nil {
		t.Fatalf("helper: %v: %s", err, helperOut.String())
	}
	if out, err := step("30"); err != nil {
		t.Fatalf("run-alone.sh after the binary's work ended: %v: %s", err, out)
	}
}

// TestContainerStartsRegister: every image pull and container start in this
// package registers for quiet mode before anything else waits or runs.
func TestContainerStartsRegister(t *testing.T) {
	fakeRunner(t)
	// A docker that refuses everything: a call site that skipped the
	// registration fails here, never reaching the host's real docker.
	refuse := filepath.Join(t.TempDir(), "docker")
	if err := os.WriteFile(refuse, []byte("#!/bin/sh\necho 'fake docker: reached without registering' >&2\nexit 99\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	origBin := dockerBin
	dockerBin = refuse
	t.Cleanup(func() { dockerBin = origBin })
	errRegistered := errors.New("registered")
	orig := hostWorkRegister
	t.Cleanup(func() { hostWorkRegister = orig })
	calls := 0
	hostWorkRegister = func(context.Context) error { calls++; return errRegistered }
	ctx := context.Background()
	dir := t.TempDir()
	for _, c := range []struct {
		name string
		run  func() error
	}{
		{"RunInSandboxRaw", func() error { _, err := RunInSandboxRaw(ctx, "img", dir, "doctor"); return err }},
		{"RunInSandboxWithInput", func() error {
			_, err := RunInSandboxWithInput(ctx, "img", dir, nil, []byte("x"), nil, "doctor")
			return err
		}},
		{"RunToolInSandbox", func() error { _, _, err := RunToolInSandbox(ctx, "img", dir, "true"); return err }},
		{"RunSetupMSVC", func() error { _, err := RunSetupMSVC(ctx, "img", dir); return err }},
		{"EnsureImage", func() error {
			installFakeDocker(t)
			t.Setenv("FAKE_DOCKER_INSPECT_EXIT", "1")
			return EnsureImage(ctx, testPinnedImage, io.Discard)
		}},
	} {
		before := calls
		if err := c.run(); !errors.Is(err, errRegistered) || calls != before+1 {
			t.Errorf("%s: did not register for quiet mode first (err %v, %d calls)", c.name, err, calls-before)
		}
	}
}
