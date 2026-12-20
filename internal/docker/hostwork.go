package docker

import (
	"errors"
	"path/filepath"
)

// Quiet-mode environment, shared with scripts/host-quiet.sh.
const (
	HostWorkFDEnv  = "TARTARUS_HOST_WORK_FD"
	QuietWaitEnv   = "TARTARUS_QUIET_WAIT"
	QuietNoteEnv   = "TARTARUS_QUIET_NOTE"
	StampDirEnv    = "TARTARUS_STAMP_DIR"
	quietWaitSecs  = 7200
	quietNoteSecs  = 60
	hostGateLock   = "host-gate.lock"
	hostWorkLock   = "host-work.lock"
	quietWhoPrefix = "tartarus"
)

// QuietStampDir is the directory of the quiet-mode locks: TARTARUS_STAMP_DIR,
// else ~/.cache/tartarus/verify-stamps (scripts/trailing-verify.sh's stamp
// directory, where the timing lock lives too).
func QuietStampDir(getenv func(string) string) (string, error) {
	dir := getenv(StampDirEnv)
	if dir == "" {
		home := getenv("HOME")
		if home == "" {
			return "", errors.New("neither " + StampDirEnv + " nor HOME is set: no place for the quiet-mode locks")
		}
		dir = filepath.Join(home, ".cache", "tartarus", "verify-stamps")
	}
	return filepath.Abs(dir)
}
