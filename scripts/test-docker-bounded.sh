#!/bin/sh
# scripts/test-docker-bounded.sh -- hermetic test for scripts/docker-bounded.sh.
# Fake docker/timeout/systemd-run/tartarus binaries on PATH: no daemon, no root.
# Run from the repo root:  sh scripts/test-docker-bounded.sh
set -eu

fail() {
	printf 'test-docker-bounded: FAIL: %s\n' "$*" >&2
	exit 1
}

SCRIPT="$(pwd)/scripts/docker-bounded.sh"
[ -f "$SCRIPT" ] || fail "missing $SCRIPT (run from the repo root)"
command -v jq >/dev/null 2>&1 || fail "jq is required to test the cleanup trap"
BASH_BIN=$(command -v bash) || fail "bash is required (docker-bounded.sh is a bash script)"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/docker-bounded-test.XXXXXX") || fail "mktemp failed"
trap 'rm -rf "$WORK"' EXIT HUP INT TERM

FAKEBIN="$WORK/bin"
mkdir -p "$FAKEBIN"
TARTARUS_TEST_LOG="$WORK/calls.log"
TARTARUS_TEST_INSPECT_COUNTER="$WORK/buildx-inspect.count"
export TARTARUS_TEST_LOG TARTARUS_TEST_INSPECT_COUNTER
: >"$TARTARUS_TEST_LOG"

# ---------------------------------------------------------------- fake docker
cat >"$FAKEBIN/docker" <<'FAKE'
#!/bin/sh
printf 'docker %s\n' "$*" >>"${TARTARUS_TEST_LOG:-/dev/null}"
if [ "${1:-}" = "buildx" ] && [ "${2:-}" = "inspect" ]; then
	cnt_file="${TARTARUS_TEST_INSPECT_COUNTER:-/dev/null}"
	n=0
	if [ -f "$cnt_file" ]; then n=$(cat "$cnt_file"); fi
	n=$((n + 1))
	printf '%s\n' "$n" >"$cnt_file"
	if [ "$n" -le "${FAKE_INSPECT_FAIL_TIMES:-1}" ]; then exit 1; fi
	if [ -n "${FAKE_INSPECT_OPTS:-}" ]; then printf 'Driver Options:        %s\n' "$FAKE_INSPECT_OPTS"; fi
fi
exit "${FAKE_DOCKER_RC:-0}"
FAKE

# --------------------------------------------------------------- fake timeout
cat >"$FAKEBIN/timeout" <<'FAKE'
#!/bin/sh
printf 'timeout %s\n' "$*" >>"${TARTARUS_TEST_LOG:-/dev/null}"
while [ "$#" -gt 0 ]; do
	case "$1" in
	--?*=*) shift ;;
	-*) shift ;;
	*) break ;;
	esac
done
if [ "$#" -gt 0 ]; then shift; fi
exec "$@"
FAKE

# ----------------------------------------------------------- fake systemd-run
cat >"$FAKEBIN/systemd-run" <<'FAKE'
#!/bin/sh
printf 'systemd-run %s\n' "$*" >>"${TARTARUS_TEST_LOG:-/dev/null}"
while [ "$#" -gt 0 ]; do
	case "$1" in
	--user | --scope) shift ;;
	--?*=*) shift ;;
	-p)
		shift
		if [ "$#" -gt 0 ]; then shift; fi
		;;
	--) shift ;;
	*) break ;;
	esac
done
if [ "$#" -eq 0 ]; then exit 0; fi
exec "$@"
FAKE

# -------------------------------------------------------- fake tartarus CLI(s)
cat >"$FAKEBIN/tartarus-ok" <<'FAKE'
#!/bin/sh
printf 'tartarus %s\n' "$*" >>"${TARTARUS_TEST_LOG:-/dev/null}"
printf '%s\n' '{"status":"pass","gates":[{"summary":"removed 0 orphaned ephemeral container(s)"}]}'
FAKE

cat >"$FAKEBIN/tartarus-orphan" <<'FAKE'
#!/bin/sh
printf 'tartarus %s\n' "$*" >>"${TARTARUS_TEST_LOG:-/dev/null}"
printf '%s\n' '{"status":"pass","gates":[{"summary":"removed 2 orphaned ephemeral container(s)"}]}'
FAKE

chmod +x "$FAKEBIN"/docker "$FAKEBIN"/timeout "$FAKEBIN"/systemd-run \
	"$FAKEBIN"/tartarus-ok "$FAKEBIN"/tartarus-orphan

# Fakes shadow the real tools for every call below.
ISLAND=$("$BASH_BIN" "$SCRIPT" island) || fail "island mode failed"
[ -n "$ISLAND" ] || fail "island mode printed nothing"

PATH="$FAKEBIN:$PATH"
export PATH

# ------------------------------------------------------------------ assertions
# require_line <log> <description> <pattern>...
# Fails unless some single log line contains every pattern.
require_line() {
	_log=$1
	_desc=$2
	shift 2
	_found=0
	while IFS= read -r _line || [ -n "$_line" ]; do
		_ok=1
		for _p in "$@"; do
			case $_line in
			*"$_p"*) ;;
			*)
				_ok=0
				break
				;;
			esac
		done
		if [ "$_ok" -eq 1 ]; then
			_found=1
			break
		fi
	done <"$_log"
	if [ "$_found" -ne 1 ]; then
		printf 'test-docker-bounded: FAIL: %s\n' "$_desc" >&2
		printf '  wanted one line containing: %s\n' "$*" >&2
		printf '  log %s:\n' "$_log" >&2
		sed 's/^/    /' "$_log" >&2
		exit 1
	fi
}

require_text() {
	if ! grep -qF -- "$2" "$1"; then
		printf 'test-docker-bounded: FAIL: %s\n' "$3" >&2
		printf '  wanted: %s\n' "$2" >&2
		printf '  in %s:\n' "$1" >&2
		sed 's/^/    /' "$1" >&2
		exit 1
	fi
}

# ------------------------------------------------- 1. run mode: limits + 900s
log="$WORK/run.log"
: >"$log"
TARTARUS_TEST_LOG="$log" TARTARUS_BIN="$FAKEBIN/tartarus-ok" \
	"$BASH_BIN" "$SCRIPT" run --rm -v "$PWD:/src" tartarus:dev true
require_line "$log" "run mode is not bounded like a sandbox" \
	"timeout" "--kill-after=30" " 900 " "docker run" \
	"--init" "--label tartarus.ephemeral=true" "--label tartarus.owner=" "--cpuset-cpus $ISLAND" \
	"--cpus 2" "--memory 4g" "--pids-limit 512" "--ulimit core=1:1"
require_line "$log" "cleanup binary was not invoked after a run" \
	"tartarus cleanup --json"
# CP 7.17a: the trap names its own process, so its own leftovers are reaped
# while other live runs' containers are kept.
require_line "$log" "the exit trap did not name its own process to cleanup" \
	"tartarus cleanup --json --exited-owner "
grep -Eq -- '--label tartarus\.owner=[0-9]+:[0-9]+:pid:\[[0-9]+\] ' "$log" || fail "run mode's owner label is not <pid>:<start>:pid:[namespace]"
grep -Eq -- 'cleanup --json --exited-owner [0-9]+:[0-9]+:pid:\[[0-9]+\]$' "$log" || fail "the trap's owner is not <pid>:<start>:pid:[namespace]"

# ------------------------------------ 2. build mode: builder + --load + 3600s
log="$WORK/build.log"
: >"$log"
rm -f "$TARTARUS_TEST_INSPECT_COUNTER"
TARTARUS_TEST_LOG="$log" TARTARUS_BIN="$FAKEBIN/tartarus-ok" \
	"$BASH_BIN" "$SCRIPT" build -t tartarus:dev -f docker/Dockerfile .
require_line "$log" "build did not create the cgroup-limited builder" \
	"docker buildx create --name tartarus-bounded" "memory=6g" \
	"cpu-period=100000" "cpu-quota=200000" "cpuset-cpus=$ISLAND"
require_line "$log" "build did not run through the bounded builder with --load" \
	"timeout" " 3600 " "docker buildx build --builder tartarus-bounded" "--load"
require_line "$log" "cleanup binary was not invoked after a build" \
	"tartarus cleanup --json"
require_line "$log" "a successful build did not prune dangling Tartarus images" \
	"docker image prune -f --filter label=org.tartarus.verify-cache-protocol"
require_line "$log" "a successful build did not trim the builder cache" \
	"docker buildx prune --builder tartarus-bounded --max-used-space 20gb -f"
require_line "$log" "a successful build did not stop the idle builder" \
	"docker buildx stop tartarus-bounded"

# ------------------------------------------------- 3. DOCKER_TIMEOUT override
log="$WORK/timeout.log"
: >"$log"
DOCKER_TIMEOUT=42 TARTARUS_TEST_LOG="$log" TARTARUS_BIN="$FAKEBIN/tartarus-ok" \
	"$BASH_BIN" "$SCRIPT" pull busybox:latest
require_line "$log" "DOCKER_TIMEOUT=42 did not override the default" \
	"timeout --kill-after=30 42 " "docker pull busybox:latest"

# ------------------------------------------------- 4. forced systemd-run path
log="$WORK/fallback.log"
err="$WORK/fallback.err"
: >"$log"
TARTARUS_HOST_RESERVE_CPUS=0 TARTARUS_BOUNDED_FORCE_FALLBACK=1 TARTARUS_TEST_LOG="$log" \
	TARTARUS_BIN="$FAKEBIN/tartarus-ok" \
	"$BASH_BIN" "$SCRIPT" build -t tartarus:dev . 2>"$err"
require_line "$log" "forced fallback did not use the cgroup scope" \
	"systemd-run --user --scope" "-p CPUQuota=200%" "-p MemoryMax=6G" \
	"-p TasksMax=2048" "docker build"
require_text "$err" "client" "fallback warning must say the scope bounds only the client"

# ------------------- 4b. CP 7.15a: no fallback while the desktop has a reserve
log="$WORK/fallback-refused.log"
err="$WORK/fallback-refused.err"
: >"$log"
rc=0
TARTARUS_BOUNDED_FORCE_FALLBACK=1 TARTARUS_TEST_LOG="$log" \
	TARTARUS_BIN="$FAKEBIN/tartarus-ok" \
	"$BASH_BIN" "$SCRIPT" build -t tartarus:dev . 2>"$err" || rc=$?
[ "$rc" -ne 0 ] || fail "the fallback must be refused while a CPU reserve is set"
if grep -q "docker build" "$log"; then fail "a refused fallback must not build"; fi
require_text "$err" "cannot pin" "the refusal must say why"

# ------------- 4c. CP 7.15a: an unpinned builder is recreated, cache kept
log="$WORK/recreate.log"
: >"$log"
rm -f "$TARTARUS_TEST_INSPECT_COUNTER"
FAKE_INSPECT_FAIL_TIMES=0 FAKE_INSPECT_OPTS='cpu-period="100000" cpu-quota="200000" memory="6g"' \
	TARTARUS_TEST_LOG="$log" TARTARUS_BIN="$FAKEBIN/tartarus-ok" \
	"$BASH_BIN" "$SCRIPT" build -t tartarus:dev -f docker/Dockerfile . 2>/dev/null
require_line "$log" "an unpinned builder was not removed with its state kept" \
	"docker buildx rm --keep-state tartarus-bounded"
require_line "$log" "the builder was not recreated on the island" \
	"docker buildx create --name tartarus-bounded" "cpuset-cpus=$ISLAND"

# ------------------------- 4d. a builder already on the island is kept
log="$WORK/keep.log"
: >"$log"
rm -f "$TARTARUS_TEST_INSPECT_COUNTER"
FAKE_INSPECT_FAIL_TIMES=0 FAKE_INSPECT_OPTS="cpu-period=\"100000\" cpu-quota=\"200000\" cpuset-cpus=\"$ISLAND\" memory=\"6g\"" \
	TARTARUS_TEST_LOG="$log" TARTARUS_BIN="$FAKEBIN/tartarus-ok" \
	"$BASH_BIN" "$SCRIPT" build -t tartarus:dev -f docker/Dockerfile . 2>/dev/null
if grep -q "docker buildx rm\|docker buildx create" "$log"; then fail "a pinned builder must be kept"; fi
require_line "$log" "the kept builder did not build" "docker buildx build --builder tartarus-bounded"

# ------------------------------------------------------ 5. orphan => failure
log="$WORK/orphan.log"
: >"$log"
rc=0
TARTARUS_TEST_LOG="$log" TARTARUS_BIN="$FAKEBIN/tartarus-orphan" \
	"$BASH_BIN" "$SCRIPT" run --rm tartarus:dev true 2>/dev/null || rc=$?
[ "$rc" -ne 0 ] || fail "a cleanup report with 2 orphans must make the script exit non-zero"

# ------------------------------------------- 6. docker failure is propagated
log="$WORK/failing.log"
: >"$log"
rc=0
FAKE_DOCKER_RC=7 TARTARUS_TEST_LOG="$log" TARTARUS_BIN="$FAKEBIN/tartarus-ok" \
	"$BASH_BIN" "$SCRIPT" run --rm tartarus:dev true || rc=$?
[ "$rc" -eq 7 ] || fail "expected exit 7 from the failing docker command, got $rc"

printf 'test-docker-bounded: PASS\n'
