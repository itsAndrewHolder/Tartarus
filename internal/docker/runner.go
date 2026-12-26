package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/l5timing"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const (
	EphemeralLabel = "tartarus.ephemeral=true"
	// OwnerLabelKey (CP 7.17a) names the process that started a container,
	// "<pid>:<start ticks>:<pid namespace>" from /proc: cleanup
	// removes a container only when that process is gone.
	OwnerLabelKey           = "tartarus.owner"
	DefaultSandboxTimeout   = envcfg.DefaultSandboxTimeout
	DefaultSandboxPidsLimit = "256"
	// The one-off MSVC SDK download keeps the pre-7.12a fixed size.
	msvcSetupCPUs   = "2"
	msvcSetupMemory = "2g"
)

var (
	dockerBin         = "docker"
	sandboxTimeout    = envcfg.SandboxTimeout()
	removeContainerFn = forceRemoveContainer
	containerSeq      uint64
)

// ContainerRunArgs is the start of every Tartarus `docker run` (CP 7.15a):
// removed on exit, an init process, the ephemeral label that `tartarus
// cleanup` reaps, the CPU island (the desktop keeps the reserve; see
// envcfg.HostBudget) and no core dumps. TestNoBareDockerRun keeps every other
// `docker run` in the tree going through here or scripts/docker-bounded.sh.
func ContainerRunArgs() []string {
	return []string{
		"run", "--rm", "--init",
		"--label", EphemeralLabel,
		"--label", OwnerLabelKey + "=" + selfOwner(),
		"--label", JobLabelKey + "=" + JobID(),
		"--cpuset-cpus=" + envcfg.HostBudget().IslandList(),
		"--ulimit", NoCoreDumpUlimit,
	}
}

// deadlineUsed is the highest fraction of its deadline a sandbox container
// of this process used, in millionths (CP 7.15a: reported, never a failure).
var deadlineUsed atomic.Int64

// DeadlineUsedMax returns the highest fraction of the sandbox deadline any
// container of this process used, with that container's wall time.
func DeadlineUsedMax() (fraction float64, deadline time.Duration) {
	return float64(deadlineUsed.Load()) / 1e6, sandboxTimeout
}

func recordDeadlineUse(elapsed time.Duration) {
	f := int64(float64(elapsed) / float64(sandboxTimeout) * 1e6)
	for {
		cur := deadlineUsed.Load()
		if f <= cur || deadlineUsed.CompareAndSwap(cur, f) {
			return
		}
	}
}

func nextContainerSeq() uint64 {
	return atomic.AddUint64(&containerSeq, 1)
}

func makeContainerName(prefix string) string {
	seq := nextContainerSeq()
	return fmt.Sprintf("%s-%d-%d-%d", prefix, os.Getpid(), time.Now().UnixNano(), seq)
}

func forceRemoveContainer(cname string) error {
	if strings.TrimSpace(cname) == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, dockerBin, "rm", "-f", cname)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker rm -f %s: %w (%s)", cname, err, strings.TrimSpace(out.String()))
	}
	return nil
}

var (
	selfOwnerOnce sync.Once
	selfOwnerVal  string
)

// selfOwner is this process's owner label value.
func selfOwner() string {
	selfOwnerOnce.Do(func() {
		pid := os.Getpid()
		start, _ := processStart("/proc", pid)
		selfOwnerVal = fmt.Sprintf("%d:%s:%s", pid, start, pidNamespace("self"))
	})
	return selfOwnerVal
}

// processStart reads a process's start time (field 22 of /proc/<pid>/stat,
// after the parenthesised command name, which may hold spaces).
func processStart(proc string, pid int) (string, error) {
	raw, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "stat"))
	if err != nil {
		return "", err
	}
	s := string(raw)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return "", fmt.Errorf("malformed /proc/%d/stat", pid)
	}
	fields := strings.Fields(s[i+1:])
	if len(fields) < 20 {
		return "", fmt.Errorf("malformed /proc/%d/stat", pid)
	}
	return fields[19], nil
}

// PID numbers and /proc are local to a namespace. In particular, cleanup
// inside an isolated shell cannot infer that a host process has exited.
func pidNamespace(pid string) string {
	ns, _ := os.Readlink("/proc/" + pid + "/ns/pid")
	return ns
}

// Linux UAPI PID_NS_INIT_INO (linux/nsfs.h, 0xeffffffc). Only the
// initial namespace can see all nested owners through its /proc.
const initialPIDNamespace = "pid:[4026531836]"

func ownerAlive(owner, local string) bool {
	pidText, rest, ok := strings.Cut(owner, ":")
	pid, err := strconv.Atoi(pidText)
	start, ns, scoped := strings.Cut(rest, ":")
	if !ok || err != nil || pid <= 0 {
		return false
	}
	if scoped && (start == "" || ns == "" || local == "") {
		return true // no reliable identity on this platform
	}
	if !scoped && local != initialPIDNamespace {
		return true // legacy pid:start may name a host process
	}
	if scoped && ns != local {
		return local != initialPIDNamespace || nestedOwnerAlive("/proc", pidText, start, ns)
	}
	got, err := processStart("/proc", pid)
	if err != nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	return got == start
}

// Match the innermost PID in NSpid, not the PID allocated by the host.
// Check start ticks first to avoid reading every process's status file.
func nestedOwnerAlive(proc, pid, start, ns string) bool {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return true
	}
	for _, entry := range entries {
		hostPID, err := strconv.Atoi(entry.Name())
		if err != nil || !entry.IsDir() {
			continue
		}
		got, err := processStart(proc, hostPID)
		if errors.Is(err, os.ErrNotExist) || err == nil && got != start {
			continue
		}
		dir := filepath.Join(proc, entry.Name())
		ownerNS, err := os.Readlink(filepath.Join(dir, "ns/pid"))
		if err == nil && ownerNS != ns {
			continue
		}
		status, err := os.ReadFile(filepath.Join(dir, "status"))
		if err != nil {
			return true
		}
		_, tail, ok := strings.Cut(string(status), "\nNSpid:")
		line, _, _ := strings.Cut(tail, "\n")
		ids := strings.Fields(line)
		if !ok || len(ids) == 0 || ids[len(ids)-1] == pid {
			return true
		}
	}
	return false
}

// CleanupOrphanedContainers removes the stray containers labeled
// tartarus.ephemeral=true whose owner process is gone (CP 7.17a: a live
// run's containers are left alone). exitedOwners are owner values to treat
// as gone (the docker-bounded.sh exit trap names its own process). It returns
// how many it removed and how many it kept for live owners.
func CleanupOrphanedContainers(ctx context.Context, exitedOwners ...string) (int, int, error) {
	listCtx, cancelList := context.WithTimeout(ctx, 15*time.Second)
	defer cancelList()
	psCmd := exec.CommandContext(listCtx, dockerBin, "ps", "-a", "--filter", "label="+EphemeralLabel,
		"--format", `{{.ID}} {{.Label "`+OwnerLabelKey+`"}}`)
	var stdout, stderr bytes.Buffer
	psCmd.Stdout = &stdout
	psCmd.Stderr = &stderr
	if err := psCmd.Run(); err != nil {
		return 0, 0, formatDockerError(DefaultImage(), err, stderr.String())
	}
	raw := strings.TrimSpace(stdout.String())
	if raw == "" {
		return 0, 0, nil
	}
	var ids []string
	kept := 0
	local := pidNamespace("self")
	for _, line := range strings.Split(raw, "\n") {
		id, owner, _ := strings.Cut(strings.TrimSpace(line), " ")
		owner = strings.TrimSpace(owner)
		if id == "" {
			continue
		}
		exited := slices.Contains(exitedOwners, owner) && strings.HasSuffix(owner, ":"+local)
		if !exited && ownerAlive(owner, local) {
			kept++
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return 0, kept, nil
	}

	rmCtx, cancelRm := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelRm()
	rmArgs := append([]string{"rm", "-f"}, ids...)
	rmCmd := exec.CommandContext(rmCtx, dockerBin, rmArgs...)
	var rmErr bytes.Buffer
	rmCmd.Stderr = &rmErr
	if err := rmCmd.Run(); err != nil {
		return 0, kept, fmt.Errorf("remove orphaned containers (%v): %w (%s)", ids, err, strings.TrimSpace(rmErr.String()))
	}
	return len(ids), kept, nil
}

// CleanupJobContainers removes every Tartarus container labelled with job
// (CP 8.21e): a job's own cleanup after it was stopped, which never touches
// another job's containers, live or not.
func CleanupJobContainers(ctx context.Context, job string) (int, error) {
	if strings.TrimSpace(job) == "" {
		return 0, nil
	}
	listCtx, cancelList := context.WithTimeout(ctx, 15*time.Second)
	defer cancelList()
	psCmd := exec.CommandContext(listCtx, dockerBin, "ps", "-a", "--filter", "label="+EphemeralLabel,
		"--filter", "label="+JobLabelKey+"="+job, "--format", "{{.ID}}")
	var stdout, stderr bytes.Buffer
	psCmd.Stdout = &stdout
	psCmd.Stderr = &stderr
	if err := psCmd.Run(); err != nil {
		return 0, formatDockerError(DefaultImage(), err, stderr.String())
	}
	ids := strings.Fields(stdout.String())
	if len(ids) == 0 {
		return 0, nil
	}
	rmCtx, cancelRm := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelRm()
	rmCmd := exec.CommandContext(rmCtx, dockerBin, append([]string{"rm", "-f"}, ids...)...)
	var rmErr bytes.Buffer
	rmCmd.Stderr = &rmErr
	if err := rmCmd.Run(); err != nil {
		return 0, fmt.Errorf("remove job %s containers (%v): %w (%s)", job, ids, err, strings.TrimSpace(rmErr.String()))
	}
	return len(ids), nil
}

// DepMount describes a read-only dependency slice bind-mounted at /deps/<Name>.
// A non-empty Target mounts HostDir read-only there instead (timing tests
// use it to bench an archived tree against that tree's own runtime headers).
type DepMount struct {
	Name    string
	HostDir string
	Target  string
}

// HostMSVCSDKDir returns ~/.cache/tartarus/msvc-sdk on the host (never redistributed).
func HostMSVCSDKDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "tartarus", "msvc-sdk"), nil
}

// NoCoreDumpUlimit disables core dumps in every sandbox container. With a
// pipe kernel.core_pattern (systemd-coredump) only a limit of 1 is skipped
// by the kernel; 0 still runs the host crash handler.
const NoCoreDumpUlimit = "core=1:1"

// ImageIncludeDir is where the image installs the Tartarus runtime headers
// and sources (docker/Dockerfile).
const ImageIncludeDir = "/opt/tartarus/include"

// RunInSandboxRaw executes tartarus-runner inside a locked-down ephemeral Docker container
// and returns raw stdout JSON bytes. If hostPath is non-empty, it is mounted read-only at /workspace/src.
func RunInSandboxRaw(ctx context.Context, image, hostPath string, runnerArgs ...string) ([]byte, error) {
	return RunInSandboxRawWithDeps(ctx, image, hostPath, nil, runnerArgs...)
}

// buildSandboxArgs assembles the sandbox `docker run`. A non-nil runner is
// mounted read-only at RunnerMountPath (CP 7.19d: the image has none).
func buildSandboxArgs(containerName, image, hostPath string, deps []DepMount, runner *Runner, runnerArgs ...string) ([]string, error) {
	if image == "" {
		image = DefaultImage()
	}

	// CP 7.12a: the resolved size, clamped to the host, never a raw value.
	res := envcfg.SandboxResources()
	budget := envcfg.HostBudget()
	// CP 7.15a: no sandbox starts whose caps exceed the host budget.
	if err := envcfg.CheckPlan(budget, res); err != nil {
		return nil, fmt.Errorf("host budget: %w", err)
	}
	mem := strconv.FormatInt(res.MemoryBytes, 10)
	args := append(ContainerRunArgs(),
		"--name", containerName,
		"--network=none",
		"--read-only",
		"--cap-drop=ALL",
		"--cap-add=SYS_PTRACE",
		"--security-opt=no-new-privileges",
		"--cpus="+strconv.Itoa(res.CPUs),
		"--memory="+mem,
		"--memory-swap="+mem,
		"--pids-limit="+DefaultSandboxPidsLimit,
		// ContainerRunArgs sets RLIMIT_CORE=1: the kernel then skips core
		// dumps even when the host pipes them to systemd-coredump (a 0 limit
		// does not stop a pipe), so gates that crash on purpose never reach
		// the host crash reporter or its desktop notifications.
		"--tmpfs", "/tmp:rw,exec,nosuid,nodev,size=512m",
	)

	if runner != nil {
		mount, err := runnerMountArg(*runner)
		if err != nil {
			return nil, err
		}
		args = append(args, "--mount", mount)
	}

	if hostPath != "" {
		absPath, err := filepath.Abs(hostPath)
		if err != nil {
			return nil, fmt.Errorf("resolve host path: %w", err)
		}
		args = append(args, "-v", absPath+":/workspace/src:ro")
	}

	for _, d := range deps {
		absDep, err := filepath.Abs(d.HostDir)
		if err != nil {
			return nil, fmt.Errorf("resolve dep %q path: %w", d.Name, err)
		}
		target := "/deps/" + d.Name
		if d.Target != "" {
			target = d.Target
		}
		args = append(args, "-v", absDep+":"+target+":ro")
	}

	if v := os.Getenv(envcfg.FormalTimeoutEnv); v != "" {
		args = append(args, "-e", envcfg.FormalTimeoutEnv+"="+v)
	}
	// The runner sizes the L5 fan-out from the container it really got.
	// The container is already the budget (pinned to the island), so the
	// runner applies no second reserve; it times on the host's bench CPU.
	args = append(args,
		"-e", envcfg.SandboxCPUsEnv+"="+strconv.Itoa(res.CPUs),
		"-e", envcfg.SandboxMemoryEnv+"="+mem,
		"-e", envcfg.HostReserveCPUsEnv+"=0",
		"-e", envcfg.HostReserveMemoryEnv+"=0",
		"-e", envcfg.BenchCPUEnv+"="+strconv.Itoa(budget.BenchCPU))
	// CP 7.19f: each L5 program records its start and end in the container's
	// own /tmp, which the host reads on a timeout (stdout is lost then).
	args = append(args, "-e", l5timing.FileEnv+"="+l5timing.SandboxFile)
	if l5timing.Path() != "" {
		args = append(args, "-e", l5timing.StderrEnv+"=1")
	}
	for _, name := range []string{envcfg.L5JobsEnv, envcfg.L5SkipUnreachedEnv, envcfg.L5BudgetShareEnv, envcfg.L5AssertFormEnv, envcfg.L5OnlyProgramEnv} {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			args = append(args, "-e", name+"="+v)
		}
	}
	if envcfg.L5OnlyProgram() != "" && envcfg.L5NoFallback() {
		args = append(args, "-e", envcfg.L5NoFallbackEnv+"=1")
	}

	if sdkDir, err := HostMSVCSDKDir(); err == nil {
		if info, serr := os.Stat(filepath.Join(sdkDir, "crt", "include")); serr == nil && info.IsDir() {
			args = append(args, "-v", sdkDir+":/opt/tartarus/msvc-sdk:ro")
		}
	}

	args = append(args, image, "tartarus-runner")
	args = append(args, runnerArgs...)
	return args, nil
}

// RunInSandboxRawWithDeps executes tartarus-runner inside a locked-down ephemeral Docker container
// with optional read-only dependency slice mounts under /deps/<name>.
func RunInSandboxRawWithDeps(ctx context.Context, image, hostPath string, deps []DepMount, runnerArgs ...string) ([]byte, error) {
	return RunInSandboxWithInput(ctx, image, hostPath, deps, nil, nil, runnerArgs...)
}

// lineTap gives each whole line of a running sandbox's stderr to take as it comes.
// What take leaves, and a line that never ended, stays in rest.
type lineTap struct {
	take func(line []byte) bool
	rest *bytes.Buffer
	part []byte
}

func (t *lineTap) Write(p []byte) (int, error) {
	n := len(p)
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			t.part = append(t.part, p...)
			return n, nil
		}
		line := append(t.part, p[:i+1]...)
		if t.part, p = nil, p[i+1:]; !t.take(line[:len(line)-1]) {
			t.rest.Write(line)
		}
	}
}

func (t *lineTap) end() { t.rest.Write(t.part) }

// RunInSandboxWithInput passes an optional runner protocol payload on stdin. take,
// if set, sees each line of the runner's stderr while the sandbox runs and says
// whether it was meant for it (CP 9.14a).
func RunInSandboxWithInput(ctx context.Context, image, hostPath string, deps []DepMount, input []byte, take func(line []byte) bool, runnerArgs ...string) ([]byte, error) {
	if image == "" {
		image = DefaultImage()
	}
	cname := makeContainerName("tartarus-run")
	runner, err := ResolveRunner()
	if err != nil {
		return nil, err
	}
	args, err := buildSandboxArgs(cname, image, hostPath, deps, &runner, runnerArgs...)
	if err != nil {
		return nil, err
	}

	if input != nil {
		args = append([]string{"run", "-i"}, args[1:]...)
	}

	// CP 8.21l: quiet mode, before anything else waits (a timing step may
	// hold this process back until it ends).
	if err := registerHostWork(ctx); err != nil {
		return nil, err
	}
	// CP 7.19d: the run's sandbox slot, before the deadline starts.
	release, err := acquireSandboxSlot(ctx)
	if err != nil {
		return nil, fmt.Errorf("sandbox slot: %w", err)
	}
	defer release()
	// CP 8.21e: the sandbox's CPU tokens and memory, also before.
	res := envcfg.SandboxResources()
	releaseTokens, err := acquireSandboxTokens(ctx, res.CPUs, res.MemoryBytes)
	if err != nil {
		return nil, fmt.Errorf("sandbox tokens: %w", err)
	}
	defer releaseTokens()

	runCtx, cancel := context.WithTimeout(ctx, sandboxTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, dockerBin, args...)
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}

	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	tap := lineTap{take: take, rest: &stderr}
	if take != nil {
		cmd.Stderr = &tap
	}

	done := make(chan struct{})
	watcherDone := make(chan struct{})
	var unfinished string
	readTried := false
	go func() {
		defer close(watcherDone)
		select {
		case <-runCtx.Done():
			// CP 7.19f: name the L5 harnesses still running before the
			// container (and its timing file) goes.
			if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				unfinished = unfinishedL5(cname)
				readTried = true
			}
			_ = removeContainerFn(cname)
		case <-done:
		}
	}()

	started := time.Now()
	runErr := cmd.Run()
	recordDeadlineUse(time.Since(started))
	close(done)
	<-watcherDone
	tap.end()
	if hostTiming := l5timing.Path(); hostTiming != "" && stderr.Len() > 0 {
		l5timing.ForwardFromStderr(hostTiming, stderr.Bytes())
	}

	if ctxErr := runCtx.Err(); ctxErr != nil {
		if !readTried && errors.Is(ctxErr, context.DeadlineExceeded) {
			// The watcher may have seen done first; the container is
			// removed only below then.
			unfinished = unfinishedL5(cname)
		}
		_ = removeContainerFn(cname)
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			if unfinished != "" {
				return nil, fmt.Errorf("sandbox container %s timed out after %s; %s", cname, sandboxTimeout, unfinished)
			}
			return nil, fmt.Errorf("sandbox container %s timed out after %s", cname, sandboxTimeout)
		}
		return nil, fmt.Errorf("sandbox container %s cancelled: %w", cname, ctxErr)
	}

	rawOut := bytes.TrimSpace(stdout.Bytes())
	if len(rawOut) > 0 {
		return rawOut, nil
	}
	if runErr != nil {
		_ = removeContainerFn(cname)
		return nil, formatDockerError(image, runErr, stderr.String())
	}
	return nil, fmt.Errorf("empty output from tartarus-runner")
}

// unfinishedL5Timeout bounds reading the timing file of a timed-out
// container: the read is best effort (a container out of PIDs or memory
// cannot start `cat`; `docker cp` cannot read a tmpfs), and the slot is
// held until the container is removed.
const unfinishedL5Timeout = 2 * time.Second

// unfinishedL5 reads a running container's L5 timing file and names the
// programs that never finished (CP 7.19f), or returns "".
func unfinishedL5(cname string) string {
	ctx, cancel := context.WithTimeout(context.Background(), unfinishedL5Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, dockerBin, "exec", cname, "cat", l5timing.SandboxFile)
	cmd.WaitDelay = 500 * time.Millisecond
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return ""
	}
	return l5timing.DescribeTimeout(out, time.Now())
}

func formatDockerError(image string, runErr error, stderr string) error {
	trimmed := strings.TrimSpace(stderr)
	if errors.Is(runErr, exec.ErrNotFound) {
		return fmt.Errorf("docker CLI not found in PATH (%v). Install Docker; for a local build run 'TARTARUS_IMAGE=tartarus:dev make image'", runErr)
	}
	lower := strings.ToLower(trimmed)
	switch {
	case strings.Contains(lower, "unable to find image") || strings.Contains(lower, "no such image"):
		return fmt.Errorf("docker image %q not found locally: re-run without --image to pull the pinned image, pass --image <ref>, or build locally with 'TARTARUS_IMAGE=tartarus:dev make image' (%s)", image, trimmed)
	case strings.Contains(lower, "cannot connect to the docker daemon") || strings.Contains(lower, "is the docker daemon running"):
		return fmt.Errorf("docker daemon is not reachable: start your Docker daemon (e.g. Docker Desktop or systemctl start docker) (%s)", trimmed)
	case strings.Contains(lower, "permission denied"):
		return fmt.Errorf("permission denied talking to Docker: add your user to the docker group or adjust socket permissions (%s)", trimmed)
	default:
		if trimmed != "" {
			return fmt.Errorf("sandbox container failed (%v): %s", runErr, trimmed)
		}
		return fmt.Errorf("sandbox container failed: %v", runErr)
	}
}

// RunInSandbox executes tartarus-runner inside a locked-down ephemeral Docker container
// and decodes a verification/doctor/contract diag.Report.
func RunInSandbox(ctx context.Context, image, sliceDir string, runnerArgs ...string) (diag.Report, error) {
	return RunInSandboxWithDeps(ctx, image, sliceDir, nil, runnerArgs...)
}

// RunInSandboxWithDeps executes tartarus-runner with read-only /deps/<name> mounts
// and decodes a verification/doctor/contract diag.Report.
func RunInSandboxWithDeps(ctx context.Context, image, sliceDir string, deps []DepMount, runnerArgs ...string) (diag.Report, error) {
	rawOut, err := RunInSandboxRawWithDeps(ctx, image, sliceDir, deps, runnerArgs...)
	if err != nil {
		return diag.Report{}, err
	}
	var rep diag.Report
	if uerr := json.Unmarshal(rawOut, &rep); uerr != nil {
		return diag.Report{}, fmt.Errorf("invalid output from tartarus-runner: %w (%s)", uerr, string(rawOut))
	}
	return rep, nil
}

// RunSetupMSVC runs xwin inside a temporary networked container to populate hostOutDir
// after the user explicitly accepts the Microsoft EULA.
func RunSetupMSVC(ctx context.Context, image, hostOutDir string) (string, error) {
	if image == "" {
		image = DefaultImage()
	}
	if err := os.MkdirAll(hostOutDir, 0755); err != nil {
		return "", fmt.Errorf("mkdir %s: %w", hostOutDir, err)
	}
	absOut, err := filepath.Abs(hostOutDir)
	if err != nil {
		return "", err
	}

	uid := os.Getuid()
	gid := os.Getgid()
	cname := makeContainerName("tartarus-msvc")
	args := append(ContainerRunArgs(),
		"--name", cname,
		"--cpus="+msvcSetupCPUs,
		"--memory="+msvcSetupMemory,
		"--memory-swap="+msvcSetupMemory,
	)
	if uid >= 0 && gid >= 0 {
		args = append(args, "--user", fmt.Sprintf("%d:%d", uid, gid))
	}
	args = append(args,
		"--env", "HOME=/tmp",
		"--tmpfs", "/tmp:rw,nosuid,nodev,size=512m",
		"-v", absOut+":/out:rw",
		image,
		"xwin", "--accept-license", "--cache-dir", "/out/.xwin-cache", "splat", "--output", "/out",
	)
	if err := registerHostWork(ctx); err != nil { // CP 8.21l quiet mode
		return "", err
	}
	cmd := exec.CommandContext(ctx, dockerBin, args...)
	cmd.WaitDelay = 2 * time.Second
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	done := make(chan struct{})
	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case <-ctx.Done():
			_ = removeContainerFn(cname)
		case <-done:
		}
	}()
	runErr := cmd.Run()
	close(done)
	<-watcherDone
	if runErr != nil {
		_ = removeContainerFn(cname)
		return out.String(), fmt.Errorf("xwin setup failed (%v): %s", runErr, out.String())
	}
	_ = os.RemoveAll(filepath.Join(absOut, ".xwin-cache"))
	return out.String(), nil
}

// RunToolInSandbox runs one image tool (argv[0], e.g. clang++-20) in the same
// locked-down ephemeral container as the runner, with hostDir mounted
// read-only as the working directory /workspace/src and a tmpfs /tmp for
// outputs. It returns stdout and stderr; err is non-nil on a non-zero exit.
// Tests use it to reach the image toolchain without a host install (CP 5.11).
func RunToolInSandbox(ctx context.Context, image, hostDir string, argv ...string) (string, string, error) {
	if len(argv) == 0 {
		return "", "", errors.New("RunToolInSandbox: empty command")
	}
	if image == "" {
		image = DefaultImage()
	}
	cname := makeContainerName("tartarus-tool")
	args, err := buildSandboxArgs(cname, image, hostDir, nil, nil)
	if err != nil {
		return "", "", err
	}
	// buildSandboxArgs ends with image, "tartarus-runner": swap in the tool.
	args = append(args[:len(args)-1], argv...)
	args = append(args[:2], append([]string{"-w", "/workspace/src"}, args[2:]...)...)

	if err := registerHostWork(ctx); err != nil { // CP 8.21l quiet mode
		return "", "", err
	}
	release, err := acquireSandboxSlot(ctx)
	if err != nil {
		return "", "", fmt.Errorf("sandbox slot: %w", err)
	}
	defer release()
	res := envcfg.SandboxResources()
	releaseTokens, err := acquireSandboxTokens(ctx, res.CPUs, res.MemoryBytes)
	if err != nil {
		return "", "", fmt.Errorf("sandbox tokens: %w", err)
	}
	defer releaseTokens()
	runCtx, cancel := context.WithTimeout(ctx, sandboxTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, dockerBin, args...)
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if runCtx.Err() != nil {
		_ = removeContainerFn(cname)
		return stdout.String(), stderr.String(), fmt.Errorf("sandbox tool %s: %w", argv[0], runCtx.Err())
	}
	if runErr != nil {
		return stdout.String(), stderr.String(), fmt.Errorf("sandbox tool %s: %w", argv[0], runErr)
	}
	return stdout.String(), stderr.String(), nil
}
