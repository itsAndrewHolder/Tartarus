#!/usr/bin/env bash
# scripts/test-host-bounded.sh (CP 8.21k): hermetic tests of quiet mode, the
# registration scripts/host-bounded.sh takes for every command it runs and the
# quiet step scripts/run-alone.sh takes around a timing test. No docker, no
# image, no Go; every lock lives in a private stamp directory. Order is shown
# by handshake files, never by sleeps, so a loaded host (go test ./...) cannot
# make a case pass or fail by timing.
#
#   T1  both scripts name the same locks as trailing-verify.sh
#   T2  register: a command holds its registration for its whole life, on the
#       full bounded path (systemd scope, taskset, nice) too
#   T3  nested: a command inside registered work takes no new registration
#   T4  wait: a timing step waits for registered work to finish
#   T5  block: new work waits while a timing step runs
#   T6  inherit: a step inside registered work does not wait for its own
#       registration, still waits for others, and gives it back afterwards;
#       a step that inherits the timing lock (a trailing run's) never waits
#   T7  stale: a registrant or a timing step killed with SIGKILL leaves
#       nothing behind that anyone waits for; a step stopped by TERM inside a
#       recipe gives the recipe its shared registration back
#   T8  a step waiting for the timing lock drops its registration, so the
#       step that holds the timing lock is not stuck behind it
#   T12 go's test limit: 20 minutes by default, after the caller's other
#       GOFLAGS; the caller's own -timeout wins
#   T13 the scope limits memory and the number of tasks
#   T9  refusals and progress: an unreachable inherited registration, a wait
#       that outlives TARTARUS_QUIET_WAIT, a line per TARTARUS_QUIET_NOTE
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
HB="$SCRIPT_DIR/host-bounded.sh"
RA="$SCRIPT_DIR/run-alone.sh"
TV="$SCRIPT_DIR/trailing-verify.sh"

fail() {
	printf 'test-host-bounded: FAIL: %s\n' "$*" >&2
	exit 1
}

command -v flock >/dev/null 2>&1 || fail "flock (util-linux) is required"
bash -n "$HB" || fail "bash -n failed on $HB"
bash -n "$RA" || fail "bash -n failed on $RA"
bash -n "$0" || fail "bash -n failed on $0"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/host-bounded-test.XXXXXX") || fail "mktemp failed"
BG=()
cleanup() {
	# Every hold below ends when its release file appears (or its directory
	# goes); give them a moment to see it, then kill what is left.
	touch "$WORK"/all.release 2>/dev/null || true
	sleep 0.2
	if [ "${#BG[@]}" -gt 0 ]; then
		for _p in "${BG[@]}"; do
			kill -KILL "$_p" 2>/dev/null || true
		done
	fi
	pkill -KILL -f "$WORK/" 2>/dev/null || true
	rm -rf "$WORK"
}
trap cleanup EXIT HUP INT TERM

# This suite may itself run inside registered work (make, host-bounded.sh, go
# test): none of that reaches the commands under test.
unset TARTARUS_HOST_WORK_FD TARTARUS_HOST_BOUNDED_INNER TARTARUS_QUIET_WAIT TARTARUS_QUIET_NOTE
S="$WORK/stamps"
mkdir -p "$S"
export TARTARUS_STAMP_DIR="$S" TARTARUS_TRAILING_WAIT=120
# Fast path for most cases: registration still happens, the CPU island and
# memory scope do not (T2 checks the full path).
export TARTARUS_HOST_BOUNDED=0
# run-alone.sh reads interrupts through bench-irqs.sh (CP 8.21l): a fake
# machine with nothing movable on the bench CPUs (T11 uses another).
irq_tree() { # irq_tree <dir> <affinity of irq 115>
	mkdir -p "$1/sys/devices/system/cpu/cpu11/topology" "$1/proc/irq/115/snd_hda_intel:card1"
	printf '0-15\n' >"$1/sys/devices/system/cpu/online"
	printf '10-11\n' >"$1/sys/devices/system/cpu/cpu11/topology/thread_siblings_list"
	printf 'f3ff\n' >"$1/proc/irq/default_smp_affinity"
	printf '%s\n' "$2" >"$1/proc/irq/115/smp_affinity_list"
	{
		printf '      CPU10      CPU11\n'
		printf ' 115:          0          3  IR-PCI-MSI 0-edge  snd_hda_intel:card1\n'
		printf ' RES:          0          4  Rescheduling interrupts\n'
	} >"$1/proc/interrupts"
}
irq_tree "$WORK/irq-quiet" 0-9,12-15
export TARTARUS_BENCH_CPU=11 BENCH_IRQS_PROC="$WORK/irq-quiet/proc" BENCH_IRQS_SYS="$WORK/irq-quiet/sys"

# hold <name>: stand-in for registered work: touches <name>.started, runs
# until <name>.release (or all.release) appears, touches <name>.done. It also
# ends when the work directory is gone, so a failed run's cleanup can never
# leave one polling (at most 10 minutes in any case).
cat >"$WORK/hold" <<B
#!/bin/sh
touch "$WORK/\$1.started"
n=0
while [ -d "$WORK" ] && [ ! -e "$WORK/\$1.release" ] && [ ! -e "$WORK/all.release" ] && [ "\$n" -lt 12000 ]; do
	n=\$((n + 1))
	sleep 0.05
done
touch "$WORK/\$1.done" 2>/dev/null || true
B
# body <need|-> <hold|->: a timing test's stand-in: fails when the file
# <need> is missing (it ran too early), holds like `hold` when given a name,
# then passes.
cat >"$WORK/body" <<B
#!/bin/sh
[ "\$1" = - ] || [ -e "\$1" ] || { echo "ran too early: \$1 is missing"; exit 1; }
[ "\$2" = - ] || "$WORK/hold" "\$2"
echo '--- PASS: TestQ (0.00s)'
B
# step <need|-> <hold|->: one timing step through run-alone.sh.
cat >"$WORK/step" <<B
#!/bin/sh
exec "$RA" TestQ -- "$WORK/body" "\$@"
B
# recipe <need|-> <hold|->: a make recipe line around a timing step: the
# step (in the background, its pid in recipe.steppid), then the rest of the
# recipe, which must find its registration shared again whatever the step's
# exit status.
cat >"$WORK/recipe" <<B
#!/bin/sh
"$WORK/step" "\$@" &
echo \$! >"$WORK/recipe.steppid"
wait \$! && echo step-passed || echo step-failed
flock -x -n "$S/host-work.lock" true && { echo 'registration not given back'; exit 1; }
flock -s -n "$S/host-work.lock" true || { echo 'registration left exclusive'; exit 1; }
echo recipe-continues
B
# holder [<ready file> <file to grep> <line>]: a trailing run: it holds the
# timing lock on fd 9 for its whole life, its steps register as host work,
# and its own timing step inherits both. Given a ready file, it touches it,
# then waits until <file to grep> holds <line> before its step.
cat >"$WORK/holder" <<B
#!/usr/bin/env bash
exec 9>>"$S/timing.lock"
flock -n 9 || exit 3
if [ -n "\${1:-}" ]; then
	touch "\$1"
	n=0
	until grep -qF "\$3" "\$2" 2>/dev/null; do
		n=\$((n + 1)); [ "\$n" -lt 600 ] || { echo "holder: never saw '\$3'"; exit 4; }
		sleep 0.05
	done
fi
"$HB" "$WORK/step" - -
B
chmod +x "$WORK/hold" "$WORK/body" "$WORK/step" "$WORK/recipe" "$WORK/holder"

wait_for() { # wait_for <secs> <cmd...>: poll every 0.05 s until cmd succeeds
	_n=$(($1 * 20))
	shift
	while ! "$@" >/dev/null 2>&1; do
		_n=$((_n - 1))
		[ "$_n" -gt 0 ] || return 1
		sleep 0.05
	done
}
ex_free() { flock -x -n "$S/host-work.lock" true; }
ex_busy() { ! ex_free; }
sh_free() { flock -s -n "$S/host-work.lock" true; }
gate_free() { flock -x -n "$S/host-gate.lock" true; }
gate_busy() { ! gate_free; }
started() { test -e "$WORK/$1.started"; }
release() { touch "$WORK/$1.release"; }

# --- T1: the lock paths agree with trailing-verify.sh ---
tl=$(bash "$TV" timing-lock)
[ "$tl" = "$S/timing.lock" ] || fail "T1: timing-lock is $tl"
"$HB" true || fail "T1: host-bounded.sh true failed"
[ -e "$S/host-work.lock" ] && [ -e "$S/host-gate.lock" ] || fail "T1: host-bounded.sh made no locks in $S: $(ls -A "$S")"
# The default directory too (HOME decides it when TARTARUS_STAMP_DIR is unset).
H="$WORK/home"
mkdir -p "$H"
env -u TARTARUS_STAMP_DIR HOME="$H" "$HB" true || fail "T1: host-bounded.sh with the default stamp dir failed"
dtl=$(env -u TARTARUS_STAMP_DIR HOME="$H" bash "$TV" timing-lock)
[ -e "$(dirname -- "$dtl")/host-work.lock" ] || fail "T1: default dir: no host-work.lock beside $dtl"
# A relative TARTARUS_STAMP_DIR is taken from the working directory.
(cd "$WORK" && TARTARUS_STAMP_DIR=rel "$HB" true) || fail "T1: relative stamp dir failed"
[ -e "$WORK/rel/host-work.lock" ] || fail "T1: relative stamp dir: no lock in $WORK/rel"
# Neither set: a loud refusal, not an unbound-variable crash.
rc=0
out=$(env -u TARTARUS_STAMP_DIR -u HOME "$HB" true 2>&1) || rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -qF 'neither TARTARUS_STAMP_DIR nor HOME is set' \
	|| fail "T1: no stamp dir and no HOME (rc $rc): $out"

# --- T2: a command holds its registration for its whole life ---
out=$("$HB" bash -c 'printf "%s %s\n" "$TARTARUS_HOST_WORK_FD" "$(readlink "/proc/self/fd/$TARTARUS_HOST_WORK_FD")"')
[ "$out" = "${out%% *} $S/host-work.lock" ] || fail "T2: the command's TARTARUS_HOST_WORK_FD does not name the lock: $out"
"$HB" "$WORK/hold" t2 &
p=$!
BG+=("$p")
wait_for 30 started t2 || fail "T2: setup: the command never started"
ex_busy || fail "T2: no registration while the command runs"
sh_free || fail "T2: a registration is not shared (another command could not register)"
gate_free || fail "T2: the command kept the gate"
release t2
wait "$p" || fail "T2: host-bounded.sh hold failed"
ex_free || fail "T2: the registration outlived the command"
# The full bounded path keeps the descriptor through every exec.
if command -v taskset >/dev/null 2>&1; then
	env -u TARTARUS_HOST_BOUNDED "$HB" "$WORK/hold" t2b &
	p=$!
	BG+=("$p")
	wait_for 30 started t2b || fail "T2: setup: the bounded command never started"
	ex_busy || fail "T2: no registration on the full bounded path"
	release t2b
	wait "$p" || fail "T2: bounded host-bounded.sh hold failed"
	ex_free || fail "T2: the bounded registration outlived the command"
fi

# --- T3: nested work takes no new registration, even past a held gate ---
exec {g}>>"$S/host-gate.lock"
flock -x -n "$g" || fail "T3: could not hold the gate"
rc=0
out=$(TARTARUS_HOST_WORK_FD=99 timeout 20 "$HB" echo nested 2>&1) || rc=$?
[ "$rc" -eq 0 ] && [ "$out" = nested ] || fail "T3: a nested command waited at the gate or failed (rc $rc): $out"
rc=0
out=$(TARTARUS_QUIET_WAIT=1 "$HB" echo fresh 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "T3: a fresh command did not wait at a held gate (rc $rc): $out"
printf '%s\n' "$out" | grep -qF 'waiting for a timing step to finish' || fail "T3: no wait message: $out"
printf '%s\n' "$out" | grep -qF 'still held the quiet gate after 1s: FAILED' || fail "T3: no loud timeout: $out"
exec {g}>&-

# --- T4: wait: a timing step waits for registered work to finish ---
"$HB" "$WORK/hold" w4 &
p=$!
BG+=("$p")
wait_for 30 started w4 || fail "T4: setup: the work never started"
"$WORK/step" "$WORK/w4.done" - >"$WORK/t4-out" 2>&1 &
s4=$!
BG+=("$s4")
wait_for 30 grep -qF 'quiet mode: waiting for registered host work to finish' "$WORK/t4-out" \
	|| fail "T4: the step did not wait: $(cat "$WORK/t4-out")"
wait_for 30 grep -qF "$WORK/hold w4" "$WORK/t4-out" || fail "T4: the wait message does not name the work: $(cat "$WORK/t4-out")"
release w4
rc=0
wait "$s4" || rc=$?
[ "$rc" -eq 0 ] || fail "T4: the step ran before registered work finished (rc $rc): $(cat "$WORK/t4-out")"
wait "$p" || true

# --- T5: block: new work waits while a timing step runs ---
"$WORK/step" - s5 >"$WORK/t5-step" 2>&1 &
p=$!
BG+=("$p")
wait_for 30 started s5 || fail "T5: setup: the step never started: $(cat "$WORK/t5-step")"
gate_busy || fail "T5: the running step holds no gate"
ex_busy || fail "T5: the running step holds no work lock"
"$HB" sh -c "test -e '$WORK/s5.done' && echo after" >"$WORK/t5-new" 2>&1 &
n5=$!
BG+=("$n5")
wait_for 30 grep -qF 'waiting for a timing step to finish' "$WORK/t5-new" \
	|| fail "T5: new work did not wait for the timing step: $(cat "$WORK/t5-new")"
release s5
rc=0
wait "$n5" || rc=$?
[ "$rc" -eq 0 ] && grep -qx after "$WORK/t5-new" || fail "T5: new work started while the timing step ran (rc $rc): $(cat "$WORK/t5-new")"
wait "$p" || fail "T5: the step failed: $(cat "$WORK/t5-step")"
gate_free && ex_free || fail "T5: the step left a lock held"

# --- T6: inherit ---
# (a) A step inside registered work (a make recipe) does not wait for itself.
rc=0
out=$(timeout 60 "$HB" "$WORK/recipe" - - 2>&1) || rc=$?
[ "$rc" -eq 0 ] || fail "T6a: a step inside registered work failed (rc $rc): $out"
printf '%s\n' "$out" | grep -qx step-passed || fail "T6a: the step did not pass: $out"
if printf '%s\n' "$out" | grep -qF 'waiting for registered host work'; then fail "T6a: the step waited for its own registration: $out"; fi
# (b) It still waits for other work, and afterwards its work is registered
# (shared) again for the rest of the recipe.
"$HB" "$WORK/hold" o6 &
p=$!
BG+=("$p")
wait_for 30 started o6 || fail "T6b: setup: the work never started"
timeout 60 "$HB" "$WORK/recipe" "$WORK/o6.done" - >"$WORK/t6b" 2>&1 &
r6=$!
BG+=("$r6")
wait_for 30 grep -qF 'quiet mode: waiting for registered host work' "$WORK/t6b" \
	|| fail "T6b: the step did not wait for other work: $(cat "$WORK/t6b")"
release o6
rc=0
wait "$r6" || rc=$?
[ "$rc" -eq 0 ] && grep -qx step-passed "$WORK/t6b" && grep -qx recipe-continues "$WORK/t6b" \
	|| fail "T6b: (rc $rc): $(cat "$WORK/t6b")"
wait "$p" || true
ex_free || fail "T6b: a lock outlived the recipe"
# (c) A trailing run's own step: the timing lock is inherited on fd 9 and
# held by the run; the step neither waits for it nor for the run's own
# registration.
rc=0
out=$(timeout 60 "$WORK/holder" 2>&1) || rc=$?
[ "$rc" -eq 0 ] || fail "T6c: a step that inherits the timing lock failed (rc $rc): $out"
if printf '%s\n' "$out" | grep -qF 'waiting for'; then fail "T6c: the trailing run's own step waited: $out"; fi

# --- T7: stale: SIGKILL leaves nothing anyone waits for ---
"$HB" "$WORK/hold" k7 &
p=$!
BG+=("$p")
wait_for 30 started k7 || fail "T7: setup: the work never started"
kill -KILL "$p"
wait "$p" 2>/dev/null || true
rc=0
out=$(TARTARUS_QUIET_WAIT=20 "$WORK/step" - - 2>&1) || rc=$?
[ "$rc" -eq 0 ] || fail "T7: a killed registrant still blocks the step (rc $rc): $out"
if printf '%s\n' "$out" | grep -qF 'waiting for registered host work'; then fail "T7: the step waited for a killed registrant: $out"; fi
# A timing step killed mid-test leaves no gate behind.
"$WORK/step" - s7 >/dev/null 2>&1 &
p=$!
BG+=("$p")
wait_for 30 started s7 || fail "T7: setup: the step never started"
gate_busy || fail "T7: setup: the step holds no gate"
kill -KILL "$p"
wait "$p" 2>/dev/null || true
release s7
wait_for 30 gate_free || fail "T7: a killed timing step left the gate held"
rc=0
out=$(TARTARUS_QUIET_WAIT=20 "$HB" echo free 2>&1) || rc=$?
[ "$rc" -eq 0 ] && [ "$out" = free ] || fail "T7: new work waited for a killed timing step (rc $rc): $out"
# A step inside a recipe stopped by TERM (timeout's first signal) gives the
# recipe its registration back as shared, so other work is not held back
# for the rest of the recipe.
timeout 60 "$HB" "$WORK/recipe" - t7t >"$WORK/t7t" 2>&1 &
r7=$!
BG+=("$r7")
wait_for 30 started t7t || fail "T7t: setup: the step never started: $(cat "$WORK/t7t")"
kill -TERM "$(cat "$WORK/recipe.steppid")"
release t7t
rc=0
wait "$r7" || rc=$?
[ "$rc" -eq 0 ] && grep -qx step-failed "$WORK/t7t" && grep -qx recipe-continues "$WORK/t7t" \
	|| fail "T7t: after a TERMed step the recipe's registration was not shared again (rc $rc): $(cat "$WORK/t7t")"
ex_free || fail "T7t: a lock outlived the recipe"

# --- T8: no cycle between a waiting step and the step holding the timing lock ---
# The holder (a trailing run) takes the timing lock and, once the other step
# is waiting for it, runs its own timing step.
"$WORK/holder" "$WORK/h-ready" "$WORK/r-out" 'waiting for the timing lock' >"$WORK/h-out" 2>&1 &
holder=$!
BG+=("$holder")
wait_for 30 test -e "$WORK/h-ready" || fail "T8: setup: the holder did not start"
TARTARUS_QUIET_WAIT=60 "$HB" "$WORK/step" - - >"$WORK/r-out" 2>&1 &
waiter=$!
BG+=("$waiter")
rc=0
wait "$holder" || rc=$?
[ "$rc" -eq 0 ] || fail "T8: the timing-lock holder's step was stuck behind the waiting step (rc $rc): $(cat "$WORK/h-out")"
rc=0
wait "$waiter" || rc=$?
[ "$rc" -eq 0 ] || fail "T8: the waiting step failed after the holder (rc $rc): $(cat "$WORK/r-out")"

# --- T9: refusals and progress ---
rc=0
out=$(TARTARUS_HOST_WORK_FD=77 "$WORK/step" - - 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "T9: an unreachable registration was accepted (rc $rc): $out"
printf '%s\n' "$out" | grep -qF 'cannot reach' || fail "T9: unexpected refusal: $out"
"$HB" "$WORK/hold" w9 &
p=$!
BG+=("$p")
wait_for 30 started w9 || fail "T9: setup: the work never started"
rc=0
out=$(TARTARUS_QUIET_WAIT=3 TARTARUS_QUIET_NOTE=1 "$WORK/step" - ran9 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "T9: a quiet wait past TARTARUS_QUIET_WAIT did not fail (rc $rc): $out"
printf '%s\n' "$out" | grep -qF 'still running after 3s (timing step not started): FAILED' || fail "T9: no loud timeout: $out"
[ "$(printf '%s\n' "$out" | grep -c 'still waiting for registered host work')" -ge 2 ] || fail "T9: no progress line per second: $out"
[ ! -e "$WORK/ran9.started" ] || fail "T9: the step ran on a busy host"
gate_free || fail "T9: the failed step left the gate held"
release w9
wait "$p" || true

# --- T10: a $ in the arguments reaches the command unchanged (CP 8.21l) ---
args=('a$$b' '${HOME}' '$HOME' 'x ${HOME} y' '$NO_SUCH_VAR_T10')
want=$(printf '[%s]\n' "${args[@]}")
# The real path: systemd-run's scope where this host has a user manager, the
# taskset fallback otherwise; neither may rewrite anything.
got=$(env -u TARTARUS_HOST_BOUNDED "$HB" printf '[%s]\n' "${args[@]}" 2>/dev/null) || fail "T10: the real path failed"
[ "$got" = "$want" ] || fail "T10: the real path rewrote a \$: $got"
# Fake systemd-run: one that knows --expand-environment gets that option and
# the arguments as they are; an older one (systemd before 254) gets every $
# doubled, which its own expansion turns back into one.
for v in new old; do
	mkdir -p "$WORK/fakebin-$v"
	cat >"$WORK/fakebin-$v/systemd-run" <<B
#!/bin/sh
if [ "\$1" = --help ]; then
	[ $v = old ] || echo '     --expand-environment=BOOL'
	exit 0
fi
printf '%s\n' "\$@" >"$WORK/sr-$v.args"
B
	printf '#!/bin/sh\nexit 0\n' >"$WORK/fakebin-$v/systemctl"
	chmod +x "$WORK/fakebin-$v/systemd-run" "$WORK/fakebin-$v/systemctl"
	env -u TARTARUS_HOST_BOUNDED PATH="$WORK/fakebin-$v:$PATH" "$HB" printf '[%s]\n' "${args[@]}" >/dev/null 2>&1 ||
		fail "T10: the host-bounded.sh run with the $v fake systemd-run failed"
done
grep -qx -e '--expand-environment=no' "$WORK/sr-new.args" || fail "T10: --expand-environment=no not passed: $(cat "$WORK/sr-new.args")"
[ "$(tail -n 5 "$WORK/sr-new.args")" = "$(printf '%s\n' "${args[@]}")" ] || fail "T10: arguments changed on the way to a new systemd-run: $(cat "$WORK/sr-new.args")"
! grep -q -e '--expand-environment' "$WORK/sr-old.args" || fail "T10: an old systemd-run was given --expand-environment"
[ "$(tail -n 5 "$WORK/sr-old.args")" = "$(printf '%s\n' "${args[@]//\$/\$\$}")" ] || fail "T10: an old systemd-run did not get every \$ doubled: $(cat "$WORK/sr-old.args")"

# --- T11: a timing step warns about interrupts on the bench CPUs and counts them ---
out=$("$WORK/step" - - 2>&1) || fail "T11: a step on a quiet machine failed: $out"
! printf '%s\n' "$out" | grep -q 'warning' || fail "T11: a warning with no movable interrupt on the bench CPUs: $out"
printf '%s\n' "$out" | grep -qF 'run-alone: bench-irqs: bench CPU 11 took 0 device interrupt(s) during the step and 0 IPI(s)' ||
	fail "T11: no interrupt count after the step: $out"
irq_tree "$WORK/irq-noisy" 0-15
out=$(BENCH_IRQS_PROC="$WORK/irq-noisy/proc" BENCH_IRQS_SYS="$WORK/irq-noisy/sys" "$WORK/step" - - 2>&1) ||
	fail "T11: a movable interrupt on the bench CPUs failed the step (a warning only): $out"
printf '%s\n' "$out" | grep -qF 'run-alone: warning: bench-irqs: check FAILED: 1 interrupt(s) can land on the bench CPUs 10-11' ||
	fail "T11: no warning for a movable interrupt on the bench CPUs: $out"
printf '%s\n' "$out" | grep -qF -- '--- PASS: TestQ' || fail "T11: the step did not run: $out"

# --- T12: go's limit on a test binary ---
for pair in '|-timeout=20m' '-mod=mod|-mod=mod -timeout=20m' '-timeout=5m|-timeout=5m' '-mod=mod -timeout=5m|-mod=mod -timeout=5m'; do
	got=$(GOFLAGS=${pair%%|*} "$HB" bash -c 'printf %s "$GOFLAGS"') || fail "T12: host-bounded failed with GOFLAGS='${pair%%|*}'"
	[ "$got" = "${pair#*|}" ] || fail "T12: GOFLAGS='${pair%%|*}' became '$got', want '${pair#*|}'"
done

# --- T13: the scope limits memory and the number of tasks ---
for v in new old; do
	for want in MemoryMax=4G MemorySwapMax=0 TasksMax=2048; do
		grep -qx -e "$want" "$WORK/sr-$v.args" || fail "T13: $want not passed to systemd-run: $(cat "$WORK/sr-$v.args")"
	done
done
# The real scope, where this host has a user manager and the pids controller.
if systemctl --user show-environment >/dev/null 2>&1; then
	got=$(env -u TARTARUS_HOST_BOUNDED "$HB" bash -c 'cat "/sys/fs/cgroup$(cut -d: -f3 /proc/self/cgroup | tail -n 1)/pids.max" 2>/dev/null || echo none')
	[ "$got" = 2048 ] || [ "$got" = none ] || fail "T13: the scope's task limit is $got, want 2048"
fi

printf '%s\n' 'test-host-bounded: all tests passed'
