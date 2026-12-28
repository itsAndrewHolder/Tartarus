#!/usr/bin/env bash
# scripts/test-trailing-verify.sh (CP 8.21j): hermetic test suite for
# scripts/trailing-verify.sh. No docker image and no real make verify-run:
# Sections 1-10 write every stamp and .running record themselves (start only
# on its refusal and no-op paths); Section 11 runs real trailing runs on a stub
# repository whose Makefile, host-bounded.sh, bin/tartarus and docker are
# stubs (pass, fail, the timing lock both ways, TERM, SIGKILL and the sweep,
# the environment scrub); Section 12 checks that a merge commit is a close.
# CP 9.19a: Section 13, the last close when the index has another form; Section
# 14, the unit tests and lints of a run; Section 15, start on a commit that
# closes a card (its tree must be the one scripts/card-verify.sh passed on).
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
TV="$SCRIPT_DIR/trailing-verify.sh"

fail() {
	printf 'test-trailing-verify: FAIL: %s\n' "$*" >&2
	exit 1
}

command -v git >/dev/null 2>&1 || fail "git is required"
command -v python3 >/dev/null 2>&1 || fail "python3 is required (last-close/last-pass)"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/trailing-verify-test.XXXXXX") || fail "mktemp failed"
SLEEPERS=()
cleanup() {
	# A detached run (Section 11) leads its own process group (setsid).
	for _r in "$WORK"/stamps-*/*.running; do
		[ -e "$_r" ] || continue
		read -r _ _ _p _ _ <"$_r" || continue
		kill -KILL -- "-$_p" 2>/dev/null || true
		# Its steps run under timeout, which leads a process group of its
		# own: the run's session (setsid) holds them all.
		pkill -KILL -s "$_p" 2>/dev/null || true
	done
	if [ -s "$WORK/mark/sleep.pid" ]; then
		kill -KILL "$(cat "$WORK/mark/sleep.pid")" 2>/dev/null || true
	fi
	if [ "${#SLEEPERS[@]}" -gt 0 ]; then
		for _p in "${SLEEPERS[@]}"; do
			kill "$_p" 2>/dev/null || true
		done
	fi
	chmod -R u+w "$WORK" 2>/dev/null || true
	rm -rf "$WORK"
}
trap cleanup EXIT HUP INT TERM

# --- 0. Syntax check ---
bash -n "$TV" || fail "bash -n failed on $TV"
bash -n "$0" || fail "bash -n failed on $0"

# CP 8.21k: a registration this suite inherited (run under make or
# host-bounded.sh) names the real stamp dir, never this suite's.
unset TARTARUS_HOST_WORK_FD

# CP 8.28a: this suite's records are judged by their pids, as the host does,
# also when the suite itself runs in a sandbox's PID namespace (the two sides
# of that boundary are scripts/test-trailing-liveness.sh).
mkdir "$WORK/hostbin"
cat >"$WORK/hostbin/readlink" <<EOF
#!/bin/sh
[ "\$1" = /proc/self/ns/pid ] && echo 'pid:[4026531836]' && exit 0
exec "$(command -v readlink)" "\$@"
EOF
chmod +x "$WORK/hostbin/readlink"
PATH="$WORK/hostbin:$PATH"
export PATH

# The stamp dir and the checkout dir live under $WORK: never the real cache.
TARTARUS_TRAILING_DIR="$WORK/trailing"
TARTARUS_TRAILING_POLL=1
export TARTARUS_TRAILING_DIR TARTARUS_TRAILING_POLL
mkdir -p "$TARTARUS_TRAILING_DIR"

# use_stamps <name>: a fresh, empty stamp directory for one section.
use_stamps() {
	TARTARUS_STAMP_DIR="$WORK/stamps-$1"
	mkdir -p "$TARTARUS_STAMP_DIR"
	export TARTARUS_STAMP_DIR
}

stamp() { # stamp <sha> <verdict> <log>
	printf '%s %s %s\n' "$1" "$2" "$3" >"$TARTARUS_STAMP_DIR/$1"
}

running_record() { # running_record <sha> <pid> <starttime> <log>
	printf '%s running %s %s %s\n' "$1" "$2" "$3" "$4" >"$TARTARUS_STAMP_DIR/$1.running"
}

# stamp_later <secs> <sha> <verdict> <log>: the stamp of a run that finishes
# while --wait / wait-idle is polling. Written atomically, as the run does.
stamp_later() {
	(
		sleep "$1"
		printf '%s %s %s\n' "$2" "$3" "$4" >"$TARTARUS_STAMP_DIR/$2.tmp"
		mv -f "$TARTARUS_STAMP_DIR/$2.tmp" "$TARTARUS_STAMP_DIR/$2"
	) &
	WRITER_PID=$!
}

# start_sleeper: a live process standing in for a going trailing verify-run;
# its pid and the field-22 starttime of /proc/<pid>/stat are the record's
# pid and starttime. cleanup kills it.
start_sleeper() {
	sleep 60 &
	SLEEPER_PID=$!
	SLEEPER_ST=$(awk '{print $22}' "/proc/$SLEEPER_PID/stat")
	SLEEPERS+=("$SLEEPER_PID")
}

# --- 1. Fixture repositories ---
INDEX=docs/v0.4.0/checkpoints/index.md
INDEX2=docs/v0.5.0/checkpoints/index.md

git_commit() { # git_commit <repo> <message>: commit everything, print the sha
	git -C "$1" add -A || fail "git add in $1"
	git -C "$1" -c user.name=t -c user.email=t@t -c commit.gpgsign=false \
		commit -qm "$2 ($1)" || fail "git commit in $1"
	git -C "$1" rev-parse HEAD
}

# flip_row <repo> <relpath> <cp> <from> <to>: flip one index row's status cell.
flip_row() {
	python3 - "$1/$2" "$3" "$4" "$5" <<'PY'
import re
import sys

path, cp, src, dst = sys.argv[1:5]
text = open(path, encoding="utf-8").read()
pat = re.compile(r"^(\| " + re.escape(cp) + r" \|.*\| )" + src + r"( \|)$", re.M)
new, n = pat.subn(lambda m: m.group(1) + dst + m.group(2), text)
if n != 1:
    raise SystemExit(f"{path}: row {cp} {src}->{dst} matched {n} rows")
open(path, "w", encoding="utf-8").write(new)
PY
}

commit_flip() { # commit_flip <repo> <relpath> <cp> <from> <to> <message>
	flip_row "$1" "$2" "$3" "$4" "$5" || fail "flip_row $2 $3 $4->$5"
	git_commit "$1" "$6"
}

# make_repo <dir>: two docs/*/checkpoints/index.md, one milestone each, printed
# base commit sha.
make_repo() {
	rm -rf "$1"
	mkdir -p "$1/docs/v0.4.0/checkpoints" "$1/docs/v0.5.0/checkpoints"
	cat >"$1/$INDEX" <<'EOF'
# v0.4.0 checkpoint index (fixture)

**Totals:** **3 checkpoint rows (3 active, 0 superseded, 0 moved)** in 1 milestones: M7 3. Trailing prose must stay untouched.

## M7: Standard library (3)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 7.1 | Add `a|b` pipe check | 5.12 | Rev 8.3 Q16 | none | todo |
| 7.2 | Generate rule docs | 7.1 | Rev 8.3 Q17 | none | todo |
| 7.3 | Add drift check | 7.2 | — | none | todo |
EOF
	cat >"$1/$INDEX2" <<'EOF'
# v0.5.0 checkpoint index (fixture)

**Totals:** **1 checkpoint rows (1 active, 0 superseded, 0 moved)** in 1 milestones: M5 1.

## M5: Follow-up work (1)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 5.1 | Later card | none | Q1 | new | todo |
EOF
	git -C "$1" init -q -b main || fail "git init in $1"
	git_commit "$1" base
}

assert_rc() { # assert_rc <want> <label> <cmd...>
	_want=$1
	_label=$2
	shift 2
	_rc=0
	"$@" >/dev/null 2>&1 || _rc=$?
	[ "$_rc" -eq "$_want" ] || fail "$_label: exited $_rc, want $_want"
}

REPO="$WORK/repo"
C0=$(make_repo "$REPO")

# =============================================================================
# Section 1: last-close (the previous card's close commit, from git history)
# =============================================================================
use_stamps last-close

lc=$(bash "$TV" last-close --root "$REPO")
[ -z "$lc" ] || fail "1a: last-close with no close commit printed '$lc'"

C71=$(commit_flip "$REPO" "$INDEX" 7.1 todo 'done' "close 7.1")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C71 7.1" ] || fail "1b: last-close is '$lc', want '$C71 7.1'"

C72=$(commit_flip "$REPO" "$INDEX" 7.2 todo 'done' "close 7.2")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C72 7.2" ] || fail "1c: last-close is '$lc', want '$C72 7.2'"

# A reopen (done -> todo) hides the close it undoes.
C72R=$(commit_flip "$REPO" "$INDEX" 7.2 'done' todo "reopen 7.2")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C71 7.1" ] || fail "1d: last-close must skip the reopened close of 7.2: got '$lc'"

# A commit that edits index.md without flipping a row is not a close.
sed -i 's/^\*\*Totals:.*/&\n\nA prose note./' "$REPO/$INDEX" || fail "prose"
CPROSE=$(git_commit "$REPO" "prose")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C71 7.1" ] || fail "1e: a non-row edit of index.md must not read as a close: got '$lc'"

# Every docs/*/checkpoints/index.md is scanned, not just v0.4.0's.
C51=$(commit_flip "$REPO" "$INDEX2" 5.1 todo 'done' "close 5.1")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C51 5.1" ] || fail "1f: last-close is '$lc', want '$C51 5.1' (docs/v0.5.0 index)"

C73=$(commit_flip "$REPO" "$INDEX" 7.3 todo 'done' "close 7.3")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C73 7.3" ] || fail "1g: last-close is '$lc', want '$C73 7.3'"

C73R=$(commit_flip "$REPO" "$INDEX" 7.3 'done' todo "reopen 7.3")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C51 5.1" ] || fail "1h: last-close is '$lc', want '$C51 5.1'"

# CP 9.13d: a card added and closed in one commit is a close, the shape of
# CP 9.13a and 9.13b; a card added as todo is none, and neither is an edit of a
# row that was done already.
printf '| 7.4 | Added open | 7.3 | none | new | todo |\n' >>"$REPO/$INDEX"
git_commit "$REPO" "add 7.4" >/dev/null
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C51 5.1" ] || fail "1k: a card added as todo must not read as a close: got '$lc'"
printf '| 7.5 | Added and closed | 7.4 | none | new | done |\n' >>"$REPO/$INDEX"
C75=$(git_commit "$REPO" "add and close 7.5")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C75 7.5" ] || fail "1l: a card added and closed in one commit: last-close is '$lc', want '$C75 7.5'"
sed -i 's/^| 7\.5 | Added and closed |/| 7.5 | Added, closed, retitled |/' "$REPO/$INDEX" || fail "retitle 7.5"
git_commit "$REPO" "retitle 7.5" >/dev/null
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C75 7.5" ] || fail "1m: an edit of a done row must not read as a close: got '$lc'"
# An imported plan (a new index.md with finished cards) closes nothing.
mkdir -p "$REPO/docs/v0.6.0/checkpoints" || fail "mkdir docs/v0.6.0"
printf '| ID | Status |\n| :- | :- |\n| 1.1 | done |\n' >"$REPO/docs/v0.6.0/checkpoints/index.md"
git_commit "$REPO" "import a plan" >/dev/null
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C75 7.5" ] || fail "1n: the rows of a new index.md must not read as closes: got '$lc'"
commit_flip "$REPO" "$INDEX" 7.5 'done' todo "reopen 7.5" >/dev/null
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C51 5.1" ] || fail "1o: with 7.5 reopened last-close is '$lc', want '$C51 5.1'"

# Reopened too (5.1, then 7.1): no live close is left on the line of history.
C51R=$(commit_flip "$REPO" "$INDEX2" 5.1 'done' todo "reopen 5.1")
lc=$(bash "$TV" last-close --root "$REPO")
[ "$lc" = "$C71 7.1" ] || fail "1i: with 5.1 reopened last-close is '$lc', want '$C71 7.1'"
commit_flip "$REPO" "$INDEX" 7.1 'done' todo "reopen 7.1" >/dev/null
lc=$(bash "$TV" last-close --root "$REPO")
[ -z "$lc" ] || fail "1j: with every close reopened last-close must print nothing, got '$lc'"

# =============================================================================
# Section 2: last-pass (the newest first-parent commit with a pass stamp)
# =============================================================================
lp=$(bash "$TV" last-pass --root "$REPO")
[ -z "$lp" ] || fail "2a: last-pass with no stamps printed '$lp'"

stamp "$C71" pass /logs/71.log
lp=$(bash "$TV" last-pass --root "$REPO")
[ "$lp" = "$C71" ] || fail "2b: last-pass is '$lp', want '$C71'"

stamp "$C73R" fail /logs/73r.log
lp=$(bash "$TV" last-pass --root "$REPO")
[ "$lp" = "$C71" ] || fail "2c: a fail stamp must never answer last-pass, got '$lp'"

stamp "$C51" pass /logs/51.log
lp=$(bash "$TV" last-pass --root "$REPO")
[ "$lp" = "$C51" ] || fail "2d: last-pass is '$lp', want the newest pass stamp '$C51'"

# =============================================================================
# Section 3: status (pass | fail | running | crashed | missing)
# =============================================================================
use_stamps status

stamp "$C71" pass /logs/71.log
stamp "$C72" fail /logs/72.log
out=$(bash "$TV" status "$C71" --root "$REPO")
[ "$out" = "pass /logs/71.log" ] || fail "3a: status pass printed '$out'"
out=$(bash "$TV" status "$C72" --root "$REPO")
[ "$out" = "fail /logs/72.log" ] || fail "3b: status fail printed '$out'"
out=$(bash "$TV" status "$C72R" --root "$REPO")
[ "$out" = "missing" ] || fail "3c: status of an unstamped commit printed '$out'"

start_sleeper
running_record "$C73" "$SLEEPER_PID" "$SLEEPER_ST" /logs/73.log
out=$(bash "$TV" status "$C73" --root "$REPO")
[ "$out" = "running /logs/73.log" ] || fail "3d: status running printed '$out'"

# A record whose starttime does not match /proc/<pid>/stat is a reused pid.
running_record "$CPROSE" "$SLEEPER_PID" 0 /logs/cprose.log
out=$(bash "$TV" status "$CPROSE" --root "$REPO")
[ "$out" = "crashed /logs/cprose.log" ] || fail "3e: a mismatched starttime must read crashed, got '$out'"

# A record whose process is gone reads crashed.
sh -c 'exit 0' &
dead_pid=$!
wait "$dead_pid" || true
running_record "$C51R" "$dead_pid" 0 /logs/51r.log
out=$(bash "$TV" status "$C51R" --root "$REPO")
[ "$out" = "crashed /logs/51r.log" ] || fail "3f: a dead pid must read crashed, got '$out'"

# A stamp that does not parse is never a pass.
printf 'garbage that is not a stamp\n' >"$TARTARUS_STAMP_DIR/$C0"
out=$(bash "$TV" status "$C0" --root "$REPO")
[ "$out" = "fail unreadable stamp $TARTARUS_STAMP_DIR/$C0" ] \
	|| fail "3g: an unreadable stamp must read fail, got '$out'"
rm -f "$TARTARUS_STAMP_DIR/$C0"

# =============================================================================
# Section 4: check (exit 0 only on a pass stamp) and check --wait
# =============================================================================
use_stamps check

stamp "$C71" pass /logs/71.log
rc=0
out=$(bash "$TV" check "$C71" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 0 ] || fail "4a: check on a pass stamp exited $rc, want 0: $out"
[ "$out" = "trailing-verify: ${C71:0:12}: pass (/logs/71.log)" ] \
	|| fail "4a: unexpected output: $out"

stamp "$C72" fail /logs/72.log
rc=0
out=$(bash "$TV" check "$C72" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "4b: check on a fail stamp exited $rc, want 1"
printf '%s\n' "$out" | grep -q 'FAILED' || fail "4b: a fail stamp must say FAILED: $out"
printf '%s\n' "$out" | grep -qF '(log /logs/72.log)' || fail "4b: the failing log is not named: $out"

rc=0
out=$(bash "$TV" check "$C72R" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "4c: check with no stamp exited $rc, want 1"
printf '%s\n' "$out" \
	| grep -qF "no trailing verify-run stamp; start it: scripts/trailing-verify.sh start $C72R" \
	|| fail "4c: missing-stamp message wrong: $out"

# A going run: check refuses at once without --wait, and waits with it.
start_sleeper
running_record "$C73" "$SLEEPER_PID" "$SLEEPER_ST" /logs/73.log
rc=0
out=$(bash "$TV" check "$C73" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "4d: check on a running record exited $rc, want 1"
printf '%s\n' "$out" | grep -q 'still running' || fail "4d: expected 'still running', got: $out"

stamp_later 2 "$C73" pass /logs/73.log
SECONDS=0
rc=0
out=$(TARTARUS_TRAILING_WAIT=20 bash "$TV" check --wait "$C73" --root "$REPO" 2>&1) || rc=$?
waited=$SECONDS
wait "$WRITER_PID" 2>/dev/null || true
[ "$rc" -eq 0 ] || fail "4e: check --wait exited $rc, want 0: $out"
[ "$waited" -ge 1 ] || fail "4e: check --wait returned in ${waited}s, without waiting for the stamp"
printf '%s\n' "$out" | grep -q 'waiting for its trailing verify-run' \
	|| fail "4e: the wait was not announced: $out"
printf '%s\n' "$out" | grep -qF "pass (/logs/73.log)" \
	|| fail "4e: the pass was not reported after the wait: $out"

# =============================================================================
# Section 5: gate (check --wait on the previous card's close commit)
# =============================================================================
GATE="$WORK/gate"
make_repo "$GATE" >/dev/null
CGA=$(commit_flip "$GATE" "$INDEX" 7.1 todo 'done' "close 7.1")
use_stamps gate

rc=0
out=$(bash "$TV" gate --root "$GATE" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "5a: gate without a stamp exited $rc, want 1"
printf '%s\n' "$out" | grep -qF "(CP 7.1)" || fail "5a: the gate must name CP 7.1: $out"
printf '%s\n' "$out" \
	| grep -qF "no trailing verify-run stamp; start it: scripts/trailing-verify.sh start $CGA" \
	|| fail "5a: unexpected gate output: $out"

stamp "$CGA" pass /logs/gate.log
rc=0
out=$(bash "$TV" gate --root "$GATE" 2>&1) || rc=$?
[ "$rc" -eq 0 ] || fail "5b: gate with a pass stamp exited $rc, want 0: $out"
printf '%s\n' "$out" | grep -qF "pass (/logs/gate.log)" || fail "5b: unexpected gate output: $out"

# No close on the line of history ($REPO ends with every close reopened).
out=$(bash "$TV" gate --root "$REPO" 2>&1)
[ "$out" = "trailing-verify: no earlier card close on this line of history; nothing to wait for" ] \
	|| fail "5c: unexpected gate output with no close: $out"

# =============================================================================
# Section 6: drift (one line: OK ... or DRIFT ..., for drift-check.sh)
# =============================================================================
use_stamps drift
SHA12=${CGA:0:12}

out=$(bash "$TV" drift --root "$GATE")
[ "$out" = "DRIFT CP 7.1 close commit $SHA12 has no trailing verify-run stamp; start it: scripts/trailing-verify.sh start $CGA" ] \
	|| fail "6a: unexpected drift line (missing stamp): $out"

stamp "$CGA" pass /logs/g.log
out=$(bash "$TV" drift --root "$GATE")
[ "$out" = "OK CP 7.1 close commit $SHA12 has a pass stamp" ] \
	|| fail "6b: unexpected drift line (pass): $out"

rm -f "$TARTARUS_STAMP_DIR/$CGA"
start_sleeper
running_record "$CGA" "$SLEEPER_PID" "$SLEEPER_ST" /logs/g.log
out=$(bash "$TV" drift --root "$GATE")
[ "$out" = "OK CP 7.1 close commit $SHA12: trailing verify-run running (log /logs/g.log)" ] \
	|| fail "6c: unexpected drift line (running): $out"

rm -f "$TARTARUS_STAMP_DIR/$CGA.running"
stamp "$CGA" fail /logs/g.log
out=$(bash "$TV" drift --root "$GATE")
[ "$out" = "DRIFT CP 7.1 close commit $SHA12: trailing verify-run FAILED (log /logs/g.log); reopen the card: scripts/checkpoint-close.sh 7.1 --reopen --reason \"...\"" ] \
	|| fail "6d: unexpected drift line (fail): $out"

rm -f "$TARTARUS_STAMP_DIR/$CGA"
sh -c 'exit 0' &
dead_pid=$!
wait "$dead_pid" || true
running_record "$CGA" "$dead_pid" 0 /logs/g.log
out=$(bash "$TV" drift --root "$GATE")
[ "$out" = "DRIFT CP 7.1 close commit $SHA12: trailing verify-run stopped before it finished (log /logs/g.log); start it again: scripts/trailing-verify.sh start $CGA" ] \
	|| fail "6e: unexpected drift line (crashed): $out"

out=$(bash "$TV" drift --root "$REPO")
[ "$out" = "OK no card close on this line of history" ] \
	|| fail "6f: unexpected drift line (no close): $out"

# =============================================================================
# Section 7: wait-idle (a timing job never runs beside a trailing verify-run)
# =============================================================================
use_stamps wait-idle

rc=0
out=$(bash "$TV" wait-idle 2>&1) || rc=$?
[ "$rc" -eq 0 ] || fail "7a: wait-idle with nothing running exited $rc, want 0: $out"
[ -z "$out" ] || fail "7a: wait-idle with nothing running printed '$out'"

start_sleeper
running_record "$C73" "$SLEEPER_PID" "$SLEEPER_ST" /logs/73.log
stamp_later 2 "$C73" pass /logs/73.log
SECONDS=0
rc=0
out=$(bash "$TV" wait-idle 2>&1) || rc=$?
waited=$SECONDS
wait "$WRITER_PID" 2>/dev/null || true
rm -f "$TARTARUS_STAMP_DIR/$C73.running"
[ "$rc" -eq 0 ] || fail "7b: wait-idle exited $rc, want 0: $out"
[ "$waited" -ge 1 ] || fail "7b: wait-idle returned in ${waited}s, while the run was going"
printf '%s\n' "$out" | grep -qF "waiting for the trailing verify-run of ${C73:0:12}" \
	|| fail "7b: wait-idle did not announce the wait: $out"

# The timing lock lives in the stamp directory (run-alone.sh asks for it).
out=$(bash "$TV" timing-lock)
[ "$out" = "$TARTARUS_STAMP_DIR/timing.lock" ] || fail "7c: timing-lock printed '$out'"
running_record "$C72" "$SLEEPER_PID" "$SLEEPER_ST" /logs/72.log

# Another commit's record is waited for, and the wait gives up loudly.
rc=0
out=$(TARTARUS_TRAILING_WAIT=2 bash "$TV" wait-idle 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "7d: wait-idle while still running exited $rc, want 1: $out"
printf '%s\n' "$out" \
	| grep -qF "the trailing verify-run of ${C72:0:12} is still running after 2s; a timing job never runs beside it" \
	|| fail "7d: unexpected wait-idle refusal: $out"

# 7e (CP 8.21k quiet mode): inside registered host work, wait-idle and
# check --wait refuse at once while a run is going (its timing step waits for
# that work); with nothing going, wait-idle still returns at once.
rc=0
SECONDS=0
out=$(TARTARUS_HOST_WORK_FD=11 TARTARUS_TRAILING_WAIT=30 bash "$TV" wait-idle 2>&1) || rc=$?
[ "$rc" -eq 1 ] && [ "$SECONDS" -lt 5 ] || fail "7e: wait-idle inside registered work exited $rc after ${SECONDS}s, want an immediate 1: $out"
printf '%s\n' "$out" | grep -qF "refusing to wait for the trailing verify-run of ${C72:0:12} from inside registered host work" \
	|| fail "7e: unexpected wait-idle output: $out"
rc=0
SECONDS=0
out=$(TARTARUS_HOST_WORK_FD=11 TARTARUS_TRAILING_WAIT=30 bash "$TV" check --wait "$C72" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 1 ] && [ "$SECONDS" -lt 5 ] || fail "7e: check --wait inside registered work exited $rc after ${SECONDS}s, want an immediate 1: $out"
printf '%s\n' "$out" | grep -qF "refusing to wait for the trailing verify-run of ${C72:0:12}" \
	|| fail "7e: unexpected check --wait output: $out"
rm -f "$TARTARUS_STAMP_DIR/$C72.running"
rc=0
out=$(TARTARUS_HOST_WORK_FD=11 bash "$TV" wait-idle 2>&1) || rc=$?
[ "$rc" -eq 0 ] && [ -z "$out" ] || fail "7e: wait-idle inside registered work with nothing running exited $rc: $out"

# =============================================================================
# Section 8: run is internal: only the private copy `start` makes may run it
# =============================================================================
use_stamps run

rc=0
out=$(bash "$TV" run "$C71" --log "$WORK/run.log" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "8a: run outside the private copy dir exited $rc, want 1"
printf '%s\n' "$out" | grep -q 'run is internal: use start <rev>' \
	|| fail "8a: unexpected run refusal: $out"

rc=0
out=$(bash "$TV" run "$C71" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "8b: run without --log exited $rc, want 1"
printf '%s\n' "$out" | grep -q 'run needs --log' || fail "8b: unexpected refusal: $out"
[ ! -e "$WORK/run.log" ] || fail "8a: run wrote a log"
[ ! -e "$TARTARUS_STAMP_DIR/$C71.running" ] || fail "8a: run wrote a .running record"

# =============================================================================
# Section 9: usage errors exit 2
# =============================================================================
assert_usage() { # assert_usage <label> <args...>
	_label=$1
	shift
	_rc=0
	bash "$TV" "$@" >/dev/null 2>&1 || _rc=$?
	[ "$_rc" -eq 2 ] || fail "9 ($_label): exited $_rc, want 2"
}
assert_usage "no command"
assert_usage "unknown command" frobnicate --root "$REPO"
assert_usage "status without a rev" status --root "$REPO"
assert_usage "status with two revs" status "$C71" "$C71" --root "$REPO"
assert_usage "check without a rev" check --root "$REPO"
assert_usage "gate with an argument" gate extra --root "$REPO"
assert_usage "drift with an argument" drift extra --root "$REPO"
assert_usage "last-close with an argument" last-close extra --root "$REPO"
assert_usage "last-pass with an argument" last-pass extra --root "$REPO"
assert_usage "wait-idle with an argument" wait-idle extra
assert_usage "run without a rev" run --root "$REPO"
assert_usage "--root without a value" status "$C71" --root
assert_usage "unknown option" status "$C71" --bogus --root "$REPO"

# =============================================================================
# Section 10: start, on its refusal and no-op paths only. Each returns or
# refuses before the launch, so no verify-run, checkout or image is started.
# =============================================================================
use_stamps start

stamp "$C71" fail /logs/71.log
rc=0
out=$(bash "$TV" start "$C71" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "10a: start on a fail stamp exited $rc, want 1"
printf '%s\n' "$out" | grep -q 'never rerun' \
	|| fail "10a: a failed run must never be rerun to look for a pass: $out"

stamp "$C72" pass /logs/72.log
rc=0
out=$(bash "$TV" start "$C72" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 0 ] || fail "10b: start on a pass stamp exited $rc, want 0: $out"
printf '%s\n' "$out" | grep -qF "already has a pass stamp (/logs/72.log)" \
	|| fail "10b: unexpected output: $out"

start_sleeper
running_record "$C73" "$SLEEPER_PID" "$SLEEPER_ST" /logs/73.log
rc=0
out=$(bash "$TV" start "$C73" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 0 ] || fail "10c: start on an already running commit exited $rc, want 0: $out"
printf '%s\n' "$out" | grep -qF "is already running (log /logs/73.log)" \
	|| fail "10c: unexpected output: $out"

# One trailing run at a time: another commit's live record refuses the start.
rc=0
out=$(bash "$TV" start "$C72R" --root "$REPO" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "10d: start while another sha is running exited $rc, want 1"
printf '%s\n' "$out" | grep -qF "one trailing run at a time: $C73 is still running" \
	|| fail "10d: unexpected refusal: $out"

# No run was launched anywhere: no checkout copy, no log, no record.
leftover=$(find "$TARTARUS_TRAILING_DIR" -mindepth 1 -maxdepth 1 | wc -l | tr -d ' ')
[ "$leftover" = "0" ] || fail "10: a run directory was created: $(ls -A "$TARTARUS_TRAILING_DIR")"

# =============================================================================
# Section 11: real runs on a stub repository (no docker, no image, no Go):
# pass, fail, the timing lock both ways, TERM, SIGKILL + sweep, and the
# environment scrub. The stub Makefile's verify-run does what the committed
# file `mode` says.
# =============================================================================
use_stamps runs
SR="$WORK/stubrepo"
MARK="$WORK/mark"
STUBBIN="$WORK/stubbin"
mkdir -p "$SR/scripts" "$SR/stub" "$MARK" "$STUBBIN"
cp "$SCRIPT_DIR/run-alone.sh" "$SCRIPT_DIR/trailing-verify.sh" "$SR/scripts/"
printf '#!/bin/sh\nexec "$@"\n' >"$SR/scripts/host-bounded.sh"
printf '#!/bin/sh\necho "{\\"status\\": \\"pass\\", \\"gates\\": [{\\"summary\\": \\"removed 0 orphaned ephemeral container(s)\\"}]}"\n' >"$SR/stub/tartarus"
chmod +x "$SR/scripts/host-bounded.sh" "$SR/stub/tartarus"
cat >"$SR/Makefile" <<'EOF'
image:
	@echo stub image $(IMAGE)
verify-run:
	@mkdir -p bin && cp stub/tartarus bin/tartarus
	@echo "stub verify-run mode=$$(cat mode) audit=[$${TARTARUS_CACHE_AUDIT-unset}]"
	@case $$(cat mode) in \
	pass) ;; \
	fail) exit 1 ;; \
	dirty) echo changed >>Makefile ;; \
	stray) echo new >stray.txt ;; \
	sleep) echo $$$$ >"$$TVT_MARK/sleep.pid"; exec sleep 60 ;; \
	alone) scripts/run-alone.sh TestStub -- sh -c "echo '--- PASS: TestStub (0.00s)'" ;; \
	quiet) n=0; while [ ! -e "$$TVT_MARK/caller-gone" ] && [ $$n -lt 600 ]; do n=$$((n + 1)); sleep 0.05; done; \
		scripts/run-alone.sh TestStub -- sh -c "test -e $$TVT_MARK/outside-done && echo '--- PASS: TestStub (0.00s)'" ;; \
	esac
EOF
printf 'bin/\n' >"$SR/.gitignore"
# docker is a stub that logs its calls; `image ls` shows one leftover trail tag.
cat >"$STUBBIN/docker" <<'EOF'
#!/bin/sh
echo "$*" >>"$TVT_MARK/docker.log"
[ "$1 $2" = "image ls" ] && printf 'dev\ntrail-deadbeef0000\ntrail-mine\n'
exit 0
EOF
chmod +x "$STUBBIN/docker"
git -C "$SR" init -q -b main || fail "git init $SR"
export TVT_MARK="$MARK"
PATH="$STUBBIN:$PATH"
export PATH

commit_mode() { # commit_mode <mode>: a commit whose verify-run does <mode>
	printf '%s\n' "$1" >"$SR/mode"
	git_commit "$SR" "mode $1"
}
commit_empty() { # commit_empty <message>: a new commit, same tree
	git -C "$SR" -c user.name=t -c user.email=t@t -c commit.gpgsign=false \
		commit -q --allow-empty -m "$1" || fail "git commit --allow-empty in $SR"
	git -C "$SR" rev-parse HEAD
}
wait_for() { # wait_for <secs> <cmd...>: poll every 0.2 s until cmd succeeds
	_n=$(($1 * 5))
	shift
	while ! "$@" >/dev/null 2>&1; do
		_n=$((_n - 1))
		[ "$_n" -gt 0 ] || return 1
		sleep 0.2
	done
}
st_is() { # st_is <sha> <prefix>
	case $(bash "$TV" status "$1" --root "$SR") in "$2"*) return 0 ;; esac
	return 1
}
run_pid() { # the pid of <sha>'s live run, from its .running record
	read -r _ _ _rp _ _ <"$TARTARUS_STAMP_DIR/$1.running"
	printf '%s\n' "$_rp"
}
trail_empty() { # no checkout and no private copy under the trailing dir
	[ "$(find "$TARTARUS_TRAILING_DIR" -mindepth 1 -maxdepth 1 ! -name keep.me ! -name abcdef012345 | wc -l | tr -d ' ')" = 0 ]
}
no_leftovers() { # no_leftovers <label>
	wait_for 10 trail_empty || fail "$1: leftovers in the trailing dir: $(ls -A "$TARTARUS_TRAILING_DIR")"
	git -C "$SR" worktree prune
	[ "$(git -C "$SR" worktree list | wc -l | tr -d ' ')" = 1 ] || fail "$1: a worktree is still registered"
}
drop_mark() { # forget the stub step's pid file
	rm -f -- "${MARK:?}/sleep.pid"
}

# 11a: pass -> a pass stamp naming the log; nothing left behind; the caller's
# TARTARUS_CACHE_AUDIT never reaches the run.
SP=$(commit_mode pass)
TARTARUS_CACHE_AUDIT=0 bash "$TV" start "$SP" --root "$SR" >/dev/null 2>&1 || fail "11a: start failed"
out=$(TARTARUS_TRAILING_WAIT=60 bash "$TV" check --wait "$SP" --root "$SR" 2>&1) || fail "11a: no pass: $out"
plog=$(bash "$TV" status "$SP" --root "$SR")
plog=${plog#pass }
grep -qF 'audit=[unset]' "$plog" || fail "11a: the caller's TARTARUS_CACHE_AUDIT reached the run: $(grep 'stub verify-run' "$plog")"
[ ! -e "$TARTARUS_STAMP_DIR/$SP.running" ] || fail "11a: .running record left behind"
no_leftovers 11a

# 11b: fail -> a fail stamp; start refuses to rerun it. MAKEFLAGS=i from the
# caller (make's ignore-errors) must not turn the failure into a pass.
SF=$(commit_mode fail)
MAKEFLAGS=i bash "$TV" start "$SF" --root "$SR" >/dev/null 2>&1 || fail "11b: start failed"
wait_for 60 test -e "$TARTARUS_STAMP_DIR/$SF" || fail "11b: no stamp"
st_is "$SF" fail || fail "11b: status is $(bash "$TV" status "$SF" --root "$SR"), want fail"
rc=0
bash "$TV" start "$SF" --root "$SR" >/dev/null 2>&1 || rc=$?
[ "$rc" -eq 1 ] || fail "11b: start of a failed commit exited $rc, want 1"
no_leftovers 11b
# An exported shell function from the caller (here a timeout that always
# succeeds, which would skip every step) never reaches the run.
SF2=$(commit_empty "fail again")
(
	# shellcheck disable=SC2329 # the run calls it, if it gets that far
	timeout() { return 0; }
	export -f timeout
	bash "$TV" start "$SF2" --root "$SR" >/dev/null 2>&1
) || fail "11b: start with an exported function failed"
wait_for 60 test -e "$TARTARUS_STAMP_DIR/$SF2" || fail "11b: no stamp (exported function)"
st_is "$SF2" fail || fail "11b: an exported timeout function turned a failing run into $(bash "$TV" status "$SF2" --root "$SR")"
f2log=$(bash "$TV" status "$SF2" --root "$SR")
f2log=${f2log#fail }
grep -q 'stub verify-run mode=fail' "$f2log" || fail "11b: the run's steps did not run (an exported function replaced timeout): $(tail -3 "$f2log")"
no_leftovers 11b2

# A run whose tests edit a tracked file or leave a new one in the checkout is a
# fail, although every step passed (CP 7.15a, 9.13c).
for m in dirty stray; do
	SD=$(commit_mode "$m")
	bash "$TV" start "$SD" --root "$SR" >/dev/null 2>&1 || fail "11b: start failed ($m)"
	wait_for 60 test -e "$TARTARUS_STAMP_DIR/$SD" || fail "11b: no stamp ($m)"
	st_is "$SD" fail || fail "11b: a run that changed its checkout ($m) is $(bash "$TV" status "$SD" --root "$SR"), want fail"
	no_leftovers "11b $m"
done

# 11c: a held timing lock makes a run wait; it passes once the lock is free.
printf 'pass\n' >"$SR/mode"
SW=$(git_commit "$SR" "lock wait")
LOCK=$(bash "$TV" timing-lock)
exec 8>>"$LOCK"
# Wait briefly for 11b2's exiting runner process to close fd 9 after cleanup.
flock -w 10 8 || fail "11c: could not take the timing lock"
bash "$TV" start "$SW" --root "$SR" >/dev/null 2>&1 || fail "11c: start failed"
wlog=$(bash "$TV" status "$SW" --root "$SR")
wlog=${wlog#running }
wait_for 10 grep -q 'waiting for the timing lock' "$wlog" || fail "11c: the run did not wait for the lock: $(cat "$wlog")"
sleep 1
st_is "$SW" running || fail "11c: the run did not keep waiting"
if grep -q 'stub verify-run' "$wlog"; then fail "11c: verify-run started while a timing test held the lock"; fi
exec 8>&-
out=$(TARTARUS_TRAILING_WAIT=60 bash "$TV" check --wait "$SW" --root "$SR" 2>&1) || fail "11c: no pass after the lock was freed: $out"
no_leftovers 11c

# 11d: a run holds the lock: a timing test outside it waits and gives up
# loudly; TERM stops the run with no stamp and no leftovers, and kills its step.
SS=$(commit_mode sleep)
drop_mark
bash "$TV" start "$SS" --root "$SR" >/dev/null 2>&1 || fail "11d: start failed"
wait_for 20 test -s "$MARK/sleep.pid" || fail "11d: the stub step never started"
rc=0
out=$(TARTARUS_TRAILING_WAIT=2 bash "$SCRIPT_DIR/run-alone.sh" TestStub -- sh -c "echo '--- PASS: TestStub (0.00s)'" 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "11d: a timing test beside a trailing run exited $rc, want 1: $out"
printf '%s\n' "$out" | grep -q 'timing lock is still held' || fail "11d: unexpected run-alone output: $out"
step_pid=$(cat "$MARK/sleep.pid")
kill -TERM "$(run_pid "$SS")"
wait_for 20 st_is "$SS" crashed || fail "11d: a TERMed run reads $(bash "$TV" status "$SS" --root "$SR"), want crashed"
[ ! -e "$TARTARUS_STAMP_DIR/$SS" ] || fail "11d: a TERMed run wrote a stamp"
wait_for 10 sh -c "! kill -0 $step_pid" || fail "11d: the run's step (pid $step_pid) outlived the TERM"
no_leftovers 11d
drop_mark

# 11e: SIGKILL skips the run's own cleanup, and its orphaned step keeps the
# timing lock; the next start kills that orphan (it holds the lock in the dead
# run's session) and sweeps the leftover checkout, private copy and image tag,
# and nothing that is not its own (keep.me, a name without .<pid>, the dev and
# trail-mine tags).
SK=$(commit_empty "sigkill")
bash "$TV" start "$SK" --root "$SR" >/dev/null 2>&1 || fail "11e: start failed"
wait_for 20 test -s "$MARK/sleep.pid" || fail "11e: the stub step never started"
orphan=$(cat "$MARK/sleep.pid")
kill -KILL "$(run_pid "$SK")"
wait_for 10 st_is "$SK" crashed || fail "11e: a SIGKILLed run reads $(bash "$TV" status "$SK" --root "$SR")"
kill -0 "$orphan" 2>/dev/null || fail "11e: the stub step died with its run (the orphan case is not exercised)"
[ "$(find "$TARTARUS_TRAILING_DIR" -mindepth 1 -maxdepth 1 | wc -l | tr -d ' ')" -ge 2 ] \
	|| fail "11e: expected a leftover checkout and private copy after SIGKILL"
: >"$TARTARUS_TRAILING_DIR/keep.me"
mkdir "$TARTARUS_TRAILING_DIR/abcdef012345"
: >"$MARK/docker.log"
SA=$(commit_mode alone)
out=$(TARTARUS_TRAILING_WAIT=20 bash "$TV" start "$SA" --root "$SR" 2>&1) || fail "11e: start after a SIGKILL failed: $out"
printf '%s\n' "$out" | grep -q 'leftover(s) of an earlier killed run' || fail "11e: no sweep reported: $out"
wait_for 10 sh -c "! kill -0 $orphan" || fail "11e: the orphaned step (pid $orphan) still runs after the sweep"
drop_mark
grep -qF 'image rm tartarus:trail-deadbeef0000' "$MARK/docker.log" || fail "11e: the leftover image tag was not removed"
if grep -qE 'image rm tartarus:(dev|trail-mine)$' "$MARK/docker.log"; then fail "11e: the sweep removed a tag that is not a trail-<sha12> tag"; fi
[ -e "$TARTARUS_TRAILING_DIR/keep.me" ] && [ -d "$TARTARUS_TRAILING_DIR/abcdef012345" ] \
	|| fail "11e: the sweep removed an entry that is not its own"

# 11f: the run's own timing step (run-alone.sh inside the run) inherits the
# lock and never waits on its own run.
out=$(TARTARUS_TRAILING_WAIT=60 bash "$TV" check --wait "$SA" --root "$SR" 2>&1) \
	|| fail "11f: a run whose verify-run calls run-alone.sh did not pass: $out"
no_leftovers 11f

# 11g (CP 8.21k quiet mode): with the real host-bounded.sh, the run's own
# steps are registered host work, and its timing step waits for host work
# registered outside the run (and not for the run's own registration): the
# step's command fails unless the outside work has finished.
cp "$SCRIPT_DIR/host-bounded.sh" "$SCRIPT_DIR/host-budget.sh" "$SCRIPT_DIR/host-quiet.sh" "$SR/scripts/"
SQ=$(commit_mode quiet)
rm -f "$MARK/outside-done" "$MARK/outside-release"
touch "$MARK/caller-gone"
TARTARUS_HOST_BOUNDED=0 "$SCRIPT_DIR/host-bounded.sh" sh -c "n=0; while [ -d '$MARK' ] && [ ! -e '$MARK/outside-release' ] && [ \$n -lt 2400 ]; do n=\$((n + 1)); sleep 0.05; done; touch '$MARK/outside-done'" &
outside=$!
SLEEPERS+=("$outside")
wait_for 10 sh -c "! flock -x -n '$TARTARUS_STAMP_DIR/host-work.lock' true" || fail "11g: the outside work holds no registration"
bash "$TV" start "$SQ" --root "$SR" >/dev/null 2>&1 || fail "11g: start failed"
qlog=$(bash "$TV" status "$SQ" --root "$SR")
qlog=${qlog#running }
# The outside work ends only once the run's step is seen waiting for it.
wait_for 60 grep -qF 'quiet mode: waiting for registered host work to finish' "$qlog" \
	|| fail "11g: the run's step did not wait for the outside work: $(cat "$qlog")"
wait_for 30 grep -qF "outside-release" "$qlog" || fail "11g: the wait did not name the outside work: $(cat "$qlog")"
touch "$MARK/outside-release"
out=$(TARTARUS_TRAILING_WAIT=90 bash "$TV" check --wait "$SQ" --root "$SR" 2>&1) || {
	fail "11g: the run's timing step did not pass once the outside work ended: $out $(cat "$qlog" 2>/dev/null)"
}
wait "$outside" || fail "11g: the outside work failed"
no_leftovers 11g

# 11h: start called from inside registered work: the run closes the caller's
# registration it inherited (its own timing step would wait for it) and
# passes, with nothing else registered. The run's step starts only once the
# caller has exited (caller-gone): until then the caller is registered work
# the step rightly waits for.
SQ2=$(commit_empty "start inside registered work")
touch "$MARK/outside-done"
rm -f "$MARK/caller-gone"
TARTARUS_HOST_BOUNDED=0 "$SCRIPT_DIR/host-bounded.sh" bash "$TV" start "$SQ2" --root "$SR" >/dev/null 2>&1 \
	|| fail "11h: start inside registered work failed"
touch "$MARK/caller-gone"
out=$(TARTARUS_TRAILING_WAIT=60 bash "$TV" check --wait "$SQ2" --root "$SR" 2>&1) || {
	qlog=$(bash "$TV" status "$SQ2" --root "$SR")
	fail "11h: a run started inside registered work did not pass (did it keep the caller's registration?): $out $(cat "${qlog#* }" 2>/dev/null)"
}
q2log=$(bash "$TV" status "$SQ2" --root "$SR")
q2log=${q2log#pass }
if grep -qF 'waiting for registered host work' "$q2log"; then fail "11h: the run's step waited (for the caller's registration): $(cat "$q2log")"; fi
no_leftovers 11h

# =============================================================================
# Section 12: a merge commit counts by its first-parent diff (a milestone
# merge is a close of its own)
# =============================================================================
MR="$WORK/mergerepo"
make_repo "$MR" >/dev/null
git -C "$MR" checkout -q -b side
commit_flip "$MR" "$INDEX" 7.1 todo 'done' "close 7.1 on side" >/dev/null
git -C "$MR" checkout -q main
git -C "$MR" -c user.name=t -c user.email=t@t -c commit.gpgsign=false merge -q --no-ff -m "merge side" side \
	|| fail "12: merge failed"
MSHA=$(git -C "$MR" rev-parse HEAD)
lc=$(bash "$TV" last-close --root "$MR")
[ "$lc" = "$MSHA 7.1" ] || fail "12: last-close on main is '$lc', want the merge commit '$MSHA 7.1'"

# =============================================================================
# Section 13 (CP 9.19a): the plan of the next release writes its index in
# another form. The close of its card is found, or the answer is a refusal:
# never the last close of the plan before, which has its pass stamp already.
# =============================================================================
use_stamps forms
NR="$WORK/nextplan"
make_repo "$NR" >/dev/null
OLD=$(commit_flip "$NR" "$INDEX" 7.1 todo 'done' "CP 7.1: close it")
stamp "$OLD" pass /logs/71.log
git -C "$NR" tag v0.4.0
NEXT="$NR/docs/v0.5.1"
mkdir -p "$NEXT/checkpoints"
new_index() { # new_index <status of 1.1>: other columns, a link, a bold ID
	cat >"$NEXT/checkpoints/index.md" <<EOF
| Status | Card title | ID |
|:-:|:-|:-|
| $1 | First, with \\| and \`a|b\` | [1.1](M1.md#cp-11) |
| todo | Second | **1.2** |
EOF
}
state_says() { # state_says <Current>: STATE.md of the new plan
	printf '| Field | Value |\n| :- | :- |\n| **Current** | %s |\n' "$1" >"$NEXT/STATE.md"
}
answers() { # answers <label> <want>: last-close, and the gate goes by it
	out=$(bash "$TV" last-close --root "$NR" 2>&1) || fail "13 $1: last-close refused: $out"
	[ "$out" = "$2" ] || fail "13 $1: last-close is '$out', want '$2'"
}
refuses() { # refuses <label> <message>: no last close; the gate and the drift line say so
	rc=0
	out=$(bash "$TV" last-close --root "$NR" 2>&1) || rc=$?
	[ "$rc" -eq 1 ] || fail "13 $1: last-close exited $rc, want 1: $out"
	printf '%s\n' "$out" | grep -qF -- "$2" || fail "13 $1: unexpected refusal: $out"
	rc=0
	out=$(bash "$TV" gate --root "$NR" 2>&1) || rc=$?
	[ "$rc" -eq 1 ] || fail "13 $1: the gate exited $rc, want 1: $out"
	out=$(bash "$TV" drift --root "$NR" 2>&1) || fail "13 $1: drift failed: $out"
	case $out in "DRIFT "*"$2"*) ;; *) fail "13 $1: drift printed: $out" ;; esac
	[ "$(printf '%s\n' "$out" | wc -l)" -eq 1 ] || fail "13 $1: drift printed more than one line: $out"
}
new_index todo
state_says '**CP 7.1 done (2026-12-10).** The plan before.'
git_commit "$NR" "docs: import the next plan" >/dev/null
answers "no card of the new plan closed yet" "$OLD 7.1"
bash "$TV" gate --root "$NR" >/dev/null 2>&1 || fail "13: the first card after a tag must pass the gate"
new_index '**done**'
state_says '**CP 1.1 done (2026-12-28).** First.'
C11=$(git_commit "$NR" "CP 1.1: first card")
answers "a closed card in another form" "$C11 1.1"
rc=0
bash "$TV" gate --root "$NR" >/dev/null 2>&1 || rc=$?
[ "$rc" -eq 1 ] || fail "13: the gate let the next close through without the stamp of CP 1.1"
# Forms that the reader does not know.
printf '| Card | State |\n| :- | :- |\n| 1.1 | done |\n' >"$NEXT/checkpoints/index.md"
git_commit "$NR" "other names of the columns" >/dev/null
refuses columns "outside a table with the columns ID and Status"
mv "$NEXT/checkpoints/index.md" "$NEXT/checkpoints/cards.md"
git_commit "$NR" "the index under another name" >/dev/null
refuses name "docs/v0.5.1 has a plan and no checkpoints/index.md"
new_index finished
git_commit "$NR" "an unknown status" >/dev/null
refuses status "CP 1.1 has the unknown status 'finished'"
# The index is read and shows no close, but the plan or a commit names one.
new_index todo
git_commit "$NR" "1.1 open again" >/dev/null
refuses state "docs/v0.5.1/STATE.md says CP 1.1 is done"
state_says '**Rev 1 signed.**'
git_commit "$NR" "a state without a close" >/dev/null
refuses no-state "no STATE.md says which was the last"
# The first card after a tag was reopened, or has a commit before its close.
state_says '**CP 1.1 reopened (2026-12-29).** It failed.'
git_commit "$NR" "CP 1.1 reopened: it failed" >/dev/null
answers "the first card after a tag was reopened" "$OLD 7.1"
state_says '**CP 7.1 done (2026-12-10).** The plan before.'
git_commit "$NR" "CP 1.1: part one" >/dev/null
answers "a commit of a card in work" "$OLD 7.1"
state_says '**CP 1.2 reopened (2026-12-29).** It failed.'
sed -i 's/| todo | Second/| done | Second/' "$NEXT/checkpoints/index.md"
sed -i '/1\.1/d' "$NEXT/checkpoints/index.md"
git -C "$NR" tag v0.5.0
git_commit "$NR" "CP 1.1: a card that the index does not have" >/dev/null
git -C "$NR" tag v0.5.1 "$(git -C "$NR" rev-parse HEAD)"
new_index todo
sed -i '/1\.1/d' "$NEXT/checkpoints/index.md"
git_commit "$NR" "CP 1.1: again" >/dev/null
refuses commit "a commit since then is called CP 1.1"

# =============================================================================
# Section 14 (CP 9.19a): a commit from CP 9.19a on (it has scripts/closelib.py)
# earns its stamp only with make verify-units too: go test ./... and the lints
# =============================================================================
use_stamps units
git -C "$SR" checkout -q -b units
cp "$SCRIPT_DIR/closelib.py" "$SR/scripts/"
printf 'pass\n' >"$SR/mode"
unit_run() { # unit_run <commit>: start it, wait for the stamp, print the log's path
	bash "$TV" start "$1" --root "$SR" >/dev/null 2>&1 || return 1
	wait_for 60 test -e "$TARTARUS_STAMP_DIR/$1" || return 1
	awk '{ print $3 }' "$TARTARUS_STAMP_DIR/$1"
}
U0=$(git_commit "$SR" "no such target")
ulog=$(unit_run "$U0") || fail "14: no stamp without the target"
st_is "$U0" fail || fail "14: a commit without make verify-units got $(bash "$TV" status "$U0" --root "$SR")"
no_leftovers "14 no target"
# shellcheck disable=SC2016
printf 'verify-units:\n\t@echo "stub verify-units $(IMAGE)"; [ "$$(cat units)" = pass ]\n' >>"$SR/Makefile"
echo fail >"$SR/units"
U1=$(git_commit "$SR" "a red unit test")
ulog=$(unit_run "$U1") || fail "14: no stamp (red unit test)"
st_is "$U1" fail || fail "14: a red unit test got $(bash "$TV" status "$U1" --root "$SR")"
grep -q "make verify-units IMAGE=tartarus:trail-${U1:0:12} FAILED" "$ulog" || fail "14: the log does not name the step: $(cat "$ulog")"
no_leftovers "14 red"
echo pass >"$SR/units"
U2=$(git_commit "$SR" "green")
ulog=$(unit_run "$U2") || fail "14: no stamp (green)"
st_is "$U2" pass || fail "14: a green run got $(bash "$TV" status "$U2" --root "$SR"): $(cat "$ulog")"
for want in 'stub verify-units' 'stub verify-run' 'timing: make image [0-9]+s, make verify-units [0-9]+s, make verify-run [0-9]+s, total'; do
	grep -qE "$want" "$ulog" || fail "14: '$want' is not in the log: $(cat "$ulog")"
done
no_leftovers "14 green"

# =============================================================================
# Section 15 (CP 9.19a): a commit that closes a card is what card-verify.sh
# passed on, or start refuses it (the window between the close and the commit)
# =============================================================================
use_stamps close
mkdir -p "$SR/docs/v0.4.0/checkpoints"
cat >"$SR/$INDEX" <<'EOF'
| ID | Title | Status |
| :- | :- | :- |
| 7.1 | First | todo |
| 7.2 | Second | todo |
EOF
# shellcheck disable=SC2016
for c in 7.1 7.2; do printf '### CP %s: Card\n\n**Verify.**\n```bash\ntest -d docs\n```\n\n' "$c"; done >"$SR/docs/v0.4.0/checkpoints/M7.md"
PLAN=$(git_commit "$SR" "a plan")
verified() { # verified <cp>: the stamp card-verify.sh leaves for the tree as it is
	python3 -I - "$SCRIPT_DIR" "$SR" "$1" <<'PY' || fail "15: verified $1"
import sys
sys.dont_write_bytecode = True
scripts, root, cp = sys.argv[1:]
sys.path.insert(0, scripts)
import closelib as c
_, block = c.verify_block(c.read(root, c.cards_rel("v0.4.0", cp)), cp, "fixture")
c.write_stamp("v0.4.0", cp, block, c.tree_id(root), "tartarus:dev", "sha256:any", "fast")
PY
}
start_refused() { # start_refused <commit> <message>
	rc=0
	out=$(bash "$TV" start "$1" --root "$SR" 2>&1) || rc=$?
	[ "$rc" -eq 1 ] || fail "15: start exited $rc, want 1 ($2): $out"
	printf '%s\n' "$out" | grep -qF -- "$2" || fail "15: unexpected refusal: $out"
	st_is "$1" missing || fail "15: a refused start left a record"
}
git -C "$SR" checkout -q -b never-verified "$PLAN"
CN=$(commit_flip "$SR" "$INDEX" 7.1 todo 'done' "close 7.1, never verified")
start_refused "$CN" "CP 7.1 has no stamp of scripts/card-verify.sh"
git -C "$SR" checkout -q -b one-more-file "$PLAN"
verified 7.1
echo changed >"$SR/after.txt"
CX=$(commit_flip "$SR" "$INDEX" 7.1 todo 'done' "close 7.1, and one more file")
start_refused "$CX" "1 file(s) are not as scripts/card-verify.sh 7.1 saw them: after.txt"
git -C "$SR" checkout -q -b as-verified "$PLAN"
echo '# state' >"$SR/docs/v0.4.0/STATE.md"
CC=$(commit_flip "$SR" "$INDEX" 7.1 todo 'done' "close 7.1 as verified")
unit_run "$CC" >/dev/null || fail "15: start refused the verified commit"
st_is "$CC" pass || fail "15: the verified commit got $(bash "$TV" status "$CC" --root "$SR")"
no_leftovers 15
# No close of its own: a reopen, and a merge of a side line.
CR=$(commit_flip "$SR" "$INDEX" 7.1 'done' todo "reopen 7.1")
unit_run "$CR" >/dev/null || fail "15: start refused a commit that closes nothing"
no_leftovers "15 reopen"
git -C "$SR" checkout -q -b side
commit_flip "$SR" "$INDEX" 7.2 todo 'done' "close 7.2 on a side line" >/dev/null
git -C "$SR" checkout -q as-verified
git -C "$SR" -c user.name=t -c user.email=t@t -c commit.gpgsign=false merge -q --no-ff -m "merge side" side || fail "15: merge"
unit_run "$(git -C "$SR" rev-parse HEAD)" >/dev/null || fail "15: start refused a merge"
no_leftovers "15 merge"
# A merge that closes a card which neither side had closed is a close, and so is a
# commit that takes the reader of the stamps away with it.
commit_flip "$SR" "$INDEX" 7.2 'done' todo "reopen 7.2" >/dev/null
git -C "$SR" checkout -q -b side2
echo beside >"$SR/beside.txt"
git_commit "$SR" "beside" >/dev/null
git -C "$SR" checkout -q as-verified
git -C "$SR" -c user.name=t -c user.email=t@t -c commit.gpgsign=false merge -q --no-ff --no-commit side2 || fail "15: merge side2"
start_refused "$(commit_flip "$SR" "$INDEX" 7.2 todo 'done' "merge side2, and close 7.2")" "CP 7.2 has no stamp of scripts/card-verify.sh"
# Nor is it an import when this line reopened the card and the other still has it closed.
git -C "$SR" checkout -q -b still-closed
echo beside >"$SR/more.txt"
git_commit "$SR" "more" >/dev/null
git -C "$SR" checkout -q as-verified
commit_flip "$SR" "$INDEX" 7.2 'done' todo "reopen 7.2 here" >/dev/null
git -C "$SR" -c user.name=t -c user.email=t@t -c commit.gpgsign=false merge -q --no-ff --no-commit still-closed || fail "15: merge still-closed"
start_refused "$(commit_flip "$SR" "$INDEX" 7.2 todo 'done' "merge still-closed, closed again")" "CP 7.2 has no stamp of scripts/card-verify.sh"
git -C "$SR" checkout -q -b no-reader "$PLAN"
rm "$SR/scripts/closelib.py"
start_refused "$(commit_flip "$SR" "$INDEX" 7.1 todo 'done' "close 7.1 without a reader")" "takes scripts/closelib.py away"

printf '%s\n' 'test-trailing-verify: all tests passed'
