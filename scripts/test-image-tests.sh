#!/usr/bin/env bash
# scripts/test-image-tests.sh (CP 9.13c): scripts/image-tests.sh with a fake go
# that prints a run's report. Each case spoils one line of a report that
# passes; the script must refuse it with the line named. Needs no docker.
set -euo pipefail
REPO=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
T=$(mktemp -d "${TMPDIR:-/tmp}/image-tests.XXXXXX")
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/repo/scripts" "$T/bin"
cp "$REPO/scripts/image-tests.sh" "$T/repo/scripts/"
for p in a b c d e f g e2e; do
	mkdir -p "$T/repo/internal/$p"
	echo '// TARTARUS_IMAGE' >"$T/repo/internal/$p/x_test.go"
done
mkdir "$T/repo/cmd"
# The fake: the report of all packages, of the tests run by name, of the race run.
cat >"$T/bin/go" <<'FAKE'
#!/usr/bin/env bash
case " $* " in
*' -race '*) cat "$FAKE/race" ;;
*TestProofCacheEquivalence*) [ "${ALONE_RUN:-}" = 1 ] && cat "$FAKE/alone" ;;
*' ./internal/slicetest '*) [ "${TARTARUS_E2E:-}" = 1 ] && cat "$FAKE/slow" ;;
*' -run '*) cat "$FAKE/named" ;;
*) echo "$*" >"$FAKE/argv"; cat "$FAKE/all" ;;
esac
FAKE
# The fake of scripts/run-alone.sh: only under it does the fake go know the test.
cat >"$T/repo/scripts/run-alone.sh" <<'FAKE'
#!/usr/bin/env bash
echo "$1" >"$FAKE/alone.argv"
[ "$2" = -- ] && shift 2 && ALONE_RUN=1 exec "$@"
FAKE
chmod +x "$T/bin/go" "$T/repo/scripts/run-alone.sh"
export FAKE="$T" PATH="$T/bin:$PATH" TARTARUS_IMAGE=fake:img

# report: what a good run prints.
report() {
	sed -n "/^ALLOWED='/,/^'/p" "$REPO/scripts/image-tests.sh" | sed -nE 's/^(Test[^ ]+) .*/    --- SKIP: \1 (0.00s)/p' >"$T/all"
	printf '%s\n' '--- SKIP: TestSchedulerHostSafety (0.00s)' '    --- SKIP: TestProofCacheEquivalence/cold_equals_warm (0.00s)' '    --- SKIP: TestProofCacheCutOff/the_next_check_goes_on (0.00s)' '--- PASS: TestX (0.01s)' >>"$T/all"
	for p in a b c d e f g; do printf 'ok  \tx/internal/%s\t0.1s\n' $p; done >>"$T/all"
	printf '%s\n' '--- PASS: TestSchedulerHostSafety (9.00s)' '--- PASS: TestProofCacheMutants (9.00s)' '--- PASS: TestProofCacheCutOff (9.00s)' '    --- PASS: TestProofCacheCutOff/the_next_check_goes_on (9.00s)' >"$T/named"
	printf '%s\n' '--- PASS: TestProofCacheEquivalence (9.00s)' '    --- PASS: TestProofCacheEquivalence/cold_equals_warm (9.00s)' >"$T/alone"
	printf '%s\n' '--- PASS: TestPageClockCarryE2E (20.00s)' '--- PASS: TestWideReuseProofsE2E (60.00s)' >"$T/slow"
	echo '--- PASS: TestL5ParallelMatchesSerial (9.00s)' >"$T/race"
}
# try <case> <wanted exit> <text>
try() {
	local rc=0
	bash "$T/repo/scripts/image-tests.sh" >"$T/out" 2>&1 || rc=$?
	if [ "$rc" -ne "$2" ] || ! grep -Fq -- "$3" "$T/out"; then
		echo "test-image-tests: FAIL: $1: exit $rc, want $2 with '$3'" >&2
		tail -20 "$T/out" >&2
		exit 1
	fi
	echo "test-image-tests: $1"
}

report
try "a full run passes" 0 "image-tests: 7 packages passed, 1 tests and 7 by name, no unlisted skip"
grep -qx 'TestProofCacheEquivalence' "$T/alone.argv" || { echo "test-image-tests: FAIL: the test with a time limit of its own shares the computer" >&2; exit 1; }
! grep -q 'internal/e2e' "$T/argv" || { echo "test-image-tests: FAIL: internal/e2e has a run of its own" >&2; exit 1; }
# CP 9.13d: "cat a b | grep -q" under pipefail reads as "not found" when grep ends
# before cat does (6 of 1500 tries on a long report): grep must read the files.
if grep -nE '[^|]\| *grep -[a-zA-Z]*q' "$REPO/scripts/image-tests.sh"; then
	echo "test-image-tests: FAIL: a pipe into grep -q can lose a line that is there" >&2
	exit 1
fi
echo '--- SKIP: TestNew (0.00s)' >>"$T/all"
try "a skip that is not listed" 1 "image-tests: TestNew skipped although the image is set"
report
sed -i '/TestNearAsmSmoke/d' "$T/all"
try "a listed test that did not skip" 1 "image-tests: TestNearAsmSmoke is listed as skipped, but did not skip"
report
sed -i '/TestProofCacheMutants/d' "$T/named"
try "a named test that did not run" 1 "image-tests: TestProofCacheMutants did not run and pass"
report
sed -i 's/PASS: TestProofCacheEquivalence\/cold/SKIP: TestProofCacheEquivalence\/cold/' "$T/alone"
try "a part that skips in the run that names it" 1 "the tests above skipped in the run that names them"
report
: >"$T/alone"
try "the test that runs alone ran nothing" 1 "image-tests: TestProofCacheEquivalence did not run and pass"
report
: >"$T/race"
try "the race run ran nothing" 1 "image-tests: TestL5ParallelMatchesSerial did not run and pass"
report
echo '    x_test.go:9: host cannot build for i386' >>"$T/all"
try "no 32-bit C library" 1 "install the 32-bit C library"
report
sed -i '/internal\/c/d' "$T/all"
try "a package that the report does not name" 1 "image-tests: no test of ./internal/c ran"
report
sed -i 's/\(internal\/c.*\)/\1 [no tests to run]/' "$T/all"
try "a package whose tests are gone" 1 "image-tests: no test of ./internal/c ran"
report
rm -r "$T/repo/internal/a"
try "a package lost" 1 "only 6 packages read TARTARUS_IMAGE"
echo "test-image-tests: all tests passed"
