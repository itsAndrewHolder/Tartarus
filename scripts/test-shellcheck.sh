#!/usr/bin/env bash
# scripts/test-shellcheck.sh (CP 9.13i): scripts/shellcheck.sh says what it read,
# and says so when it did not run. A fake docker and a fake shellcheck; the last
# case uses the real one where there is one.
set -euo pipefail
REPO=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
T=$(mktemp -d "${TMPDIR:-/tmp}/test-shellcheck.XXXXXX")
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/repo/scripts" "$T/bin" "$T/with"
cp "$REPO"/scripts/{shellcheck,docker-bounded,host-budget,host-quiet}.sh "$T/repo/scripts/"
printf '#!/bin/sh\nexit 1\n' >"$T/bin/docker"
# shellcheck disable=SC2016,SC2028 # the fake prints what it was given
printf '#!/bin/sh\n[ "$1" != --version ] || { echo "version: 9"; exit 0; }\necho "$@" >>"$ARGV"\n[ -z "$SC_RC" ] || echo "a finding"\nexit "${SC_RC:-0}"\n' >"$T/with/shellcheck"
chmod +x "$T/bin/docker" "$T/with/shellcheck"
export ARGV="$T/argv"
printf '#!/bin/sh\ntrue\n' >"$T/repo/scripts/a.sh"
: >"$T/repo/scripts/empty.sh"
BASE=$(printf '%s' "$PATH" | tr ':' '\n' | while read -r d; do [ -x "$d/shellcheck" ] || printf '%s:' "$d"; done)
# try <case> <wanted exit> <text> <PATH in front> <file...>
try() {
	local name=$1 want=$2 text=$3 path=$4 rc=0
	shift 4
	PATH="$path:$BASE" "$T/repo/scripts/shellcheck.sh" "$@" >"$T/out" 2>&1 || rc=$?
	if [ "$rc" -ne "$want" ] || ! grep -Fq -- "$text" "$T/out"; then
		echo "test-shellcheck: FAIL: $name: exit $rc, want $want with '$text'" >&2
		cat "$T/out" >&2
		exit 1
	fi
	echo "test-shellcheck: $name"
}
cd "$T/repo/scripts"
try "clean, and it says how many files" 0 "shellcheck: 1 files clean (9)" "$T/with" a.sh
grep -Fq "scripts/a.sh" "$ARGV" || { echo "test-shellcheck: FAIL: the file was not passed on" >&2; exit 1; }
SC_RC=1 try "a finding" 1 "a finding" "$T/with" a.sh
try "neither installed nor an image" 3 "shellcheck: DID NOT RUN over 1 files" "$T/bin" a.sh
try "an empty file" 2 "empty.sh is missing or empty" "$T/with" empty.sh
try "no such file" 2 "nobody.sh is missing or empty" "$T/with" nobody.sh
try "a file outside the repo" 2 "is not in" "$T/with" "$T/with/shellcheck"
try "a script of the list is gone" 2 "is missing or empty" "$T/with"
# shellcheck disable=SC2016
printf '#!/bin/sh\n[ "$1" != run ] || exit 137\n' >"$T/bin/docker"
try "an image, but nothing to run it with" 3 "shellcheck: DID NOT RUN over 1 files" "$T/bin" a.sh
TARTARUS_BIN=$T/with/shellcheck try "the image's run was killed" 2 "shellcheck: the run in the image FAILED" "$T/bin" a.sh
cd "$REPO"
# The real one still finds a fault, so the options do not switch it off.
# shellcheck disable=SC2016
printf '#!/bin/sh\nrm $1/*\n' >"$REPO/scripts/.test-shellcheck.$$.sh"
trap 'rm -rf "$T"; rm -f "$REPO/scripts/.test-shellcheck.$$.sh"' EXIT
rc=0
"$REPO/scripts/shellcheck.sh" "$REPO/scripts/.test-shellcheck.$$.sh" >"$T/out" 2>&1 || rc=$?
case $rc in
1) grep -q SC2086 "$T/out" || { echo "test-shellcheck: FAIL: the planted fault is not named" >&2; cat "$T/out" >&2; exit 1; } ;;
3) cat "$T/out" ;;
*) echo "test-shellcheck: FAIL: the planted fault gave exit $rc" >&2; cat "$T/out" >&2; exit 1 ;;
esac
echo "test-shellcheck: all tests passed"
