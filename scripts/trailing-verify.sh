#!/usr/bin/env bash
# scripts/trailing-verify.sh (CP 8.21j): the full fresh-cache `make verify-run`
# that trails a card close. A card closes on a fast check (card-verify.sh's
# fast spine); this script then runs today's whole verification on the exact
# commit that closed it, in the background, while the next card starts. The
# next close (checkpoint-close.sh), and the milestone PR, merge and tag
# (agent-brain git-app.sh), wait for its pass stamp. Every commit is still
# fully verified; only the order changes.
#
# Usage (from anywhere; --root defaults to this checkout):
#   trailing-verify.sh start <rev>         start the trailing run of <rev> in the
#                                          background; prints its log path
#   trailing-verify.sh status <rev>        one line: pass <log> | fail <log> |
#                                          running <log> | crashed <log> | missing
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
# scripts/host-bounded.sh, `make image` and `make verify-run` (dogfood and the
# whole E2E suite on one fresh gate cache, its timing part alone) with the
# image built from that checkout and tagged tartarus:trail-<sha12>, so a
# `make image` of the next card can never swap the image under it. The run
# gets none of the caller's TARTARUS_*, GIT_*, make, bash-startup or Go tuning
# variables: it is the commit's own `make verify-run`, nothing the caller set.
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
# A crash or kill writes no stamp (the .running record of a dead process reads
# as crashed, and `start` may run it again); only a finished run writes pass
# or fail. A fail is a verdict: it is never rerun to look for a pass. Its card
# is reopened (checkpoint-close.sh <cp> --reopen) and the fix is the next work.
#
# The previous card's close commit: the newest commit on HEAD's first-parent
# line that flips a checkpoint row of docs/*/checkpoints/index.md to done,
# skipping a close whose card a later commit reopened (done -> todo). A merge
# commit counts by its diff against its first parent, so a milestone merge is
# a close of its own: its trailing run must pass before the next milestone's
# first close, and before a tag on it (git-app.sh).
#
# Env: TARTARUS_STAMP_DIR, TARTARUS_TRAILING_DIR (checkouts; default
# ~/.cache/tartarus/trailing, disk-backed), TARTARUS_TRAILING_WAIT (seconds
# --wait and wait-idle wait, default 7200), TARTARUS_TRAILING_POLL (default 30),
# TARTARUS_TRAILING_TIMEOUT (each make step's timeout, default 7200).
#
# Exit codes: 0 ok; 1 refusal (no pass stamp, failed, still running, ...);
# 2 usage.
set -euo pipefail

TV_SHA= TV_WT= TV_IMG= TV_VERDICT=none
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
	set -- $s
	printf '%s\n' "${20}"
}

alive() {
	local st
	st=$(starttime "$1") || return 1
	[ "$st" = "$2" ]
}

# status_of <sha>: pass <log> | fail <log> | running <log> | crashed <log> | missing
status_of() {
	local sha=$1 f r s verdict rest pid st
	f=$STAMPS/$sha
	r=$STAMPS/$sha.running
	if [ -f "$f" ]; then
		read -r s verdict rest <"$f" || true
		if [ "$s" = "$sha" ] && { [ "$verdict" = pass ] || [ "$verdict" = fail ]; }; then
			printf '%s %s\n' "$verdict" "$rest"
		else
			# A stamp that does not parse is no pass.
			printf 'fail unreadable stamp %s\n' "$f"
		fi
		return 0
	fi
	if [ -f "$r" ]; then
		read -r s _ pid st rest <"$r" || true
		if [ "$s" = "$sha" ] && [ -n "${pid:-}" ] && alive "$pid" "${st:-}"; then
			printf 'running %s\n' "$rest"
		else
			printf 'crashed %s\n' "$rest"
		fi
		return 0
	fi
	printf 'missing\n'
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
		running*)
			if [ "$wait" -eq 1 ] && [ "$waited" -lt "$WAIT_S" ]; then
				refuse_inside_work "$sha"
				if [ "$announced" -eq 0 ]; then
					printf 'trailing-verify: %s: waiting for its trailing verify-run (log %s; at most %ss)\n' "$what" "${st#running }" "$WAIT_S" >&2
					announced=1
				fi
				sleep "$POLL_S"
				waited=$((waited + POLL_S))
				continue
			fi
			printf 'trailing-verify: %s: its trailing verify-run is still running (log %s)\n' "$what" "${st#running }" >&2
			return 1
			;;
		esac
	done
}

# running_other: the sha of a live trailing run, if any.
running_other() {
	local r sha
	[ -d "$STAMPS" ] || return 0
	for r in "$STAMPS"/*.running; do
		[ -e "$r" ] || continue
		sha=$(basename -- "$r" .running)
		case $(status_of "$sha") in running*)
			printf '%s\n' "$sha"
			return 0
			;;
		esac
	done
}

# git_history <mode>: last-close | last-pass, from git history (python3 -I).
git_history() {
	command -v python3 >/dev/null 2>&1 || die "python3 is required"
	python3 -I - "$1" "$root" "$STAMPS" <<'PY'
import os, re, subprocess, sys

mode, root, stamps = sys.argv[1], sys.argv[2], sys.argv[3]

def git(*a):
    return subprocess.run(["git", "-C", root, *a], check=True, capture_output=True, text=True).stdout

if mode == "last-pass":
    for sha in git("log", "--first-parent", "-n", "5000", "--format=%H", "HEAD").split():
        try:
            with open(os.path.join(stamps, sha), encoding="utf-8") as fh:
                f = fh.read().split()
        except OSError:
            continue
        if len(f) >= 2 and f[0] == sha and f[1] == "pass":
            print(sha)
            break
    sys.exit(0)

# last-close: rows "| <id> | ... | <status> |" of any docs/*/checkpoints/index.md.
ROW = re.compile(r"^([+-])\|\s*([0-9]+\.[0-9]+[a-z]?)\s*\|.*\|\s*([a-z]+)\s*\|\s*$")
out = git("log", "--first-parent", "--diff-merges=first-parent", "-p", "-U0", "--no-color", "--no-ext-diff",
          "--format=%x00%H", "HEAD", "--", ":(glob)docs/*/checkpoints/index.md")
reopened = set()
for chunk in out.split("\x00")[1:]:
    lines = chunk.split("\n")
    sha = lines[0].strip()
    path = None
    old, new = {}, {}
    for ln in lines[1:]:
        if ln.startswith("diff --git "):
            path = ln.split(" b/", 1)[-1]
            continue
        m = ROW.match(ln)
        if not m or path is None:
            continue
        key = (path, m.group(2))
        (old if m.group(1) == "-" else new)[key] = m.group(3)
    closes = [k for k, st in new.items() if st == "done" and k in old and old[k] != "done"]
    reopens = [k for k, st in old.items() if st == "done" and k in new and new[k] != "done"]
    live = [k for k in closes if k not in reopened]
    if live:
        print(sha, live[0][1])
        break
    reopened.update(reopens)
PY
}

trail_gate() {
	local lc sha cp
	lc=$(git_history last-close)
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
	lc=$(git_history last-close)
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
	local other waited=0 announced=0
	while other=$(running_other) && [ -n "$other" ]; do
		refuse_inside_work "$other"
		if [ "$waited" -ge "$WAIT_S" ]; then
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
	local sha st other copy i
	sha=$(resolve "$1")
	# One start at a time: the checks below and the launch are one step (the
	# lock is released once the run's .running record exists).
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
	esac
	other=$(running_other)
	[ -z "$other" ] || die "one trailing run at a time: $other is still running"
	sweep_leftovers
	log=$STAMPS/logs/$sha-$(date +%Y%m%dT%H%M%S).log
	rm -f "$STAMPS/$sha.running"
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
	env "${scrub[@]}" setsid nohup bash "$copy" run "$sha" --root "$root" --log "$log" >"$log" 2>&1 </dev/null 7>&- &
	for i in $(seq 1 100); do
		[ -f "$STAMPS/$sha.running" ] || [ -f "$STAMPS/$sha" ] && break
		sleep 0.1
	done
	exec 7>&-
	[ -f "$STAMPS/$sha.running" ] || [ -f "$STAMPS/$sha" ] || die "the trailing run of $sha did not start (log $log)"
	printf 'trailing-verify: started the trailing make verify-run of %s (log %s)\n' "$sha" "$log"
}

# sweep_leftovers: what a run killed by SIGKILL (which skips its EXIT trap)
# left behind: its checkout, its private script copy and its image tag. Only
# called by start once no trailing run is live.
HEX12='[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]'
sweep_leftovers() {
	local d n=0 tag r rsha rpid lock=$STAMPS/timing.lock fdp pid sid dead=" "
	# Processes of a dead run: it ran under setsid, so its pid is the session
	# id of every step it started. One that still holds the timing lock (an
	# orphaned step after a SIGKILL) would keep every timing test and the next
	# run waiting; it is killed. Both tests must hold: a pid reused since is
	# never in that session holding that lock.
	for r in "$STAMPS"/*.running; do
		[ -e "$r" ] || continue
		read -r rsha _ rpid _ _ <"$r" || continue
		case $(status_of "$rsha") in crashed*) dead="$dead$rpid " ;; esac
	done
	if [ "$dead" != " " ] && [ -e "$lock" ]; then
		for fdp in /proc/[0-9]*/fd/*; do
			[ "$fdp" -ef "$lock" ] 2>/dev/null || continue
			pid=${fdp#/proc/}
			pid=${pid%%/*}
			sid=$(sed -n 's/^.*) [A-Za-z] [0-9-]* [0-9-]* \([0-9-]*\) .*$/\1/p' "/proc/$pid/stat" 2>/dev/null) || continue
			case $dead in *" $sid "*)
				kill -KILL "$pid" 2>/dev/null && n=$((n + 1))
				;;
			esac
		done
	fi
	for d in "$TRAIL_DIR"/*; do
		[ -e "$d" ] || continue
		case ${d##*/} in
		trailing-verify.*) rm -f -- "$d" ;;
		$HEX12.[0-9]*)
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
			timeout -k 30 300 docker image rm "tartarus:$tag" >/dev/null 2>&1 || true
			n=$((n + 1))
		done < <(timeout -k 10 60 docker image ls tartarus --format '{{.Tag}}' 2>/dev/null || true)
	fi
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

trail_run() {
	# The EXIT trap (finish) runs after this function returns, so everything it
	# reads is global (TV_*), never local.
	local me st0 short t0 t1 t2 t3 rep
	TV_SHA=$1
	TV_VERDICT=none
	local sha=$TV_SHA
	[ -n "$log" ] || die "run needs --log"
	# Only the private copy `start` makes may run (it deletes itself at the end).
	case $SCRIPT_PATH in "$TRAIL_DIR"/trailing-verify.*) ;; *) die "run is internal: use start <rev>" ;; esac
	me=$$
	st0=$(starttime "$me") || die "cannot read /proc/$me/stat"
	short=${sha:0:12}
	TV_WT=$TRAIL_DIR/$short.$me
	TV_IMG=tartarus:trail-$short
	local wt=$TV_WT img=$TV_IMG
	mkdir -p "$STAMPS"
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
	trap finish EXIT
	trap on_signal INT TERM HUP

	# The timing lock (fd 9, inherited by every step), held to the end. A
	# descriptor of the lock inherited from whoever ran `start` is closed
	# first: it would hold the lock on the caller's behalf, and the caller's
	# own timing test must finish before this run starts.
	local fdp fdn
	for fdp in /proc/$$/fd/*; do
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
	if ! step timeout --kill-after=60 "$RUN_TIMEOUT" scripts/host-bounded.sh make verify-run IMAGE="$img"; then
		echo "trailing-verify: make verify-run IMAGE=$img FAILED"
		TV_VERDICT=fail
		exit 1
	fi
	t2=$(date +%s)
	rep=$(./bin/tartarus cleanup --json 2>/dev/null) || true
	if ! printf '%s' "$rep" | jq -e '.status == "pass"' >/dev/null 2>&1; then
		echo "trailing-verify: cleanup after the run FAILED: $rep"
		TV_VERDICT=fail
		exit 1
	fi
	t3=$(date +%s)
	printf 'trailing-verify: %s timing: make image %ss, make verify-run %ss, total %ss\n' "$sha" "$((t1 - t0))" "$((t2 - t1))" "$((t3 - t0))"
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
	git_history last-close
	;;
last-pass)
	need_args 0
	git_history last-pass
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
