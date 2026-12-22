//go:build linux

package gates

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

// TestSchedulerHostSafety (CP 8.21e, Hecatoncheires: Cottus) runs more
// slice checks than the island holds: job P checks six slices side by side,
// job Q two more beside it, each sandbox taking CPU tokens and memory from
// the host-wide ledger. While they run it samples every container of both
// jobs and checks the five host-safety rules: every container's cpuset is
// inside the island, the CPUs and memory limits live at once fit the island
// and the memory budget, every container has a PID limit, and no Tartarus
// process may run on a CPU outside the island. Mid-run it sends SIGTERM to
// P: none of P's containers may remain, and Q, another job, must finish
// untouched. It needs Docker and the image, so it runs only when asked for
// by name (-run TestSchedulerHostSafety) or with TARTARUS_SCHEDULER_STRESS=1.
func TestSchedulerHostSafety(t *testing.T) {
	if f := flag.Lookup("test.run"); (f == nil || !strings.Contains(f.Value.String(), "TestSchedulerHostSafety")) &&
		os.Getenv("TARTARUS_SCHEDULER_STRESS") != "1" {
		t.Skip("Docker stress test: run it by name or with TARTARUS_SCHEDULER_STRESS=1")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin", "tartarus")
	if v := os.Getenv("TARTARUS_BIN"); v != "" {
		bin = v
	}
	image := "tartarus:dev"
	if v := os.Getenv("TARTARUS_IMAGE"); v != "" {
		image = v
	}
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("%s: %v (run make build)", bin, err)
	}
	if out, err := exec.Command("docker", "image", "inspect", "--format", "{{.Id}}", image).CombinedOutput(); err != nil {
		t.Fatalf("image %s: %v: %s (run TARTARUS_IMAGE=tartarus:dev make image)", image, err, out)
	}
	budget := envcfg.HostBudget()
	island := map[int]bool{}
	for _, c := range budget.Island {
		island[c] = true
	}

	// The slices: t_prng copies beside the t_u64 they depend on.
	work := t.TempDir()
	core := filepath.Join(work, "core")
	if err := os.MkdirAll(core, 0o755); err != nil {
		t.Fatal(err)
	}
	copySlice := func(src, name string) string {
		dst := filepath.Join(core, name)
		if out, err := exec.Command("cp", "-a", filepath.Join(root, "core", src), dst).CombinedOutput(); err != nil {
			t.Fatalf("copy %s: %v: %s", src, err, out)
		}
		_ = os.Remove(filepath.Join(dst, ".tartarus-state.json"))
		return dst
	}
	copySlice("t_u64", "t_u64")
	var pDirs, qDirs []string
	for i := 0; i < 6; i++ {
		pDirs = append(pDirs, copySlice("t_prng", fmt.Sprintf("t_prng_p%d", i)))
	}
	for i := 0; i < 2; i++ {
		qDirs = append(qDirs, copySlice("t_prng", fmt.Sprintf("t_prng_q%d", i)))
	}
	stamp := strconv.FormatInt(time.Now().UnixNano(), 36)
	jobP, jobQ := "stress-p-"+stamp, "stress-q-"+stamp

	start := func(job string, dirs []string) (*exec.Cmd, *bytes.Buffer) {
		args := append([]string{"check"}, dirs...)
		args = append(args, "--phase", "verify", "--only", "L5-cbmc", "--no-cache", "--image", image)
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "TARTARUS_JOB="+job, envcfg.CheckJobsEnv+"=2")
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd, &out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	p, pOut := start(jobP, pDirs)
	q, qOut := start(jobQ, qDirs)
	var pDone, qDone = make(chan error, 1), make(chan error, 1)
	go func() { pDone <- p.Wait() }()
	go func() { qDone <- q.Wait() }()

	// The monitor: sample both jobs' containers until both jobs end.
	var (
		mu        sync.Mutex
		problems  []string
		samples   int
		maxLive   int
		maxCPUs   float64
		maxMem    int64
		seenP     = map[string]bool{}
		seenQ     = map[string]bool{}
		stopMon   = make(chan struct{})
		monDone   = make(chan struct{})
		firstPRun = make(chan struct{})
	)
	report := func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		if len(problems) < 20 {
			problems = append(problems, fmt.Sprintf(format, a...))
		}
	}
	affinity := func(pid int, what string) {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		if err != nil {
			return // already gone
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if rest, ok := strings.CutPrefix(line, "Cpus_allowed_list:"); ok {
				for _, c := range parseCPUList(strings.TrimSpace(rest)) {
					if !island[c] {
						report("%s (pid %d) may run on CPU %d, outside the island %s", what, pid, c, budget.IslandList())
					}
				}
			}
		}
	}
	go func() {
		defer close(monDone)
		signalled := false
		for {
			select {
			case <-stopMon:
				return
			case <-time.After(150 * time.Millisecond):
			}
			affinity(p.Process.Pid, "job P's tartarus")
			affinity(q.Process.Pid, "job Q's tartarus")
			for _, c := range descendants(p.Process.Pid) {
				affinity(c, "a job P child")
			}
			for _, c := range descendants(q.Process.Pid) {
				affinity(c, "a job Q child")
			}
			live := jobContainers(t, jobP, jobQ)
			mu.Lock()
			samples++
			mu.Unlock()
			cpus, mem := 0.0, int64(0)
			for _, c := range live {
				cpus += float64(c.nanoCPUs) / 1e9
				mem += c.memory
				for _, cpu := range parseCPUList(c.cpuset) {
					if !island[cpu] {
						report("container %s cpuset %q leaves the island %s", c.id, c.cpuset, budget.IslandList())
					}
				}
				if c.cpuset == "" {
					report("container %s has no cpuset", c.id)
				}
				if c.pids <= 0 {
					report("container %s has no PID limit (%d)", c.id, c.pids)
				}
				if c.memory <= 0 {
					report("container %s has no memory limit", c.id)
				}
				mu.Lock()
				if c.job == jobP {
					seenP[c.id] = true
					if !signalled {
						signalled = true
						close(firstPRun)
					}
				} else {
					seenQ[c.id] = true
				}
				mu.Unlock()
			}
			if cpus > float64(budget.CPUs) {
				report("%d containers ask for %.1f CPUs at once, the island holds %d", len(live), cpus, budget.CPUs)
			}
			if budget.MemoryBytes > 0 && mem > budget.MemoryBytes-envcfg.HostScopeMemory {
				report("%d containers hold %s of memory limits, the budget leaves %s", len(live), envcfg.FormatMemory(mem),
					envcfg.FormatMemory(budget.MemoryBytes-envcfg.HostScopeMemory))
			}
			mu.Lock()
			maxLive, maxCPUs, maxMem = max(maxLive, len(live)), max(maxCPUs, cpus), max(maxMem, mem)
			mu.Unlock()
		}
	}()

	// Mid-run: SIGTERM to job P once its first container is up and a
	// second has had time to start.
	select {
	case <-firstPRun:
	case err := <-pDone:
		t.Fatalf("job P ended before any container was seen: %v\n%s", err, pOut)
	case <-ctx.Done():
		t.Fatal("no container of job P appeared")
	}
	time.Sleep(3 * time.Second)
	if err := p.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM job P: %v", err)
	}
	select {
	case err := <-pDone:
		if err == nil {
			t.Errorf("job P exited 0 after SIGTERM mid-run (did it finish first?)\n%s", pOut)
		}
	case <-ctx.Done():
		_ = p.Process.Kill()
		t.Fatalf("job P did not stop after SIGTERM\n%s", pOut)
	}
	if n := waitNoContainers(jobP, 20*time.Second); n != 0 {
		t.Errorf("%d container(s) of job P left after SIGTERM to its parent", n)
	}
	select {
	case err := <-qDone:
		if err != nil {
			t.Errorf("job Q (another job) failed beside the stopped job P: %v\n%s", err, qOut)
		}
	case <-ctx.Done():
		_ = q.Process.Kill()
		t.Fatalf("job Q did not finish\n%s", qOut)
	}
	close(stopMon)
	<-monDone
	if n := waitNoContainers(jobQ, 20*time.Second); n != 0 {
		t.Errorf("%d container(s) of job Q left after it finished", n)
	}

	mu.Lock()
	defer mu.Unlock()
	for _, p := range problems {
		t.Error(p)
	}
	t.Logf("%d samples; containers seen: job P %d, job Q %d; at most %d live, %.1f CPUs, %d MiB at once (island %d CPUs, sandbox budget %d MiB)",
		samples, len(seenP), len(seenQ), maxLive, maxCPUs, maxMem>>20, budget.CPUs,
		(budget.MemoryBytes-envcfg.HostScopeMemory)>>20)
	if len(seenQ) < 2 {
		t.Errorf("job Q ran %d container(s), want 2 (one per slice)", len(seenQ))
	}
	if !strings.Contains(pOut.String()+qOut.String(), "sandbox tokens: waiting") {
		t.Errorf("no sandbox waited for tokens: the run never asked for more than the island\n%s\n%s", pOut, qOut)
	}
	if !strings.Contains(pOut.String(), "of job "+jobP) {
		t.Errorf("job P did not report its own cleanup:\n%s", pOut)
	}
}

type stressContainer struct {
	id, cpuset, job string
	nanoCPUs        int64
	memory, pids    int64
}

// jobContainers lists the live containers of the given jobs with their caps.
func jobContainers(t *testing.T, jobs ...string) []stressContainer {
	var ids []string
	for _, j := range jobs {
		out, err := exec.Command("docker", "ps", "-q", "--filter", "label=tartarus.job="+j).Output()
		if err != nil {
			continue
		}
		ids = append(ids, strings.Fields(string(out))...)
	}
	if len(ids) == 0 {
		return nil
	}
	args := append([]string{"inspect", "--format",
		`{{.Id}} {{.HostConfig.CpusetCpus}} {{.HostConfig.NanoCpus}} {{.HostConfig.Memory}} {{if .HostConfig.PidsLimit}}{{.HostConfig.PidsLimit}}{{else}}0{{end}} {{index .Config.Labels "tartarus.job"}}`}, ids...)
	out, _ := exec.Command("docker", args...).Output() // a container may end in between
	var cs []stressContainer
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		if len(f) != 6 {
			continue
		}
		nano, _ := strconv.ParseInt(f[2], 10, 64)
		mem, _ := strconv.ParseInt(f[3], 10, 64)
		pids, _ := strconv.ParseInt(f[4], 10, 64)
		cs = append(cs, stressContainer{id: f[0][:12], cpuset: f[1], nanoCPUs: nano, memory: mem, pids: pids, job: f[5]})
	}
	return cs
}

// waitNoContainers waits until no container (running or not) carries the
// job's label and returns how many are left at the deadline.
func waitNoContainers(job string, wait time.Duration) int {
	deadline := time.Now().Add(wait)
	for {
		out, _ := exec.Command("docker", "ps", "-aq", "--filter", "label=tartarus.job="+job).Output()
		n := len(strings.Fields(string(out)))
		if n == 0 || time.Now().After(deadline) {
			return n
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// descendants lists the pids below pid (from /proc/<pid>/task/*/children).
func descendants(pid int) []int {
	var out []int
	queue := []int{pid}
	for len(queue) > 0 && len(out) < 512 {
		cur := queue[0]
		queue = queue[1:]
		tasks, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", cur))
		for _, tf := range tasks {
			raw, err := os.ReadFile(tf)
			if err != nil {
				continue
			}
			for _, f := range strings.Fields(string(raw)) {
				if c, err := strconv.Atoi(f); err == nil {
					out = append(out, c)
					queue = append(queue, c)
				}
			}
		}
	}
	return out
}

// parseCPUList reads a cpuset list such as "0-3,8,10-11".
func parseCPUList(s string) []int {
	var cpus []int
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(lo)
		if err != nil {
			continue
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(hi); err != nil {
				continue
			}
		}
		for c := a; c <= b; c++ {
			cpus = append(cpus, c)
		}
	}
	return cpus
}
