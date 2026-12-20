#!/usr/bin/env bash
# scripts/preflight-slices.sh (CP 8.27a): the slice checks of
# scripts/card-preflight.sh step 4, sourced. Every slice of the L1 list gets
# one `check --fast`, then every slice of the L3 list gets one
# `check --only <gate>` per gate of PREFLIGHT_L3_GATES: the checks the step
# ran one at a time before CP 8.27a, now several side by side.
#
# Host limits: each check is its own `tartarus check`, so each sandbox takes
# its CPUs and memory from the host-wide ledger (internal/docker/tokens.go)
# and waits there when the island or the memory budget is full. The job counts
# below only say how many checks are started; they never raise the budget.
#   L1  TARTARUS_CHECK_JOBS, default 2: the sandbox size is part of the gate
#       cache key, so L1 keeps the size `make dogfood` and the card's own
#       `check --fast` lines use, and all of them share results.
#   L3  TARTARUS_CHECK_JOBS, default 3 (the E2E suite's split, 4 CPUs each
#       instead of 6, the same deadline): an `--only` run reads and writes no
#       gate cache.
#
# Order: results are judged and printed in list order, so a failure names the
# first failing check of the list whatever finished first. A failure stops
# the step: nothing new starts, the running checks are stopped.
# pool_stop (also the caller's EXIT trap) stops every running check, which
# removes its own container, then removes what is left of this run's job and
# of no other.
#
# The caller sets CP, WORK, TARTARUS_IMAGE and fail(), and runs in the repo
# root. Tests: scripts/test-preflight-slices.sh.

PREFLIGHT_L3_GATES=(L3-sparc-leon3 L3-sparc-user L3-kernel L3-sparc64-user)
# How long a stopped check has to remove its container before it is killed.
PREFLIGHT_STOP_GRACE=${PREFLIGHT_STOP_GRACE:-40}

declare -A POOL_PIDS=() # running checks: pid -> task number
POOL_JOB=""

# pool_stop: stop every running check and leave no container of this run.
pool_stop() {
	local pid until
	[ "${#POOL_PIDS[@]}" -gt 0 ] || return 0
	trap '' HUP INT TERM # a second signal must not cut the cleanup short
	for pid in "${!POOL_PIDS[@]}"; do
		kill -TERM "$pid" 2>/dev/null || true
	done
	until=$((SECONDS + PREFLIGHT_STOP_GRACE))
	for pid in "${!POOL_PIDS[@]}"; do
		while kill -0 "$pid" 2>/dev/null && [ "$SECONDS" -lt "$until" ]; do
			sleep 0.1
		done
		if kill -0 "$pid" 2>/dev/null; then kill -KILL "$pid" 2>/dev/null || true; fi
		wait "$pid" 2>/dev/null || true
	done
	POOL_PIDS=()
	./bin/tartarus cleanup --job "$POOL_JOB" --json >/dev/null 2>&1 ||
		echo "card-preflight $CP: stopped, but tartarus cleanup --job $POOL_JOB FAILED" >&2
}

# pool <jobs> <start> <judge> <n>: runs tasks 0..n-1, at most <jobs> at once.
# `<start> i` execs task i's check (it runs in a background subshell, so its
# pid is the check's); `<judge> i` reads its report once every earlier task
# has passed, prints its line, and calls fail() on a failure.
pool() {
	local jobs=$1 start=$2 judge=$3 n=$4 next=0 judged=0 pid rc
	local -A finished=()
	while [ "$judged" -lt "$n" ]; do
		while [ "${#POOL_PIDS[@]}" -lt "$jobs" ] && [ "$next" -lt "$n" ]; do
			"$start" "$next" &
			POOL_PIDS[$!]=$next
			next=$((next + 1))
		done
		pid="" rc=0
		wait -n -p pid "${!POOL_PIDS[@]}" || rc=$?
		[ -n "$pid" ] && [ -n "${POOL_PIDS[$pid]:-}" ] || fail "lost track of a running check (wait exit $rc)"
		finished[${POOL_PIDS[$pid]}]=1
		unset "POOL_PIDS[$pid]"
		while [ -n "${finished[$judged]:-}" ]; do
			"$judge" "$judged"
			judged=$((judged + 1))
		done
	done
}

l1_start() {
	local s=${L1_SLICES[$1]}
	exec ./bin/tartarus check "core/$s" --phase verify --fast --image "$TARTARUS_IMAGE" --json >"$WORK/l1-$s.json" 2>"$WORK/l1-$s.err"
}
l1_judge() {
	local s=${L1_SLICES[$1]} out cached total
	out="$WORK/l1-$s.json"
	if ! jq -e '.status == "pass"' "$out" >/dev/null 2>&1; then
		jq -r '.diagnostics[]? | "  \(.rule_id // .ruleId // "?") \(.file // "")\(if .line then ":" + (.line|tostring) else "" end) \(.message)"' "$out" 2>/dev/null | head -20 >&2 || true
		tail -5 "$WORK/l1-$s.err" >&2 || true
		fail "Layer 1 of core/$s ($(jq -r '.status // "no report"' "$out" 2>/dev/null))"
	fi
	cached=$(jq -r '[.gates[] | select(.summary == "cached" or (.summary // "" | endswith(" (cached)")))] | length' "$out" 2>/dev/null || echo "?")
	total=$(jq -r '.gates | length' "$out" 2>/dev/null || echo "?")
	echo "card-preflight $CP: L1 core/$s pass ($cached of $total gates cached)"
}

# An L3 task is (slice, gate): task i is gate i mod 4 of slice i div 4.
l3_start() {
	local s=${L3_SLICES[$(($1 / ${#PREFLIGHT_L3_GATES[@]}))]} g=${PREFLIGHT_L3_GATES[$(($1 % ${#PREFLIGHT_L3_GATES[@]}))]}
	export TARTARUS_CHECK_JOBS=$L3_JOBS # the sandbox size for this split
	exec ./bin/tartarus check "core/$s" --phase verify --only "$g" --image "$TARTARUS_IMAGE" --json >"$WORK/l3-$s-$g.json" 2>"$WORK/l3-$s-$g.err"
}
l3_judge() {
	local s=${L3_SLICES[$(($1 / ${#PREFLIGHT_L3_GATES[@]}))]} g=${PREFLIGHT_L3_GATES[$(($1 % ${#PREFLIGHT_L3_GATES[@]}))]} out st
	out="$WORK/l3-$s-$g.json"
	# A report that passes without naming the gate is no pass of that gate.
	st=$(jq -r --arg g "$g" '[.gates[]? | select(.name == $g) | .status][0] // (if .status == "pass" or .status == "skipped" then "gate not in the report" else .status end) // "no report"' "$out" 2>/dev/null || echo "no report")
	case "$st" in
	pass | skipped) ;;
	*)
		jq -r '.diagnostics[]? | "  \(.rule_id // "?") \(.message)"' "$out" 2>/dev/null | head -20 >&2 || true
		tail -5 "$WORK/l3-$s-$g.err" >&2 || true
		fail "$g of core/$s (${st:-no report})"
		;;
	esac
	if [ $((($1 + 1) % ${#PREFLIGHT_L3_GATES[@]})) -eq 0 ]; then
		echo "card-preflight $CP: L3 core/$s pass"
	fi
}

# preflight_slices: L1_SLICES, then L3_SLICES (arrays the plan wrote).
preflight_slices() {
	local t l1_jobs=${TARTARUS_CHECK_JOBS:-2}
	# wait -n -p needs bash 5.1.
	[ "$((BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1]))" -ge 501 ] || fail "bash $BASH_VERSION is older than 5.1"
	L3_JOBS=${TARTARUS_CHECK_JOBS:-3}
	case "$l1_jobs" in '' | 0* | *[!0-9]*) fail "TARTARUS_CHECK_JOBS=$l1_jobs is not a positive number" ;; esac
	# A job of this run's own, never an inherited one: pool_stop removes every
	# container of it.
	POOL_JOB=preflight-$$-$(date +%s)
	export TARTARUS_JOB=$POOL_JOB
	# A signal ends the `wait` at once; the EXIT trap then runs pool_stop.
	trap 'exit 129' HUP
	trap 'exit 130' INT
	trap 'exit 143' TERM
	t=$SECONDS
	pool "$l1_jobs" l1_start l1_judge "${#L1_SLICES[@]}"
	echo "card-preflight $CP: L1 of ${#L1_SLICES[@]} slice(s) in $((SECONDS - t)) s ($l1_jobs side by side)"
	t=$SECONDS
	pool "$L3_JOBS" l3_start l3_judge $((${#L3_SLICES[@]} * ${#PREFLIGHT_L3_GATES[@]}))
	echo "card-preflight $CP: L3 of ${#L3_SLICES[@]} slice(s) in $((SECONDS - t)) s ($L3_JOBS side by side)"
	trap - HUP INT TERM
}
