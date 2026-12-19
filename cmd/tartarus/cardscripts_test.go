package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// runScriptTest runs one of the repo's script test suites and requires its
// final success line.
func runScriptTest(t *testing.T, limit time.Duration, want string, argv ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = "../.."
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte(want)) {
		t.Fatalf("%v: %v\n%s", argv, err, out)
	}
	t.Logf("%s", bytes.TrimSpace(out))
}

// TestCardVerifySpine (CP 8.21d) runs scripts/test-card-verify.sh: besides the
// block runner's cases it checks the per-line timing table and JSON on a
// two-line fixture card (T17), the spine's hand-off of the kept fresh cache
// to the card's lines, the "done by the spine" skips and the cache removal
// (T18), and that a failing preflight stops the run before any card line
// (T19).
func TestCardVerifySpine(t *testing.T) {
	runScriptTest(t, 5*time.Minute, "card-verify: all tests passed", "sh", "scripts/test-card-verify.sh")
}

// TestTrailingVerify (CP 8.21j) runs scripts/test-trailing-verify.sh: the
// stamps of the trailing make verify-run (pass, fail, running, crashed,
// missing, unreadable), last-close across reopens and every index.md,
// last-pass, check --wait, the close gate, the drift line, wait-idle, and
// start's refusals; it never starts a run.
func TestTrailingVerify(t *testing.T) {
	runScriptTest(t, 5*time.Minute, "test-trailing-verify: all tests passed", "bash", "scripts/test-trailing-verify.sh")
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
// (slice, gate) checks of the one-at-a-time loop it replaced, a failure names
// the first failing check of the list and stops the rest, and a stopped step
// leaves no check running.
func TestPreflightSlices(t *testing.T) {
	runScriptTest(t, 2*time.Minute, "test-preflight-slices: all tests passed", "bash", "scripts/test-preflight-slices.sh")
}

// TestCardPreflight (CP 8.21d) runs scripts/test-card-preflight.sh: six
// planted faults, each in its own fixture tree, each caught by
// scripts/card-preflight.sh at its own step within five minutes. It needs
// docker and the tartarus:dev image (the lock and lint faults are found by
// check --fast). Inside a preflight it skips: the preflight's own go test
// would otherwise run the preflight again.
func TestCardPreflight(t *testing.T) {
	if os.Getenv("TARTARUS_PREFLIGHT") == "1" {
		t.Skip("inside scripts/card-preflight.sh, which this test runs")
	}
	limit := 9 * time.Minute
	if d, ok := t.Deadline(); ok && time.Until(d) < limit {
		limit = time.Until(d) - 10*time.Second
	}
	runScriptTest(t, limit, "test-card-preflight: all 6 planted faults caught, and the base rule holds", "bash", "scripts/test-card-preflight.sh")
}
