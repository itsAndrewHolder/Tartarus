#!/bin/sh
# scripts/check-shrink-only.sh (CP 2.12): fail if a JSON findings list gained
# an entry compared with its version at a base ref. Entries are counted per
# (guideline, file, note); a count may fall or stay, never rise. Line numbers
# are not part of the key, so moving a finding is not growth.
#
# Usage: scripts/check-shrink-only.sh FILE [BASE_REF]
#   BASE_REF defaults to the first of origin/main, HEAD whose tree has FILE
#   (a list that exists at neither ref is new and passes).
set -eu

file=${1:?usage: check-shrink-only.sh FILE [BASE_REF]}
[ -f "$file" ] || { printf 'check-shrink-only: no such file %s\n' "$file" >&2; exit 2; }
root=$(git rev-parse --show-toplevel)
rel=$(cd "$(dirname "$file")" && pwd)/$(basename "$file")
rel=${rel#"$root"/}
case $rel in
/*) printf 'check-shrink-only: %s is outside the repository %s\n' "$file" "$root" >&2; exit 2 ;;
esac

tmp=$(mktemp -d "${TMPDIR:-/tmp}/shrink-only.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

base=
for ref in ${2:-origin/main HEAD}; do
	if git -C "$root" cat-file -e "$ref:$rel" 2>/dev/null; then
		base=$ref
		break
	fi
done
if [ -z "$base" ]; then
	printf 'check-shrink-only: %s is new (no base version); PASS\n' "$rel"
	exit 0
fi
git -C "$root" show "$base:$rel" >"$tmp/base.json"

python3 -I - "$tmp/base.json" "$file" "$base" <<'PY'
import collections, json, sys
def counts(path):
    c = collections.Counter()
    for e in json.load(open(path))["entries"]:
        c[(e.get("guideline", ""), e.get("file", ""), e.get("note", ""))] += 1
    return c
base, cur = counts(sys.argv[1]), counts(sys.argv[2])
grew = [(k, base[k], n) for k, n in sorted(cur.items()) if n > base[k]]
for (g, f, note), was, now in grew:
    print("GREW %s %s (%s): %d -> %d" % (g, f, note, was, now))
if grew:
    print("check-shrink-only: FAIL: %s may only shrink against %s" % (sys.argv[2], sys.argv[3]))
    sys.exit(1)
print("check-shrink-only: PASS (%d entries, base %s had %d)" % (sum(cur.values()), sys.argv[3], sum(base.values())))
PY
