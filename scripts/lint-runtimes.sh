#!/bin/sh
# scripts/lint-runtimes.sh (CP 0.13): run the image's tartarus-lint over the
# runtime sources that L1 never sees (it only lints slice sources), in bounded
# Docker, and fail on any finding not recorded in docs/runtime-findings.md.
#
# Usage: scripts/lint-runtimes.sh [--dir DIR] [--image IMAGE]
#   default files: include/tartarus_runtime.c arch/dos/tartarus_dos_runtime.c
#                  arch/leon3/leon3_runtime.c
#   --dir DIR      lint every *.c directly under DIR instead (fixtures)
# A finding is "recorded" when docs/runtime-findings.md has a table row whose
# first three cells are `file`, line and `rule_id` (backticks optional).
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
image=${TARTARUS_IMAGE:-tartarus:dev}
dir=

while [ $# -gt 0 ]; do
	case $1 in
	--dir) dir=${2:?--dir needs a value}; shift 2 ;;
	--image) image=${2:?--image needs a value}; shift 2 ;;
	-h | --help) sed -n '2,11p' "$0"; exit 0 ;;
	*) printf 'lint-runtimes: unknown argument %s\n' "$1" >&2; exit 2 ;;
	esac
done

cd "$root"
if [ -n "$dir" ]; then
	[ -d "$dir" ] || { printf 'lint-runtimes: no such dir %s\n' "$dir" >&2; exit 2; }
	files=$(find "$dir" -maxdepth 1 -name '*.c' | LC_ALL=C sort)
else
	files="include/tartarus_runtime.c arch/dos/tartarus_dos_runtime.c arch/dos/t_dos_fault16.c arch/dos/t_dos_fault32.c arch/leon3/leon3_runtime.c"
fi
[ -n "$files" ] || { printf 'lint-runtimes: no .c files to lint\n' >&2; exit 2; }

allow=docs/runtime-findings.md
tmp=$(mktemp -d "${TMPDIR:-/tmp}/lint-runtimes.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' HUP INT TERM

# Recorded findings as file|line|rule lines.
: >"$tmp/allowed"
if [ -f "$allow" ]; then
	awk -F'|' '/^\| *`?[A-Za-z0-9_.\/-]+\.c`? *\| *[0-9]+ *\| *`?T-[A-Z0-9.-]+`? *\|/ {
		f=$2; l=$3; r=$4; gsub(/[ `]/, "", f); gsub(/[ `]/, "", l); gsub(/[ `]/, "", r)
		print f "|" l "|" r }' "$allow" >"$tmp/allowed"
fi

status=0
: >"$tmp/all"
for f in $files; do
	# The single-quoted -c script runs inside the container, so its $vars are
	# meant to expand there, not here.
	# shellcheck disable=SC2016
	# One file per tartarus-lint run, as a pure/freestanding/no_alloc unit; the
	# conio.h/dos.h stub dir only satisfies the DOS runtime's Watcom includes;
	# -D__interrupt= -D__far= strip the two Watcom keywords for the host parse.
	DOCKER_TIMEOUT=${DOCKER_TIMEOUT:-600} "$here/docker-bounded.sh" run --rm \
		--network=none --read-only --label tartarus.ephemeral=true \
		-v "$root:/src:ro" -w /src --entrypoint /bin/sh "$image" -c '
		res=$(clang-20 -print-resource-dir 2>/dev/null || true)
		set -- --mode=pure --env=freestanding --memory=no_alloc \
			--slice-dir=/src --slice-name=t --slice-mode=greenfield "$1" -- -std=c89
		[ -n "$res" ] && set -- "$@" "-resource-dir=$res"
		exec tartarus-lint "$@" -I/src/include -I/src/testdata/runtime_stubs -D__interrupt= -D__far=' sh "$f" \
		>"$tmp/out.json" 2>"$tmp/err" || true
	if ! python3 -I -c 'import json,sys; json.load(open(sys.argv[1]))' "$tmp/out.json" 2>/dev/null &&
		[ -s "$tmp/out.json" ]; then
		printf 'lint-runtimes: %s: tartarus-lint did not return JSON\n' "$f" >&2
		cat "$tmp/out.json" "$tmp/err" >&2
		exit 2
	fi
	[ -s "$tmp/out.json" ] || continue
	# Keep only findings in the linted file: the shared include/ headers are
	# linted with every slice by L1, and the conio.h stub is never shipped.
	python3 -I -c '
import json, sys
want = sys.argv[2]
for d in json.load(open(sys.argv[1])) or []:
    f = str(d.get("file", "")).replace("/src/", "", 1)
    if f != want:
        continue
    print("%s|%s|%s|%s" % (f, d.get("line", 0), d.get("rule_id", ""), d.get("message", "")))
' "$tmp/out.json" "$f" >>"$tmp/all"
done

while IFS='|' read -r file line rule msg; do
	if grep -qxF "$file|$line|$rule" "$tmp/allowed"; then
		printf 'recorded   %s:%s %s %s\n' "$file" "$line" "$rule" "$msg"
	else
		printf 'UNRECORDED %s:%s %s %s\n' "$file" "$line" "$rule" "$msg"
		status=1
	fi
done <"$tmp/all"

if [ "$status" -ne 0 ]; then
	printf 'lint-runtimes: FAIL: findings not recorded in %s\n' "$allow" >&2
	exit 1
fi
printf 'lint-runtimes: PASS (%s finding(s), all recorded)\n' "$(wc -l <"$tmp/all" | tr -d ' ')"
