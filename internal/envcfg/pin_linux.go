//go:build linux

package envcfg

import (
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

// cpuSetWords holds 1024 CPUs, glibc's cpu_set_t.
const cpuSetWords = 16

type cpuSet [cpuSetWords]uint64

func getAffinity(tid int) (cpuSet, bool) {
	var s cpuSet
	_, _, errno := syscall.RawSyscall(syscall.SYS_SCHED_GETAFFINITY, uintptr(tid), uintptr(len(s)*8), uintptr(unsafe.Pointer(&s[0])))
	return s, errno == 0
}

func setAffinity(tid int, s *cpuSet) {
	_, _, _ = syscall.RawSyscall(syscall.SYS_SCHED_SETAFFINITY, uintptr(tid), uintptr(len(s)*8), uintptr(unsafe.Pointer(&s[0])))
}

// PinToIsland (CP 8.21e) narrows this process, every thread of it, and so
// every process it starts, to the CPUs it may already use that are inside
// the host budget's island: a Tartarus process never runs on the desktop's
// reserved CPUs, however it was started. It never widens a narrower set (a
// taskset to the bench CPU, scripts/host-bounded.sh) and leaves a set with
// no island CPU alone. It reports whether it changed anything.
func PinToIsland() bool {
	cur, ok := getAffinity(0)
	if !ok {
		return false
	}
	var island cpuSet
	for _, c := range HostBudget().Island {
		if c >= 0 && c < cpuSetWords*64 {
			island[c/64] |= 1 << (c % 64)
		}
	}
	want, empty, same := cpuSet{}, true, true
	for i := range want {
		want[i] = cur[i] & island[i]
		empty = empty && want[i] == 0
		same = same && want[i] == cur[i]
	}
	if empty || same {
		return false
	}
	// A thread started while the first pass runs inherits from its creator,
	// which the second pass reaches if the first missed it.
	for pass := 0; pass < 2; pass++ {
		tasks, err := os.ReadDir("/proc/self/task")
		if err != nil {
			setAffinity(0, &want)
			return true
		}
		for _, t := range tasks {
			if tid, err := strconv.Atoi(t.Name()); err == nil {
				setAffinity(tid, &want)
			}
		}
	}
	return true
}
