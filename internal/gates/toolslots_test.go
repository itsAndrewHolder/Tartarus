package gates

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// withToolSlots gives the test its own slot count. Not parallel: the slots
// are shared by every runCmd of the process.
func withToolSlots(t *testing.T, n int) {
	t.Helper()
	old := toolSlots
	toolSlots = make(chan struct{}, n)
	t.Cleanup(func() { toolSlots = old })
}

// TestToolSlots (CP 8.30): the time limit measures the tool, not its wait for
// a CPU, and a tool that does run past its limit still fails and says so.
func TestToolSlots(t *testing.T) {
	ctx := context.Background()

	t.Run("wait_is_not_charged", func(t *testing.T) {
		withToolSlots(t, 1)
		const limit = 2 * time.Second // five in a row take 2.5 s
		start := time.Now()
		res := make([]cmdResult, 5)
		var wg sync.WaitGroup
		for i := range res {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res[i] = runCmd(ctx, limit, nil, "", "sleep", "0.5")
			}()
		}
		wg.Wait()
		for i, r := range res {
			if r.TimedOut || r.ExitCode != 0 || r.Duration >= limit {
				t.Errorf("tool %d: timed out %t, exit %d, %s; want a clean run inside %s", i, r.TimedOut, r.ExitCode, r.Duration, limit)
			}
		}
		if got := time.Since(start); got < 2500*time.Millisecond {
			t.Errorf("five tools on one slot took %s, so they overlapped", got)
		}
	})

	t.Run("limit_still_kills", func(t *testing.T) {
		withToolSlots(t, 1)
		r := runCmd(ctx, 200*time.Millisecond, nil, "", "sh", "-c", "echo 't.c:1:2: warning: seen first' >&2; exec sleep 20")
		if !r.TimedOut || r.ExitCode != -1 || r.Duration > 10*time.Second {
			t.Fatalf("timed out %t, exit %d after %s; want a kill at the limit", r.TimedOut, r.ExitCode, r.Duration)
		}
		ds := buildDiags("L4-tysan", "clang-20", "T-L4-TYSAN-COMPILE", r)
		last := ds[len(ds)-1]
		if last.RuleID != "T-L4-TYSAN-COMPILE" || last.FaultClass != diag.FaultTimeout || !strings.Contains(last.Message, "sh timed out after 200ms.") {
			t.Errorf("last finding = %+v; want the time limit named", last)
		}
		if c := buildFaultClass(r); c != diag.FaultTimeout {
			t.Errorf("run class = %q, want %q", c, diag.FaultTimeout)
		}
		if next := runCmd(ctx, 5*time.Second, nil, "", "true"); next.ExitCode != 0 {
			t.Errorf("the killed tool kept its slot: %+v", next)
		}
	})

	t.Run("cancelled_wait_returns", func(t *testing.T) {
		withToolSlots(t, 1)
		held, release := holdToolSlot(ctx)
		defer release()
		if r := runCmd(held, 5*time.Second, nil, "", "true"); r.ExitCode != 0 {
			t.Errorf("a tool under a held slot: %+v", r)
		}
		cctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
		if r := runCmd(cctx, 5*time.Second, nil, "", "true"); r.ExitCode == 0 {
			t.Error("a tool ran without a slot after its context ended")
		}
	})

	t.Run("compile_error_stays_one", func(t *testing.T) {
		r := cmdResult{ExitCode: 1, Stderr: "ld: cannot find -lnothing"}
		ds := buildDiags("L4-tysan", "clang-20", "T-L4-TYSAN-COMPILE", r)
		if len(ds) != 1 || ds[0].FaultClass != "" || buildFaultClass(r) != diag.FaultCompile {
			t.Errorf("plain compile failure = %+v, class %q", ds, buildFaultClass(r))
		}
	})
}
