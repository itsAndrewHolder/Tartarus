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
# Env: TARTARUS_HOST_RESERVE_CPUS (default 4), TARTARUS_HOST_SCOPE_MEMORY
# (default 4G), TARTARUS_HOST_BOUNDED=0 (skip CPU and memory setup for an
# already bounded caller). Linux still requires prlimit for the core guard.
set -euo pipefail

if [ "$#" -eq 0 ]; then
	echo "usage: host-bounded.sh <command> [args...]" >&2
	exit 2
fi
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
