//go:build linux

package export

import "syscall"

// Tests here run programs they built from an export, and one that is wrong
// can crash. A core limit of exactly 1 keeps the desktop's crash handler out
// of it (0 does not): see internal/gates/nocore_linux_test.go.
func init() {
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 1, Max: 1})
}
