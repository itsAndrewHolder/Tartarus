package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// hostWorkHelperEnv makes the test binary the registered process of
// TestHostWorkRunAloneWaits instead of running tests.
const hostWorkHelperEnv = "TARTARUS_HOSTWORK_HELPER"

// TestMain keeps this package's unit tests, whose docker is a fake, off the
// host-wide token ledger (CP 8.21e): a real run beside them must not make
// them wait, nor they it. TestTokenLedger sets its own ledger. Likewise
// their quiet-mode registrations (CP 8.21l) go to a private directory: they
// are not the host's work, and a timing step must not hold them back.
func TestMain(m *testing.M) {
	if dir := os.Getenv(hostWorkHelperEnv); dir != "" {
		os.Exit(hostWorkHelper(dir))
	}
	scripttest.Once("internal/docker") // after the helper, which starts nothing
	_ = os.Setenv(TokenDirEnv, "off")
	stamps, err := os.MkdirTemp("", "docker-test-stamps.")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.Setenv(StampDirEnv, stamps)
	code := m.Run()
	_ = os.RemoveAll(stamps)
	os.Exit(code)
}

// hostWorkHelper registers as the binary does, marks <dir>/registered and
// waits (at most 60 s) for <dir>/release.
func hostWorkHelper(dir string) int {
	if err := registerHostWork(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "helper:", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(dir, "registered"), nil, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "helper:", err)
		return 1
	}
	for i := 0; i < 1200; i++ {
		if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
			return 0
		}
		time.Sleep(50 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr, "helper: never released")
	return 1
}
