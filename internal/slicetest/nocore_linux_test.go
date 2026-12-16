//go:build linux

package slicetest

import "syscall"

// Tests here kill processes on purpose (TestRtAssertGoldenBytes's trap,
// TestOsSignals, TestOverlapEntryAssert's run-time assert); this is a copy of
// internal/gates/nocore_linux_test.go, kept equal by TestSliceTestCopiesMatch.
// The host's core_pattern pipes to systemd-coredump, which pops a desktop
// "Process crashed" toast per kill. A core limit of exactly 1 makes the kernel
// skip a pipe handler (0 does not), the same rule as the sandbox's
// --ulimit core=1:1; children inherit it.
func init() {
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 1, Max: 1})
}
