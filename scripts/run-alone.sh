#!/usr/bin/env bash
# scripts/run-alone.sh -- run one timing test in its own `go test`
# invocation and prove it ran (CP 7.15a). `go test -run` that matches nothing
# exits 0, and a timing test skips unless selected, so the exit status alone
# proves nothing: this fails unless every named test printed `--- PASS`.
#
# Usage: scripts/run-alone.sh <TestName[/sub]>[,<TestName>...] -- go test -v ...
set -euo pipefail

[ "$#" -ge 3 ] && [ "$2" = "--" ] || {
	echo "usage: run-alone.sh <Test>[,<Test>...] -- go test -v ..." >&2
	exit 2
}
want=$1
shift 2
# CP 8.21j: the timing lock (scripts/trailing-verify.sh). A trailing
# verify-run holds it from start to end, so a timing test waits for one, and a
# trailing run waits for this test; taking it is one atomic step, never a
# check then a start. Inside a trailing run, fd 9 is already the lock's open
# descriptor (only a process the run started can inherit it), and flock on it
# succeeds at once: the run's own timing step never waits on itself.
lock=$("$(dirname -- "$0")/trailing-verify.sh" timing-lock) || {
	echo "run-alone: trailing-verify.sh timing-lock FAILED" >&2
	exit 1
}
mkdir -p -- "$(dirname -- "$lock")"
if ! { [ -e /proc/self/fd/9 ] && [ /proc/self/fd/9 -ef "$lock" ]; }; then
	exec 9>>"$lock"
fi
if ! flock -n 9; then
	echo "run-alone: waiting for the timing lock (a trailing verify-run or another timing test holds it; $lock)" >&2
	flock -w "${TARTARUS_TRAILING_WAIT:-7200}" 9 || {
		echo "run-alone: the timing lock is still held after ${TARTARUS_TRAILING_WAIT:-7200}s: FAILED" >&2
		exit 1
	}
fi
log=$(mktemp "${TMPDIR:-/tmp}/tartarus-run-alone.XXXXXX")
trap 'rm -f "$log"' EXIT
rc=0
"$@" 2>&1 | tee "$log" || rc=$?
[ "$rc" -eq 0 ] || {
	echo "run-alone: '$*' FAILED (exit $rc)" >&2
	exit "$rc"
}
IFS=, read -ra names <<<"$want"
for n in "${names[@]}"; do
	if ! grep -q -- "--- PASS: $n " "$log"; then
		echo "run-alone: $n did not run and pass (no '--- PASS: $n' line): FAILED" >&2
		exit 1
	fi
done
