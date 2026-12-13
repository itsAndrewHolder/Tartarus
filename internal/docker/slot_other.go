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
