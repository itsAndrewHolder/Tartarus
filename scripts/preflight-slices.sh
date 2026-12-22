#!/usr/bin/env bash
# scripts/preflight-slices.sh (CP 8.27a): the slice checks of
# scripts/card-preflight.sh step 4, sourced. Every slice of the L1 list gets
# one `check --fast`, then every slice of the L3 list gets one
# `check --only <gate>` per L3 lane it has (l3_gates): the checks the step
# ran one at a time before CP 8.27a, now several side by side. CP 9.13b: a
# slice has one 32-bit SPARC lane, the bare LEON3 or the hosted one, by its
# manifest's env. Asked for both, it ran the one it has twice.
#
# Host limits: each check is its own `tartarus check`, so each sandbox takes
# its CPUs and memory from the host-wide ledger (internal/docker/tokens.go)
# and waits there when the island or the memory budget is full. The job counts
# below only say how many checks are started; they never raise the budget.
# Both lists run TARTARUS_CHECK_JOBS at once (default 3, envcfg's
# DefaultCheckJobs; TestCheckJobsDefault compares them) at the size every
# check takes, so Layer 1 shares its results with `make dogfood`, the E2E run
# and the card's own `check --fast` lines (the size is part of the gate key).
# An `--only` run reads and writes no gate cache.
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

PREFLIGHT_JOBS_DEFAULT=3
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

# l3_gates <slice>: the L3 gates the slice has a lane for, one per line. Every
# env but freestanding (hosted, kernel, or none in an adopted manifest) runs on
# the hosted SPARC lanes, as in internal/gates/layer3.go. L3-kernel is always
# asked for: whether a slice makes OS calls is the runner's to say.
l3_gates() {
	local env
	env=$(jq -r '.env // ""' "core/$1/tartarus.json") || return 1
	case "$env" in
	freestanding) printf '%s\n' L3-sparc-leon3 L3-kernel ;;
	hosted | kernel | '') printf '%s\n' L3-sparc-user L3-kernel L3-sparc64-user ;;
	*)
		echo "core/$1/tartarus.json: env is $env, not freestanding, hosted or kernel" >&2
		return 1
		;;
	esac
}

# An L3 task is one "<slice> <gate>" of L3_TASKS, a slice's tasks together.
l3_start() {
	local s=${L3_TASKS[$1]% *} g=${L3_TASKS[$1]#* }
	exec ./bin/tartarus check "core/$s" --phase verify --only "$g" --image "$TARTARUS_IMAGE" --json >"$WORK/l3-$s-$g.json" 2>"$WORK/l3-$s-$g.err"
}
l3_judge() {
	local s=${L3_TASKS[$1]% *} g=${L3_TASKS[$1]#* } next=${L3_TASKS[$(($1 + 1))]:-} out st
	out="$WORK/l3-$s-$g.json"
	# A report that passes without naming the gate is no pass of that gate.
	# A gate the runner says the slice has no lane for was the wrong one to ask:
	# the slice's own lane did not run.
	st=$(jq -r --arg g "$g" '[.gates[]? | select(.name == $g) | if .status == "skipped" and (.summary // "" | startswith("gate does not run for this slice")) then "not a lane of this slice" else .status end][0] // (if .status == "pass" or .status == "skipped" then "gate not in the report" else .status end) // "no report"' "$out" 2>/dev/null || echo "no report")
	case "$st" in
	pass | skipped) ;;
	*)
		jq -r '.diagnostics[]? | "  \(.rule_id // "?") \(.message)"' "$out" 2>/dev/null | head -20 >&2 || true
		tail -5 "$WORK/l3-$s-$g.err" >&2 || true
		fail "$g of core/$s (${st:-no report})"
		;;
	esac
	if [ "${next% *}" != "$s" ]; then
		echo "card-preflight $CP: L3 core/$s pass"
	fi
}

# preflight_slices: L1_SLICES, then L3_SLICES (arrays the plan wrote).
preflight_slices() {
	local t s g gates jobs=${TARTARUS_CHECK_JOBS:-$PREFLIGHT_JOBS_DEFAULT}
	# wait -n -p needs bash 5.1.
	[ "$((BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1]))" -ge 501 ] || fail "bash $BASH_VERSION is older than 5.1"
	case "$jobs" in '' | 0* | *[!0-9]*) fail "TARTARUS_CHECK_JOBS=$jobs is not a positive number" ;; esac
	L3_TASKS=()
	for s in "${L3_SLICES[@]}"; do
		gates=$(l3_gates "$s") || fail "no L3 lanes for core/$s"
		for g in $gates; do L3_TASKS+=("$s $g"); done
	done
	# A job of this run's own, never an inherited one: pool_stop removes every
	# container of it.
	POOL_JOB=preflight-$$-$(date +%s)
	export TARTARUS_JOB=$POOL_JOB
	# A signal ends the `wait` at once; the EXIT trap then runs pool_stop.
	trap 'exit 129' HUP
	trap 'exit 130' INT
	trap 'exit 143' TERM
	t=$SECONDS
	pool "$jobs" l1_start l1_judge "${#L1_SLICES[@]}"
	echo "card-preflight $CP: L1 of ${#L1_SLICES[@]} slice(s) in $((SECONDS - t)) s ($jobs side by side)"
	t=$SECONDS
	pool "$jobs" l3_start l3_judge "${#L3_TASKS[@]}"
	echo "card-preflight $CP: L3 of ${#L3_SLICES[@]} slice(s), ${#L3_TASKS[@]} lane(s), in $((SECONDS - t)) s ($jobs side by side)"
	trap - HUP INT TERM
}
