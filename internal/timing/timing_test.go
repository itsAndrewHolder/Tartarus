package timing

import (
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

// TestPairedVerdict pins the rule on fixed samples.
func TestPairedVerdict(t *testing.T) {
	for _, tc := range []struct {
		name     string
		old, cur []float64
		want     Verdict
	}{
		{"same speed, quiet", []float64{100, 101, 100, 102, 100}, []float64{100, 100, 101, 100, 101}, Pass},
		{"faster, quiet", []float64{110, 111, 110}, []float64{100, 101, 100}, Pass},
		{"5% slower, quiet: fails", []float64{100, 100.5, 100}, []float64{105, 105.5, 105}, Fail},
		{"1% slower inside a 2% window", []float64{100, 102, 100}, []float64{101, 101, 102}, Pass},
		{"busy host: 9% spread", []float64{100, 109, 100}, []float64{100, 100, 101}, Inconclusive},
		{"busy host but far too slow: still fails", []float64{100, 109, 100}, []float64{130, 131, 130}, Fail},
		{"exactly at the ceiling", []float64{100, 105, 100}, []float64{100, 100, 100}, Pass},
	} {
		if got := Judge(tc.old, tc.cur); got.Verdict != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	calls := 0
	r, n := JudgeWithRetry(func() ([]float64, []float64) {
		calls++
		if calls == 1 {
			return []float64{100, 120}, []float64{100, 100}
		}
		return []float64{100, 101}, []float64{100, 100}
	})
	if n != 2 || r.Verdict != Pass {
		t.Fatalf("one retry after an inconclusive spread: %s after %d", r, n)
	}
}

// pinToBenchCPU locks this goroutine to one OS thread on the host's bench
// CPU, as the bench gate does with taskset.
func pinToBenchCPU(t *testing.T) int {
	t.Helper()
	cpu := envcfg.HostBudget().BenchCPU
	var mask, saved [16]uint64
	if cpu >= len(mask)*64 {
		t.Fatalf("bench CPU %d is beyond the %d-CPU affinity mask", cpu, len(mask)*64)
	}
	runtime.LockOSThread()
	if _, _, e := syscall.RawSyscall(syscall.SYS_SCHED_GETAFFINITY, 0, unsafe.Sizeof(saved), uintptr(unsafe.Pointer(&saved))); e != 0 {
		runtime.UnlockOSThread()
		t.Fatalf("read the affinity mask: %v", e)
	}
	// Give the thread its old mask back before the scheduler reuses it.
	t.Cleanup(func() {
		_, _, _ = syscall.RawSyscall(syscall.SYS_SCHED_SETAFFINITY, 0, unsafe.Sizeof(saved), uintptr(unsafe.Pointer(&saved)))
		runtime.UnlockOSThread()
	})
	mask[cpu/64] |= 1 << (cpu % 64)
	if _, _, e := syscall.RawSyscall(syscall.SYS_SCHED_SETAFFINITY, 0, unsafe.Sizeof(mask), uintptr(unsafe.Pointer(&mask))); e != 0 {
		t.Fatalf("pin to CPU %d: %v", cpu, e)
	}
	return cpu
}

var sink uint64

// work is the synthetic core: n rounds of a dependent integer chain.
func work(n int) {
	x := uint64(88172645463325252)
	for i := 0; i < n; i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	sink += x
}

// sampleNs is the median of 9 timed calls, in nanoseconds.
func sampleNs(n int) float64 {
	var s []float64
	for i := 0; i < 9; i++ {
		start := time.Now()
		work(n)
		s = append(s, float64(time.Since(start).Nanoseconds()))
	}
	return Median(s)
}

// TestSlowSyntheticCoreFails (CP 7.15a) proves the timing check can see a
// 5% regression: a synthetic core doing 5% more work than its old self is
// benched with the same pairing the real timing tests use and must fail,
// while the same core against itself must pass. It is a timing test, so it
// runs only when selected alone (make test-timing).
func TestSlowSyntheticCoreFails(t *testing.T) {
	if !Selected("TestSlowSyntheticCoreFails") {
		t.Skip("timing test: runs alone in make test-timing (-run '^TestSlowSyntheticCoreFails$')")
	}
	cpu := pinToBenchCPU(t)
	const base = 4_000_000
	work(base) // warm up
	paired := func(oldN, curN int) func() ([]float64, []float64) {
		return func() ([]float64, []float64) {
			var old, cur []float64
			for round := 0; round < 5; round++ {
				if round%2 == 0 {
					old, cur = append(old, sampleNs(oldN)), append(cur, sampleNs(curN))
				} else {
					cur, old = append(cur, sampleNs(curN)), append(old, sampleNs(oldN))
				}
			}
			return old, cur
		}
	}
	same, n := JudgeWithRetry(paired(base, base))
	t.Logf("CPU %d, A/A: %s (%d measurement(s))", cpu, same, n)
	if same.Verdict == Inconclusive {
		t.Fatal(InconclusiveMessage + ": " + same.String())
	}
	if same.Verdict != Pass {
		t.Fatalf("the same core against itself must pass: %s", same)
	}
	slow, n := JudgeWithRetry(paired(base, base+base/20))
	t.Logf("CPU %d, 5%% slower: %s (%d measurement(s))", cpu, slow, n)
	if slow.Verdict == Inconclusive {
		t.Fatal(InconclusiveMessage + ": " + slow.String())
	}
	if slow.Verdict != Fail {
		t.Fatalf("a core 5%% slower must fail the paired check: %s", slow)
	}
}
