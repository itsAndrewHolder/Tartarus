#!/bin/sh
# scripts/lint-runtimes.sh (CP 0.13, CP 2.12): run the image's tartarus-lint
# over the runtime sources that L1 never sees (it only lints slice sources),
# and the Cppcheck MISRA addon (as L1-cppcheck-misra runs it) over those
# runtimes, the two C CLIs and the shared include/ headers, in bounded Docker.
# Fails on any finding not recorded in docs/misra/own-findings.json, and on a
# recorded tool entry that no longer matches a finding (shrink-only upkeep).
#
# CP 3.5: also runs the T-L1-ASM-* isolation checks over every assembly file
# under arch/ (go test -run TestRuntimeAsmIsolation; arch/leon3/crt0.S, the
# startup file and trap table, is the one named exception).
#
# Usage: scripts/lint-runtimes.sh [--dir DIR] [--image IMAGE]
#   default files: include/tartarus_runtime.c include/tartarus_rt_assert.c include/tartarus_rt_f64.c include/tartarus_sync_single.c
#                  arch/dos/tartarus_dos_runtime.c arch/dos/t_dos_fault16.c
#                  arch/dos/t_dos_fault32.c arch/dos/cycles.c arch/dos/t_rt_port.c arch/leon3/leon3_runtime.c
#                  arch/leon3/cycles.c arch/kernel/t_kernel_init.c
#   --dir DIR      lint every *.c directly under DIR instead (fixtures)
# A finding is "recorded" when own-findings.json has an entry with the same
# file, line, guideline (MISRA C:2025, or the tartarus-lint rule ID) and tool.
# --dir mode checks tartarus-lint only and has no recorded findings.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
image=${TARTARUS_IMAGE:-tartarus:dev}
dir=

while [ $# -gt 0 ]; do
	case $1 in
	--dir) dir=${2:?--dir needs a value}; shift 2 ;;
	--image) image=${2:?--image needs a value}; shift 2 ;;
	-h | --help) sed -n '2,20p' "$0"; exit 0 ;;
	*) printf 'lint-runtimes: unknown argument %s\n' "$1" >&2; exit 2 ;;
	esac
done

cd "$root"
if [ -n "$dir" ]; then
	[ -d "$dir" ] || { printf 'lint-runtimes: no such dir %s\n' "$dir" >&2; exit 2; }
	files=$(find "$dir" -maxdepth 1 -name '*.c' | LC_ALL=C sort)
else
	files="include/tartarus_runtime.c include/tartarus_rt_assert.c include/tartarus_rt_f64.c include/tartarus_sync_single.c arch/dos/tartarus_dos_runtime.c arch/dos/t_dos_fault16.c arch/dos/t_dos_fault32.c arch/dos/cycles.c arch/dos/t_rt_port.c arch/dos/t_dos_irq.c arch/leon3/leon3_runtime.c arch/leon3/cycles.c arch/kernel/t_kernel_init.c"
fi
[ -n "$files" ] || { printf 'lint-runtimes: no .c files to lint\n' >&2; exit 2; }

allow=docs/misra/own-findings.json
tmp=$(mktemp -d "${TMPDIR:-/tmp}/lint-runtimes.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' HUP INT TERM

status=0
: >"$tmp/all"
for f in $files; do
	# The single-quoted -c script runs inside the container, so its $vars are
	# meant to expand there, not here.
	# shellcheck disable=SC2016
	# One file per tartarus-lint run, as a pure/freestanding/no_alloc unit; the
	# stub dir only satisfies the DOS files' Watcom includes (dos.h, conio.h);
	# -D__interrupt= -D__far= strip the two Watcom keywords for the host parse.
	# The analysis lane's generated headers come first, as for slice L1 (CP 8.14):
	# its single sync backend matches tartarus_sync_single.c, which the host
	# fallback copy (pthreads mutex storage) left unparseable before.
	rc=0
	DOCKER_TIMEOUT=${DOCKER_TIMEOUT:-600} "$here/docker-bounded.sh" run --rm \
		--network=none --read-only --tmpfs /tmp --label tartarus.ephemeral=true \
		-v "$root:/src:ro" -w /src --entrypoint /bin/sh "$image" -c '
		res=$(clang-20 -print-resource-dir 2>/dev/null || true)
		set -- --mode=pure --env=freestanding --memory=no_alloc --outdir=/tmp \
			--slice-dir=/src --slice-name=t --slice-mode=greenfield \
			--sized-types-header=/src/include/lanes/analysis/tartarus_types.h \
			--sized-types-header=/src/include/lanes/analysis/tartarus_sys.h "$1" -- -std=c89 -D__NO_CTYPE
		[ -n "$res" ] && set -- "$@" "-resource-dir=$res"
		rc=0
		tartarus-lint "$@" -I/src/include/lanes/analysis -I/src/include -isystem/src/testdata/runtime_stubs -D__interrupt= -D__far= || rc=$?
		cat /tmp/judged.json || exit 3
		exit "$rc"' sh "$f" \
		>"$tmp/out.json" 2>"$tmp/err" || rc=$?
	# tartarus-lint prints a list, also an empty one, and exits 1 when the list
	# has an error; judged.json, which follows it, names the file. Anything else
	# says nothing about the file (CP 9.13h).
	if [ "$rc" -gt 1 ] || [ ! -s "$tmp/out.json" ]; then
		printf 'lint-runtimes: %s: tartarus-lint gave no answer (exit %s)\n' "$f" "$rc" >&2
		cat "$tmp/out.json" "$tmp/err" >&2
		exit 2
	fi
	if ! python3 -I -c '
import json, sys
text = open(sys.argv[1]).read().strip()
found, end = json.JSONDecoder().raw_decode(text)
judged = json.loads(text[end:])["judged"]
assert "/src/" + sys.argv[3] in judged or sys.argv[3] in judged
json.dump(found, open(sys.argv[1], "w"))
assert isinstance(found, list) and all(isinstance(d, dict) and d["file"] and d["rule_id"] for d in found)
assert any(d["severity"] == "error" for d in found) == (sys.argv[2] == "1")' "$tmp/out.json" "$rc" "$f" 2>/dev/null; then
		printf 'lint-runtimes: %s: tartarus-lint did not return a list of findings about it that fits its exit %s\n' "$f" "$rc" >&2
		cat "$tmp/out.json" "$tmp/err" >&2
		exit 2
	fi
	# Keep only findings in the linted file: the shared include/ headers are
	# linted with every slice by L1, and the dos.h stub is never shipped.
	python3 -I -c '
import json, sys
want = sys.argv[2]
for d in json.load(open(sys.argv[1])):
    f = str(d.get("file", "")).replace("/src/", "", 1)
    if f != want:
        continue
    print("%s|%s|%s|%s" % (f, d.get("line", 0), d.get("rule_id", ""), d.get("message", "")))
' "$tmp/out.json" "$f" >>"$tmp/all"
done

# Cppcheck MISRA addon (CP 2.12): same flags as runL1Cppcheck, one file per
# run, with the header directories of every slice the CLI files include
# (CP 8.21: without them each call into t_json, t_host and the others read
# as an implicit declaration, Rule 17.3); the misra-findings subcommand applies the gate's own parser (rekeying,
# GRP Disapplication, 8.7 scoped to include/tartarus.h exports) and judges
# Rule 2.3 on a type a public header declares against the whole tree: each
# run sees one translation unit, and the slices use types no runtime does.
: >"$tmp/misra"
if [ -z "$dir" ]; then
	tartarus=${TARTARUS_BIN:-$root/bin/tartarus}
	[ -x "$tartarus" ] || { printf 'lint-runtimes: %s not built (make build)\n' "$tartarus" >&2; exit 2; }
	for f in $files tools/tartarus-core/main.c core/t_cscan/cli/cscan_main.c; do
		rc=0
		# shellcheck disable=SC2016
		DOCKER_TIMEOUT=${DOCKER_TIMEOUT:-600} "$here/docker-bounded.sh" run --rm \
			--network=none --read-only --tmpfs /tmp --label tartarus.ephemeral=true \
			-v "$root:/src:ro" -w /src --entrypoint /bin/sh "$image" -c '
			b=$(mktemp -d)
			cppcheck --cppcheck-build-dir="$b" --std=c89 \
				--enable=warning,style,performance,portability --addon=misra \
				--xml --xml-version=2 -I/src/include/lanes/analysis -I/src/include -I/src/testdata/runtime_stubs \
				-I/src/core/t_cscan -I/src/core/t_json -I/src/core/t_host -I/src/core/t_os \
				-I/src/core/t_u64 -I/src/core/t_f64 -I/src/core/t_sha256 -I/src/core/t_diff -I/src/core/t_lock \
				-D__interrupt= -D__far= "$1" 2>&1 >/dev/null' sh "$f" \
			>"$tmp/cppcheck.xml" || rc=$?
		if [ "$rc" -ne 0 ] || ! grep -q '</results>' "$tmp/cppcheck.xml"; then
			printf 'lint-runtimes: %s: cppcheck gave no answer (exit %s)\n' "$f" "$rc" >&2
			cat "$tmp/cppcheck.xml" >&2
			exit 2
		fi
		if grep -q 'id="internalError"' "$tmp/cppcheck.xml"; then
			printf 'lint-runtimes: %s: cppcheck internalError (addon did not run)\n' "$f" >&2
			exit 2
		fi
		# 8.7 is disapplied for the exports of the public headers the runtimes
		# implement (CP 6.10c: t_rt_write/t_rt_trap and the cycle counter are
		# C on some lanes, called from other translation units).
		if ! "$tartarus" misra-findings --root "$root" \
			--header include/tartarus.h,include/tartarus_rt_asm.h,include/tartarus_cycles.h <"$tmp/cppcheck.xml" >"$tmp/read"; then
			printf 'lint-runtimes: %s: the answer of cppcheck cannot be read\n' "$f" >&2
			exit 2
		fi
		awk -F'|' -v f="$f" '$1 == f || $1 ~ /^include\/.*\.h$/ { print $1 "|" $2 "|" $3 "|cppcheck" }' "$tmp/read" >>"$tmp/misra"
	done
fi
sort -u "$tmp/misra" >"$tmp/misra.u"
awk -F'|' '{ print $1 "|" $2 "|" $3 "|tartarus-lint|" $4 }' "$tmp/all" >>"$tmp/misra.u"

python3 -I - "$tmp/misra.u" "$allow" "$dir" <<'PY' || status=1
import json, sys
found_path, allow_path, dirmode = sys.argv[1], sys.argv[2], sys.argv[3]
entries = []
if not dirmode:
    entries = [e for e in json.load(open(allow_path))["entries"]
               if e["tool_or_manual"] in ("cppcheck", "tartarus-lint")]
recorded = {(e["file"], str(e["line"]), e["guideline"], e["tool_or_manual"]) for e in entries}
seen, bad = set(), False
for ln in open(found_path):
    parts = ln.rstrip("\n").split("|", 4)
    key = tuple(parts[:4])
    msg = parts[4] if len(parts) > 4 else ""
    seen.add(key)
    if key in recorded:
        print("recorded   %s:%s %s (%s) %s" % (key + (msg,)))
    else:
        print("UNRECORDED %s:%s %s (%s) %s" % (key + (msg,)))
        bad = True
for key in sorted(recorded - seen):
    print("STALE      %s:%s %s (%s): no longer found; delete the entry" % key)
    bad = True
print("lint-runtimes: %d finding(s), %d recorded tool entr(ies)" % (len(seen), len(recorded)))
sys.exit(1 if bad else 0)
PY

if [ "$status" -ne 0 ]; then
	printf 'lint-runtimes: FAIL: findings and %s disagree\n' "$allow" >&2
	exit 1
fi
if [ -z "$dir" ]; then
	if ! go test ./internal/gates -run '^TestRuntimeAsmIsolation$' -count=1 >"$tmp/asm" 2>&1; then
		cat "$tmp/asm" >&2
		printf 'lint-runtimes: FAIL: arch/ assembly breaks the T-L1-ASM-* isolation rules\n' >&2
		exit 1
	fi
	printf 'lint-runtimes: arch/ assembly passes the T-L1-ASM-* isolation checks\n'
fi
printf 'lint-runtimes: PASS (all findings recorded, no stale entries)\n'
