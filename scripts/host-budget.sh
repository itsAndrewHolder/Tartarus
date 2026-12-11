#!/usr/bin/env bash
# scripts/host-budget.sh -- the host budget of CP 7.15a, in shell.
#
# Tartarus keeps to the island: the first (online CPUs - reserve) CPUs, never
# fewer than min(online, 8) so a small host keeps today's sandbox size. The
# desktop keeps the rest (Andrew 2026-12-11: 12 of 16 CPUs). This is the shell
# twin of internal/envcfg BudgetFor; TestShellIslandMatchesGo keeps them equal.
#
# Sourced by docker-bounded.sh and host-bounded.sh, or run:
#   host-budget.sh island     -> 0-11      (the --cpuset-cpus / taskset list)
#   host-budget.sh cpus       -> 12
#   host-budget.sh bench-cpu  -> 11
#
# Env: TARTARUS_HOST_RESERVE_CPUS (default 4), TARTARUS_BENCH_CPU.

# small_count prints its argument as a number when it is 1 to 6 decimal
# digits after trimming blanks (envcfg smallCount), and fails otherwise.
small_count() {
	local v=$1
	v="${v#"${v%%[![:space:]]*}"}"
	v="${v%"${v##*[![:space:]]}"}"
	case $v in '' | *[!0-9]*) return 1 ;; esac
	[ "${#v}" -le 6 ] || return 1
	echo $((10#$v))
}

# host_online_cpus prints the online CPU ids, one per line; when the kernel's
# list is missing or malformed, 0..nproc-1 (envcfg OnlineCPUs).
host_online_cpus() {
	local list part lo hi c out=''
	list=$(cat /sys/devices/system/cpu/online 2>/dev/null) || list=''
	IFS=, read -ra parts <<<"$list"
	for part in "${parts[@]}"; do
		part=${part//[[:space:]]/}
		[ -n "$part" ] || continue
		lo=${part%%-*} hi=${part#*-}
		case $lo$hi in *[!0-9]*) out='' && break ;; esac
		[ "$hi" -ge "$lo" ] || { out='' && break; }
		for ((c = lo; c <= hi; c++)); do out+="$c"$'\n'; done
	done
	if [ -z "$out" ]; then
		for ((c = 0; c < $(getconf _NPROCESSORS_ONLN); c++)); do out+="$c"$'\n'; done
	fi
	printf '%s' "$out"
}

# host_island_ids prints the island's CPU ids, one per line.
host_island_ids() {
	local -a online
	mapfile -t online < <(host_online_cpus)
	local reserve
	reserve=$(small_count "${TARTARUS_HOST_RESERVE_CPUS:-}") || reserve=4
	local n=${#online[@]} floor keep
	floor=$((n < 8 ? n : 8))
	keep=$((n - reserve))
	[ "$keep" -ge "$floor" ] || keep=$floor
	printf '%s\n' "${online[@]:0:keep}"
}

# host_island prints the island in the kernel's list format (0-3,8-11).
host_island() {
	local out='' start='' prev='' c
	while read -r c; do
		if [ -z "$start" ]; then
			start=$c
		elif [ "$c" -ne $((prev + 1)) ]; then
			out+="${out:+,}$start$([ "$prev" = "$start" ] || echo "-$prev")"
			start=$c
		fi
		prev=$c
	done < <(host_island_ids)
	[ -z "$start" ] || out+="${out:+,}$start$([ "$prev" = "$start" ] || echo "-$prev")"
	echo "$out"
}

host_budget_cpus() { host_island_ids | wc -l; }

# host_bench_cpu: $TARTARUS_BENCH_CPU when it is in the island, else the
# island's last CPU.
host_bench_cpu() {
	local c last='' want
	want=$(small_count "${TARTARUS_BENCH_CPU:-}") || want=-1
	while read -r c; do
		last=$c
		if [ "$c" -eq "$want" ]; then
			echo "$c"
			return
		fi
	done < <(host_island_ids)
	echo "$last"
}

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
	set -euo pipefail
	case "${1:-}" in
	island) host_island ;;
	cpus) host_budget_cpus ;;
	bench-cpu) host_bench_cpu ;;
	*)
		echo "usage: host-budget.sh island|cpus|bench-cpu" >&2
		exit 2
		;;
	esac
fi
