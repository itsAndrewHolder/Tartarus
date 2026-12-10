package docker

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

func TestBuildSandboxArgsResourceCapsAndLabels(t *testing.T) {
	sliceDir := t.TempDir()
	depDir := t.TempDir()
	// CP 7.12a: a request above the host is clamped before it reaches Docker.
	t.Setenv(envcfg.SandboxCPUsEnv, "100000")
	t.Setenv(envcfg.SandboxMemoryEnv, "100000g")
	t.Setenv(envcfg.L5JobsEnv, "3")
	res := envcfg.SandboxResources()
	if host := envcfg.HostResources(); res.CPUs > host.CPUs || host.MemoryBytes > 0 && res.MemoryBytes > host.MemoryBytes/2 {
		t.Fatalf("resources %+v not clamped to host %+v", res, host)
	}

	args, err := buildSandboxArgs(
		"tartarus-run-test-1",
		"tartarus:dev",
		sliceDir,
		[]DepMount{{Name: "t_json", HostDir: depDir}},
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

	count, err := CleanupOrphanedContainers(context.Background())
	if err != nil {
		t.Fatalf("CleanupOrphanedContainers failed: %v", err)
	}
	if count != 2 {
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

// TestSandboxForwardsFormalTimeout checks that TARTARUS_FORMAL_TIMEOUT reaches
// the in-container runner (slow CI runners raise the CBMC limit with it).
func TestSandboxForwardsFormalTimeout(t *testing.T) {
	t.Setenv("TARTARUS_FORMAL_TIMEOUT", "120")
	args, err := buildSandboxArgs("c", "img", t.TempDir(), nil)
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
	args, err = buildSandboxArgs("c", "img", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "TARTARUS_FORMAL_TIMEOUT=") {
			t.Fatalf("forwarded an unset override: %v", args)
		}
	}
}
