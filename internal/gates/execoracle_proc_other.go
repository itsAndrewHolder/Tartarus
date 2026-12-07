//go:build !unix

package gates

import (
	"os/exec"
	"time"
)

func configureExecOracleProc(cmd *exec.Cmd) {
	cmd.WaitDelay = 2 * time.Second
}
