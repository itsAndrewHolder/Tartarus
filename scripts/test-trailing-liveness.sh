#!/usr/bin/env bash
# scripts/test-trailing-liveness.sh (CP 8.28a): who owns a trailing verify-run
# when its process cannot be seen. Hermetic: stub repository, docker, make
# targets and stamps under one temp dir; no real run, stamp, image or sandbox.
#
# A sandbox with its own PID namespace sees a live run's .running record, no
# process behind its pid, and the run's .live lock as held. Part A builds
# exactly that from files and lock holders and drives the public commands
# (status, check, gate, drift, wait-idle, start). Part B runs real trailing
# runs on a stub repository: cleanup paused after the verdict, SIGKILL with a
# surviving step, SIGKILL while waiting for the timing lock, a reused pid.
#
# `readlink /proc/self/ns/pid` is a stub that answers what $NSFILE holds, so
# both sides of the boundary are tested wherever the suite itself runs.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
TV="$SCRIPT_DIR/trailing-verify.sh"

fail() {
	printf 'test-trailing-liveness: FAIL: %s\n' "$*" >&2
	exit 1
}
command -v git >/dev/null 2>&1 || fail "git is required"
WORK=$(mktemp -d "${TMPDIR:-/tmp}/trailing-liveness-test.XXXXXX") || fail "mktemp failed"
PIDS=()
cleanup() {
	: >"$WORK/mark/release" 2>/dev/null || true
	for _r in "$WORK"/stamps-*/*.running; do
		{ [ -e "$_r" ] && grep -q " $WORK/stamps-" "$_r"; } || continue
		read -r _ _ _p _ _ <"$_r" || continue
		# Only a real run of this suite (its log is under $WORK) has a session.
		pkill -KILL -s "$_p" 2>/dev/null || true
	done
	for _p in "${PIDS[@]}"; do kill -KILL "$_p" 2>/dev/null || true; done
	chmod -R u+rwX "$WORK" 2>/dev/null || true
	rm -rf "$WORK"
}
trap cleanup EXIT HUP INT TERM
bash -n "$TV" || fail "bash -n failed on $TV"
unset TARTARUS_HOST_WORK_FD

export TARTARUS_TRAILING_DIR="$WORK/trailing" TARTARUS_TRAILING_POLL=1 TARTARUS_TRAILING_WAIT=20
export TVT_MARK="$WORK/mark" NSFILE="$WORK/ns"
BIN="$WORK/bin"
mkdir -p "$TARTARUS_TRAILING_DIR" "$TVT_MARK" "$BIN"
REAL_READLINK=$(command -v readlink)
REAL_FLOCK=$(command -v flock)
cat >"$BIN/readlink" <<EOF
#!/bin/sh
[ "\$1" = /proc/self/ns/pid ] && exec cat "$NSFILE"
exec "$REAL_READLINK" "\$@"
EOF
cat >"$BIN/docker" <<'EOF'
#!/bin/sh
echo "$*" >>"$TVT_MARK/docker.log"
[ "$1 $2" = "image ls" ] && cat "$TVT_MARK/tags" 2>/dev/null
exit 0
EOF
chmod +x "$BIN/readlink" "$BIN/docker"
PATH="$BIN:$PATH"
export PATH
on_host() { echo 'pid:[4026531836]' >"$NSFILE"; }
in_sandbox() { echo 'pid:[4026532999]' >"$NSFILE"; }
on_host

use_stamps() {
	export TARTARUS_STAMP_DIR="$WORK/stamps-$1"
	mkdir -p "$TARTARUS_STAMP_DIR/logs"
}
wait_for() { # wait_for <secs> <cmd...>
	_n=$(($1 * 20))
	shift
	while ! "$@" >/dev/null 2>&1; do
		_n=$((_n - 1))
		[ "$_n" -gt 0 ] || return 1
		sleep 0.05
	done
}
st() { bash "$TV" status "$1" --root "$SR"; }
is() { # is <label> <sha> <want>
	_o=$(st "$2")
	[ "$_o" = "$3" ] || fail "$1: status is '$_o', want '$3'"
}
st_is() { case $(st "$1") in "$2"*) return 0 ;; esac; return 1; }
# refuses <label> <text> <args...>: exit 1 and <text> in the output.
refuses() {
	_l=$1 _t=$2
	shift 2
	_rc=0
	_o=$(bash "$TV" "$@" 2>&1) || _rc=$?
	[ "$_rc" -eq 1 ] || fail "$_l: '$*' exited $_rc, want 1: $_o"
	printf '%s\n' "$_o" | grep -qF -- "$_t" || fail "$_l: '$*' does not say '$_t': $_o"
}
record() { printf '%s running %s %s %s\n' "$1" "$2" "$3" "$4" >"$TARTARUS_STAMP_DIR/$1.running"; }
verdict() { # as the run writes it
	printf '%s %s %s\n' "$1" "$2" "$3" >"$TARTARUS_STAMP_DIR/$1.tmp"
	mv -f "$TARTARUS_STAMP_DIR/$1.tmp" "$TARTARUS_STAMP_DIR/$1"
}
live_file() { printf '%s\n' "$TARTARUS_STAMP_DIR/$1.$2.$3.live"; }
# hold <file>: a process that is not in any record holds <file> exclusively.
hold() {
	rm -f "$WORK/held"
	(
		exec 6>>"$1"
		flock -x 6
		: >"$WORK/held"
		exec sleep 120
	) &
	HOLDER=$!
	PIDS+=("$HOLDER")
	wait_for 10 test -e "$WORK/held" || fail "the holder of $1 did not start"
}
drop() {
	kill -KILL "$HOLDER"
	wait "$HOLDER" 2>/dev/null || true
}

SR="$WORK/repo"
mkdir -p "$SR/scripts" "$SR/stub" "$SR/docs/v0.4.0/checkpoints"
printf '#!/bin/sh\nexec "$@"\n' >"$SR/scripts/host-bounded.sh"
# cleanup pauses, once the verdict is out, while $TVT_MARK/pause exists.
cat >"$SR/stub/tartarus" <<'EOF'
#!/bin/sh
sha=$(cat "$TVT_MARK/sha" 2>/dev/null)
if [ -e "$TVT_MARK/pause" ] && [ -e "$TARTARUS_STAMP_DIR/$sha" ]; then
	: >"$TVT_MARK/paused"
	n=0
	while [ ! -e "$TVT_MARK/release" ] && [ $n -lt 1200 ]; do n=$((n + 1)); sleep 0.05; done
fi
echo '{"status": "pass", "gates": [{"summary": "removed 0 orphaned ephemeral container(s)"}]}'
EOF
chmod +x "$SR/scripts/host-bounded.sh" "$SR/stub/tartarus"
cat >"$SR/Makefile" <<'EOF'
image:
	@echo stub image $(IMAGE)
verify-run:
	@mkdir -p bin && cp stub/tartarus bin/tartarus
	@case $$(cat mode) in \
	pass) ;; \
	fail) exit 1 ;; \
	sleep) echo $$$$ >"$$TVT_MARK/sleep.pid"; exec sleep 120 ;; \
	esac
EOF
# CP 9.13c: a run that leaves its checkout changed fails; bin/ is ignored, as in
# the real repo.
printf 'bin/\n' >"$SR/.gitignore"
row() { # row <status>
	printf '| ID | Title | Status |\n| :- | :- | :- |\n| 7.1 | Card | %s |\n' "$1" >"$SR/docs/v0.4.0/checkpoints/index.md"
}
g() { git -C "$SR" -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }
commit() { # commit <mode> <message>
	printf '%s\n' "$1" >"$SR/mode"
	g add -A
	g commit -q --allow-empty -m "$2"
	g rev-parse HEAD
}
g init -q -b main
row todo
C0=$(commit pass base)
C1=$(commit pass other)
row 'done'
CL=$(commit pass close)

# The pid of a process that is gone, as a record names it.
sh -c 'exit 0' &
DEAD=$!
wait "$DEAD"

# =============================================================================
# A1: the false crash. The record's pid is not visible; another process holds
# the run's .live lock. Every command must see a going run, on both sides.
# =============================================================================
use_stamps hidden
record "$CL" "$DEAD" 77 /logs/run.log
L=$(live_file "$CL" "$DEAD" 77)
hold "$L"
cat "$TARTARUS_STAMP_DIR/$CL.running" >"$L"
mkdir "$TARTARUS_TRAILING_DIR/${CL:0:12}.$DEAD"
: >"$TARTARUS_TRAILING_DIR/trailing-verify.abcdef"
printf 'trail-%s\n' "${CL:0:12}" >"$TVT_MARK/tags"
untouched() { # untouched <label>: nothing of the going run was swept
	[ -d "$TARTARUS_TRAILING_DIR/${CL:0:12}.$DEAD" ] && [ -e "$TARTARUS_TRAILING_DIR/trailing-verify.abcdef" ] \
		|| fail "$1: the going run's checkout or script copy was removed"
	if grep -q 'image rm' "$TVT_MARK/docker.log" 2>/dev/null; then fail "$1: an image was removed"; fi
}
for side in in_sandbox on_host; do
	$side
	is "A1 $side" "$CL" "running /logs/run.log"
	refuses "A1 $side" "still running (log /logs/run.log)" check "$CL" --root "$SR"
	o=$(bash "$TV" drift --root "$SR")
	case $o in "OK CP 7.1 "*"trailing verify-run running (log /logs/run.log)") ;; *) fail "A1 $side: drift: $o" ;; esac
	refuses "A1 $side" "one trailing run at a time: $CL is still running" start "$C0" --root "$SR"
	o=$(bash "$TV" start "$CL" --root "$SR" 2>&1) || fail "A1 $side: start of the going commit: $o"
	case $o in *"is already running (log /logs/run.log)"*) ;; *) fail "A1 $side: start of the going commit: $o" ;; esac
	untouched "A1 $side"
done
# The record replaced or damaged, or not written yet: the lock still says live.
in_sandbox
: >"$TARTARUS_STAMP_DIR/$CL.running"
is "A1 empty record" "$CL" "running /logs/run.log"
rm -f "$TARTARUS_STAMP_DIR/$CL.running"
is "A1 before the record" "$CL" "running /logs/run.log"
record "$CL" "$DEAD" 77 /logs/run.log
# Waiting inside registered host work is still refused at once.
rc=0
o=$(TARTARUS_HOST_WORK_FD=11 bash "$TV" wait-idle 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "A1: wait-idle inside registered work exited $rc: $o"
case $o in *"refusing to wait"*) ;; *) fail "A1: wait-idle inside registered work: $o" ;; esac

# A2: another commit's verdict wakes nobody; the exact one does, pass or fail.
verdict "$C1" pass /logs/other.log
rc=0
o=$(TARTARUS_TRAILING_WAIT=1 bash "$TV" check --wait "$CL" --root "$SR" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "A2: another commit's pass woke the waiter: $o"
bash "$TV" gate --root "$SR" >"$WORK/gate.out" 2>&1 &
waiter=$!
bash "$TV" wait-idle >"$WORK/idle.out" 2>&1 &
idler=$!
wait_for 10 grep -q 'waiting for' "$WORK/gate.out" || fail "A2: gate does not wait: $(cat "$WORK/gate.out")"
wait_for 10 grep -q 'waiting for' "$WORK/idle.out" || fail "A2: wait-idle does not wait: $(cat "$WORK/idle.out")"
verdict "$CL" fail /logs/run.log
rm -f "$TARTARUS_STAMP_DIR/$CL.running"
rc=0
wait "$waiter" || rc=$?
{ [ "$rc" -eq 1 ] && grep -q 'FAILED (log /logs/run.log)' "$WORK/gate.out"; } || fail "A2: gate on a fail exited $rc: $(cat "$WORK/gate.out")"
# The verdict is out, the lock still held: cleanup. Idle only after it.
kill -0 "$idler" 2>/dev/null || fail "A2: wait-idle returned during the run's cleanup"
TARTARUS_TRAILING_WAIT=1 refuses "A2 cleanup" "still cleaning up" start "$C0" --root "$SR"
refuses "A2 fail" "never rerun" start "$CL" --root "$SR"
untouched "A2 cleanup"
drop
rc=0
wait "$idler" || rc=$?
[ "$rc" -eq 0 ] || fail "A2: wait-idle exited $rc after the cleanup: $(cat "$WORK/idle.out")"

# =============================================================================
# A3: the verdict is published while the owner is being looked at. A stub flock
# does it between the reader's two looks and then reports the lock free.
# =============================================================================
use_stamps race
for v in pass fail; do
	record "$CL" "$DEAD" 77 /logs/race.log
	: >"$(live_file "$CL" "$DEAD" 77)"
	cat >"$BIN/flock" <<EOF
#!/bin/sh
printf '%s %s /logs/race.log\n' $CL $v >"$TARTARUS_STAMP_DIR/$CL"
rm -f "$TARTARUS_STAMP_DIR/$CL.running"
exit 0
EOF
	chmod +x "$BIN/flock"
	o=$(st "$CL")
	rm -f "$BIN/flock"
	[ "$o" = "$v /logs/race.log" ] || fail "A3: a $v published during the look reads '$o'"
	rm -f "$TARTARUS_STAMP_DIR/$CL"
done
[ "$(command -v flock)" = "$REAL_FLOCK" ] || hash -r

# =============================================================================
# A4: a crash is proven by the free lock, in a sandbox too, and a timing lock
# held by somebody else does not bring the run back to life.
# =============================================================================
use_stamps crash
record "$CL" "$DEAD" 77 /logs/dead.log
: >"$(live_file "$CL" "$DEAD" 77)"
hold "$TARTARUS_STAMP_DIR/timing.lock"
for side in in_sandbox on_host; do
	$side
	is "A4 $side" "$CL" "crashed /logs/dead.log"
	refuses "A4 $side" "stopped before it finished" check --wait "$CL" --root "$SR"
	bash "$TV" wait-idle || fail "A4 $side: wait-idle waits for a crashed run"
done
drop
# Two readers at once: a shared probe never looks like an owner.
(
	exec 5<"$(live_file "$CL" "$DEAD" 77)"
	flock -s 5
	[ "$(st "$CL")" = "crashed /logs/dead.log" ]
) || fail "A4: a concurrent reader reads as an owner"

# =============================================================================
# A5: no readable lock to ask. Legacy records (no .live file), damaged records
# and an unreadable .live file: only the host can call them dead; a sandbox
# holds everything back, says so, and never grants a pass.
# =============================================================================
use_stamps legacy
record "$CL" "$DEAD" 77 /logs/old.log
on_host
is "A5 legacy, host" "$CL" "crashed /logs/old.log"
record "$CL" $$ 0 /logs/old.log
is "A5 reused pid, host" "$CL" "crashed /logs/old.log"
record "$CL" $$ "$(sed 's/.*) //' /proc/$$/stat | cut -d' ' -f20)" /logs/old.log
is "A5 live legacy, host" "$CL" "running /logs/old.log"
uncertain() { # uncertain <label>
	: >"$TVT_MARK/docker.log"
	st_is "$CL" uncertain || fail "$1: status is '$(st "$CL")', want uncertain"
	refuses "$1" "counts as busy" check "$CL" --root "$SR"
	TARTARUS_TRAILING_WAIT=1 refuses "$1" "counts as busy" check --wait "$CL" --root "$SR"
	TARTARUS_TRAILING_WAIT=1 refuses "$1" "counts as busy" wait-idle
	refuses "$1" "counts as busy" start "$CL" --root "$SR"
	refuses "$1" "counts as busy" start "$C0" --root "$SR"
	case $(bash "$TV" drift --root "$SR") in "DRIFT CP 7.1 "*"counts as busy"*) ;; *) fail "$1: drift: $(bash "$TV" drift --root "$SR")" ;; esac
	untouched "$1"
}
in_sandbox
record "$CL" "$DEAD" 77 /logs/old.log
uncertain "A5 legacy, sandbox"
# A waiter that cannot tell still wakes on the exact verdict.
bash "$TV" check --wait "$CL" --root "$SR" >"$WORK/w.out" 2>&1 &
waiter=$!
wait_for 10 grep -q 'waiting for' "$WORK/w.out" || fail "A5: no wait: $(cat "$WORK/w.out")"
verdict "$CL" pass /logs/old.log
wait "$waiter" || fail "A5: the uncertain waiter did not wake on the pass: $(cat "$WORK/w.out")"
rm -f "$TARTARUS_STAMP_DIR/$CL"
for bad in '' 'garbage' "$CL pass /logs/forged.log" "$CL running" "$CL running x y /logs/l" "$C0 running $DEAD 77 /logs/l"; do
	printf '%s\n' "$bad" >"$TARTARUS_STAMP_DIR/$CL.running"
	in_sandbox
	st_is "$CL" uncertain || fail "A5: a damaged record ($bad) reads '$(st "$CL")' in a sandbox"
	on_host
	st_is "$CL" crashed || fail "A5: a damaged record ($bad) reads '$(st "$CL")' on the host"
done
for bad in '' pass "$C0 pass /logs/l" "$CL passed /logs/l" "$CL running 1 2 /logs/l"; do
	printf '%s\n' "$bad" >"$TARTARUS_STAMP_DIR/$CL"
	st_is "$CL" "fail unreadable stamp" || fail "A5: a damaged stamp ($bad) reads '$(st "$CL")'"
done
rm -f "$TARTARUS_STAMP_DIR/$CL"
if [ "$(id -u)" -ne 0 ]; then
	record "$CL" "$DEAD" 77 /logs/old.log
	: >"$(live_file "$CL" "$DEAD" 77)"
	chmod 000 "$(live_file "$CL" "$DEAD" 77)"
	on_host
	uncertain "A5 unreadable .live"
	chmod 600 "$(live_file "$CL" "$DEAD" 77)"
fi
rm -rf "${TARTARUS_TRAILING_DIR:?}"/* "$TVT_MARK/tags"
: >"$TVT_MARK/docker.log"

# =============================================================================
# B1: a real run, its cleanup paused after the verdict. The verdict reads at
# once; a second start, from either side, leaves the checkout, the private
# script copy and the image alone.
# =============================================================================
use_stamps pause
on_host
SP=$(commit pass "paused cleanup")
SN=$(commit pass "next")
echo "$SP" >"$TVT_MARK/sha"
: >"$TVT_MARK/pause"
rm -f "$TVT_MARK/release" "$TVT_MARK/paused"
bash "$TV" start "$SP" --root "$SR" >/dev/null 2>&1 || fail "B1: start failed"
wait_for 30 test -e "$TVT_MARK/paused" || fail "B1: the cleanup never paused: $(cat "$TARTARUS_STAMP_DIR"/logs/*)"
st_is "$SP" pass || fail "B1: status is '$(st "$SP")' while the cleanup is paused"
bash "$TV" check "$SP" --root "$SR" >/dev/null || fail "B1: check does not see the pass"
printf 'trail-%s\n' "${SP:0:12}" >"$TVT_MARK/tags"
for side in in_sandbox on_host; do
	$side
	TARTARUS_TRAILING_WAIT=1 refuses "B1 $side" "$SP has its verdict and is still cleaning up" start "$SN" --root "$SR"
	TARTARUS_TRAILING_WAIT=1 refuses "B1 $side" "is still running" wait-idle
done
[ -x "$(echo "$TARTARUS_TRAILING_DIR/${SP:0:12}".*/bin/tartarus)" ] || fail "B1: the competing start removed the checkout"
[ -e "$(echo "$TARTARUS_TRAILING_DIR"/trailing-verify.*)" ] || fail "B1: the competing start removed the running script"
if grep -q 'image rm' "$TVT_MARK/docker.log"; then fail "B1: the competing start removed the image"; fi
[ ! -e "$TARTARUS_STAMP_DIR/$SN.running" ] || fail "B1: a second run was started"
# Released: the next start waits for the rest of the cleanup and goes ahead.
: >"$TVT_MARK/release"
rm -f "$TVT_MARK/pause"
bash "$TV" start "$SN" --root "$SR" >/dev/null 2>&1 || fail "B1: the next start failed after the cleanup"
bash "$TV" check --wait "$SN" --root "$SR" >/dev/null 2>&1 || fail "B1: the next run did not pass: $(st "$SN")"
bash "$TV" wait-idle || fail "B1: not idle after the next run"
if find "$TARTARUS_STAMP_DIR" -mindepth 1 | grep -E '\.(live|running)' >/dev/null; then fail "B1: left behind: $(ls -A "$TARTARUS_STAMP_DIR")"; fi

# =============================================================================
# B2: SIGKILL. The step survives its run, without the lock: crashed at once, on
# both sides, and the next start recovers. The run's timing lock is held by
# that orphan all along.
# =============================================================================
use_stamps kill
SS=$(commit sleep "killed")
rm -f "$TVT_MARK/sleep.pid"
bash "$TV" start "$SS" --root "$SR" >/dev/null 2>&1 || fail "B2: start failed"
wait_for 30 test -s "$TVT_MARK/sleep.pid" || fail "B2: the step never started"
orphan=$(cat "$TVT_MARK/sleep.pid")
PIDS+=("$orphan")
read -r _ _ owner ost _ <"$TARTARUS_STAMP_DIR/$SS.running"
in_sandbox
st_is "$SS" running || fail "B2: a going run reads '$(st "$SS")'"
[ -n "$(find "/proc/$orphan/fd" -lname '*/timing.lock')" ] || fail "B2: the step does not hold the timing lock (test setup)"
for p in $(ps -o pid= -s "$owner"); do
	[ "$p" = "$owner" ] || [ -z "$(find "/proc/$p/fd" -lname '*.live' 2>/dev/null)" ] || fail "B2: pid $p ($(ps -o args= -p "$p")) has the .live lock"
done
kill -KILL "$owner"
wait_for 5 st_is "$SS" crashed || fail "B2: a killed run reads '$(st "$SS")' in a sandbox"
kill -0 "$orphan" || fail "B2: the step did not survive (the case is not exercised)"
on_host
st_is "$SS" crashed || fail "B2: a killed run reads '$(st "$SS")' on the host"
# From a sandbox, the dead run's number is somebody else's: its orphan is not
# signalled, an unproven checkout stays, the proven one goes.
in_sandbox
mkdir "$TARTARUS_TRAILING_DIR/0123456789ab.1"
SW=$(commit pass "waits for the orphan")
bash "$TV" start "$SW" --root "$SR" >/dev/null 2>&1 || fail "B2: start from a sandbox after a proven crash failed"
kill -0 "$orphan" || fail "B2: a start in another PID namespace signalled pid $orphan"
[ ! -d "$TARTARUS_TRAILING_DIR/${SS:0:12}.$owner" ] || fail "B2: the proven dead run's checkout is still there"
[ -d "$TARTARUS_TRAILING_DIR/0123456789ab.1" ] || fail "B2: an unproven checkout was removed from a sandbox"

# B3: SIGKILL while that run waits for the timing lock: its waiting flock
# child survives, again without the .live lock.
wlog=$(st "$SW")
wait_for 10 grep -q 'waiting for the timing lock' "${wlog#running }" || fail "B3: the run does not wait: $(st "$SW")"
read -r _ _ wowner _ _ <"$TARTARUS_STAMP_DIR/$SW.running"
wait_for 10 pgrep -s "$wowner" -x flock || fail "B3: no waiting flock"
kill -KILL "$wowner"
wait_for 5 st_is "$SW" crashed || fail "B3: a run killed at the timing lock reads '$(st "$SW")'"
pgrep -s "$wowner" -x flock >/dev/null || fail "B3: the waiting flock did not survive (the case is not exercised)"

# B4: reused pids. Each record names the leader of an unrelated session that
# holds the timing lock: one with another start time, one in a record damaged
# to carry another commit's sha. It is not signalled; the killed runs' orphans are.
setsid sh -c "exec 9>>'$TARTARUS_STAMP_DIR/timing.lock'; echo \$\$ >'$WORK/other.pid'; exec sleep 120" &
wait_for 10 test -s "$WORK/other.pid" || fail "B4: no unrelated session"
other=$(cat "$WORK/other.pid")
PIDS+=("$other")
record "$C0" "$other" 1 /logs/reused.log
# A damaged record that names that very process (right start time, another
# commit's sha) is nobody's either.
printf '%s running %s %s /logs/l\n' "$SS" "$other" "$(sed 's/.*) //' "/proc/$other/stat" | cut -d' ' -f20)" >"$TARTARUS_STAMP_DIR/$C1.running"
on_host
SF=$(commit pass "after the crash")
bash "$TV" start "$SF" --root "$SR" >/dev/null 2>&1 || fail "B4: start after the crashes failed"
kill -0 "$other" || fail "B4: the sweep killed an unrelated session (pid $other) with a reused pid"
wait_for 10 sh -c "! kill -0 $orphan" || fail "B4: the killed run's orphan (pid $orphan) was not swept"
[ ! -d "$TARTARUS_TRAILING_DIR/0123456789ab.1" ] || fail "B4: the host's sweep left a dead checkout"
bash "$TV" check --wait "$SF" --root "$SR" >/dev/null 2>&1 || fail "B4: recovery run: $(st "$SF")"
# The crashed commits may run again, and a .live file stays beside its record.
[ -e "$(live_file "$SS" "$owner" "$ost")" ] || fail "B4: the sweep removed the proof of a crash whose record is still there"
in_sandbox
st_is "$SS" crashed || fail "B4: the crash reads '$(st "$SS")' after the sweep"

printf '%s\n' 'test-trailing-liveness: all tests passed'
