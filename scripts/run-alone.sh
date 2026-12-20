#!/usr/bin/env bash
# scripts/run-alone.sh -- run one timing test in its own `go test`
# invocation and prove it ran (CP 7.15a). `go test -run` that matches nothing
# exits 0, and a timing test skips unless selected, so the exit status alone
# proves nothing: this fails unless every named test printed `--- PASS`.
#
# Usage: scripts/run-alone.sh <TestName[/sub]>[,<TestName>...] -- go test -v ...
#
# Env: TARTARUS_TRAILING_WAIT (seconds to wait for the timing lock, default
# 7200), TARTARUS_QUIET_WAIT (seconds to wait for registered host work,
# default 7200), TARTARUS_QUIET_NOTE (seconds between progress lines while
# waiting, default 60), TARTARUS_STAMP_DIR (where the locks live),
# TARTARUS_BENCH_CPU (the CPU scripts/bench-irqs.sh watches, CP 8.21l).
set -euo pipefail

[ "$#" -ge 3 ] && [ "$2" = "--" ] || {
	echo "usage: run-alone.sh <Test>[,<Test>...] -- go test -v ..." >&2
	exit 2
}
want=$1
shift 2
quiet_wait=${TARTARUS_QUIET_WAIT:-7200}
note=${TARTARUS_QUIET_NOTE:-60}
case $quiet_wait$note in *[!0-9]*)
	echo "run-alone: TARTARUS_QUIET_WAIT and TARTARUS_QUIET_NOTE are whole seconds: FAILED" >&2
	exit 1
	;;
esac
[ "$note" -gt 0 ] || note=1
# CP 8.21j: the timing lock (scripts/trailing-verify.sh). A trailing
# verify-run holds it from start to end, so a timing test waits for one, and a
# trailing run waits for this test; taking it is one atomic step, never a
# check then a start. Inside a trailing run, fd 9 is already the lock's open
# descriptor (only a process the run started can inherit it), and flock on it
# succeeds at once: the run's own timing step never waits on itself.
lock=$("$(dirname -- "$0")/trailing-verify.sh" timing-lock) || {
	echo "run-alone: trailing-verify.sh timing-lock FAILED" >&2
	exit 1
}
dir=$(dirname -- "$lock")
mkdir -p -- "$dir"
gate_lock=$dir/host-gate.lock work_lock=$dir/host-work.lock

# CP 8.21k quiet mode (scripts/host-bounded.sh): the registration this step
# inherited, when it runs inside registered host work (a make recipe). That
# registration is this step's own and never one it waits for: it is turned
# into the exclusive lock below and back into a shared one at the end.
reg=
if [ -n "${TARTARUS_HOST_WORK_FD:-}" ]; then
	reg=$TARTARUS_HOST_WORK_FD
	case $reg in *[!0-9]*) reg= ;; esac
	if [ -z "$reg" ] || ! { [ -e "/proc/self/fd/$reg" ] && [ "/proc/self/fd/$reg" -ef "$work_lock" ]; }; then
		echo "run-alone: inside registered host work whose lock this step cannot reach (TARTARUS_HOST_WORK_FD=${TARTARUS_HOST_WORK_FD}, not an open descriptor of $work_lock): it would wait for itself: FAILED" >&2
		exit 1
	fi
fi

# restore gives the inherited registration back as a shared lock, on every
# way out: the descriptor is shared with the work around this step (the
# recipe goes on), so an exclusive lock left on it would hold every other
# registration back for that work's whole life. Normally immediate (this step
# holds the gate and the timing lock); after a failed wait another step may
# hold the work lock, and the registration waits for it like any new one.
restore() {
	[ -n "$reg" ] || return 0
	flock -s -n "$reg" && return 0
	echo "run-alone: waiting to register the surrounding work again (a timing step is running)" >&2
	flock -s -w "$quiet_wait" "$reg" || {
		echo "run-alone: could not register the surrounding work again on fd $reg: FAILED" >&2
		return 1
	}
}
log=
irqs=$(dirname -- "$0")/bench-irqs.sh irq_snap=
finish() {
	[ -z "$log" ] || rm -f "$log"
	if [ -n "$irq_snap" ]; then
		timeout 30 "$irqs" delta "$irq_snap" 2>&1 | sed 's/^/run-alone: /' >&2 || :
		rm -f "$irq_snap"
	fi
	restore || true
}
trap finish EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

# holders prints the processes outside this step's own ancestry that hold the
# work lock open: the registered work being waited for.
holders() {
	local p=$$ anc=" " fdp pid seen=" " n=0
	while [ -n "$p" ] && [ "$p" -gt 1 ]; do
		anc="$anc$p "
		p=$(sed -n 's/^PPid:[[:space:]]*//p' "/proc/$p/status" 2>/dev/null) || break
	done
	for fdp in /proc/[0-9]*/fd/*; do
		[ "$fdp" -ef "$work_lock" ] 2>/dev/null || continue
		pid=${fdp#/proc/}
		pid=${pid%%/*}
		case "$anc$seen" in *" $pid "*) continue ;; esac
		seen="$seen$pid "
		n=$((n + 1))
		[ "$n" -le 10 ] || continue
		printf '  pid %s: %s\n' "$pid" "$(tr '\0' ' ' <"/proc/$pid/cmdline" 2>/dev/null | cut -c1-160)"
	done
	[ "$n" -le 10 ] || printf '  ... and %d more\n' "$((n - 10))"
}

# wait_lock <fd> <flock mode> <seconds> <what> [list]: flock in steps of
# TARTARUS_QUIET_NOTE seconds, with a progress line (and, given list, the
# holders) after each, for at most <seconds>.
wait_lock() {
	local fd=$1 mode=$2 total=$3 what=$4 list=${5:-} waited=0 step
	while :; do
		step=$note
		[ $((total - waited)) -ge "$step" ] || step=$((total - waited))
		[ "$step" -gt 0 ] || return 1
		flock "$mode" -w "$step" "$fd" && return 0
		waited=$((waited + step))
		[ "$waited" -lt "$total" ] || return 1
		echo "run-alone: still waiting for $what (${waited}s of ${total}s)" >&2
		[ -z "$list" ] || holders >&2
	done
}

if ! { [ -e /proc/self/fd/9 ] && [ /proc/self/fd/9 -ef "$lock" ]; }; then
	exec 9>>"$lock"
fi
if ! flock -n 9; then
	# While this step waits, its registration is dropped: a trailing run's
	# own timing step, which holds the timing lock, waits for registered
	# work, and must never wait for a step that waits for it.
	[ -z "$reg" ] || flock -u "$reg"
	trail_wait=${TARTARUS_TRAILING_WAIT:-7200}
	echo "run-alone: waiting for the timing lock (a trailing verify-run or another timing test holds it; $lock)" >&2
	wait_lock 9 -x "$trail_wait" "the timing lock" || {
		echo "run-alone: the timing lock is still held after ${trail_wait}s: FAILED" >&2
		exit 1
	}
fi

# Quiet: the gate first (new registrations wait from here on), then the
# exclusive work lock (registered work has finished). Both are held until
# this process ends; the exclusive lock is given back before the gate.
exec {gate}>>"$gate_lock"
if ! flock -n "$gate"; then
	echo "run-alone: waiting for the quiet gate ($gate_lock)" >&2
	wait_lock "$gate" -x "$quiet_wait" "the quiet gate" || {
		echo "run-alone: the quiet gate was still held after ${quiet_wait}s: FAILED" >&2
		exit 1
	}
fi
if [ -n "$reg" ]; then
	work=$reg
else
	exec {work}>>"$work_lock"
fi
if ! flock -x -n "$work"; then
	echo "run-alone: quiet mode: waiting for registered host work to finish (at most ${quiet_wait}s):" >&2
	holders >&2
	wait_lock "$work" -x "$quiet_wait" "registered host work" list || {
		echo "run-alone: registered host work was still running after ${quiet_wait}s (timing step not started): FAILED" >&2
		exit 1
	}
	echo "run-alone: quiet mode: the host is quiet" >&2
fi

# The step's own children are inside it: a host-bounded.sh they run is
# covered by this step and never waits at the gate this step holds.
export TARTARUS_HOST_WORK_FD=$work
# CP 8.21l: interrupts on the bench CPU (scripts/bench-irqs.sh). One that
# can land there is a warning, never a failure (a host without the root step,
# such as a CI runner, still times); what the bench CPU took during the step
# is printed when it ends.
if [ -x "$irqs" ]; then
	timeout 30 "$irqs" check --quiet 2>&1 | sed 's/^/run-alone: warning: /' >&2 || :
	irq_snap=$(mktemp "${TMPDIR:-/tmp}/tartarus-run-alone-irqs.XXXXXX") || irq_snap=
	[ -z "$irq_snap" ] || timeout 30 "$irqs" count >"$irq_snap" 2>/dev/null || {
		rm -f "$irq_snap"
		irq_snap=
	}
fi
log=$(mktemp "${TMPDIR:-/tmp}/tartarus-run-alone.XXXXXX")
rc=0
"$@" 2>&1 | tee "$log" || rc=$?
[ "$rc" -eq 0 ] || {
	echo "run-alone: '$*' FAILED (exit $rc)" >&2
	exit "$rc"
}
IFS=, read -ra names <<<"$want"
for n in "${names[@]}"; do
	if ! grep -q -- "--- PASS: $n " "$log"; then
		echo "run-alone: $n did not run and pass (no '--- PASS: $n' line): FAILED" >&2
		exit 1
	fi
done
