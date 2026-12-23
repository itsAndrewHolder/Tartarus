//go:build !linux

package docker

import (
	"context"
	"errors"
)

// AcquireSlot needs flock(2); the E2E run that sets the slot env is Linux
// only, so elsewhere a configured cap is an error, never silently ignored.
func AcquireSlot(ctx context.Context, dir string, n int) (func(), error) {
	return nil, errors.New("the sandbox slot cap (" + SandboxSlotDirEnv + ") needs Linux flock(2)")
}

// LockFile is lockFile for other packages.
func LockFile(ctx context.Context, path string) (func(), error) { return lockFile(ctx, path) }

// lockFile needs flock(2): elsewhere the token ledger is not kept (the
// island and budget caps still bound each sandbox).
func lockFile(ctx context.Context, path string) (func(), error) {
	return nil, errors.New("the sandbox token ledger needs Linux flock(2)")
}
