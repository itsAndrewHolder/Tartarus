package docker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// CP 7.19d: tartarus-runner leaves the image. The host builds it (static,
// -trimpath, the flags below) into a content-addressed path,
// $HOME/.cache/tartarus/runner/<sha256>/tartarus-runner, and every sandbox
// mounts that file read-only at RunnerMountPath. The digest is of the file
// and is never embedded in it: the file read is the file hashed, so a runner
// or generator-template change needs no `make image` (docs/gate-keys.md).

// RunnerMountPath is where every sandbox container sees the runner.
const RunnerMountPath = "/usr/local/bin/tartarus-runner"

// RunnerDigestEnv names the runner a host binary built without the
// make-build pin should use (sha256 of the file, 64 hex digits).
const RunnerDigestEnv = "TARTARUS_RUNNER_DIGEST"

// runnerDigest is the runner this host binary was built with, set by
// `make build` (-ldflags -X .../internal/docker.runnerDigest=<sha256>). It
// describes the runner, not this binary, so it may live here.
var runnerDigest string

// runnerModule is the module whose cmd/tartarus-runner a source tree builds.
const runnerModule = "github.com/itsAndrewHolder/Tartarus"

// RunnerBuildEnv and RunnerBuildArgs are the one definition of how the runner
// is built (the flags the image's go-builder stage used before CP 7.19d).
var (
	RunnerBuildEnv  = []string{"CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64"}
	RunnerBuildArgs = []string{"build", "-trimpath", "-ldflags=-s -w"}
)

var digestRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// runnerCacheRoot is $HOME/.cache/tartarus/runner (a variable for tests).
var runnerCacheRoot = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("runner: locate the home directory: %w", err)
	}
	return filepath.Join(home, ".cache", "tartarus", "runner"), nil
}

// Runner is a verified runner file: Path holds bytes whose sha256 is Digest.
type Runner struct {
	Path   string
	Digest string
}

// RunnerCacheRoot is where runners are installed by digest.
func RunnerCacheRoot() (string, error) { return runnerCacheRoot() }

// RunnerPath is the content-addressed path of the runner with this digest.
func RunnerPath(root, digest string) string {
	return filepath.Join(root, digest, "tartarus-runner")
}

// errRunnerNext is the next action every runner error ends with.
const errRunnerNext = "run `make build` in the Tartarus tree (it builds and installs the runner), or set " +
	RunnerDigestEnv + " to an installed runner's digest"

// verifyRunner checks the file at the digest's path: present, a regular
// file, and its sha256 equal to the digest that names its directory.
func verifyRunner(root, digest string) (Runner, error) {
	if !digestRe.MatchString(digest) {
		return Runner{}, fmt.Errorf("runner digest %q is not a sha256 (64 lowercase hex digits): %s", digest, errRunnerNext)
	}
	p := RunnerPath(root, digest)
	info, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Runner{}, fmt.Errorf("runner %s is not installed at %s: %s", digest[:12], p, errRunnerNext)
		}
		return Runner{}, fmt.Errorf("runner %s: %w: %s", digest[:12], err, errRunnerNext)
	}
	if !info.Mode().IsRegular() {
		return Runner{}, fmt.Errorf("runner %s at %s is not a regular file: %s", digest[:12], p, errRunnerNext)
	}
	got, err := fileDigest(p)
	if err != nil {
		return Runner{}, fmt.Errorf("runner %s: %w: %s", digest[:12], err, errRunnerNext)
	}
	if got != digest {
		return Runner{}, fmt.Errorf("runner at %s changed after it was installed (sha256 %s, its path says %s): %s",
			p, got[:12], digest[:12], errRunnerNext)
	}
	return Runner{Path: p, Digest: digest}, nil
}

func fileDigest(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// InstallRunner copies the file at src into its content-addressed path under
// root (read-only, 0555) and returns it. An installed file that no longer
// matches its digest is replaced; the move is atomic.
func InstallRunner(root, src string) (Runner, error) {
	digest, err := fileDigest(src)
	if err != nil {
		return Runner{}, fmt.Errorf("runner: hash %s: %w", src, err)
	}
	if r, err := verifyRunner(root, digest); err == nil {
		return r, nil
	}
	dir := filepath.Join(root, digest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Runner{}, fmt.Errorf("runner: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".install-*")
	if err != nil {
		return Runner{}, fmt.Errorf("runner: %w", err)
	}
	defer os.Remove(tmp.Name())
	in, err := os.Open(src)
	if err != nil {
		_ = tmp.Close()
		return Runner{}, fmt.Errorf("runner: %w", err)
	}
	_, cerr := io.Copy(tmp, in)
	_ = in.Close()
	if err := errors.Join(cerr, tmp.Chmod(0o555), tmp.Sync(), tmp.Close()); err != nil {
		return Runner{}, fmt.Errorf("runner: install %s: %w", src, err)
	}
	dst := RunnerPath(root, digest)
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return Runner{}, fmt.Errorf("runner: install %s: %w", src, err)
	}
	return verifyRunner(root, digest)
}

// BuildRunner builds cmd/tartarus-runner of the module at moduleRoot with the
// one set of flags and installs it under root.
func BuildRunner(ctx context.Context, moduleRoot, root string) (Runner, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Runner{}, fmt.Errorf("runner: %w", err)
	}
	tmpDir, err := os.MkdirTemp(root, ".build-")
	if err != nil {
		return Runner{}, fmt.Errorf("runner: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	out := filepath.Join(tmpDir, "tartarus-runner")
	args := append(append([]string{}, RunnerBuildArgs...), "-o", out, "./cmd/tartarus-runner")
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = moduleRoot
	cmd.Env = append(os.Environ(), RunnerBuildEnv...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return Runner{}, fmt.Errorf("runner: go build ./cmd/tartarus-runner in %s: %w (%s)", moduleRoot, err, strings.TrimSpace(stderr.String()))
	}
	return InstallRunner(root, out)
}

// sourceModuleRoot finds the Tartarus module above the working directory, if
// any (tests and `go run` inside the tree).
func sourceModuleRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			first, _, _ := strings.Cut(string(raw), "\n")
			if strings.TrimSpace(first) == "module "+runnerModule {
				if st, err := os.Stat(filepath.Join(dir, "cmd", "tartarus-runner")); err == nil && st.IsDir() {
					return dir, true
				}
			}
			return "", false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

var (
	runnerMu     sync.Mutex
	runnerCached *Runner
)

// ResolveRunner returns the runner every sandbox of this process mounts:
//  1. the digest pinned at build time (`make build`), else RunnerDigestEnv:
//     its installed file, verified;
//  2. else, inside the Tartarus source tree (tests, `go run`): built from
//     that tree with the one set of flags and installed;
//  3. else a tartarus-runner beside this executable (a release archive),
//     installed by its digest.
//
// The file is re-hashed on every call, so a runner changed under its digest
// path fails the next sandbox, not only the first.
func ResolveRunner() (Runner, error) {
	root, err := runnerCacheRoot()
	if err != nil {
		return Runner{}, err
	}
	digest := strings.TrimSpace(runnerDigest)
	if digest == "" {
		digest = strings.TrimSpace(os.Getenv(RunnerDigestEnv))
	}
	if digest != "" {
		r, err := verifyRunner(root, digest)
		if err != nil && !fileExists(RunnerPath(root, digest)) {
			// A release archive carries the pinned runner beside the binary.
			if exe, eerr := os.Executable(); eerr == nil {
				side := filepath.Join(filepath.Dir(exe), "tartarus-runner")
				if d, derr := fileDigest(side); derr == nil && d == digest {
					return InstallRunner(root, side)
				}
			}
		}
		return r, err
	}
	runnerMu.Lock()
	defer runnerMu.Unlock()
	if runnerCached != nil {
		return verifyRunner(root, runnerCached.Digest)
	}
	var r Runner
	if mod, ok := sourceModuleRoot(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		r, err = BuildRunner(ctx, mod, root)
	} else if exe, eerr := os.Executable(); eerr == nil && fileExists(filepath.Join(filepath.Dir(exe), "tartarus-runner")) {
		r, err = InstallRunner(root, filepath.Join(filepath.Dir(exe), "tartarus-runner"))
	} else {
		err = fmt.Errorf("no tartarus-runner: this tartarus was built without a runner digest, runs outside the Tartarus tree and has no tartarus-runner beside it: %s", errRunnerNext)
	}
	if err != nil {
		return Runner{}, err
	}
	runnerCached = &r
	return r, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// runnerMountArg is the read-only bind of a verified runner (--mount, so a
// Windows drive letter's ':' is no separator).
func runnerMountArg(r Runner) (string, error) {
	if strings.ContainsAny(r.Path, ",\n\"") {
		return "", fmt.Errorf("runner path %q has a ',', quote or newline and cannot be mounted; set HOME to a plain path and run `make build`", r.Path)
	}
	return "type=bind,source=" + r.Path + ",target=" + RunnerMountPath + ",readonly", nil
}
