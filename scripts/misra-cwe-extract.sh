#!/bin/sh
# Re-derive docs/misra/c2025-cwe.json from the owner's copy of MISRA C:2025
# Addendum 5 (CWE coverage) and compare (CP 8.17). The Addendum is licensed
# text: it is read with pdftotext to a pipe only, and this script prints and
# stores numbers only (guideline ids and CWE ids), never its prose.
#
# Usage:
#   scripts/misra-cwe-extract.sh [path/to/MISRA-C-2025-ADD5.pdf]           # check
#   scripts/misra-cwe-extract.sh --write [path/to/MISRA-C-2025-ADD5.pdf]   # rewrite the pairs
# Default path: ~/Documents/PDFs/MISRA-C-2025-ADD5.pdf. The mapping table is
# found by its CWE rows; the guideline column's shorthand (R.x.y, D.x.y,
# ranges like R.11.1-6, lists like R.21.6/21.17) is expanded, and every
# guideline must be a C90 guideline of docs/misra/c2025-table.json.
set -eu
cd "$(dirname "$0")/.."
MODE=check
if [ "${1:-}" = "--write" ]; then MODE=write; shift; fi
PDF=${1:-$HOME/Documents/PDFs/MISRA-C-2025-ADD5.pdf}
[ -f "$PDF" ] || { echo "misra-cwe-extract: $PDF not found" >&2; exit 2; }
command -v pdftotext >/dev/null || { echo "misra-cwe-extract: pdftotext missing" >&2; exit 2; }
PY=$(cat <<'PYEOF'
import collections, json, os, re, sys
mode, out = sys.argv[1], "docs/misra/c2025-cwe.json"
if mode != "write" and not os.path.exists(out):
    sys.exit("misra-cwe-extract: %s missing; run with --write" % out)
known = {g["id"] for g in json.load(open("docs/misra/c2025-table.json"))["guidelines"] if g["applies_to"]["c90"]}
row = re.compile(r"^(CWE-\d+)\s+\S+\s+(.+?)\s{2,}(Collection|Implicit|Explicit|Restrictive|Partial/Restrictive|Partial)\s")
by, nrows, errs = collections.defaultdict(set), 0, []
for line in sys.stdin:
    m = row.match(line.strip())
    if not m:
        continue
    nrows += 1
    cwe, expr = "CWE-%d" % int(m.group(1)[4:]), m.group(2).strip()
    if expr == "Aggregate":
        continue
    for part in expr.split("+"):
        part = part.strip()
        pm = re.match(r"^([RD])\.?(.*)$", part)
        if not pm:
            errs.append("unparsed guideline expression in the %s row" % cwe); continue
        kind = "Rule" if pm.group(1) == "R" else "Dir"
        for item in pm.group(2).split("/"):
            item = re.sub(r"^[RD]\.?", "", item.strip())
            rm = re.match(r"^(\d+)\.(\d+)(?:-(\d+))?$", item)
            if not rm:
                errs.append("unparsed guideline item in the %s row" % cwe); continue
            for n in range(int(rm.group(2)), int(rm.group(3) or rm.group(2)) + 1):
                g = "%s %s.%d" % (kind, rm.group(1), n)
                if g not in known:
                    errs.append("%s (%s row) is not a C90 guideline" % (g, cwe))
                by[g].add(cwe)
if nrows == 0:
    errs.append("no CWE rows found; is this the Addendum 5 PDF?")
for e in errs:
    print("misra-cwe-extract: " + e, file=sys.stderr)
if errs:
    sys.exit(1)
key = lambda g: (g.startswith("Rule"), [int(x) for x in g.split()[1].split(".")])
rows = [{"guideline": g, "cwe": sorted(by[g], key=lambda c: int(c[4:]))} for g in sorted(by, key=key)]
text = json.dumps(rows, indent=1) + "\n"
pairs = sum(len(r["cwe"]) for r in rows)
if mode == "write":
    open(out, "w").write(text)
    print("misra-cwe-extract: wrote %s (%d CWE rows, %d guidelines, %d pairs)" % (out, nrows, len(rows), pairs))
elif open(out).read() == text:
    print("misra-cwe-extract: OK (%d CWE rows, %d guidelines, %d pairs match %s)" % (nrows, len(rows), pairs, out))
else:
    old = {r["guideline"]: set(r["cwe"]) for r in json.load(open(out))}
    for g in sorted(set(old) | set(by), key=key):
        a, b = old.get(g, set()), by.get(g, set())
        if a != b:
            print("misra-cwe-extract: %s: stored %s, Addendum %s" % (g, sorted(a - b) or "-", sorted(b - a) or "-"), file=sys.stderr)
    sys.exit(1)
PYEOF
)
# The licensed text stays in this shell's memory only (no temporary file), so
# a pdftotext failure is caught on its own.
TXT=$(pdftotext -layout "$PDF" -) || { echo "misra-cwe-extract: pdftotext could not read $PDF" >&2; exit 1; }
printf '%s\n' "$TXT" | python3 -I -c "$PY" "$MODE" || { echo "misra-cwe-extract: FAILED" >&2; exit 1; }
