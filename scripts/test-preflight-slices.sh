#!/usr/bin/env bash
# scripts/test-preflight-slices.sh (CP 8.27a): scripts/preflight-slices.sh
# with a fake tartarus that logs its argv and how many of it are alive.
#   set      the checks run are exactly those of the loop it replaced (one
#            check --fast per L1 slice, one check --only per L3 lane), each
#            once, with the same arguments, and never more than the job count
#            at once. The only ones gone (CP 9.13b) name a lane the slice does
#            not have
#   lanes    a slice asked for the wrong lane, or with an unknown env, fails
#            the step: its own lane never ran
#   l1 / l3  a failing check fails the step with the slice, the gate and the
#            diagnostics; no check starts after it, none is left running, and
#            the job's cleanup runs
#   order    two failures: the earlier one of the list is named, though the
#            later one finishes first
#   noreport a check that prints nothing fails the step
#   term     SIGTERM mid-run: exit 143, every check stopped, cleanup run
# Needs no docker.
set -euo pipefail
REPO=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
T=$(mktemp -d "${TMPDIR:-/tmp}/preflight-slices.XXXXXX")
trap 'rm -rf "$T"' EXIT
fail_t() {
	echo "test-preflight-slices: FAIL: $*" >&2
	[ ! -f "$T/out" ] || tail -20 "$T/out" >&2
	exit 1
}

mkdir -p "$T/bin" "$T/state"
cat >"$T/bin/tartarus" <<'FAKE'
#!/usr/bin/env bash
# argv is logged on one line; behaviour per "<slice>:<gate or fast>" comes
# from $FAKE/plan ("<key> <sleep> <status>"), default 0.3 s and pass.
set -u
if [ "$1" = cleanup ]; then
	echo "$*" >>"$FAKE/cleanup"
	exit 0
fi
(
	flock 9
	echo "$* jobs=${TARTARUS_CHECK_JOBS:-} cpus=${TARTARUS_SANDBOX_CPUS:-} mem=${TARTARUS_SANDBOX_MEMORY:-} job=${TARTARUS_JOB:-}" >>"$FAKE/argv"
	: >"$FAKE/live.$$"
	pool=l1
	[ "${5:-}" != --only ] || pool=l3
	set -- "$FAKE"/live.*
	echo "$#" >>"$FAKE/livecount"
	echo "$#" >>"$FAKE/livecount.$pool"
) 9>"$FAKE/lock"
end() {
	rm -f "$FAKE/live.$$"
}
trap end EXIT
trap 'echo "$$" >>"$FAKE/termed"; exit 1' TERM
slice=$(basename "$2") gate=fast prev=""
for a in "$@"; do
	[ "$prev" != --only ] || gate=$a
	prev=$a
done
nap=0.3 status=pass
while read -r k n st; do
	[ "$k" != "$slice:$gate" ] || { nap=$n status=$st; }
done <"$FAKE/plan"
sleep "$nap" &
wait $!
echo "$slice:$gate" >>"$FAKE/done"
[ "$status" != noreport ] || exit 1
diags='[]'
name=$gate
[ "$status" != othergate ] || name=L3-other status=pass
summary=cached
[ "$status" != nolane ] || summary="gate does not run for this slice (its env, triage or toolchain excludes it)" status=skipped
[ "$status" != fail ] || diags='[{"rule_id":"T-FAKE","file":"x.c","line":7,"message":"planted in '"$slice:$gate"'"}]'
printf '{"status":"%s","gates":[{"name":"%s","status":"%s","summary":"%s"}],"diagnostics":%s}\n' "$status" "$name" "$status" "$summary" "$diags"
[ "$status" = pass ]
FAKE
chmod +x "$T/bin/tartarus"

# The caller card-preflight.sh is: CP, WORK, fail, the EXIT trap, the plan.
cat >"$T/run.sh" <<'RUN'
set -euo pipefail
cd "$T"
CP=fx TARTARUS_IMAGE=fake:img
WORK=$(mktemp -d "$T/work.XXXXXX")
. "$REPO/scripts/preflight-slices.sh"
trap 'pool_stop; rm -rf "$WORK"' EXIT
fail() {
	echo "card-preflight $CP: FAIL step 4 slices: $*" >&2
	exit 1
}
read -r -a L1_SLICES <<<"$L1"
read -r -a L3_SLICES <<<"$L3"
preflight_slices
echo "step done"
RUN
export T REPO FAKE="$T/state"
unset TARTARUS_CHECK_JOBS TARTARUS_SANDBOX_CPUS TARTARUS_SANDBOX_MEMORY
export TARTARUS_JOB=outer # an inherited job: never used, never cleaned up

# go <plan lines>: one run; sets RC, output in $T/out.
go() {
	rm -f "$FAKE"/*
	printf '%s\n' "$1" >"$FAKE/plan"
	RC=0
	bash "$T/run.sh" >"$T/out" 2>&1 || RC=$?
	set -- "$FAKE"/live.*
	[ ! -e "$1" ] || fail_t "checks still alive after the step: $*"
}
want() { grep -Fq -- "$1" "$T/out" || fail_t "no '$1' in the output"; }

export L1="t_a t_b t_c t_d t_e" L3="t_b t_a t_c"
for s in a:hosted b:freestanding c:hosted d:mixed; do
	mkdir -p "$T/core/t_${s%:*}"
	echo "{\"env\":\"${s#*:}\"}" >"$T/core/t_${s%:*}/tartarus.json"
done

# set: the loop before CP 8.27a, as a list of argv, less the lanes a slice
# does not have: those only ever reported a skip (the other 32-bit SPARC lane
# after running the slice's own once more).
before() {
	local s g no
	for s in $L1; do echo "check core/$s --phase verify --fast --image fake:img --json"; done
	for s in $L3; do
		case "$s" in t_b) no="L3-sparc-user L3-sparc64-user" ;; *) no=L3-sparc-leon3 ;; esac
		for g in L3-sparc-leon3 L3-sparc-user L3-kernel L3-sparc64-user; do
			case " $no " in *" $g "*) continue ;; esac
			echo "check core/$s --phase verify --only $g --image fake:img --json"
		done
	done
}
# A gate that does not apply to a slice reports skipped, as before.
go "t_a:L3-kernel 0.3 skipped"
[ "$RC" -eq 0 ] || fail_t "set: exit $RC"
want "step done"
before | sort >"$T/before"
sed 's/ jobs=.*//' "$FAKE/argv" | sort >"$T/after"
diff "$T/before" "$T/after" || fail_t "set: the checks differ from the loop before CP 8.27a (< before, > after)"
max=$(sort -n "$FAKE/livecount" | tail -1)
max1=$(sort -n "$FAKE/livecount.l1" | tail -1) max3=$(sort -n "$FAKE/livecount.l3" | tail -1)
[ "$max1" -eq 3 ] || fail_t "set: $max1 L1 checks at once, want 3"
[ "$max3" -eq 3 ] || fail_t "set: $max3 L3 checks at once, want 3"
[ "$(grep -vc 'jobs= cpus= mem= ' "$FAKE/argv")" -eq 0 ] || fail_t "set: a check does not run at the default sandbox size (it is in the gate key)"
[ "$(sort "$T/after" | uniq -d | wc -l)" -eq 0 ] || fail_t "set: a check ran twice"
[ ! -e "$FAKE/cleanup" ] || fail_t "set: a passing step ran the job cleanup"
[ "$(sed 's/.* job=//' "$FAKE/argv" | sort -u | wc -l)" -eq 1 ] || fail_t "set: the checks do not share one job"
TARTARUS_CHECK_JOBS=1 go ""
[ "$RC" -eq 0 ] || fail_t "set: TARTARUS_CHECK_JOBS=1: exit $RC"
[ "$(sort -n "$FAKE/livecount" | tail -1)" = 1 ] || fail_t "set: TARTARUS_CHECK_JOBS=1 ran checks side by side"
sed 's/ jobs=.*//' "$FAKE/argv" | diff <(before) - || fail_t "set: one job must keep the old order"
echo "test-preflight-slices: the same $(wc -l <"$T/before") checks as before, at most $max at once"

# t_b is judged once t_a, before it in the list, has ended. t_c and t_d take
# longer than t_a, so no job is free for t_e before that (with equal times the
# order of t_a and t_c was chance).
go "t_b:fast 0.05 fail
t_c:fast 20 pass
t_d:fast 20 pass"
[ "$RC" -eq 1 ] || fail_t "l1: exit $RC, want 1"
want "card-preflight fx: FAIL step 4 slices: Layer 1 of core/t_b (fail)"
want "  T-FAKE x.c:7 planted in t_b:fast"
! grep -q 'L3-\|core/t_e' "$FAKE/argv" || fail_t "l1: checks started long after the failure"
echo "test-preflight-slices: a Layer 1 failure names its slice and stops the step"

go "t_c:L3-sparc-user 0.05 nolane"
[ "$RC" -eq 1 ] || fail_t "lanes: exit $RC, want 1"
want "FAIL step 4 slices: L3-sparc-user of core/t_c (not a lane of this slice)"
L3="t_a t_d" go ""
[ "$RC" -eq 1 ] || fail_t "lanes: unknown env: exit $RC, want 1"
want "core/t_d/tartarus.json: env is mixed, not freestanding, hosted or kernel"
[ ! -e "$FAKE/argv" ] || fail_t "lanes: checks ran before the lanes were known"
echo "test-preflight-slices: a wrong or unknown lane fails the step"

go "t_b:L3-kernel 0.05 fail
t_a:L3-sparc-user 20 pass
t_a:L3-kernel 20 pass"
[ "$RC" -eq 1 ] || fail_t "l3: exit $RC, want 1"
want "card-preflight fx: FAIL step 4 slices: L3-kernel of core/t_b (fail)"
want "  T-FAKE planted in t_b:L3-kernel"
[ "$(wc -l <"$FAKE/termed")" -ge 1 ] || fail_t "l3: the running checks were not stopped"
job=$(sed -n '1s/.* job=//p' "$FAKE/argv")
[ "$job" != outer ] || fail_t "l3: the checks joined the caller's job"
grep -Fxq -- "cleanup --job $job --json" "$FAKE/cleanup" || fail_t "l3: no cleanup of job $job"
! grep -q 'core/t_c --phase verify --only' "$FAKE/argv" || fail_t "l3: checks started after the failure"
echo "test-preflight-slices: an L3 failure names slice and gate, stops the running checks and cleans up its job"

go "t_a:fast 2 fail
t_b:fast 0.05 fail"
[ "$(head -1 "$FAKE/done")" = t_b:fast ] || fail_t "order: t_b did not finish first (loaded host?)"
[ "$RC" -eq 1 ] || fail_t "order: exit $RC, want 1"
want "FAIL step 4 slices: Layer 1 of core/t_a (fail)"
echo "test-preflight-slices: of two failures the earlier slice is named"

go "t_c:L3-sparc-user 0.05 noreport"
[ "$RC" -eq 1 ] || fail_t "noreport: exit $RC, want 1"
want "FAIL step 4 slices: L3-sparc-user of core/t_c (no report)"
go "t_c:fast 0.05 noreport"
[ "$RC" -eq 1 ] || fail_t "noreport: L1 exit $RC, want 1"
want "FAIL step 4 slices: Layer 1 of core/t_c"
go "t_c:L3-kernel 0.05 othergate"
[ "$RC" -eq 1 ] || fail_t "noreport: a pass that does not name the gate: exit $RC, want 1"
want "FAIL step 4 slices: L3-kernel of core/t_c (gate not in the report)"
echo "test-preflight-slices: a check without a report of its gate fails the step"

rm -f "$FAKE"/*
printf 't_a:fast 30 pass\nt_b:fast 30 pass\nt_c:fast 30 pass\n' >"$FAKE/plan"
bash "$T/run.sh" >"$T/out" 2>&1 &
pid=$!
for _ in $(seq 1 300); do
	[ "$(cat "$FAKE/livecount" 2>/dev/null | wc -l)" -lt 3 ] || break
	sleep 0.1
done
kill -TERM "$pid"
RC=0
wait "$pid" || RC=$?
[ "$RC" -eq 143 ] || fail_t "term: exit $RC, want 143"
[ "$(wc -l <"$FAKE/termed")" -eq 3 ] || fail_t "term: not every check was stopped"
set -- "$FAKE"/live.*
[ ! -e "$1" ] || fail_t "term: checks still alive: $*"
grep -q -- '^cleanup --job ' "$FAKE/cleanup" || fail_t "term: no job cleanup"
echo "test-preflight-slices: SIGTERM stops every check and cleans up"

echo "test-preflight-slices: all tests passed"
