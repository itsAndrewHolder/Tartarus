//go:build unix

package gates

import (
	"os/exec"
	"syscall"
	"time"
)

// configureExecOracleProc isolates the child shell in its own process group so
// a timeout terminates the shell and all descendants (e.g. a hung compiler or
// test binary holding stdout/stderr pipes open).
func configureExecOracleProc(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
}
