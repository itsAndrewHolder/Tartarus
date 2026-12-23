//go:build linux

package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// slotPoll is how often the one queued waiter re-tries the slots when the
// cap is above 1 (CP 7.19b: a 0.2 s poll cost about 3% of the suite).
const slotPoll = 50 * time.Millisecond

// AcquireSlot takes one of n slots under dir (flock on dir/slot<i>) and
// returns its release. One slot blocks on the lock; more queue on dir/queue
// so one waiter at a time polls. The wait ends early when ctx ends.
func AcquireSlot(ctx context.Context, dir string, n int) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	open := func(name string) (*os.File, error) {
		return os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY, 0o644)
	}
	if n == 1 {
		f, err := open("slot0")
		if err != nil {
			return nil, err
		}
		if err := flockCtx(ctx, f, syscall.LOCK_EX); err != nil {
			return nil, err
		}
		return func() { _ = f.Close() }, nil
	}
	q, err := open("queue")
	if err != nil {
		return nil, err
	}
	if err := flockCtx(ctx, q, syscall.LOCK_EX); err != nil {
		return nil, err
	}
	defer q.Close()
	for {
		for i := 0; i < n; i++ {
			f, err := open("slot" + strconv.Itoa(i))
			if err != nil {
				return nil, err
			}
			err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				return func() { _ = f.Close() }, nil
			}
			_ = f.Close()
			if err != syscall.EWOULDBLOCK && err != syscall.EINTR {
				// No working flock here (NFS, some overlays): say so, never spin.
				return nil, fmt.Errorf("sandbox slot %s/slot%d: flock: %w", dir, i, err)
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(slotPoll):
		}
	}
}

// flockCtx blocks on the lock until it is taken or ctx ends (a blocking
// flock, so the kernel hands the lock over at once). On an error f is
// closed: at once, or, when ctx ended first, by the goroutine still blocked
// in flock once it returns, so the descriptor is never reused under it.
func flockCtx(ctx context.Context, f *os.File, how int) error {
	done := make(chan error, 1)
	go func() { done <- syscall.Flock(int(f.Fd()), how) }()
	select {
	case err := <-done:
		if err != nil {
			_ = f.Close()
		}
		return err
	case <-ctx.Done():
		go func() {
			<-done
			_ = f.Close()
		}()
		return ctx.Err()
	}
}

// LockFile is lockFile for other packages.
func LockFile(ctx context.Context, path string) (func(), error) { return lockFile(ctx, path) }

// lockFile takes an exclusive flock on path (created if missing) and
// returns its release (CP 8.21e: the sandbox token ledger's lock).
func lockFile(ctx context.Context, path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := flockCtx(ctx, f, syscall.LOCK_EX); err != nil {
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
