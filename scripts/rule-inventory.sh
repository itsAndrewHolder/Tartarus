#!/bin/sh
# scripts/rule-inventory.sh (CP 8.13): count where one tartarus-lint rule
# fires across the tree before a rule card lands, so the card's scope guard
# is judged on numbers, not a guess. Runs the image's tartarus-lint once per
# C file (one bounded container for the whole sweep), with each slice's own
# manifest settings (mode, env, memory, compliance), and prints one line per
# finding, then per-file and per-area totals.
#
# Usage: scripts/rule-inventory.sh RULE [--image IMAGE] [--lint PATH] [--json FILE]
#                                       [--area core|examples|runtimes|testdata|all]
#   RULE           rule ID or prefix, e.g. T-M25-D4-6 (prefix match)
#   --image IMAGE  image holding tartarus-lint (default $TARTARUS_IMAGE or tartarus:dev)
#   --lint PATH    the linter inside the image (default tartarus-lint; a dev
#                  build stage may hold it at /out/tartarus-lint)
#   --json FILE    also write the findings as a JSON list to FILE
#   --area AREA    core (core/*), examples (examples/*), runtimes (the files
#                  scripts/lint-runtimes.sh lints), all (those three, the
#                  default) or testdata (every fixture directory holding a
#                  tartarus.json, its top-level .c files only: which
#                  positive fixtures a new rule would fail)
# The include path is the analysis lane plus every core slice, a superset of
# what L1 gives one slice: good for counting, not a gate. C++ slices are
# skipped. Exit 0 when the sweep ran (whatever it found), 2 on a usage or
# tool failure.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
image=${TARTARUS_IMAGE:-tartarus:dev}
lint=tartarus-lint
json=
area=all
rule=

while [ $# -gt 0 ]; do
	case $1 in
	--image) image=${2:?--image needs a value}; shift 2 ;;
	--lint) lint=${2:?--lint needs a value}; shift 2 ;;
	--json) json=${2:?--json needs a value}; shift 2 ;;
	--area) area=${2:?--area needs a value}; shift 2 ;;
	-h | --help) sed -n '2,26p' "$0"; exit 0 ;;
	-*) printf 'rule-inventory: unknown option %s\n' "$1" >&2; exit 2 ;;
	*) [ -z "$rule" ] || { printf 'rule-inventory: one RULE only\n' >&2; exit 2; }; rule=$1; shift ;;
	esac
done
[ -n "$rule" ] || { printf 'rule-inventory: RULE is required (see --help)\n' >&2; exit 2; }
case $area in core | examples | runtimes | testdata | all) ;; *) printf 'rule-inventory: bad --area %s\n' "$area" >&2; exit 2 ;; esac
command -v jq >/dev/null || { printf 'rule-inventory: jq not found\n' >&2; exit 2; }

cd "$root"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/rule-inventory.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' HUP INT TERM

inc="-I/repo/include/lanes/analysis -I/repo/include"
for d in core/*/; do inc="$inc -I/repo/${d%/}"; done

# One shell line per file: a marker, then the linter's JSON.
: >"$tmp/cmds.sh"
slices=
depth=
case $area in
core) slices="core/*/" ;;
examples) slices="examples/*/" ;;
all) slices="core/*/ examples/*/" ;;
testdata) slices=$(find testdata -name tartarus.json -printf '%h/\n' | LC_ALL=C sort -u); depth="-maxdepth 1" ;;
esac
for d in $slices; do
	d=${d%/}
	[ -f "$d/tartarus.json" ] || continue
	fields=$(jq -r '[.concurrency // "pure", .env // "freestanding", .memory // "no_alloc", .compliance // "portable", .mode // "greenfield", (.name // "fixture")] | @tsv' "$d/tartarus.json" 2>/dev/null) || {
		# A fixture may hold a deliberately broken manifest: skip it there.
		[ "$area" = testdata ] && continue
		printf 'rule-inventory: %s/tartarus.json: jq FAILED\n' "$d" >&2
		exit 2
	}
	# shellcheck disable=SC2086
	set -- $fields
	case $4 in cxx*) continue ;; esac
	# shellcheck disable=SC2086
	for f in $(cd "$d" && find . $depth -name '*.c' | sed 's|^\./||' | LC_ALL=C sort); do
		printf "echo '### %s|%s'; %s --mode=%s --env=%s --memory=%s --slice-dir=/repo/%s --slice-name=%s --slice-mode=%s --compliance=%s /repo/%s/%s -- -std=c89 -D__NO_CTYPE -I/repo/%s %s 2>/dev/null; echo\n" \
			"$d" "$d/$f" "$lint" "$1" "$2" "$3" "$d" "$6" "$5" "$4" "$d" "$f" "$d" "$inc" >>"$tmp/cmds.sh"
	done
done
if [ "$area" = runtimes ] || [ "$area" = all ]; then
	for f in include/tartarus_runtime.c include/tartarus_rt_assert.c include/tartarus_rt_f64.c \
		include/tartarus_sync_single.c arch/dos/tartarus_dos_runtime.c arch/dos/t_dos_fault16.c \
		arch/dos/t_dos_fault32.c arch/dos/cycles.c arch/leon3/leon3_runtime.c arch/leon3/cycles.c \
		arch/kernel/t_kernel_init.c; do
		printf "echo '### .|%s'; %s --mode=pure --env=freestanding --memory=no_alloc --slice-dir=/repo --slice-name=t --slice-mode=greenfield --sized-types-header=/repo/include/lanes/analysis/tartarus_types.h --sized-types-header=/repo/include/lanes/analysis/tartarus_sys.h /repo/%s -- -std=c89 -D__NO_CTYPE -I/repo/include/lanes/analysis -I/repo/include -isystem/repo/testdata/runtime_stubs -D__interrupt= -D__far= 2>/dev/null; echo\n" \
			"$f" "$lint" "$f" >>"$tmp/cmds.sh"
	done
fi
[ -s "$tmp/cmds.sh" ] || { printf 'rule-inventory: no files to lint\n' >&2; exit 2; }

DOCKER_TIMEOUT=${DOCKER_TIMEOUT:-1800} "$here/docker-bounded.sh" run --rm --network=none --read-only \
	--label tartarus.ephemeral=true -v "$root:/repo:ro" -v "$tmp:/inv:ro" --entrypoint /bin/sh \
	"$image" /inv/cmds.sh >"$tmp/out" 2>"$tmp/err" ||
	{ printf 'rule-inventory: linter sweep FAILED\n' >&2; tail -5 "$tmp/err" >&2; exit 2; }

python3 -I - "$tmp/out" "$rule" "$json" <<'PY' || { printf 'rule-inventory: report FAILED\n' >&2; exit 2; }
import collections, json, os, sys
out, rule, json_path = sys.argv[1], sys.argv[2], sys.argv[3]
blocks, cur, buf = [], None, []
for ln in open(out, errors="replace"):
    if ln.startswith("### "):
        if cur is not None:
            blocks.append((cur, "".join(buf)))
        cur, buf = ln[4:].strip(), []
    else:
        buf.append(ln)
if cur is not None:
    blocks.append((cur, "".join(buf)))
hits, unparsed = [], []
for marker, text in blocks:
    slice_dir, path = marker.split("|", 1)
    text = text.strip()
    if not text:
        continue
    try:
        found = json.loads(text) or []
    except ValueError:
        unparsed.append(path)
        continue
    seen = set()
    for d in found:
        if not str(d.get("rule_id", "")).startswith(rule):
            continue
        # tartarus-lint names a file relative to --slice-dir.
        f = str(d.get("file", ""))
        f = f[len("/repo/"):] if f.startswith("/repo/") else os.path.normpath(os.path.join(slice_dir, f))
        key = (f, d.get("line", 0), d.get("rule_id"), d.get("message", ""))
        if key in seen:
            continue
        seen.add(key)
        hits.append({"file": f, "line": d.get("line", 0), "rule_id": d.get("rule_id"),
                     "message": d.get("message", "")})
hits.sort(key=lambda h: (h["file"], h["line"]))
for h in hits:
    print("%s:%s %s %s" % (h["file"], h["line"], h["rule_id"], h["message"]))
per_file = collections.Counter(h["file"] for h in hits)
per_area = collections.Counter("/".join(h["file"].split("/")[:2]) for h in hits)
print("\nper file:")
for f, n in sorted(per_file.items()):
    print("  %4d  %s" % (n, f))
print("per area:")
for a, n in sorted(per_area.items()):
    print("  %4d  %s" % (n, a))
print("rule-inventory: %s: %d finding(s) in %d file(s), %d file(s) linted, %d unparsed%s" % (
    rule, len(hits), len(per_file), len(blocks), len(unparsed),
    (": " + ", ".join(unparsed)) if unparsed else ""))
if json_path:
    with open(json_path, "w") as fh:
        json.dump(hits, fh, indent=1)
        fh.write("\n")
PY
