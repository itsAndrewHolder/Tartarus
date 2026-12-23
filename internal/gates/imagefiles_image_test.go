package gates

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

// CP 9.13e tests on the real image (make test-image sets TARTARUS_IMAGE): what
// each narrowed gate opens, and which gates run again on an image where one
// file is another.

func imageForTest(t *testing.T) (repo, id string) {
	t.Helper()
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE (make test-image)")
	}
	id, protocol, err := docker.InspectVerifyImage(context.Background(), image)
	if err != nil || protocol < 2 {
		t.Fatalf("image %s: protocol %d, %v", image, protocol, err)
	}
	repo, err = filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return repo, id
}

// tracedRuns are the slices TestImageTrace runs, with the invocations each is
// there for. Together they open every part that a list names.
var tracedRuns = []struct {
	slice       string
	invocations []string
}{
	{"core/t_os", []string{"core-lock", "layer2", "layer3", "layer3-kernel", "layer4"}},
	{"core/t_f64", []string{"layer1-tools", "layer1", "layer2", "layer4"}},
	{"testdata/asm_ok", []string{"layer1-tools", "layer1", "layer4", "layer5"}},
	{"testdata/hot_assert", []string{"layer1-tools", "layer1", "layer4", "layer5"}},
	{"testdata/threads_ok", []string{"layer1-tools", "layer1", "layer3", "layer3-sparc64"}},
	{"testdata/kernel_ok", []string{"layer1-tools", "layer1", "layer4", "layer5"}},
	{"examples/cxx_ringbuf", []string{"layer4"}},
	{"testdata/dialect_c23", []string{"layer1-tools", "layer1", "layer4"}},
}

// TestImageTrace runs each narrowed invocation without its domain, while the
// kernel reports every file any process opens (internal/imagetrace), and
// compares the files with the invocation's list. A list that misses a file
// fails, and so does a part of a list that nothing opens.
func TestImageTrace(t *testing.T) {
	repo, image := imageForTest(t)
	tracer := filepath.Join(t.TempDir(), "imagetrace")
	build := exec.Command("go", "build", "-trimpath", "-o", tracer, "./internal/imagetrace")
	build.Dir = repo
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build imagetrace: %v\n%s", err, out)
	}
	runner, err := docker.ResolveRunner()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	opened := map[string]map[string]bool{} // invocation -> parts
	t.Run("runs", func(t *testing.T) {
		slots := make(chan struct{}, 3)
		for _, tr := range tracedRuns {
			for _, invocation := range tr.invocations {
				t.Run(filepath.Base(tr.slice)+"/"+invocation, func(t *testing.T) {
					t.Parallel()
					slots <- struct{}{}
					defer func() { <-slots }()
					files, v := traceInvocation(t, repo, image, tracer, runner.Path, tr.slice, invocation)
					ran := false
					for _, g := range v.Gates {
						ran = ran || g.Status != diag.StatusSkipped
					}
					if !ran {
						t.Errorf("no gate ran: %+v", v.Gates)
					}
					allowed := append([]string{partBase}, invocationReads[invocation]...)
					if lintAnswered[invocation] {
						allowed = append(allowed, partLint) // recorded, not keyed
					}
					mu.Lock()
					defer mu.Unlock()
					if opened[invocation] == nil {
						opened[invocation] = map[string]bool{}
					}
					for _, f := range files {
						part := partOf(f)
						opened[invocation][part] = true
						if !slices.Contains(allowed, part) {
							t.Errorf("opens %s (part %s), which its key does not hold", f, part)
						}
					}
				})
			}
		}
	})
	for invocation, reads := range invocationReads {
		for _, part := range append([]string{partBase}, reads...) {
			if !opened[invocation][part] {
				t.Errorf("%s: no traced run opens a file of part %s: take it off the list, or trace a slice that needs it", invocation, part)
			}
		}
	}
}

func traceInvocation(t *testing.T, repo, image, tracer, runner, slice, invocation string) ([]string, VerifyInvocation) {
	t.Helper()
	dir := filepath.Join(repo, filepath.FromSlash(slice))
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := os.Chmod(out, 0o777); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	name := fmt.Sprintf("tartarus-trace-%d-%d", os.Getpid(), time.Now().UnixNano())
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	// The tracer needs these capabilities; the gates run as the image's
	// user, as in a sandbox.
	args := append(docker.ContainerRunArgs(), "--name", name, "--network=none", "--read-only", "--user=0",
		"--cap-drop=ALL", "--cap-add=SYS_ADMIN", "--cap-add=SETUID", "--cap-add=SETGID", "--cap-add=SYS_PTRACE", "--cap-add=DAC_READ_SEARCH", "--cap-add=KILL",
		"--security-opt=no-new-privileges", "--cpus=4", "--memory=4g", "--memory-swap=4g", "--pids-limit=256",
		"--tmpfs", "/tmp:rw,exec,nosuid,nodev,size=512m,mode=1777",
		"-v", tracer+":/imagetrace:ro", "-v", runner+":"+docker.RunnerMountPath+":ro",
		"-v", out+":/out", "-v", dir+":/workspace/src:ro",
		"-e", envcfg.SandboxCPUsEnv+"=4", "-e", envcfg.HostReserveCPUsEnv+"=0", "-e", envcfg.HostReserveMemoryEnv+"=0")
	verify := []string{"/imagetrace", "1000", "/out/files", "tartarus-runner", "verify", "--invocation", invocation}
	deps, err := contract.ResolveDeps(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range deps {
		args = append(args, "-v", d.Dir+":/deps/"+d.Name+":ro")
		verify = append(verify, "--dep="+d.Name)
	}
	cmd := exec.CommandContext(ctx, "docker", append(append(args, image, "timeout", "240"), verify...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("trace: %v\n%s", err, stderr.String())
	}
	var v VerifyInvocation
	if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
		t.Fatalf("trace: %v\n%s\n%s", err, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(filepath.Join(out, "files"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(raw)), v
}

// changedImage returns the ID of image with the file at path replaced by edit's
// result (the same mode and owner), and removes it when the test ends. No
// container starts.
func changedImage(t *testing.T, image, path string, edit func([]byte) []byte) string {
	t.Helper()
	dockerRun := func(stdin io.Reader, args ...string) []byte {
		t.Helper()
		cmd := exec.Command("docker", args...)
		cmd.Stdin = stdin
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("docker %s: %v\n%s", args[0], err, stderr.String())
		}
		return out
	}
	name := fmt.Sprintf("tartarus-changed-%d-%d", os.Getpid(), time.Now().UnixNano())
	defer func() { _ = exec.Command("docker", "rm", "-f", name).Run() }()
	// Everything of a Tartarus run but "run --rm": without the label that names
	// its owner, any `tartarus cleanup` beside this test takes the container.
	create := append([]string{"create"}, docker.ContainerRunArgs()[2:]...)
	dockerRun(nil, append(create, "--name", name, "--network=none",
		"--cpus=1", "--memory=64m", "--memory-swap=64m", "--pids-limit=16", image)...)
	// A tar stream both ways keeps the file's owner.
	in := tar.NewReader(bytes.NewReader(dockerRun(nil, "cp", name+":"+path, "-")))
	head, err := in.Next()
	if err != nil || head.Typeflag != tar.TypeReg {
		t.Fatalf("%s is no regular file: %+v, %v", path, head, err)
	}
	raw, err := io.ReadAll(in)
	if err != nil {
		t.Fatal(err)
	}
	raw = edit(raw)
	head.Size = int64(len(raw))
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	if err := w.WriteHeader(head); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	dockerRun(&out, "cp", "-", name+":"+filepath.Dir(path))
	id := strings.TrimSpace(string(dockerRun(nil, "commit", name)))
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", id).Run() })
	return id
}

// TestNarrowedReuse changes one file of the image and checks which gates run
// again: by key for a compiler, a C library and the lane files, and by a real
// check for tartarus-lint.
func TestNarrowedReuse(t *testing.T) {
	repo, image := imageForTest(t)
	addByte := func(raw []byte) []byte { return append(raw, '\n') }
	store := ImageFilesStore{Dir: filepath.Join(t.TempDir(), "images")}
	load := func(t *testing.T, id string) *ImageFiles {
		t.Helper()
		ctx := context.Background()
		f, err := store.Load(ctx, id,
			func(ctx context.Context) ([]byte, error) { return docker.RunInSandboxRaw(ctx, id, "", "image-files") },
			func(ctx context.Context) ([]byte, error) { return docker.ImageConfig(ctx, id) })
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	base := load(t, image)
	all := []string{}
	for _, n := range verifyInvocationNames {
		if _, ok := invocationReads[n]; ok {
			all = append(all, n)
		}
	}
	t.Run("keys", func(t *testing.T) {
		for _, tc := range []struct {
			what, path string
			rerun      []string
		}{
			{"tartarus-lint", "/usr/local/bin/tartarus-lint", []string{"layer1"}},
			{"a compiler", "/usr/bin/x86_64-linux-gnu-gcc-14", all},
			{"a C library", "/usr/lib/x86_64-linux-gnu/libc.a", all},
			{"a runtime header", DefaultIncludeDir + "/tartarus_types.h", all},
			{"the DOS compiler", "/opt/watcom/binl64/wcc", []string{"layer1", "layer2", "layer4"}},
			{"cppcheck", "/usr/bin/cppcheck", []string{"layer1-tools"}},
			{"the DOS boot disk", DefaultDOSImage, []string{"layer2"}},
			{"the LEON3 emulator", "/usr/bin/qemu-system-sparc", []string{"layer3"}},
			{"the prover", "/usr/bin/cbmc", []string{"layer5"}},
		} {
			t.Run(strings.ReplaceAll(tc.what, " ", "_"), func(t *testing.T) {
				t.Parallel()
				now := load(t, changedImage(t, image, tc.path, addByte))
				if now.Names != base.Names || now.Config != base.Config {
					t.Fatalf("the changed image differs in more than one file's content: %+v, %+v", now, base)
				}
				for _, n := range all {
					rerun := base.forGate(n) != now.forGate(n)
					if want := slices.Contains(tc.rerun, n); rerun != want {
						t.Errorf("%s changed: %s runs again %v, want %v", tc.path, n, rerun, want)
					}
				}
			})
		}
	})

	t.Run("check", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "tartarus")
		build := exec.Command("go", "build", "-o", bin, "./cmd/tartarus")
		build.Dir = repo
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build tartarus: %v\n%s", err, out)
		}
		runner, err := docker.ResolveRunner()
		if err != nil {
			t.Fatal(err)
		}
		cache := t.TempDir()
		slice := filepath.Join(t.TempDir(), "stack_ok_freestanding")
		if err := copyTree(filepath.Join(repo, "testdata", "stack_ok_freestanding"), slice); err != nil {
			t.Fatal(err)
		}
		// check returns the layers of which every gate that ran was reused.
		check := func(t *testing.T, id string) (reused map[string]bool) {
			t.Helper()
			// A slice with a recorded attempt is checked without the caches.
			if err := os.Remove(filepath.Join(slice, ".tartarus-state.json")); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "check", slice, "--image", id, "--json")
			cmd.Env = append(os.Environ(), "TARTARUS_CACHE_DIR="+cache, "TARTARUS_PROOF_DIR=off", docker.RunnerDigestEnv+"="+runner.Digest, envcfg.CacheAuditEnv+"=0")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			raw, err := cmd.Output()
			var rep diag.Report
			if jerr := json.Unmarshal(raw, &rep); jerr != nil || err != nil || rep.Status != diag.StatusPass {
				t.Fatalf("check on %s: %v, %v, %s\n%s\n%s", id, err, jerr, rep.Status, raw, stderr.String())
			}
			reused = map[string]bool{}
			for _, g := range rep.Gates {
				layer, _, _ := strings.Cut(g.Name, "-")
				if g.Status == diag.StatusSkipped || g.Name == "L4-diff-exec" || g.Name == "L4-size" {
					continue
				}
				if slices.Contains([]string{"L1-gcc", "L1-clang", "L1-clang-tidy", "L1-cppcheck-misra", "L1-c23-forward"}, g.Name) {
					layer = "L1-tools"
				}
				was, seen := reused[layer]
				reused[layer] = (was || !seen) && (g.Summary == "cached" || strings.HasSuffix(g.Summary, " (cached)"))
			}
			t.Logf("%s: reused %v", id[:19], reused)
			return reused
		}
		want := func(t *testing.T, what string, got map[string]bool, layers ...string) {
			t.Helper()
			for _, layer := range []string{"L1-tools", "L1", "L2", "L3", "L4", "L5"} {
				if now, ran := got[layer]; !ran || now != slices.Contains(layers, layer) {
					t.Errorf("%s: %s reused %v (ran %v), want %v", what, layer, now, ran, !now)
				}
			}
		}
		want(t, "an empty cache", check(t, image))
		same := changedImage(t, image, "/usr/local/bin/tartarus-lint", addByte)
		want(t, "tartarus-lint with the same answers", check(t, same), "L1-tools", "L2", "L3", "L4", "L5")
		want(t, "the same image again", check(t, same), "L1-tools", "L1", "L2", "L3", "L4", "L5")
		want(t, "a changed DOS compiler", check(t, changedImage(t, image, "/opt/watcom/binl64/wcc", addByte)), "L1-tools", "L3", "L5")
		// A tool that answers with one more empty line: the slice still
		// passes, but nothing built from the old answers may be reused.
		answers := changedImage(t, image, "/usr/local/bin/tartarus-lint", func(raw []byte) []byte {
			head := "#!/bin/bash\nT=$(mktemp -d) || exit 1\ntrap 'rm -rf \"$T\"' EXIT\ntail -c +HEADLEN \"$0\" >\"$T/tartarus-lint\" && chmod 700 \"$T/tartarus-lint\" || exit 1\n\"$T/tartarus-lint\" \"$@\"\nrc=$?\necho\nexit $rc\n"
			head = strings.Replace(head, "HEADLEN", fmt.Sprintf("%07d", len(head)+1), 1)
			return append([]byte(head), raw...)
		})
		want(t, "tartarus-lint with other answers", check(t, answers), "L1-tools")
	})
}
