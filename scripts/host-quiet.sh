#!/usr/bin/env bash
# scripts/host-quiet.sh -- quiet-mode registration, sourced (CP 8.21k; shared
# since CP 8.21l by scripts/host-bounded.sh and scripts/docker-bounded.sh, and
# mirrored by the tartarus binary in internal/docker/hostwork_linux.go).
#
# quiet_register <who> [what...] registers the calling script as host work: a
# shared flock on <stamps>/host-work.lock, taken behind <stamps>/host-gate.lock
# and held on a descriptor that survives exec, so the command and every child
# that keeps it hold the registration; the kernel drops it when the last of
# them ends. A timing step (scripts/run-alone.sh) holds the gate while it
# runs, so a new registration waits here (at most TARTARUS_QUIET_WAIT
# seconds, default 7200, with a progress line every TARTARUS_QUIET_NOTE
# seconds, default 60). Work already inside a registration
# (TARTARUS_HOST_WORK_FD set) takes no new one. <stamps> is
# TARTARUS_STAMP_DIR, or ~/.cache/tartarus/verify-stamps: trailing-verify.sh's
# stamp directory, where the timing lock lives too. <who> prefixes messages;
# [what...] names the work in the waiting line.

quiet_register() {
	local who=$1 stamps qwait note waited=0 step gate work
	shift
	[ -z "${TARTARUS_HOST_WORK_FD:-}" ] || return 0
	command -v flock >/dev/null 2>&1 || {
		echo "$who: flock not found (util-linux): this command is not registered for quiet mode" >&2
		return 0
	}
	if [ -n "${TARTARUS_STAMP_DIR:-}" ]; then
		stamps=$TARTARUS_STAMP_DIR
	elif [ -n "${HOME:-}" ]; then
		stamps=$HOME/.cache/tartarus/verify-stamps
	else
		echo "$who: neither TARTARUS_STAMP_DIR nor HOME is set: no place for the quiet-mode locks: FAILED" >&2
		exit 1
	fi
	case $stamps in /*) ;; *) stamps=$PWD/$stamps ;; esac
	qwait=${TARTARUS_QUIET_WAIT:-7200}
	note=${TARTARUS_QUIET_NOTE:-60}
	case $qwait$note in *[!0-9]*)
		echo "$who: TARTARUS_QUIET_WAIT and TARTARUS_QUIET_NOTE are whole seconds: FAILED" >&2
		exit 1
		;;
	esac
	qwait=$((10#$qwait)) note=$((10#$note))
	[ "$note" -gt 0 ] || note=1
	mkdir -p -- "$stamps" || {
		echo "$who: mkdir $stamps FAILED" >&2
		exit 1
	}
	exec {gate}>>"$stamps/host-gate.lock" || {
		echo "$who: open $stamps/host-gate.lock FAILED" >&2
		exit 1
	}
	if ! flock -n "$gate"; then
		echo "$who: waiting for a timing step to finish (quiet mode, at most ${qwait}s): $*" >&2
		while :; do
			step=$note
			[ $((qwait - waited)) -ge "$step" ] || step=$((qwait - waited))
			if [ "$step" -gt 0 ] && flock -w "$step" "$gate"; then
				break
			fi
			waited=$((waited + step))
			if [ "$waited" -ge "$qwait" ]; then
				echo "$who: a timing step still held the quiet gate after ${qwait}s: FAILED" >&2
				exit 1
			fi
			echo "$who: still waiting for a timing step to finish (${waited}s of ${qwait}s)" >&2
		done
	fi
	exec {work}>>"$stamps/host-work.lock" || {
		echo "$who: open $stamps/host-work.lock FAILED" >&2
		exit 1
	}
	# Immediate while this holds the gate: a timing step takes the exclusive
	# lock only while it holds the gate, and drops it before the gate.
	flock -s -w "$qwait" "$work" || {
		echo "$who: shared lock on $stamps/host-work.lock FAILED" >&2
		exit 1
	}
	exec {gate}>&-
	export TARTARUS_HOST_WORK_FD=$work
}
