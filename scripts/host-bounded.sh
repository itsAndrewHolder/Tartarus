#!/usr/bin/env bash
# scripts/host-bounded.sh -- run a host-side Tartarus command inside the host
# budget (CP 7.15a): on the CPU island only (taskset), at lower priority
# (nice 10), with GOMAXPROCS at the island's size and, where a user systemd
# manager exists, a scope of 4 GiB memory and 2048 tasks (all Go tests at once
# reach 1.4 GiB and 274). Files the command writes to a RAM-backed /tmp count as
# its memory. The desktop keeps the reserved CPUs (scripts/host-budget.sh)
# whatever the command does.
#
# Usage: scripts/host-bounded.sh <command> [args...]
# The Makefile uses it as SHELL, so every recipe line runs inside it.
#
# Quiet mode (CP 8.21k; the registration is scripts/host-quiet.sh since CP
# 8.21l): every command this script runs is registered host work. It holds a shared flock on <stamps>/host-work.lock for its whole life:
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

# shellcheck source=scripts/host-quiet.sh
. "$(dirname "${BASH_SOURCE[0]}")/host-quiet.sh"
quiet_register host-bounded "$@"
# Limit this process tree only, including nested and already-bounded calls.
# Linux skips a piped core handler at exactly one byte. Bash ulimit -c uses
# blocks, and a soft limit alone can be raised by a child.
if [[ $OSTYPE == linux* ]]; then
	prlimit --pid "$$" --core=1:1 || {
		echo "host-bounded: could not set the one-byte core limit" >&2
		exit 1
	}
fi

# A Go test binary gets 20 minutes instead of go's own 10 (Andrew 2026-12-18
# for the power-saver profile, ledger L-072): with an empty proof store
# internal/diag alone takes 9. A -timeout on the command line or in GOFLAGS
# wins. scripts/card-verify.sh sets the same for lines that run go directly.
case " ${GOFLAGS:-}" in
*" -timeout="* | *" --timeout="*) ;;
*) export GOFLAGS="${GOFLAGS:+$GOFLAGS }-timeout=20m" ;;
esac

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
# CP 8.21l: systemd-run expands $NAME (a whole word) and ${NAME} in the
# command's arguments and turns $$ into $, as in ExecStart=, so a make
# recipe's text or a literal '$HOME' arrived changed. --expand-environment=no
# (systemd 254 and later) turns that off; an older systemd-run gets every $
# doubled, which its expansion turns back into one.
if command -v systemd-run >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
	literal=() sr_help=$(systemd-run --help 2>/dev/null || :)
	case $sr_help in
	*--expand-environment*) literal=(--expand-environment=no) ;;
	*) set -- "${@//\$/\$\$}" ;;
	esac
	exec systemd-run --user --scope --quiet --collect ${literal[@]+"${literal[@]}"} \
		-p MemoryMax="${TARTARUS_HOST_SCOPE_MEMORY:-4G}" -p MemorySwapMax=0 -p TasksMax=2048 \
		--setenv=GOMAXPROCS="$cpus" --setenv=TARTARUS_HOST_BOUNDED_INNER=1 \
		taskset -c "$island" nice -n 10 "$@"
fi
echo "host-bounded: no user systemd manager: CPU island $island and nice 10 only, no memory scope" >&2
exec taskset -c "$island" nice -n 10 "$@"
