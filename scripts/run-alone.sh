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
