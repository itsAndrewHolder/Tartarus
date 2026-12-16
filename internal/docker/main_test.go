package docker

import (
	"os"
	"testing"
)

// TestMain keeps this package's unit tests, whose docker is a fake, off the
// host-wide token ledger (CP 8.21e): a real run beside them must not make
// them wait, nor they it. TestTokenLedger sets its own ledger.
func TestMain(m *testing.M) {
	_ = os.Setenv(TokenDirEnv, "off")
	os.Exit(m.Run())
}
