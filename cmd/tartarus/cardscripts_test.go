package main

import (
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// runScriptTest runs one of the repo's script test suites and requires its
// final success line. The suite runs on a copy that holds all of scripts/ and
// the reads named, nothing else, so Go runs the test again when one of them
// changes and a read nobody named is missing (internal/scripttest). These
// tests replay after a preflight; TestCardPreflight, which cannot, has a
// package of its own (internal/cardpreflight).
func runScriptTest(t *testing.T, limit time.Duration, want, shell, script string, reads ...string) {
	t.Helper()
	dir := scripttest.Stage(t, "../..", append([]string{"scripts"}, reads...)...)
	scripttest.Run(t, dir, limit, want, shell, script)
}

// TestCardVerifySpine (CP 8.21d) runs scripts/test-card-verify.sh: besides the
// block runner's cases it checks the per-line timing table and JSON on a
// two-line fixture card (T17), the spine's hand-off of the kept fresh cache
// to the card's lines, the "done by the spine" skips and the cache removal
// (T18), and that a failing preflight stops the run before any card line
// (T19). CP 9.19a: a block that ends before its last line is no pass (T26,
// T27), and what the stamp of a pass holds (T28).
func TestCardVerifySpine(t *testing.T) {
	runScriptTest(t, 5*time.Minute, "card-verify: all tests passed", "sh", "scripts/test-card-verify.sh", "docs/v0.4.0/checkpoints/M*.md")
}

// TestTrailingVerify (CP 8.21j) runs scripts/test-trailing-verify.sh: the
// stamps of the trailing make verify-run (pass, fail, running, crashed,
// missing, unreadable), last-close across reopens and every index.md,
// last-pass, check --wait, the close gate, the drift line, wait-idle, and
// start's refusals, and real runs on a stub repository. CP 9.19a: a plan index
// in another form, a close that the history does not have, the unit tests
// inside the run, and a close commit that card-verify did not see.
//
// Its liveness half (CP 8.28a) runs scripts/test-trailing-liveness.sh: a live
// run whose process is hidden by a PID namespace, the verdict published while
// it is looked at, legacy and damaged records on both sides of the boundary,
// a start during a paused cleanup, SIGKILL with a surviving step, and a
// reused pid. The two scripts share nothing and run side by side.
func TestTrailingVerify(t *testing.T) {
	t.Run("stamps", func(t *testing.T) {
		t.Parallel()
		runScriptTest(t, 5*time.Minute, "test-trailing-verify: all tests passed", "bash", "scripts/test-trailing-verify.sh")
	})
	t.Run("liveness", func(t *testing.T) {
		t.Parallel()
		runScriptTest(t, 5*time.Minute, "test-trailing-liveness: all tests passed", "bash", "scripts/test-trailing-liveness.sh")
	})
}

// TestHostBoundedQuiet (CP 8.21k) runs scripts/test-host-bounded.sh: quiet
// mode's registration (scripts/host-bounded.sh) and timing step
// (scripts/run-alone.sh) in a private stamp directory: wait, block, inherit,
// a killed or TERMed process, no cycle with a trailing run's step, the
// refusals and the progress lines.
func TestHostBoundedQuiet(t *testing.T) {
	runScriptTest(t, 5*time.Minute, "test-host-bounded: all tests passed", "bash", "scripts/test-host-bounded.sh")
}

// TestDockerBounded (CP 8.21l) runs scripts/test-docker-bounded.sh with fake
// docker, timeout, systemd-run and tartarus: the CPU island, the cgroup-capped
// builder, the cleanup trap's orphan check, and quiet mode (a Docker job is
// registered host work; island takes no lock; work inside a registration
// takes no second one).
func TestDockerBounded(t *testing.T) {
	runScriptTest(t, 5*time.Minute, "test-docker-bounded: PASS", "sh", "scripts/test-docker-bounded.sh")
}

// TestBenchIRQs (CP 8.21l) runs scripts/test-bench-irqs.sh on a fake /proc,
// /sys, /run and /: which interrupts can land on the bench CPUs, apply
// (movable ones and the default moved, a managed one recorded as kept),
// masks past 32 CPUs, the per-step count, install and uninstall, and the
// refusal without root on the real machine.
func TestBenchIRQs(t *testing.T) {
	runScriptTest(t, 2*time.Minute, "test-bench-irqs: all tests passed", "bash", "scripts/test-bench-irqs.sh")
}

// TestPreflightSlices (CP 8.27a) runs scripts/test-preflight-slices.sh with a
// fake tartarus: the preflight's slices step side by side runs exactly the
// (slice, gate) checks of the one-at-a-time loop it replaced, less the lanes a
// slice does not have (CP 9.13b), a failure names
// the first failing check of the list and stops the rest, and a stopped step
// leaves no check running.
func TestPreflightSlices(t *testing.T) {
	runScriptTest(t, 2*time.Minute, "test-preflight-slices: all tests passed", "bash", "scripts/test-preflight-slices.sh")
}
