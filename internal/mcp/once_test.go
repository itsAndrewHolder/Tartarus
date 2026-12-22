package mcp

import (
	"os"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// The servers under test start this binary on purpose, as TestHelperProcess
// alone (newTestServer); that process starts nothing.
func init() {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		scripttest.Once("internal/mcp")
	}
}
