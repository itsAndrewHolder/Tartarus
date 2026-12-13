package docker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeRunner installs a stand-in runner under a temporary cache root and
// pins it through RunnerDigestEnv, so no test builds the real one.
func fakeRunner(t *testing.T) (string, Runner) {
	t.Helper()
	root := t.TempDir()
	old := runnerCacheRoot
	runnerCacheRoot = func() (string, error) { return root, nil }
	t.Cleanup(func() { runnerCacheRoot = old })
	src := filepath.Join(t.TempDir(), "tartarus-runner")
	if err := os.WriteFile(src, []byte("#!/bin/sh\necho runner\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := InstallRunner(root, src)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(RunnerDigestEnv, r.Digest)
	return root, r
}

// TestRunnerMount (CP 7.19d): the runner comes from a content-addressed
// host path, verified on every resolve, and is mounted read-only.
func TestRunnerMount(t *testing.T) {
	t.Run("install_and_resolve", func(t *testing.T) {
		root, r := fakeRunner(t)
		if r.Path != RunnerPath(root, r.Digest) {
			t.Fatalf("installed at %s, want %s", r.Path, RunnerPath(root, r.Digest))
		}
		info, err := os.Stat(r.Path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o222 != 0 {
			t.Fatalf("installed runner is writable: %v", info.Mode())
		}
		got, err := ResolveRunner()
		if err != nil || got != r {
			t.Fatalf("ResolveRunner = %+v, %v; want %+v", got, err, r)
		}
	})

	t.Run("digest_mismatch_fails", func(t *testing.T) {
		_, r := fakeRunner(t)
		if err := os.Chmod(r.Path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(r.Path, []byte("#!/bin/sh\necho changed\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := ResolveRunner()
		if err == nil {
			t.Fatal("a runner changed under its digest path resolved")
		}
		for _, want := range []string{"changed after it was installed", "make build"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("error %q lacks %q (next action)", err, want)
			}
		}
		// The sandbox run fails with the same error before any docker call.
		_, runErr := RunInSandboxRaw(context.Background(), "img", "", "doctor")
		if runErr == nil || !strings.Contains(runErr.Error(), "changed after it was installed") {
			t.Fatalf("sandbox run with a changed runner: %v", runErr)
		}
		// Reinstalling the original bytes restores it.
		src := filepath.Join(t.TempDir(), "tartarus-runner")
		if err := os.WriteFile(src, []byte("#!/bin/sh\necho runner\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := InstallRunner(filepath.Dir(filepath.Dir(r.Path)), src); err != nil {
			t.Fatal(err)
		}
		if _, err := ResolveRunner(); err != nil {
			t.Fatalf("reinstalled runner: %v", err)
		}
	})

	t.Run("missing_fails", func(t *testing.T) {
		fakeRunner(t)
		t.Setenv(RunnerDigestEnv, strings.Repeat("ab", 32))
		_, err := ResolveRunner()
		if err == nil || !strings.Contains(err.Error(), "is not installed") || !strings.Contains(err.Error(), "make build") {
			t.Fatalf("missing runner: %v", err)
		}
		t.Setenv(RunnerDigestEnv, "not-a-digest")
		if _, err := ResolveRunner(); err == nil || !strings.Contains(err.Error(), "not a sha256") {
			t.Fatalf("malformed digest: %v", err)
		}
	})

	t.Run("read_only", func(t *testing.T) {
		_, r := fakeRunner(t)
		args, err := buildSandboxArgs("c", "img", "", nil, &r, "verify")
		if err != nil {
			t.Fatal(err)
		}
		want := "type=bind,source=" + r.Path + ",target=" + RunnerMountPath + ",readonly"
		mounts := 0
		for i := 0; i+1 < len(args); i++ {
			if strings.Contains(args[i+1], RunnerMountPath) {
				if args[i] != "--mount" {
					t.Fatalf("runner mounted with %s, want --mount: %v", args[i], args)
				}
				mounts++
				if args[i+1] != want {
					t.Fatalf("runner mount %q, want %q", args[i+1], want)
				}
			}
		}
		if mounts != 1 {
			t.Fatalf("runner mounted %d times: %v", mounts, args)
		}
		if strings.Join(args[len(args)-3:], " ") != "img tartarus-runner verify" {
			t.Fatalf("args do not end with the image and the runner: %v", args)
		}
		// The image tool path mounts no runner.
		args, err = buildSandboxArgs("c", "img", "", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Join(args, " "), RunnerMountPath) {
			t.Fatalf("tool run mounts the runner: %v", args)
		}
	})
}

// TestSandboxSlot (CP 7.19d): with the env set, at most n containers'
// slots are held at once, and the wait honours its context.
func TestSandboxSlot(t *testing.T) {
	t.Run("cap_holds", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv(SandboxSlotDirEnv, dir)
		t.Setenv(SandboxSlotsEnv, "2")
		var live, peak atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				release, err := acquireSandboxSlot(context.Background())
				if err != nil {
					t.Error(err)
					return
				}
				n := live.Add(1)
				for {
					p := peak.Load()
					if n <= p || peak.CompareAndSwap(p, n) {
						break
					}
				}
				time.Sleep(30 * time.Millisecond)
				live.Add(-1)
				release()
			}()
		}
		wg.Wait()
		if p := peak.Load(); p < 1 || p > 2 {
			t.Fatalf("peak %d live slots, cap 2", p)
		}
	})

	t.Run("ctx_ends_wait", func(t *testing.T) {
		dir := t.TempDir()
		hold, err := AcquireSlot(context.Background(), dir, 1)
		if err != nil {
			t.Fatal(err)
		}
		defer hold()
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		if _, err := AcquireSlot(ctx, dir, 1); err == nil {
			t.Fatal("took a held slot")
		}
	})

	t.Run("unset_takes_none", func(t *testing.T) {
		t.Setenv(SandboxSlotDirEnv, "")
		release, err := acquireSandboxSlot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		release()
	})

	t.Run("bad_count_fails", func(t *testing.T) {
		t.Setenv(SandboxSlotDirEnv, t.TempDir())
		t.Setenv(SandboxSlotsEnv, "0")
		if _, err := acquireSandboxSlot(context.Background()); err == nil {
			t.Fatal("a zero cap was accepted")
		}
	})
}
