#!/usr/bin/env bash
# scripts/trailing-verify.sh (CP 8.21j): the full verification (`make
# verify-units` and a fresh-cache `make verify-run`) that trails a card close. A card closes on a fast check (card-verify.sh's
# fast spine); this script then runs today's whole verification on the exact
# commit that closed it, in the background, while the next card starts. The
# next close (checkpoint-close.sh), and the milestone PR, merge and tag
# (agent-brain git-app.sh), wait for its pass stamp. Every commit that closes
# a card is still fully verified; only the order changes.
#
# Usage (from anywhere; --root defaults to this checkout):
#   trailing-verify.sh start <rev>         start the trailing run of <rev> in the
#                                          background; prints its log path
#   trailing-verify.sh status <rev>        one line: pass <log> | fail <log> |
#                                          running <log> | crashed <log> |
#                                          uncertain <log> | missing
#   trailing-verify.sh check [--wait] <rev>
#                                          exit 0 only on a pass stamp; --wait
#                                          waits while the run is going
#   trailing-verify.sh gate                check --wait on the previous card's
#                                          close commit (checkpoint-close.sh)
#   trailing-verify.sh drift               one line, OK ... or DRIFT ..., for
#                                          drift-check.sh's trailing-verify edge
#   trailing-verify.sh last-close          "<sha> <cp>": the previous card's
#                                          close commit (see below), or nothing
#   trailing-verify.sh last-pass           the newest commit on HEAD's
#                                          first-parent line with a pass stamp
#   trailing-verify.sh wait-idle           wait while a trailing run is going
#                                          (card-verify.sh, before a card's lines)
#   trailing-verify.sh timing-lock         the timing lock's path (run-alone.sh)
#   trailing-verify.sh run <sha> --log <f> (internal: the run itself)
#
# The run (unchanged verification, CP 7.15a): a clean `git worktree` checkout
# of the exact commit under $TARTARUS_TRAILING_DIR, then, through
# scripts/host-bounded.sh, `make image`, `make verify-units` (CP 9.19a: go test
# ./... and the three lints; until then a commit got its stamp without them)
# and `make verify-run` (dogfood, the whole E2E suite and the image tests on one
# fresh gate cache, the timing part alone) with the
# image built from that checkout and tagged tartarus:trail-<sha12>, so a
# `make image` of the next card can never swap the image under it. The run
# gets none of the caller's TARTARUS_*, GIT_*, make, bash-startup or Go tuning
# variables: it is the commit's own verification, nothing the caller set.
#
# start refuses a commit that closes a card when its tree is not the one that
# scripts/card-verify.sh passed on (CP 9.19a, scripts/closelib.py commit): what
# changed between the close and the commit was never verified as that card.
#
# Quiet mode (CP 8.21k, scripts/host-bounded.sh): <stamps>/host-gate.lock and
# <stamps>/host-work.lock sit beside the timing lock. The run closes any
# descriptor of them it inherited, its own steps register as host work, and
# its timing step (scripts/run-alone.sh) waits for every other registration.
# wait-idle and check --wait refuse inside registered work while a run is
# going: that run's timing step would wait for the waiting work.
#
# The timing lock (flock on <stamps>/timing.lock): the run holds it from start
# to end, and scripts/run-alone.sh takes it around every timing test, so no
# timing test runs beside a trailing run and no trailing run starts beside a
# timing test (it waits). The run's own timing step inherits the lock's open
# descriptor (fd 9), which only a process the run started can have.
#
# Stamps, under ${TARTARUS_STAMP_DIR:-~/.cache/tartarus/verify-stamps}:
#   <sha>           one line "<sha> pass|fail <log>", written once, at the end
#   <sha>.running   "<sha> running <pid> <starttime> <log>" while it runs
#   <sha>.<pid>.<starttime>.live
#                   the run's liveness lock (below): the same line, then the
#                   PID namespace the run started in
# A crash or kill writes no stamp (the .running record of a dead process reads
# as crashed, and `start` may run it again); only a finished run writes pass
# or fail. A fail is a verdict: it is never rerun to look for a pass. Its card
# is reopened (checkpoint-close.sh <cp> --reopen) and the fix is the next work.
#
# Liveness (CP 8.28a): a pid means nothing in another PID namespace, so a
# sandbox that shares the stamp directory would read a live run as crashed.
# The run therefore holds an exclusive flock on its .live file from before the
# file has its name (and before the .running record) until its cleanup is over;
# readers try a shared lock, which never disturbs each other. Held = live,
# wherever the reader is; free = the owner is gone. Only the run's own shell
# has the descriptor (every child is started without it), so a step that
# outlives a killed run cannot keep the lock. A final stamp always wins, and is
# read again after the lock was looked at: the run writes it first. A run
# without a .live file (started before CP 8.28a, or a damaged record) is judged
# by its process, which only the host's PID namespace can do; elsewhere, and
# when a .live file cannot be read, the status is `uncertain`: it counts as
# busy (no start, no sweep, no signal, waiters keep waiting up to their limit).
# docs/gate-keys.md section 4.
#
# The previous card's close commit: the newest commit on HEAD's first-parent
# line that flips a checkpoint row of docs/*/checkpoints/index.md to done,
# skipping a close whose card a later commit reopened (done -> todo). A merge
# commit counts by its diff against its first parent, so a milestone merge is
# a close of its own: its trailing run must pass before the next milestone's
# first close, and before a tag on it (git-app.sh). scripts/closelib.py reads
# the index (tables with the columns ID and Status) for this script and all
# others. When it cannot read it, or when STATE.md or a commit since the last
# tag names a later close than the one it finds, last-close, gate and drift
# refuse: an index in a new form must never read as "nothing new" (CP 9.19a).
#
# Env: TARTARUS_STAMP_DIR, TARTARUS_TRAILING_DIR (checkouts; default
# ~/.cache/tartarus/trailing, disk-backed), TARTARUS_TRAILING_WAIT (seconds
# --wait and wait-idle wait, default 7200), TARTARUS_TRAILING_POLL (default 30),
# TARTARUS_TRAILING_TIMEOUT (each make step's timeout, default 7200).
#
# Exit codes: 0 ok; 1 refusal (no pass stamp, failed, still running, ...);
# 2 usage.
set -euo pipefail

TV_SHA='' TV_WT='' TV_IMG='' TV_LIVE='' TV_VERDICT=none
SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
SCRIPT_PATH=$SCRIPT_DIR/$(basename -- "$0")
STAMPS=${TARTARUS_STAMP_DIR:-$HOME/.cache/tartarus/verify-stamps}
TRAIL_DIR=${TARTARUS_TRAILING_DIR:-$HOME/.cache/tartarus/trailing}
# Absolute: the run reads both after it changes into its checkout.
case $STAMPS in /*) ;; *) STAMPS=$PWD/$STAMPS ;; esac
case $TRAIL_DIR in /*) ;; *) TRAIL_DIR=$PWD/$TRAIL_DIR ;; esac
WAIT_S=${TARTARUS_TRAILING_WAIT:-7200}
POLL_S=${TARTARUS_TRAILING_POLL:-30}
RUN_TIMEOUT=${TARTARUS_TRAILING_TIMEOUT:-7200}

usage() {
	sed -n '/^# Usage/,/^# The run/p' "$SCRIPT_PATH" | sed '$d; s/^# \{0,1\}//' >&2
	exit 2
}
die() {
	printf 'trailing-verify: %s\n' "$*" >&2
	exit 1
}
case $WAIT_S$POLL_S$RUN_TIMEOUT in *[!0-9]*) die "TARTARUS_TRAILING_WAIT, _POLL and _TIMEOUT are whole seconds" ;; esac
[ "$POLL_S" -gt 0 ] || POLL_S=1

cmd=${1:-}
[ -n "$cmd" ] || usage
shift
root=
wait=0
log=
args=()
while [ $# -gt 0 ]; do
	case $1 in
	--root)
		[ $# -ge 2 ] || usage
		root=$2
		shift 2
		;;
	--log)
		[ $# -ge 2 ] || usage
		log=$2
		shift 2
		;;
	--wait)
		wait=1
		shift
		;;
	-*) usage ;;
	*)
		args+=("$1")
		shift
		;;
	esac
done
if [ "$cmd" != wait-idle ] && [ "$cmd" != timing-lock ]; then
	if [ -z "$root" ]; then
		root=$(git -C "$SCRIPT_DIR" rev-parse --show-toplevel 2>/dev/null) || die "not inside a git checkout; pass --root"
	fi
	[ -d "$root" ] || die "--root is not a directory: $root"
	root=$(CDPATH='' cd -- "$root" && pwd)
fi

need_args() {
	[ "${#args[@]}" -eq "$1" ] || usage
}

resolve() {
	git -C "$root" rev-parse -q --verify "$1^{commit}" 2>/dev/null || die "not a commit in $root: $1"
}

# starttime <pid>: field 22 of /proc/<pid>/stat (clock ticks since boot), read
# after the parenthesised command name, so a pid reused later never matches.
starttime() {
	local s
	s=$(cat "/proc/$1/stat" 2>/dev/null) || return 1
	s=${s##*) }
	# shellcheck disable=SC2086 # the fields of the line
	set -- $s
	printf '%s\n' "${20}"
}

alive() {
	local st
	st=$(starttime "$1") || return 1
	[ "$st" = "$2" ]
}

# in_host_pidns: this shell is in the host's first PID namespace (its inode is
# a kernel constant, PROC_PID_INIT_INO), so a pid it cannot see is dead.
in_host_pidns() {
	[ "$(readlink /proc/self/ns/pid 2>/dev/null)" = "pid:[4026531836]" ]
}

# is_num <word...>: every word is a non-empty decimal number.
is_num() {
	local w
	for w in "$@"; do
		case $w in '' | *[!0-9]*) return 1 ;; esac
	done
}

# lock_state <live file>: held | free | gone | unreadable. A shared lock on a
# read-only descriptor: it needs no write access, creates nothing, and two
# readers at once never look like an owner to each other.
lock_state() {
	local rc=0
	(
		exec 5<"$1" || exit 3
		flock -s -n -E 4 5
	) 2>/dev/null || rc=$?
	case $rc in
	0) echo free ;;
	4) echo held ;;
	*) if [ -e "$1" ]; then echo unreadable; else echo gone; fi ;;
	esac
}

# runner_pids [<sha>]: the processes executing a private copy's `run` (of that
# commit): how a run that left no usable record is found. Meaningful only in
# the host's PID namespace.
runner_pids() {
	local f a prev hit
	while IFS= read -r f; do
		prev='' hit=
		while IFS= read -r -d '' a; do
			if [ "$hit" = run ]; then
				case $a in "${1:-$a}") f=${f#/proc/} && printf '%s\n' "${f%/cmdline}" ;; esac
				break
			fi
			case $prev in "$TRAIL_DIR"/trailing-verify.??????) [ "$a" != run ] || hit=run ;; esac
			prev=$a
		done 2>/dev/null <"$f" || true
	done < <(grep -lsaF -- "$TRAIL_DIR/trailing-verify." /proc/[0-9]*/cmdline 2>/dev/null || true)
}

# owner_of <sha>: live | dead | uncertain | none, then the log it names (if
# any). Says nothing about a verdict: status_of reads the stamp around it.
owner_of() {
	local sha=$1 r=$STAMPS/$1.running f s w pid st lg seen=0 unsure=0 rlog=
	[ ! -f "$r" ] || read -r s w pid st rlog <"$r" || true
	for f in "$STAMPS/$sha".*.live; do
		[ -e "$f" ] || continue
		case $(lock_state "$f") in
		held)
			lg=
			read -r _ _ _ _ lg <"$f" 2>/dev/null || true
			printf 'live %s\n' "${lg:-$rlog}"
			return 0
			;;
		unreadable) unsure=1 ;;
		# The record's own .live file, and nobody holds it: proof of death
		# in any PID namespace.
		free) [ "${f##*/}" != "$sha.${pid:-}.${st:-}.live" ] || seen=1 ;;
		esac
	done
	if [ "$unsure" -eq 1 ]; then
		printf 'uncertain %s\n' "$rlog"
	elif [ ! -f "$r" ]; then
		printf 'none\n'
	elif [ "$seen" -eq 1 ]; then
		printf 'dead %s\n' "$rlog"
	elif [ "${s:-}" = "$sha" ] && [ "${w:-}" = running ] && is_num "${pid:-}" "${st:-}"; then
		# A run from before CP 8.28a.
		if alive "$pid" "$st"; then
			printf 'live %s\n' "$rlog"
		elif in_host_pidns; then
			printf 'dead %s\n' "$rlog"
		else
			printf 'uncertain %s\n' "$rlog"
		fi
	elif ! in_host_pidns; then
		printf 'uncertain damaged record %s\n' "$r"
	elif [ -n "$(runner_pids "$sha")" ]; then
		printf 'live damaged record %s\n' "$r"
	else
		printf 'dead damaged record %s\n' "$r"
	fi
}

# verdict_of <sha>: pass <log> | fail <log> once the final stamp exists; a
# stamp that does not parse is no pass.
verdict_of() {
	local f=$STAMPS/$1 s='' verdict='' rest=
	[ -f "$f" ] || return 1
	read -r s verdict rest <"$f" 2>/dev/null || true
	if [ "$s" = "$1" ] && { [ "$verdict" = pass ] || [ "$verdict" = fail ]; }; then
		printf '%s %s\n' "$verdict" "$rest"
	else
		printf 'fail unreadable stamp %s\n' "$f"
	fi
}

# status_of <sha>: pass <log> | fail <log> | running <log> | crashed <log> |
# uncertain <log> | missing
status_of() {
	local o
	verdict_of "$1" && return 0
	o=$(owner_of "$1")
	# The run may have finished while its owner was looked at: it writes the
	# stamp before it lets go of anything, so one more look is enough.
	verdict_of "$1" && return 0
	case $o in
	live*) printf 'running %s\n' "${o#live }" ;;
	dead*) printf 'crashed %s\n' "${o#dead }" ;;
	none) printf 'missing\n' ;;
	*) printf 'uncertain %s\n' "${o#uncertain }" ;;
	esac
}

# uncertain_why <sha> <log>: the one diagnostic for an uncertain owner.
uncertain_why() {
	printf 'cannot tell from here whether the trailing verify-run of %s is still going (log %s): its process is not visible in this PID namespace and it has no readable .live lock, so it counts as busy; nothing is started, swept or signalled. Ask outside the sandbox, where its process is visible: scripts/trailing-verify.sh status %s' "${1:0:12}" "$2" "$1"
}

# check_sha <sha> <what>: exit status 0 only on pass; waits while running when
# --wait was given, for at most TARTARUS_TRAILING_WAIT seconds.
check_sha() {
	local sha=$1 what=$2 st waited=0 announced=0
	while :; do
		st=$(status_of "$sha")
		case $st in
		pass*)
			printf 'trailing-verify: %s: pass (%s)\n' "$what" "${st#pass }"
			return 0
			;;
		fail*)
			printf 'trailing-verify: %s: the trailing make verify-run FAILED (log %s); a failed run reopens its card: scripts/checkpoint-close.sh <cp> --reopen --reason "...", and the fix is the next work\n' "$what" "${st#fail }" >&2
			return 1
			;;
		missing)
			printf 'trailing-verify: %s: no trailing verify-run stamp; start it: scripts/trailing-verify.sh start %s\n' "$what" "$sha" >&2
			return 1
			;;
		crashed*)
			printf 'trailing-verify: %s: the trailing run stopped before it finished (no stamp; log %s); start it again: scripts/trailing-verify.sh start %s\n' "$what" "${st#crashed }" "$sha" >&2
			return 1
			;;
		running* | uncertain*)
			if [ "$wait" -eq 1 ] && [ "$waited" -lt "$WAIT_S" ]; then
				refuse_inside_work "$sha"
				if [ "$announced" -eq 0 ]; then
					printf 'trailing-verify: %s: waiting for its trailing verify-run (log %s; at most %ss)\n' "$what" "${st#* }" "$WAIT_S" >&2
					announced=1
				fi
				sleep "$POLL_S"
				waited=$((waited + POLL_S))
				continue
			fi
			case $st in
			running*) printf 'trailing-verify: %s: its trailing verify-run is still running (log %s)\n' "$what" "${st#running }" >&2 ;;
			*) printf 'trailing-verify: %s: %s\n' "$what" "$(uncertain_why "$sha" "${st#uncertain }")" >&2 ;;
			esac
			return 1
			;;
		*) die "unexpected status of $sha: $st" ;;
		esac
	done
}

# busy_run: "<live|cleanup|uncertain> <sha>" of a trailing run that still owns
# something, or nothing: live = no verdict yet; cleanup = the verdict is out
# and the run is still removing its checkout, script copy and image.
busy_run() {
	local f l sha seen=" " unsure=
	[ -d "$STAMPS" ] || return 0
	for f in "$STAMPS"/*.live "$STAMPS"/*.running; do
		[ -e "$f" ] || continue
		sha=${f##*/}
		sha=${sha%%.*}
		case $seen in *" $sha "*) continue ;; esac
		seen="$seen$sha "
		case $(status_of "$sha") in
		running*)
			printf 'live %s\n' "$sha"
			return 0
			;;
		uncertain*) unsure=${unsure:-$sha} ;;
		pass* | fail*)
			# Only a .live lock says so: a record alone may be a leftover.
			for l in "$STAMPS/$sha".*.live; do
				[ -e "$l" ] || continue
				case $(lock_state "$l") in
				held)
					printf 'cleanup %s\n' "$sha"
					return 0
					;;
				unreadable) unsure=${unsure:-$sha} ;;
				esac
			done
			;;
		esac
	done
	[ -z "$unsure" ] || printf 'uncertain %s\n' "$unsure"
}

# closelib <command...>: the shared reader of the plan and of the card stamps.
closelib() {
	command -v python3 >/dev/null 2>&1 || die "python3 is required"
	TARTARUS_STAMP_DIR=$STAMPS python3 -I "$SCRIPT_DIR/closelib.py" "$@" --root "$root"
}

last_pass() {
	command -v python3 >/dev/null 2>&1 || die "python3 is required"
	python3 -I - "$root" "$STAMPS" <<'PY'
import os, subprocess, sys

root, stamps = sys.argv[1], sys.argv[2]
for sha in subprocess.run(["git", "-C", root, "log", "--first-parent", "-n", "5000", "--format=%H", "HEAD"],
                          check=True, capture_output=True, text=True).stdout.split():
    try:
        with open(os.path.join(stamps, sha), encoding="utf-8") as fh:
            f = fh.read().split()
    except OSError:
        continue
    if len(f) >= 2 and f[0] == sha and f[1] == "pass":
        print(sha)
        break
PY
}

trail_gate() {
	local lc sha cp
	lc=$(closelib last-close) || die "the previous card's close cannot be told, so its pass cannot be asked for"
	if [ -z "$lc" ]; then
		printf 'trailing-verify: no earlier card close on this line of history; nothing to wait for\n'
		return 0
	fi
	sha=${lc%% *}
	cp=${lc#* }
	check_sha "$sha" "the previous card's close commit ${sha:0:12} (CP $cp)"
}

trail_drift() {
	local lc sha cp st
	if ! lc=$(closelib last-close 2>&1); then
		printf 'DRIFT the previous card'"'"'s close cannot be told: %s\n' "$(printf '%s' "$lc" | tr '\n' ' ')"
		return 0
	fi
	if [ -z "$lc" ]; then
		printf 'OK no card close on this line of history\n'
		return 0
	fi
	sha=${lc%% *}
	cp=${lc#* }
	st=$(status_of "$sha")
	case $st in
	pass*) printf 'OK CP %s close commit %s has a pass stamp\n' "$cp" "${sha:0:12}" ;;
	running*) printf 'OK CP %s close commit %s: trailing verify-run running (log %s)\n' "$cp" "${sha:0:12}" "${st#running }" ;;
	fail*) printf 'DRIFT CP %s close commit %s: trailing verify-run FAILED (log %s); reopen the card: scripts/checkpoint-close.sh %s --reopen --reason "..."\n' "$cp" "${sha:0:12}" "${st#fail }" "$cp" ;;
	uncertain*) printf 'DRIFT CP %s close commit %s: %s\n' "$cp" "${sha:0:12}" "$(uncertain_why "$sha" "${st#uncertain }")" ;;
	crashed*) printf 'DRIFT CP %s close commit %s: trailing verify-run stopped before it finished (log %s); start it again: scripts/trailing-verify.sh start %s\n' "$cp" "${sha:0:12}" "${st#crashed }" "$sha" ;;
	*) printf 'DRIFT CP %s close commit %s has no trailing verify-run stamp; start it: scripts/trailing-verify.sh start %s\n' "$cp" "${sha:0:12}" "$sha" ;;
	esac
}

# refuse_inside_work: waiting for a trailing run from inside registered host
# work (scripts/host-bounded.sh, CP 8.21k quiet mode) is a cycle: the run's
# own timing step waits for that work to finish, so both would wait until a
# timeout and the run would fail. Refused at once instead.
refuse_inside_work() {
	[ -z "${TARTARUS_HOST_WORK_FD:-}" ] ||
		die "refusing to wait for the trailing verify-run of ${1:0:12} from inside registered host work (TARTARUS_HOST_WORK_FD is set): its timing step waits for this work to finish (quiet mode); run this outside scripts/host-bounded.sh and make"
}

trail_wait_idle() {
	local busy other st waited=0 announced=0
	while busy=$(busy_run) && [ -n "$busy" ]; do
		other=${busy#* }
		refuse_inside_work "$other"
		if [ "$waited" -ge "$WAIT_S" ]; then
			case $busy in uncertain*) st=$(status_of "$other") && die "after ${WAIT_S}s: $(uncertain_why "$other" "${st#* }")" ;; esac
			die "the trailing verify-run of ${other:0:12} is still running after ${WAIT_S}s; a timing job never runs beside it"
		fi
		if [ "$announced" -eq 0 ]; then
			printf 'trailing-verify: waiting for the trailing verify-run of %s (a timing job never runs beside it)\n' "${other:0:12}" >&2
			announced=1
		fi
		sleep "$POLL_S"
		waited=$((waited + POLL_S))
	done
	return 0
}

trail_start() {
	local sha st busy other copy i child stray
	sha=$(resolve "$1")
	# A run whose verdict is out is seconds from done: give its cleanup a
	# minute. The check that counts is the one under the start lock.
	for ((i = 0; i < 60 && i < WAIT_S; i++)); do
		! verdict_of "$sha" >/dev/null || break
		case $(busy_run) in cleanup*) sleep 1 ;; *) break ;; esac
	done
	# One start at a time: the checks below and the launch are one step. The
	# launched run inherits the lock and drops it once its own .live lock and
	# .running record exist, so no other start can look in between, even if
	# this one gives up on a slow launch.
	mkdir -p "$STAMPS/logs" "$TRAIL_DIR"
	exec 7>>"$STAMPS/start.lock"
	flock -w 120 7 || die "another trailing-verify.sh start still holds $STAMPS/start.lock after 120s"
	st=$(status_of "$sha")
	case $st in
	pass*)
		printf 'trailing-verify: %s already has a pass stamp (%s)\n' "$sha" "${st#pass }"
		return 0
		;;
	fail*) die "$sha already failed (log ${st#fail }): a failed trailing run reopens its card; it is never rerun to look for a pass" ;;
	running*)
		printf 'trailing-verify: %s is already running (log %s)\n' "$sha" "${st#running }"
		return 0
		;;
	uncertain*) die "$(uncertain_why "$sha" "${st#uncertain }")" ;;
	esac
	closelib commit "$sha" || die "refusing to start: ${sha:0:12} closes a card and is not what scripts/card-verify.sh passed on; before it is pushed, amend it to the verified tree; else reopen the card (scripts/checkpoint-close.sh <cp> --reopen --reason ...), commit, verify and close it again"
	busy=$(busy_run)
	other=${busy#* }
	case $busy in
	live*) die "one trailing run at a time: $other is still running" ;;
	cleanup*) die "one trailing run at a time: $other has its verdict and is still cleaning up; start again when it is done" ;;
	uncertain*) st=$(status_of "$other") && die "one trailing run at a time: $(uncertain_why "$other" "${st#* }")" ;;
	esac
	# A run from before CP 8.28a has no .live lock to show while it cleans up.
	if in_host_pidns; then
		# (Asked again for a second: a run that has just let go is exiting.)
		for ((i = 0; i < 10; i++)); do
			stray=$(runner_pids | tr '\n' ' ')
			[ -n "$stray" ] || break
			sleep 0.1
		done
		[ -z "$stray" ] || die "one trailing run at a time: a run without a record is still going (pid ${stray% })"
	fi
	sweep_leftovers
	log=$STAMPS/logs/$sha-$(date +%Y%m%dT%H%M%S).log
	rm -f "$STAMPS/$sha.running" "$STAMPS/$sha".*.live
	# The run executes a private copy: a shell reads its script as it goes, so
	# an edit to this file during the run must not change the running one.
	copy=$(mktemp "$TRAIL_DIR/trailing-verify.XXXXXX")
	cp -- "$SCRIPT_PATH" "$copy"
	# The caller's cache, image, scope, E2E, make and Go settings stay with the
	# caller: the run is today's verify-run with the commit's own defaults.
	scrub=()
	while IFS= read -r v; do
		case $v in
		TARTARUS_STAMP_DIR | TARTARUS_TRAILING_DIR | TARTARUS_TRAILING_WAIT | TARTARUS_TRAILING_POLL | TARTARUS_TRAILING_TIMEOUT) ;;
		TARTARUS_* | GIT_* | MAKEFLAGS | MFLAGS | GNUMAKEFLAGS | MAKEFILES | MAKELEVEL | MAKE_TERMOUT | MAKE_TERMERR | \
			BASH_ENV | ENV | CDPATH | GOFLAGS | GOMAXPROCS | GODEBUG | GOGC | GOMEMLIMIT | IMAGE | E2E_PARALLEL | \
			VERIFY_RUN_KEEP | CI | DOCKERFILE_PATH | IMAGE_DIGEST_PATH | FOREIGN_DEPS_WRITE | NEARASM_REGEN | NEARASM_OUT | \
			LD_PRELOAD | LD_LIBRARY_PATH | LD_AUDIT | SHELLOPTS | BASHOPTS | GLOBIGNORE | PS4 | BASH_XTRACEFD | \
			DOCKER_DEFAULT_PLATFORM)
			scrub+=(-u "$v")
			;;
		esac
	done < <(compgen -e)
	# Exported shell functions travel as BASH_FUNC_<name>%% and would replace
	# make, timeout or any command inside the run.
	while IFS= read -r v; do
		scrub+=(-u "BASH_FUNC_${v}%%")
	done < <(declare -Fx | sed -n 's/^declare -[a-z]* //p')
	# shellcheck disable=SC2094 # the run gets the name of its log, and writes it
	env "${scrub[@]}" setsid nohup bash "$copy" run "$sha" --root "$root" --log "$log" >"$log" 2>&1 </dev/null &
	child=$!
	for i in $(seq 1 100); do
		[ -f "$STAMPS/$sha.running" ] || [ -f "$STAMPS/$sha" ] && break
		kill -0 "$child" 2>/dev/null || break
		sleep 0.1
	done
	exec 7>&-
	[ -f "$STAMPS/$sha.running" ] || [ -f "$STAMPS/$sha" ] || die "the trailing run of $sha did not start within 10s (log $log)"
	printf 'trailing-verify: started the trailing make verify-run of %s (log %s)\n' "$sha" "$log"
}

# sweep_leftovers: what a run killed by SIGKILL (which skips its EXIT trap)
# left behind: its checkout, its private script copy and its image tag. Only
# called by start, under the start lock, once no trailing run is live or
# uncertain. Outside the host's PID namespace only what a free .live lock
# proves dead is touched, and a process is signalled only from the PID
# namespace its run was started in (elsewhere the number is someone else's).
HEX12='[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]'
sweep_leftovers() {
	local d n=0 tag f base rsha rpid rst ns here host=0 lock=$STAMPS/timing.lock fdp pid sid st
	local kills=" " runs=" " shas=" "
	here=$(readlink /proc/self/ns/pid 2>/dev/null) || here=
	! in_host_pidns || host=1
	# Processes of a dead run: it ran under setsid, so its pid is the session
	# id of every step it started. One that still holds the timing lock (an
	# orphaned step after a SIGKILL) would keep every timing test and the next
	# run waiting; it is killed. Both tests must hold: a pid reused since is
	# never in that session holding that lock.
	for f in "$STAMPS"/*.live "$STAMPS"/*.running; do
		[ -e "$f" ] || continue
		rsha='' rpid='' rst='' ns=''
		{ read -r rsha _ rpid rst _ && read -r ns; } <"$f" 2>/dev/null || true
		# A damaged line names nobody.
		base=${f##*/}
		{ [ "$rsha" = "${base%%.*}" ] && is_num "$rpid" "$rst"; } || continue
		case $f in
		*.live) [ "$(lock_state "$f")" = free ] || continue ;;
		*) case $(status_of "$rsha") in crashed*) ;; *) continue ;; esac ;;
		esac
		runs="$runs${rsha:0:12}.$rpid " shas="$shas${rsha:0:12} "
		case $f in
		*.live) [ -n "$ns" ] && [ "$ns" = "$here" ] || continue ;;
		*) [ "$host" -eq 1 ] || continue ;;
		esac
		# The pid belongs to another process by now: so does its session.
		if st=$(starttime "$rpid") && [ "$st" != "$rst" ]; then continue; fi
		kills="$kills$rpid:$rst "
	done
	if [ "$kills" != " " ] && [ -e "$lock" ]; then
		for fdp in /proc/[0-9]*/fd/*; do
			[ "$fdp" -ef "$lock" ] 2>/dev/null || continue
			pid=${fdp#/proc/}
			pid=${pid%%/*}
			sid=$(sed -n 's/^.*) [A-Za-z] [0-9-]* [0-9-]* \([0-9-]*\) .*$/\1/p' "/proc/$pid/stat" 2>/dev/null) || continue
			case $kills in *" $sid:"*) ;; *) continue ;; esac
			# Nothing in the run's session is older than the run.
			rst=${kills#*" $sid:"} && rst=${rst%% *}
			st=$(starttime "$pid") && [ "$st" -ge "$rst" ] || continue
			kill -KILL "$pid" 2>/dev/null && n=$((n + 1))
		done
	fi
	for d in "$TRAIL_DIR"/*; do
		[ -e "$d" ] || continue
		case ${d##*/} in
		trailing-verify.*)
			[ "$host" -eq 1 ] || continue
			rm -f -- "$d"
			;;
		$HEX12.[0-9]*)
			case "$host$runs" in 1* | *" ${d##*/} "*) ;; *) continue ;; esac
			timeout -k 30 300 git -C "$root" worktree remove --force "$d" >/dev/null 2>&1 ||
				timeout -k 30 300 rm -rf -- "$d"
			;;
		*) continue ;;
		esac
		n=$((n + 1))
	done
	timeout -k 10 60 git -C "$root" worktree prune >/dev/null 2>&1 || true
	if command -v docker >/dev/null 2>&1; then
		while IFS= read -r tag; do
			# shellcheck disable=SC2254
			case $tag in trail-$HEX12) ;; *) continue ;; esac
			case "$host$shas" in 1* | *" ${tag#trail-} "*) ;; *) continue ;; esac
			timeout -k 30 300 docker image rm "tartarus:$tag" >/dev/null 2>&1 || true
			n=$((n + 1))
		done < <(timeout -k 10 60 docker image ls tartarus --format '{{.Tag}}' 2>/dev/null || true)
	fi
	# Free .live files go last; one whose record is still there stays with it:
	# it is what proves that run dead to a sandbox.
	for f in "$STAMPS"/*.live "$STAMPS"/.live.??????; do
		[ -e "$f" ] && [ "$(lock_state "$f")" = free ] || continue
		rsha=${f##*/}
		rsha=${rsha%%.*}
		if [ -n "$rsha" ] && [ -f "$STAMPS/$rsha.running" ] && [ ! -f "$STAMPS/$rsha" ]; then continue; fi
		rm -f -- "$f"
	done
	[ "$n" -eq 0 ] || printf 'trailing-verify: removed %s leftover(s) of an earlier killed run\n' "$n"
}

# step <cmd...>: run one step of the run as a waited-for child (see on_signal).
TV_CHILD=
step() {
	local rc=0
	"$@" &
	TV_CHILD=$!
	wait "$TV_CHILD" || rc=$?
	TV_CHILD=
	return "$rc"
}

# trail_run <sha>: takes the run's liveness lock on a file nobody knows yet,
# gives the file its name, and does the rest with that descriptor closed
# (`6>&-`): bash keeps its own copy for the length of the call and marks it
# close-on-exec, so this shell holds the lock until it exits and no program it
# starts ever has it.
trail_run() {
	local sha=$1 me=$$ st0 tmp
	[ -n "$log" ] || die "run needs --log"
	# Only the private copy `start` makes may run (it deletes itself at the end).
	case $SCRIPT_PATH in "$TRAIL_DIR"/trailing-verify.*) ;; *) die "run is internal: use start <rev>" ;; esac
	st0=$(starttime "$me") || die "cannot read /proc/$me/stat"
	mkdir -p "$STAMPS"
	tmp=$(mktemp "$STAMPS/.live.XXXXXX") || die "no .live file in $STAMPS"
	exec 6>>"$tmp"
	flock -x -n 6 || die "cannot lock $tmp"
	printf '%s running %s %s %s\n%s\n' "$sha" "$me" "$st0" "$log" "$(readlink /proc/self/ns/pid 2>/dev/null || true)" >&6
	TV_LIVE=$STAMPS/$sha.$me.$st0.live
	mv -f "$tmp" "$TV_LIVE"
	trail_run_locked "$sha" "$me" "$st0" 6>&-
}

trail_run_locked() {
	# The EXIT trap (finish) runs after this function returns, so everything it
	# reads is global (TV_*), never local.
	local me=$2 st0=$3 short t0 t1 t2 t3 rep units=
	TV_SHA=$1
	TV_VERDICT=none
	local sha=$TV_SHA
	short=${sha:0:12}
	TV_WT=$TRAIL_DIR/$short.$me
	TV_IMG=tartarus:trail-$short
	local wt=$TV_WT img=$TV_IMG image_s
	printf '%s running %s %s %s\n' "$sha" "$me" "$st0" "$log" >"$STAMPS/$sha.running.tmp"
	mv -f "$STAMPS/$sha.running.tmp" "$STAMPS/$sha.running"

	finish() {
		local rc=$? bin rep
		trap - EXIT INT TERM HUP
		set +eu
		cd / || true
		# The verdict first: it is final, and a slow or stuck cleanup must never
		# hold it back. Every cleanup step below is bounded.
		if [ "$TV_VERDICT" = pass ] || [ "$TV_VERDICT" = fail ]; then
			printf '%s %s %s\n' "$TV_SHA" "$TV_VERDICT" "$log" >"$STAMPS/$TV_SHA.tmp" &&
				mv -f "$STAMPS/$TV_SHA.tmp" "$STAMPS/$TV_SHA" &&
				rm -f "$STAMPS/$TV_SHA.running" &&
				printf 'trailing-verify: %s %s (stamp %s)\n' "$TV_SHA" "$TV_VERDICT" "$STAMPS/$TV_SHA"
		else
			# Killed or crashed: no stamp; the .running record of a dead
			# process reads as crashed.
			printf 'trailing-verify: %s stopped before it finished (exit %s): no stamp written\n' "$TV_SHA" "$rc"
		fi
		if [ -n "$TV_WT" ] && [ -d "$TV_WT" ]; then
			# Orphans of a killed step (owner gone) go first, with the checkout's binary.
			bin=$TV_WT/bin/tartarus
			[ -x "$bin" ] || bin=$root/bin/tartarus
			if [ -x "$bin" ]; then
				# Through a file, not $(...): a stray child holding the pipe
				# open would make the substitution wait past the timeout.
				timeout -k 30 300 "$bin" cleanup --json >"$STAMPS/$TV_SHA.cleanup" 2>&1
				printf 'trailing-verify: cleanup: %s\n' "$(tr -d '\n' <"$STAMPS/$TV_SHA.cleanup" | cut -c1-300)"
				rm -f -- "$STAMPS/$TV_SHA.cleanup"
			fi
			timeout -k 30 300 git -C "$root" worktree remove --force "$TV_WT" >/dev/null 2>&1 ||
				timeout -k 30 300 rm -rf -- "$TV_WT"
			timeout -k 10 60 git -C "$root" worktree prune >/dev/null 2>&1
		fi
		[ -z "$TV_IMG" ] || timeout -k 30 300 docker image rm "$TV_IMG" >/dev/null 2>&1
		rm -f -- "$SCRIPT_PATH"
		# Last: the lock itself goes with this process. Without a verdict the
		# file stays beside the record, unlocked: a crash, proven anywhere.
		[ ! -f "$STAMPS/$TV_SHA" ] || rm -f -- "$TV_LIVE"
	}
	# A signal stops the step that is running before the run exits: GNU
	# timeout (every step runs under it) forwards the TERM to the step's
	# process group and KILLs that group --kill-after=60 seconds later, so the
	# wait below is bounded. Bash runs this handler at once because every step
	# waits with `wait`, never in the foreground.
	on_signal() {
		trap '' INT TERM HUP
		if [ -n "${TV_CHILD:-}" ]; then
			kill -TERM "$TV_CHILD" 2>/dev/null
			wait "$TV_CHILD" 2>/dev/null
		fi
		exit 130
	}
	trap 'finish 6>&-' EXIT
	trap on_signal INT TERM HUP

	# The record and the .live lock are out: let the next start look.
	exec 7>&-

	# The timing lock (fd 9, inherited by every step), held to the end. A
	# descriptor of the lock inherited from whoever ran `start` is closed
	# first: it would hold the lock on the caller's behalf, and the caller's
	# own timing test must finish before this run starts.
	local fdp fdn
	for fdp in /proc/"$$"/fd/*; do
		fdn=${fdp##*/}
		case $fdn in '' | *[!0-9]*) continue ;; esac
		# CP 8.21k: likewise a registration (host-work.lock) or the quiet
		# gate inherited from the caller: the run's own timing step would
		# wait for it, and the caller's registration is not this run's work.
		if [ "$fdn" -gt 2 ] && { [ "$fdp" -ef "$STAMPS/timing.lock" ] ||
			[ "$fdp" -ef "$STAMPS/host-work.lock" ] || [ "$fdp" -ef "$STAMPS/host-gate.lock" ]; }; then
			eval "exec $fdn>&-"
		fi
	done
	exec 9>>"$STAMPS/timing.lock"
	if ! flock -n 9; then
		echo "trailing-verify: waiting for the timing lock (a timing test is running; at most ${WAIT_S}s)"
		flock -w "$WAIT_S" 9 || {
			echo "trailing-verify: the timing lock was still held after ${WAIT_S}s (no stamp)"
			exit 1
		}
	fi

	printf 'trailing-verify: %s: clean checkout %s (started %s)\n' "$sha" "$wt" "$(date -Is)"
	# No checkout is no verdict on the commit: no stamp, so it may start again.
	git -C "$root" worktree add --detach "$wt" "$sha" || {
		echo "trailing-verify: git worktree add FAILED (no stamp)"
		exit 1
	}
	cd "$wt"
	t0=$(date +%s)
	if ! step timeout --kill-after=60 "$RUN_TIMEOUT" scripts/host-bounded.sh make image IMAGE="$img"; then
		echo "trailing-verify: make image IMAGE=$img FAILED"
		TV_VERDICT=fail
		exit 1
	fi
	t1=$(date +%s)
	image_s=$((t1 - t0))
	# Commits from before CP 9.19a have neither the file nor the target.
	if [ -e scripts/closelib.py ]; then
		if ! step timeout --kill-after=60 "$RUN_TIMEOUT" scripts/host-bounded.sh make verify-units IMAGE="$img"; then
			echo "trailing-verify: make verify-units IMAGE=$img FAILED"
			TV_VERDICT=fail
			exit 1
		fi
		units=" make verify-units $(($(date +%s) - t1))s,"
		t1=$(date +%s)
	fi
	if ! step timeout --kill-after=60 "$RUN_TIMEOUT" scripts/host-bounded.sh make verify-run IMAGE="$img"; then
		echo "trailing-verify: make verify-run IMAGE=$img FAILED"
		TV_VERDICT=fail
		exit 1
	fi
	t2=$(date +%s)
	# exec: no shell of this run's own waits inside the substitution, where it
	# would keep the .live lock if this process were killed.
	rep=$(exec ./bin/tartarus cleanup --json 2>/dev/null) || true
	if ! printf '%s' "$rep" | jq -e '.status == "pass"' >/dev/null 2>&1; then
		echo "trailing-verify: cleanup after the run FAILED: $rep"
		TV_VERDICT=fail
		exit 1
	fi
	# CP 7.15a, 9.13c: the tests work on copies, so the checkout is still clean.
	dirty=$(git -C "$wt" status --porcelain) || dirty="git status failed"
	if [ -n "$dirty" ]; then
		printf 'trailing-verify: the run changed its own checkout; a test must work on a copy:\n%s\n' "$dirty"
		TV_VERDICT=fail
		exit 1
	fi
	t3=$(date +%s)
	printf 'trailing-verify: %s timing: make image %ss,%s make verify-run %ss, total %ss\n' "$sha" "$image_s" "$units" "$((t2 - t1))" "$((t3 - t0))"
	TV_VERDICT=pass
}

case $cmd in
start)
	need_args 1
	trail_start "${args[0]}"
	;;
status)
	need_args 1
	status_of "$(resolve "${args[0]}")"
	;;
check)
	need_args 1
	sha=$(resolve "${args[0]}")
	check_sha "$sha" "${sha:0:12}"
	;;
gate)
	need_args 0
	wait=1
	trail_gate
	;;
drift)
	need_args 0
	trail_drift
	;;
last-close)
	need_args 0
	closelib last-close
	;;
last-pass)
	need_args 0
	last_pass
	;;
wait-idle)
	need_args 0
	trail_wait_idle
	;;
timing-lock)
	need_args 0
	printf '%s\n' "$STAMPS/timing.lock"
	;;
run)
	need_args 1
	trail_run "${args[0]}"
	;;
*) usage ;;
esac
