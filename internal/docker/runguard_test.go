package docker

import (
	"bufio"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// TestContainerRunArgs (CP 7.15a): every Tartarus container is reaped by
// `tartarus cleanup`, pinned to the island and dumps no core; the sandbox
// adds its own caps and hands the runner the bench CPU and no second reserve.
func TestContainerRunArgs(t *testing.T) {
	t.Setenv(envcfg.HostReserveCPUsEnv, "")
	t.Setenv(envcfg.BenchCPUEnv, "")
	b := envcfg.HostBudget()
	got := strings.Join(ContainerRunArgs(), " ")
	want := "run --rm --init --label " + EphemeralLabel + " --label " + OwnerLabelKey + "=" + selfOwner() + " --label " + JobLabelKey + "=" + JobID() + " --cpuset-cpus=" + b.IslandList() + " --ulimit " + NoCoreDumpUlimit
	if got != want {
		t.Fatalf("ContainerRunArgs = %q, want %q", got, want)
	}
	args, err := buildSandboxArgs("tartarus-run-test-2", "tartarus:dev", "", nil, nil, "verify")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, w := range []string{
		"--cpuset-cpus=" + b.IslandList(),
		"-e " + envcfg.HostReserveCPUsEnv + "=0",
		"-e " + envcfg.HostReserveMemoryEnv + "=0",
		"-e " + envcfg.BenchCPUEnv + "=",
	} {
		if !strings.Contains(joined, w) {
			t.Fatalf("sandbox args lack %q: %s", w, joined)
		}
	}
	// The island is the online CPUs' prefix and leaves exactly the reserve
	// (unless the host is too small for it): never one of the last CPUs.
	online := envcfg.OnlineCPUs()
	if !b.Floored && len(b.Island) != len(online)-b.ReserveCPUs {
		t.Fatalf("island %s leaves %d CPUs, want the reserve %d", b.IslandList(), len(online)-len(b.Island), b.ReserveCPUs)
	}
	for i, id := range b.Island {
		if id != online[i] {
			t.Fatalf("island %s is not a prefix of the online CPUs %v", b.IslandList(), online)
		}
	}
	if b.ReserveCPUs > 0 && !b.Floored && b.BenchCPU >= online[len(online)-b.ReserveCPUs] {
		t.Fatalf("bench CPU %d is a reserved CPU", b.BenchCPU)
	}
}

// bareDockerRun matches a `docker run` that does not start from
// ContainerRunArgs: a Go argv literal or a shell command line.
var (
	goDockerRun    = regexp.MustCompile(`"docker",\s*"run"|"run",\s*"--rm"`)
	shellDockerRun = regexp.MustCompile(`(^|[;&|(\s])docker\s+run\b`)
)

// TestNoBareDockerRun (CP 7.15a) keeps every container on the island and
// under the cleanup label: Go code starts containers only through
// ContainerRunArgs (this package), and shell scripts only through
// scripts/docker-bounded.sh run.
func TestNoBareDockerRun(t *testing.T) {
	root := filepath.Join("..", "..")
	var bad []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			switch rel {
			case ".git", "testdata", "node_modules", ".tartarus", "bin":
				return filepath.SkipDir
			}
			if strings.HasPrefix(d.Name(), ".") && rel != "." && rel != ".github" {
				return filepath.SkipDir
			}
			return nil
		}
		var re *regexp.Regexp
		switch {
		case strings.HasSuffix(path, ".go"):
			if rel == filepath.Join("internal", "docker", "runner.go") || rel == filepath.Join("internal", "docker", "runguard_test.go") {
				return nil
			}
			re = goDockerRun
		case strings.HasSuffix(path, ".sh") || d.Name() == "Makefile" || strings.HasSuffix(path, ".yml"):
			if rel == filepath.Join("scripts", "docker-bounded.sh") || rel == filepath.Join("scripts", "test-docker-bounded.sh") {
				return nil
			}
			re = shellDockerRun
		default:
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for n := 1; sc.Scan(); n++ {
			line := sc.Text()
			if strings.HasPrefix(strings.TrimSpace(line), "//") || strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if re.MatchString(line) {
				bad = append(bad, rel+":"+strconv.Itoa(n)+": "+strings.TrimSpace(line))
			}
		}
		return sc.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) > 0 {
		t.Fatalf("bare docker run (use docker.ContainerRunArgs or scripts/docker-bounded.sh run):\n%s", strings.Join(bad, "\n"))
	}
}

// TestShellIslandMatchesGo (CP 7.15a): scripts/host-budget.sh (used by
// docker-bounded.sh and host-bounded.sh) computes the same island and bench
// CPU as envcfg, for this host and a few reserves.
func TestShellIslandMatchesGo(t *testing.T) {
	scripts := filepath.Join(scripttest.Stage(t, "../..", "scripts"), "scripts") // CP 8.27b: Go sees what they read
	script := filepath.Join(scripts, "docker-bounded.sh")
	for _, tc := range []struct{ reserve, bench string }{
		{"", ""}, {"0", ""}, {"2", ""}, {"4", ""}, {"64", ""}, {" 2 ", ""}, {"+2", ""}, {"9999999", ""},
		{"x", ""}, {"-1", ""}, {"0", " 03 "}, {"", "5"}, {"", "15"}, {"", "+3"},
	} {
		reserve := tc.reserve
		t.Setenv(envcfg.HostReserveCPUsEnv, reserve)
		t.Setenv(envcfg.BenchCPUEnv, tc.bench)
		out, err := exec.Command(script, "island").CombinedOutput()
		if err != nil {
			t.Fatalf("docker-bounded.sh island (reserve %q): %v\n%s", reserve, err, out)
		}
		b := envcfg.HostBudget()
		if got := strings.TrimSpace(string(out)); got != b.IslandList() {
			t.Fatalf("reserve %q: shell island %q, Go island %q", reserve, got, b.IslandList())
		}
		out, err = exec.Command(filepath.Join(scripts, "host-budget.sh"), "bench-cpu").CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != strconv.Itoa(b.BenchCPU) {
			t.Fatalf("reserve %q: shell bench CPU %q (%v), Go %d", reserve, out, err, b.BenchCPU)
		}
	}
}
