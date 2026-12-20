package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

// checkManyStopGrace is how long a stopped slice check has to remove its
// containers before it is killed.
const checkManyStopGrace = 30 * time.Second

// checkMany (CP 8.21e, Hecatoncheires: Briareus) checks several slices side
// by side: up to envcfg.CheckJobs at once, each a child `tartarus check` with
// the same flags, all labelled with this run's job (docker.JobEnv). The
// sandboxes themselves take CPU tokens and memory from the host-wide ledger
// (internal/docker/tokens.go), so the island, the memory budget and the RAM
// guard hold however many checks run. Each slice's output is printed whole,
// in the order given, under "=== Checking <dir> ===". On SIGINT or SIGTERM
// the children are stopped, then this job's containers (and only this
// job's) are removed. The exit code is the first failing slice's.
func checkMany(dirs, flagArgs []string) int {
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "check: %v\n", err)
		return 2
	}
	ctx, stop := signalContext()
	defer stop()
	jobs := min(envcfg.CheckJobs(envcfg.HostBudget()), len(dirs))
	job := docker.JobID()
	fmt.Fprintf(os.Stderr, "check: %d slice(s), %d side by side (job %s)\n", len(dirs), jobs, job)

	type result struct {
		out  []byte
		code int
	}
	results := make([]chan result, len(dirs))
	for i := range results {
		results[i] = make(chan result, 1)
	}
	go func() {
		sem := make(chan struct{}, jobs)
		for i, d := range dirs {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results[i] <- result{code: 130}
				continue
			}
			go func(i int, d string) {
				defer func() { <-sem }()
				argv := append([]string{"check"}, flagArgs...)
				argv = append(argv, "--", d)
				cmd := exec.CommandContext(ctx, self, argv...)
				cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
				cmd.WaitDelay = checkManyStopGrace
				cmd.Env = append(os.Environ(), docker.JobEnv+"="+job)
				var buf bytes.Buffer
				cmd.Stdout, cmd.Stderr = &buf, &buf
				err := cmd.Run()
				code := 0
				var exitErr *exec.ExitError
				switch {
				case errors.As(err, &exitErr):
					code = exitErr.ExitCode()
					if code < 0 {
						code = 130 // stopped by a signal
					}
				case err != nil:
					fmt.Fprintf(&buf, "check: %s: %v\n", d, err)
					code = 2
				}
				results[i] <- result{out: buf.Bytes(), code: code}
			}(i, d)
		}
	}()
	worst := 0
	for i, d := range dirs {
		r := <-results[i]
		fmt.Printf("=== Checking %s ===\n", d)
		_, _ = os.Stdout.Write(r.out)
		if r.code != 0 && worst == 0 {
			worst = r.code
		}
	}
	if ctx.Err() != nil {
		cctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		n, err := docker.CleanupJobContainers(cctx, job)
		if err != nil {
			fmt.Fprintf(os.Stderr, "check: stopped; job cleanup: %v\n", err)
		} else {
			fmt.Fprintf(os.Stderr, "check: stopped; removed %d container(s) of job %s\n", n, job)
		}
		return 130
	}
	return worst
}
