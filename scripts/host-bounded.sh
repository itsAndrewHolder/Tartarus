#!/usr/bin/env bash
# scripts/host-bounded.sh -- run a host-side Tartarus command inside the host
# budget (CP 7.15a): on the CPU island only (taskset), at lower priority
# (nice 10), with GOMAXPROCS at the island's size and, where a user systemd
# manager exists, a 4 GiB memory scope. The desktop keeps the reserved CPUs
# (scripts/host-budget.sh) whatever the command does.
#
# Usage: scripts/host-bounded.sh <command> [args...]
# The Makefile uses it as SHELL, so every recipe line runs inside it.
#
# Quiet mode (CP 8.21k): every command this script runs is registered host
# work. It holds a shared flock on <stamps>/host-work.lock for its whole life:
# the descriptor survives the exec below, so the command and every child that
# keeps it hold the registration, and the kernel drops it when the last of
# them ends (a killed process leaves nothing stale behind). A timing step
# (scripts/run-alone.sh) first takes <stamps>/host-gate.lock, so a new
# registration waits here until the step ends, then waits for the exclusive
# lock on host-work.lock, that is for registered work to finish. A command
# already inside registered work (TARTARUS_HOST_WORK_FD set: a nested make
# recipe, or a child of a registered Go program, whose exec closed the
# descriptor) is covered by that registration and takes no new one. <stamps>
# is trailing-verify.sh's stamp directory, where the timing lock lives too
# (scripts/test-host-bounded.sh checks the two scripts agree).
#
# Env: TARTARUS_HOST_RESERVE_CPUS (default 4), TARTARUS_HOST_SCOPE_MEMORY
# (default 4G), TARTARUS_HOST_BOUNDED=0 (skip CPU and memory setup for an
# already bounded caller; the command is still registered),
# TARTARUS_STAMP_DIR (default ~/.cache/tartarus/verify-stamps),
# TARTARUS_QUIET_WAIT (seconds a new registration waits for a timing step,
# default 7200), TARTARUS_QUIET_NOTE (seconds between progress lines while it
# waits, default 60). Linux still requires prlimit for the core guard.
set -euo pipefail

if [ "$#" -eq 0 ]; then
	echo "usage: host-bounded.sh <command> [args...]" >&2
	exit 2
fi

# quiet_register takes this command's registration (see Quiet mode above).
quiet_register() {
	local stamps qwait note waited=0 step gate work
	[ -z "${TARTARUS_HOST_WORK_FD:-}" ] || return 0
	command -v flock >/dev/null 2>&1 || {
		echo "host-bounded: flock not found (util-linux): this command is not registered for quiet mode" >&2
		return 0
	}
	if [ -n "${TARTARUS_STAMP_DIR:-}" ]; then
		stamps=$TARTARUS_STAMP_DIR
	elif [ -n "${HOME:-}" ]; then
		stamps=$HOME/.cache/tartarus/verify-stamps
	else
		echo "host-bounded: neither TARTARUS_STAMP_DIR nor HOME is set: no place for the quiet-mode locks: FAILED" >&2
		exit 1
	fi
	case $stamps in /*) ;; *) stamps=$PWD/$stamps ;; esac
	qwait=${TARTARUS_QUIET_WAIT:-7200}
	note=${TARTARUS_QUIET_NOTE:-60}
	case $qwait$note in *[!0-9]*)
		echo "host-bounded: TARTARUS_QUIET_WAIT and TARTARUS_QUIET_NOTE are whole seconds: FAILED" >&2
		exit 1
		;;
	esac
	[ "$note" -gt 0 ] || note=1
	mkdir -p -- "$stamps" || {
		echo "host-bounded: mkdir $stamps FAILED" >&2
		exit 1
	}
	exec {gate}>>"$stamps/host-gate.lock" || {
		echo "host-bounded: open $stamps/host-gate.lock FAILED" >&2
		exit 1
	}
	if ! flock -n "$gate"; then
		echo "host-bounded: waiting for a timing step to finish (quiet mode, at most ${qwait}s): $*" >&2
		while :; do
			step=$note
			[ $((qwait - waited)) -ge "$step" ] || step=$((qwait - waited))
			if [ "$step" -gt 0 ] && flock -w "$step" "$gate"; then
				break
			fi
			waited=$((waited + step))
			if [ "$waited" -ge "$qwait" ]; then
				echo "host-bounded: a timing step still held the quiet gate after ${qwait}s: FAILED" >&2
				exit 1
			fi
			echo "host-bounded: still waiting for a timing step to finish (${waited}s of ${qwait}s)" >&2
		done
	fi
	exec {work}>>"$stamps/host-work.lock" || {
		echo "host-bounded: open $stamps/host-work.lock FAILED" >&2
		exit 1
	}
	# Immediate while this holds the gate: a timing step takes the exclusive
	# lock only while it holds the gate, and drops it before the gate.
	flock -s -w "$qwait" "$work" || {
		echo "host-bounded: shared lock on $stamps/host-work.lock FAILED" >&2
		exit 1
	}
	exec {gate}>&-
	export TARTARUS_HOST_WORK_FD=$work
}
quiet_register "$@"
# Limit this process tree only, including nested and already-bounded calls.
# Linux skips a piped core handler at exactly one byte. Bash ulimit -c uses
# blocks, and a soft limit alone can be raised by a child.
if [[ $OSTYPE == linux* ]]; then
	prlimit --pid "$$" --core=1:1 || {
		echo "host-bounded: could not set the one-byte core limit" >&2
		exit 1
	}
fi

if [ "${TARTARUS_HOST_BOUNDED:-1}" = "0" ] || [ "${TARTARUS_HOST_BOUNDED_INNER:-}" = "1" ]; then
	exec "$@"
fi

if ! command -v taskset >/dev/null 2>&1; then
	echo "host-bounded: taskset not found (util-linux): running unpinned" >&2
	exec nice -n 10 "$@"
fi

# shellcheck source=scripts/host-budget.sh
. "$(dirname "${BASH_SOURCE[0]}")/host-budget.sh"
island="$(host_island)"
cpus="$(host_budget_cpus)"
export GOMAXPROCS="$cpus" TARTARUS_HOST_BOUNDED_INNER=1

# A nested call (a recipe that runs make again) is already inside the scope.
if command -v systemd-run >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
	exec systemd-run --user --scope --quiet --collect \
		-p MemoryMax="${TARTARUS_HOST_SCOPE_MEMORY:-4G}" -p MemorySwapMax=0 \
		--setenv=GOMAXPROCS="$cpus" --setenv=TARTARUS_HOST_BOUNDED_INNER=1 \
		taskset -c "$island" nice -n 10 "$@"
fi
echo "host-bounded: no user systemd manager: CPU island $island and nice 10 only, no memory scope" >&2
exec taskset -c "$island" nice -n 10 "$@"
