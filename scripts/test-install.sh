#!/bin/sh
# scripts/test-install.sh: hermetic, offline test for install.sh (CP 0.8). Serves
# a fake tartarus release on 127.0.0.1, installs it ("latest" and pinned
# TARTARUS_VERSION), then proves a tampered archive is rejected.
# Needs python3, tar and sha256sum or shasum.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
installer=$here/../install.sh

fail() {
	printf 'test-install: FAIL: %s\n' "$*" >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | cut -d' ' -f1
	else
		fail "need sha256sum or shasum"
	fi
}

need python3
need tar
[ -f "$installer" ] || fail "missing $installer"

case $(uname -s) in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fail "unsupported host OS: $(uname -s)" ;;
esac
case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fail "unsupported host arch: $(uname -m)" ;;
esac

version=v9.9.9
asset="tartarus_${version}_${os}_${arch}.tar.gz"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/tartarus-test-install.XXXXXX")
srv_pid=
cleanup() {
	if [ -n "$srv_pid" ]; then
		kill "$srv_pid" 2>/dev/null || true
		wait "$srv_pid" 2>/dev/null || true
	fi
	rm -rf "$tmp"
}
trap cleanup EXIT HUP INT TERM

www=$tmp/www
stage=$tmp/stage
mkdir -p "$www" "$stage"

cat >"$stage/tartarus" <<'EOF'
#!/bin/sh
echo "tartarus v9.9.9"
EOF
chmod 755 "$stage/tartarus"
cat >"$stage/tartarus-runner" <<'EOF'
#!/bin/sh
echo "tartarus-runner v9.9.9"
EOF
chmod 755 "$stage/tartarus-runner"

tar -czf "$www/$asset" -C "$stage" tartarus tartarus-runner
printf '%s  %s\n' "$(sha256_of "$www/$asset")" "$asset" >"$www/SHA256SUMS"

port=$(python3 -c 'import socket
s = socket.socket()
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()')

python3 -m http.server "$port" --bind 127.0.0.1 --directory "$www" >/dev/null 2>&1 &
srv_pid=$!

i=0
until python3 -c 'import socket, sys
s = socket.socket()
s.settimeout(0.2)
try:
    s.connect(("127.0.0.1", int(sys.argv[1])))
except OSError:
    sys.exit(1)
finally:
    s.close()' "$port" 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 100 ] || fail "http server on 127.0.0.1:$port not reachable within 10s"
	sleep 0.1
done

base_url="http://127.0.0.1:$port"

# 1. "latest": asset name discovered from SHA256SUMS.
TARTARUS_INSTALL_BASE_URL="$base_url" TARTARUS_BIN_DIR="$tmp/bin-latest" \
	sh "$installer" >"$tmp/latest.log" 2>&1 ||
	fail "install.sh (latest) failed: $(cat "$tmp/latest.log")"
got=$("$tmp/bin-latest/tartarus" 2>&1) || fail "installed binary did not run"
case $got in
*"v9.9.9"*) ;;
*) fail "installed binary printed '$got', expected v9.9.9" ;;
esac
[ -x "$tmp/bin-latest/tartarus-runner" ] || fail "install.sh (latest) did not install tartarus-runner"

# 2. Explicit TARTARUS_VERSION.
TARTARUS_VERSION="$version" TARTARUS_INSTALL_BASE_URL="$base_url" \
	TARTARUS_BIN_DIR="$tmp/bin-tag" sh "$installer" >"$tmp/tag.log" 2>&1 ||
	fail "install.sh (TARTARUS_VERSION=$version) failed: $(cat "$tmp/tag.log")"
got=$("$tmp/bin-tag/tartarus" 2>&1) || fail "tag-pinned binary did not run"
case $got in
*"v9.9.9"*) ;;
*) fail "tag-pinned binary printed '$got', expected v9.9.9" ;;
esac
[ -x "$tmp/bin-tag/tartarus-runner" ] || fail "install.sh (TARTARUS_VERSION=$version) did not install tartarus-runner"

# 3. Tampered archive with the old SHA256SUMS must fail and install nothing.
printf 'tampered\n' >>"$www/$asset"
if TARTARUS_INSTALL_BASE_URL="$base_url" TARTARUS_BIN_DIR="$tmp/bin-tamper" \
	sh "$installer" >"$tmp/tamper.log" 2>&1; then
	fail "install.sh installed a tampered archive"
fi
grep -q 'SHA-256 mismatch' "$tmp/tamper.log" || fail "tamper failure was not a checksum failure: $(cat "$tmp/tamper.log")"
[ ! -e "$tmp/bin-tamper/tartarus" ] || fail "install.sh left a binary behind after a checksum mismatch"
[ ! -e "$tmp/bin-tamper/tartarus-runner" ] || fail "install.sh left tartarus-runner behind after a checksum mismatch"

# 4. Archive missing tartarus-runner must fail and install nothing.
tar -czf "$www/$asset" -C "$stage" tartarus
printf '%s  %s\n' "$(sha256_of "$www/$asset")" "$asset" >"$www/SHA256SUMS"
if TARTARUS_INSTALL_BASE_URL="$base_url" TARTARUS_BIN_DIR="$tmp/bin-norunner" \
	sh "$installer" >"$tmp/norunner.log" 2>&1; then
	fail "install.sh installed an archive without tartarus-runner"
fi
grep -q 'does not contain tartarus-runner' "$tmp/norunner.log" || fail "missing-runner failure had unexpected output: $(cat "$tmp/norunner.log")"
[ ! -e "$tmp/bin-norunner/tartarus" ] || fail "install.sh left tartarus behind when tartarus-runner was missing"

printf '%s\n' "test-install: PASS"
