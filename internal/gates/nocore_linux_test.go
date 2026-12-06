//go:build linux

package gates

import "syscall"

// Tests here kill processes on purpose (TestSignalSegv, TestSignalAbrt,
// TestAssertTrapIsAssertClass). The host's core_pattern pipes to
// systemd-coredump, which pops a desktop "Process crashed" toast per kill. A
// core limit of exactly 1 makes the kernel skip a pipe handler (0 does not),
// the same rule as the sandbox's --ulimit core=1:1; children inherit it.
func init() {
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 1, Max: 1})
}
