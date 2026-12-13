package docker

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// CP 7.19d: a run-wide cap on live sandbox containers, taken at container
// start (before the sandbox deadline starts) instead of around a whole
// tartarus process, so a process's host phases overlap other containers.
// Env-gated: with SandboxSlotDirEnv unset no slot is taken. The E2E run sets
// both variables (internal/e2e/run_test.go); every process that inherits them
// shares the cap through flock(2) on <dir>/slot<i>, with <dir>/queue letting
// one waiter at a time poll (the protocol of the CP 7.19b slot wrapper).
const (
	SandboxSlotDirEnv = "TARTARUS_SANDBOX_SLOT_DIR"
	SandboxSlotsEnv   = "TARTARUS_SANDBOX_SLOTS"
)

// sandboxSlotConfig reads the env: dir "" means no cap.
func sandboxSlotConfig() (string, int, error) {
	dir := strings.TrimSpace(os.Getenv(SandboxSlotDirEnv))
	if dir == "" {
		return "", 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(SandboxSlotsEnv)))
	if err != nil || n < 1 {
		return "", 0, fmt.Errorf("%s=%q needs %s, a positive count (got %q)",
			SandboxSlotDirEnv, dir, SandboxSlotsEnv, os.Getenv(SandboxSlotsEnv))
	}
	return dir, n, nil
}

// acquireSandboxSlot takes one slot when the env asks for a cap and returns
// its release; without the env it takes nothing. The wait honours ctx.
func acquireSandboxSlot(ctx context.Context) (func(), error) {
	dir, n, err := sandboxSlotConfig()
	if err != nil || dir == "" {
		return func() {}, err
	}
	return AcquireSlot(ctx, dir, n)
}
