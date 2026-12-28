#!/bin/sh
# scripts/named-test.sh <package> <TestName> (CP 9.19a): one Go test by its name,
# and the proof that it ran. "go test -run" that matches nothing and a test that
# skips itself both exit 0, so a lint that asks one test would go on passing after
# the test was renamed. Prints nothing on a pass and the whole output otherwise.
# For a timing test: scripts/run-alone.sh.
set -eu
[ "$#" -eq 2 ] || { echo "usage: scripts/named-test.sh <package> <TestName>" >&2; exit 2; }
out=$(go test -count=1 -v -run "^$2\$" "$1" 2>&1) || {
	printf '%s\nnamed-test: %s of %s FAILED\n' "$out" "$2" "$1" >&2
	exit 1
}
printf '%s\n' "$out" | grep "^--- PASS: $2 " >/dev/null || {
	printf '%s\nnamed-test: %s of %s DID NOT RUN\n' "$out" "$2" "$1" >&2
	exit 1
}
