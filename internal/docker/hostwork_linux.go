//go:build linux

package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Quiet mode for the tartarus binary (CP 8.21l; Andrew 2026-12-17, "Script +
// binary"). scripts/host-quiet.sh registers the commands host-bounded.sh and
// docker-bounded.sh run; a process that starts containers on its own (an
// agent's ./bin/tartarus check, a bare go test) registers here the same way,
// before its first image pull or container: the same lock files, the same
// waits and the same environment. A timing step (scripts/run-alone.sh) then
// waits for it, and it waits for a running timing step.
//
// The registration is a shared flock on <stamps>/host-work.lock, taken behind
// <stamps>/host-gate.lock, and held for the rest of the process's life (the
// kernel drops it when the process ends, so a killed one leaves nothing
// behind). As in the shell, children inherit it (CP 8.21l: Go opens every
// file close-on-exec, so this one is made inheritable) with
// TARTARUS_HOST_WORK_FD: a host-bounded.sh run by one takes no second
// registration, a child that outlives its parent stays registered until it
// ends, and a run-alone.sh run by one turns the registration into its own
// exclusive lock instead of waiting for its own parent.

// hostWork is one process's registration.
type hostWork struct {
	mu      sync.Mutex
	covered bool     // registered here, or inside a registration already
	work    *os.File // the shared lock, kept open for the process's life
}

var processHostWork hostWork

// registerHostWork registers this process as host work, once; later calls
// return at once. Callers: every image pull and container start in this
// package.
func registerHostWork(ctx context.Context) error { return hostWorkRegister(ctx) }

// hostWorkRegister is registerHostWork's body; TestContainerStartsRegister
// swaps it to see every call site use it.
var hostWorkRegister = func(ctx context.Context) error {
	return processHostWork.register(ctx, hostWorkGetenv, os.Setenv, os.Stderr)
}

// hostWorkGetenv is os.Getenv, but the registration's descriptor is read past
// Go's test log (CP 8.27a). go test keys a package's cached result on every
// variable os.Getenv read; the descriptor only says whether the caller is
// registered already, so the preflight's `host-bounded.sh go test` and a
// card's bare `go test ./...` would never share a result.
func hostWorkGetenv(name string) string {
	if name == HostWorkFDEnv {
		v, _ := syscall.Getenv(name)
		return v
	}
	return os.Getenv(name)
}

// quietSeconds reads a whole-seconds setting, as host-quiet.sh does.
func quietSeconds(getenv func(string) string, name string, def int) (int, error) {
	v := getenv(name)
	if v == "" {
		return def, nil
	}
	if strings.Trim(v, "0123456789") != "" {
		return 0, fmt.Errorf("%s and %s are whole seconds (got %s=%q)", QuietWaitEnv, QuietNoteEnv, name, v)
	}
	// Decimal with leading zeros, as host-quiet.sh reads it; capped so a
	// huge value cannot overflow a time.Duration (68 years is forever here).
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil || n > math.MaxInt32 {
		return math.MaxInt32, nil
	}
	return int(n), nil
}

func (h *hostWork) register(ctx context.Context, getenv func(string) string, setenv func(string, string) error, stderr io.Writer) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.covered {
		return nil
	}
	if getenv(HostWorkFDEnv) != "" {
		h.covered = true
		return nil
	}
	stamps, err := QuietStampDir(getenv)
	if err != nil {
		return fmt.Errorf("quiet mode: %w", err)
	}
	wait, err := quietSeconds(getenv, QuietWaitEnv, quietWaitSecs)
	if err != nil {
		return fmt.Errorf("quiet mode: %w", err)
	}
	note, err := quietSeconds(getenv, QuietNoteEnv, quietNoteSecs)
	if err != nil {
		return fmt.Errorf("quiet mode: %w", err)
	}
	if note == 0 {
		note = 1
	}
	if err := os.MkdirAll(stamps, 0o755); err != nil {
		return fmt.Errorf("quiet mode: %w", err)
	}
	open := func(name string) (*os.File, error) {
		return os.OpenFile(filepath.Join(stamps, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	}
	gate, err := open(hostGateLock)
	if err != nil {
		return fmt.Errorf("quiet mode: %w", err)
	}
	// The gate is held only while the registration is taken, as in
	// host-quiet.sh; on an error flockWait has already closed it.
	if err := flockWait(ctx, gate, syscall.LOCK_EX, wait, note, stderr,
		quietWhoPrefix+": waiting for a timing step to finish (quiet mode, at most %ds): starting a container\n",
		quietWhoPrefix+": still waiting for a timing step to finish (%ds of %ds)\n"); err != nil {
		if errors.Is(err, errQuietTimeout) {
			return fmt.Errorf("quiet mode: a timing step still held the quiet gate after %ds", wait)
		}
		return fmt.Errorf("quiet mode: %s/%s: %w", stamps, hostGateLock, err)
	}
	defer gate.Close()
	work, err := open(hostWorkLock)
	if err != nil {
		return fmt.Errorf("quiet mode: %w", err)
	}
	// Immediate while this holds the gate: a timing step takes the exclusive
	// lock only while it holds the gate.
	if err := flockWait(ctx, work, syscall.LOCK_SH, wait, note, io.Discard, "", ""); err != nil {
		return fmt.Errorf("quiet mode: shared lock on %s/%s: %w", stamps, hostWorkLock, err)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, work.Fd(), syscall.F_SETFD, 0); errno != 0 {
		_ = work.Close()
		return fmt.Errorf("quiet mode: make %s/%s inheritable: %w", stamps, hostWorkLock, errno)
	}
	if err := setenv(HostWorkFDEnv, strconv.Itoa(int(work.Fd()))); err != nil {
		_ = work.Close()
		return fmt.Errorf("quiet mode: %w", err)
	}
	h.work = work
	h.covered = true
	return nil
}

var errQuietTimeout = errors.New("quiet-mode wait timed out")

// flockWait takes the lock on f, waiting at most total seconds and printing
// first (once, with total) and then progress (every note seconds, with the
// seconds waited and total) to stderr while it waits. One goroutine blocks in
// flock; when the wait ends without the lock, that goroutine closes f once its
// flock returns, so the descriptor is never reused under it. f is closed on
// every error.
func flockWait(ctx context.Context, f *os.File, how int, total, note int, stderr io.Writer, first, progress string) error {
	fd := int(f.Fd())
	err := syscall.Flock(fd, how|syscall.LOCK_NB)
	if err == nil {
		return nil
	}
	if err != syscall.EWOULDBLOCK && err != syscall.EINTR {
		_ = f.Close()
		return fmt.Errorf("flock: %w", err)
	}
	if first != "" {
		fmt.Fprintf(stderr, first, total)
	}
	done := make(chan error, 1)
	go func() { done <- syscall.Flock(fd, how) }()
	giveUp := func(reason error) error {
		go func() {
			<-done
			_ = f.Close()
		}()
		return reason
	}
	deadline := time.NewTimer(time.Duration(total) * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Duration(note) * time.Second)
	defer tick.Stop()
	waited := 0
	for {
		select {
		case err := <-done:
			if err != nil {
				_ = f.Close()
				return fmt.Errorf("flock: %w", err)
			}
			return nil
		case <-ctx.Done():
			return giveUp(ctx.Err())
		case <-deadline.C:
			return giveUp(errQuietTimeout)
		case <-tick.C:
			waited += note
			if progress != "" && waited < total {
				fmt.Fprintf(stderr, progress, waited, total)
			}
		}
	}
}
