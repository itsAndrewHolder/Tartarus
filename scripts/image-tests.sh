#!/usr/bin/env bash
# scripts/image-tests.sh [--list] (CP 9.13c): the Go tests that need the image.
#
# A test that reads TARTARUS_IMAGE skips without it, and until CP 9.13c no make
# target, no CI job and no trailing run set it for any package but
# internal/e2e: those tests ran only when someone set it by hand. This script
# runs every such package with the image, and fails when a test skips that is
# not listed below with the command that does run it.
#
# Start it as `make test-image` (make verify-run does). --list prints the
# packages and stops. Tests: scripts/test-image-tests.sh.
set -euo pipefail
cd "$(dirname "$0")/.."

# Tests that never run beside others: they time something, or load the whole
# host. After each name: what runs it.
ALLOWED='
TestBenchRatioStability/within_3_percent make test-timing
TestBenchRepeatStability/within_3_percent make test-timing
TestRestrictParity/c99_not_slower make test-timing
TestSlowSyntheticCoreFails make test-timing
TestNearAsmExperiment/lanes by hand: a 25-minute measurement (CP 8.21f)
TestNearAsmExperiment/open_coded by hand: the same measurement
TestNearAsmSmoke by hand: its short form
'
# These skip unless named, so that a plain "go test ./..." with the image stays
# short; this script names them. SLOW are those of internal/slicetest, which
# read TARTARUS_E2E.
BY_NAME='TestSchedulerHostSafety TestProofCacheMutants TestProofCacheCutOff'
# ALONE have a time limit that other work on the computer can use up: a check of
# core/t_os with nothing stored takes 393 of its 480 seconds. They run as a timing
# step does (scripts/run-alone.sh): registered work ends first, new work waits.
# The trailing run of b739649 failed beside an image build and all Go tests.
ALONE='TestProofCacheEquivalence'
SLOW='TestPageClockCarryE2E TestWideReuseProofsE2E'

mapfile -t PKGS < <(grep -rl --include='*_test.go' 'TARTARUS_IMAGE' cmd internal | xargs -n1 dirname | sort -u | grep -vxE 'internal/(e2e|cards)' | sed 's#^#./#')
[ "${#PKGS[@]}" -ge 7 ] || { echo "image-tests: only ${#PKGS[@]} packages read TARTARUS_IMAGE" >&2; exit 1; }
if [ "${1:-}" = --list ]; then printf '%s\n' "${PKGS[@]}"; exit 0; fi

: "${TARTARUS_IMAGE:?image-tests: set TARTARUS_IMAGE (make test-image does)}"
printf 'image-tests: reads %s\n' "${PKGS[*]}"
LOG=$(mktemp)
trap 'rm -f "$LOG" "$LOG.named" "$LOG.named2" "$LOG.slow" "$LOG.alone"' EXIT
rc=0
go test -v -count=1 -timeout 30m "${PKGS[@]}" >"$LOG" 2>&1 || rc=$?
grep -E '^(ok|FAIL|panic:|---|[[:space:]]+--- (FAIL|SKIP))|^[[:space:]]+[a-z0-9_]+_test\.go:[0-9]+:' "$LOG" | grep -vE '^--- PASS' || true
[ "$rc" -eq 0 ] || { echo "image-tests: go test failed (exit $rc)" >&2; exit "$rc"; }
go test -v -count=1 -timeout 30m ./internal/gates -run "^(${BY_NAME// /|})\$" >"$LOG.named" 2>&1 || { cat "$LOG.named"; echo "image-tests: a test that runs by name failed" >&2; exit 1; }
scripts/run-alone.sh "${ALONE// /,}" -- go test -v -count=1 -timeout 30m ./internal/gates -run "^(${ALONE// /|})\$" >"$LOG.alone" 2>&1 || { cat "$LOG.alone"; echo "image-tests: a test that runs alone failed" >&2; exit 1; }
cat "$LOG.alone" >>"$LOG.named"
TARTARUS_E2E=1 go test -v -count=1 -timeout 15m ./internal/slicetest -run "^(${SLOW// /|})\$" >"$LOG.slow" 2>&1 || { cat "$LOG.slow"; echo "image-tests: a slow test that runs by name failed" >&2; exit 1; }
cat "$LOG.slow" >>"$LOG.named"
# CP 7.12a: the parallel L5 merge under the race detector.
go test -race -v -count=1 -timeout 15m ./internal/gates -run '^TestL5ParallelMatchesSerial$' >"$LOG.named2" 2>&1 || { cat "$LOG.named2"; echo "image-tests: the race-detector run failed" >&2; exit 1; }
bad=0
# A package whose tests all left ends "ok ... [no tests to run]".
for p in "${PKGS[@]}"; do
	{ grep -qE -- "^ok[[:space:]]+[^[:space:]]*${p#./}[[:space:]]+[0-9.]+s" "$LOG" && ! grep -qE -- "^ok[[:space:]]+[^[:space:]]*${p#./}[[:space:]].*no tests to run" "$LOG"; } ||
		{ echo "image-tests: no test of $p ran" >&2; bad=1; }
done
# A name that matches no test, and a test that skips, both exit 0.
for name in $BY_NAME $ALONE $SLOW TestL5ParallelMatchesSerial; do
	grep -qE -- "^--- PASS: $name " "$LOG.named" "$LOG.named2" || { echo "image-tests: $name did not run and pass" >&2; bad=1; }
done
# An entry of the list that skipped nowhere is out of date.
while read -r name _; do
	[ -z "$name" ] || grep -qE -- "^ *--- SKIP: $name " "$LOG" || { echo "image-tests: $name is listed as skipped, but did not skip; take it off the list" >&2; bad=1; }
done <<<"$ALLOWED"
# The 32-bit x86 runs of the slice tests only log when the host cannot build
# them. A full run must have them.
if grep -E 'host cannot build|cannot build for i386' "$LOG" >&2; then
	echo "image-tests: install the 32-bit C library (gcc -m32); the i386 runs above did not happen" >&2
	bad=1
fi
while read -r name; do
	case $ALLOWED in *$'\n'"$name "*) continue ;; esac
	grep -qE -- "^ *--- PASS: $name " "$LOG.named" && continue
	echo "image-tests: $name skipped although the image is set; run it, or list it here with what does" >&2
	bad=1
done < <(sed -nE 's/^[[:space:]]*--- SKIP: ([^ ]+) .*/\1/p' "$LOG" | sort -u)
# In the runs by name nothing may skip.
if grep -hE -- '--- SKIP: ' "$LOG.named" "$LOG.named2" >&2; then
	echo "image-tests: the tests above skipped in the run that names them" >&2
	bad=1
fi
[ "$bad" -eq 0 ] || exit 1
echo "image-tests: ${#PKGS[@]} packages passed, $(grep -cE '^--- PASS: ' "$LOG") tests and $(cat "$LOG.named" "$LOG.named2" | grep -cE '^--- PASS: ') by name, no unlisted skip"
