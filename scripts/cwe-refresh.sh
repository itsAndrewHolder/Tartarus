#!/bin/sh
# Verify or refresh docs/cwe/cwe-ids.json, Tartarus's facts-only CWE reference
# (CP 8.17). CWE is handled exactly like MISRA C:2025: the source stays with
# its owner and the repository holds only facts and Tartarus's own words.
#
#   - The pinned release is one local copy outside every repository,
#     ~/Documents/CWE/cwec_v<version>.xml.zip (like the licensed MISRA PDF in
#     ~/Documents/PDFs), and its SHA-256 is pinned in the facts file. It is
#     read into memory only: never extracted to disk, printed, or given to a
#     subagent. The network is used only when the local copy is missing.
#   - Stored per id: kind, abstraction, status and MITRE's mapping-usage verdict
#     (facts), plus a one-line summary written in Tartarus's own words.
#   - Only the ids Tartarus uses are kept: those in docs/misra/c2025-cwe.json
#     and docs/cwe/tartarus-cwe.json, the current Top 25 and the
#     memory-safety grouping.
#   - Every summary is compared with MITRE's own name for the id; a copy or a
#     near copy fails. Failures print the id and a score, never MITRE's text.
#   - Like the MISRA headline deny list (internal/misra/testdata/deny.sha256),
#     internal/cwe/testdata/deny.sha256 holds only truncated SHA-256 hashes of
#     the names' four-word windows (names of four or more words; shorter
#     names are everyday vocabulary and stay covered by the live check), so offline tests can prove no generated doc or
#     summary repeats a MITRE name without the repository holding the names.
#
# Usage:
#   scripts/cwe-refresh.sh             # check: facts, lists and summaries vs the pinned release
#   scripts/cwe-refresh.sh --write     # refresh facts and lists in place (summaries are kept;
#                                      # new ids get an empty summary to write by hand)
#   scripts/cwe-refresh.sh --version 5.1 --write   # move the pin (downloads 5.1
#                                      # into ~/Documents/CWE and pins its hash)
# CWE_LOCAL_DIR overrides ~/Documents/CWE.
set -eu
cd "$(dirname "$0")/.."
OUT=docs/cwe/cwe-ids.json
MODE=check
VERSION=""
while [ $# -gt 0 ]; do
	case "$1" in
	--write) MODE=write ;;
	--version)
		[ $# -ge 2 ] || { echo "cwe-refresh: --version needs a value" >&2; exit 2; }
		case "$2" in -*) echo "cwe-refresh: --version needs a value, got $2" >&2; exit 2 ;; esac
		VERSION="$2"; shift ;;
	*) echo "cwe-refresh: unknown argument $1" >&2; exit 2 ;;
	esac
	shift
done
if [ -z "$VERSION" ]; then
	VERSION=$(python3 -I -c 'import json,sys; print(json.load(open(sys.argv[1]))["cwe_version"])' "$OUT") || {
		echo "cwe-refresh: no pinned version in $OUT; pass --version" >&2; exit 2; }
fi
case "$VERSION" in
*[!0-9.]*|"") echo "cwe-refresh: bad version $VERSION" >&2; exit 2 ;;
esac
PY=$(cat <<'PYEOF'
import hashlib, io, json, os, re, sys, zipfile
import xml.etree.ElementTree as ET
mode, out_path, zip_sha = sys.argv[1], sys.argv[2], sys.argv[3]
NS = "{http://cwe.mitre.org/cwe-8}"
TOP25_VIEW, TOP25_YEAR = "1435", 2025   # move with the pin when MITRE publishes a newer list
MEMORY_GROUPING = "1399"
data = sys.stdin.buffer.read()
with zipfile.ZipFile(io.BytesIO(data)) as z:
    names = sorted(n for n in z.namelist() if re.match(r"^cwec_v[0-9.]+\.xml$", n))
    if len(names) != 1:
        sys.exit("cwe-refresh: expected exactly one cwec_v*.xml inside the zip, found %d" % len(names))
    root = ET.fromstring(z.read(names[0]))
facts, mitre_names = {}, {}
for kind, tag in (("weakness", "Weakness"), ("grouping", "Grouping"), ("view", "View")):
    for el in root.iter(NS + tag):
        a = el.attrib
        if not a.get("ID"):
            sys.exit("cwe-refresh: a %s element has no ID in this release" % tag)
        u = el.find(NS + "Mapping_Notes/" + NS + "Usage")
        f = {"kind": kind}
        if kind == "weakness":
            f["abstraction"] = a.get("Abstraction", "")
        f["status"] = a.get("Status", "")
        f["usage"] = u.text.strip() if u is not None and u.text else ""
        facts["CWE-" + a["ID"]] = f
        mitre_names["CWE-" + a["ID"]] = a.get("Name", "")

def members(gid):
    for el in root.iter():
        if el.tag in (NS + "View", NS + "Grouping") and el.attrib.get("ID") == gid:
            ids = [m.attrib["CWE_ID"] for m in el.iter(NS + "Has_Member")]
            if ids:
                return ids
    return [w.attrib["ID"] for w in root.iter(NS + "Weakness")
            for r in w.iter(NS + "Member_Of") if r.attrib.get("CWE_ID") == gid]

top25 = ["CWE-" + i for i in members(TOP25_VIEW)]
memsafe = ["CWE-" + i for i in sorted(set(members(MEMORY_GROUPING)), key=int)]
if len(top25) != 25 or not memsafe:
    sys.exit("cwe-refresh: Top 25 or memory-safety list not found in this release")
# A newer Top 25 must be adopted deliberately: find the newest Top 25 view by
# the year in its title (read in memory; only the year and id are printed).
newest, newest_view = TOP25_YEAR, TOP25_VIEW
for v in root.iter(NS + "View"):
    m = re.search(r"\b(20[0-9]{2}) CWE Top 25\b", v.attrib.get("Name", ""))
    if m and int(m.group(1)) > newest:
        newest, newest_view = int(m.group(1)), v.attrib["ID"]
if newest != TOP25_YEAR:
    sys.exit("cwe-refresh: CWE %s has a %d Top 25 (view %s); update TOP25_VIEW and TOP25_YEAR here" % (root.attrib["Version"], newest, newest_view))

def referenced():
    ids = set()
    for e in json.load(open("docs/misra/c2025-cwe.json")):
        ids.update(e["cwe"])
    t = json.load(open("docs/cwe/tartarus-cwe.json"))
    for k in ("claims", "candidates"):
        ids.update(e["cwe"] for e in t.get(k, []))
    return ids

STOP = set("a an the of to in on for or and with by from is are be as at its it that this into via than not no".split())
def words(s):
    return [w for w in re.findall(r"[a-z0-9]+", s.lower()) if w not in STOP]

def too_close(summary, name):
    s, n = words(summary), words(name)
    if not s or not n:
        return 0.0
    if " ".join(n) in " ".join(s) and len(n) >= 3:
        return 1.0
    a, b = set(s), set(n)
    return len(a & b) / len(a | b)

old = json.load(open(out_path)) if os.path.exists(out_path) else {"entries": []}
if mode != "write" and old.get("cwe_zip_sha256") not in (None, zip_sha):
    sys.exit("cwe-refresh: local CWE copy does not match the pinned SHA-256; restore the pinned release or move the pin with --write")
old_by = {e["id"]: e for e in old.get("entries", [])}
need = referenced() | set(top25) | set(memsafe)
problems = []
for i in sorted(need, key=lambda x: int(x[4:])):
    if i not in facts:
        problems.append("%s: not in CWE %s" % (i, root.attrib["Version"]))
entries = []
for i in sorted(need, key=lambda x: int(x[4:])):
    if i not in facts:
        continue
    e = {"id": i}
    e.update(facts[i])
    e["summary"] = old_by.get(i, {}).get("summary", "")
    entries.append(e)
doc = {
    "schema": 1,
    "cwe_version": root.attrib["Version"],
    "cwe_date": root.attrib["Date"],
    "cwe_zip_sha256": zip_sha,
    "note": "Facts and Tartarus's own one-line summaries only, the same method as docs/misra: no MITRE names, descriptions or catalogue text (scripts/cwe-refresh.sh checks summaries against MITRE's names in memory).",
    "top25": {"year": TOP25_YEAR, "ids": top25},
    "memory_safety": {"ids": memsafe},
    "entries": entries,
}
for e in entries:
    if not e["summary"]:
        problems.append("%s: summary missing (write one in Tartarus's own words)" % e["id"])
        continue
    if not mitre_names[e["id"]]:
        problems.append("%s: has no name in this release; cannot check the summary" % e["id"])
        continue
    score = too_close(e["summary"], mitre_names[e["id"]])
    if score >= 0.5:
        problems.append("%s: summary too close to MITRE's name (overlap %.2f); reword it" % (e["id"], score))

def render(d):
    head = json.dumps({k: v for k, v in d.items() if k != "entries"}, indent=1, ensure_ascii=False)
    body = ",\n".join("  " + json.dumps(e, ensure_ascii=False) for e in d["entries"])
    return head[:-2] + ',\n "entries": [\n' + body + "\n ]\n}\n"

DENY = "internal/cwe/testdata/deny.sha256"
def norm(s):
    return re.sub(r"[^a-z0-9]+", " ", s.lower()).split()
deny = set()
for e in entries:
    # Short names ("double free") are everyday vocabulary, as MISRA's guard
    # skips short headlines; only four-word windows of longer names count,
    # taken both with and without stopwords (the live check above ignores
    # stopwords, so the offline guard must catch a name with them dropped).
    n = 4
    for w in (norm(mitre_names[e["id"]]), words(mitre_names[e["id"]])):
        for i in range(0, len(w) - n + 1):
            deny.add("%d:%s" % (n, hashlib.sha256(" ".join(w[i:i + n]).encode()).hexdigest()[:16]))
deny_text = ("# Truncated SHA-256 hashes of word windows of MITRE's CWE names for the ids in\n"
             "# docs/cwe/cwe-ids.json (CWE %s), with and without stopwords (list in\n"
             "# scripts/cwe-refresh.sh and internal/cwe/deny_test.go). Format: <window size>:<hash>. Generated by\n"
             "# scripts/cwe-refresh.sh --write; holds no CWE text.\n" % doc["cwe_version"]
             + "".join(h + "\n" for h in sorted(deny)))
new_text = render(doc)
if mode == "write":
    open(out_path, "w", encoding="utf-8").write(new_text)
    open(DENY, "w").write(deny_text)
    print("cwe-refresh: wrote %s and %s (CWE %s, %d ids)%s" % (out_path, DENY, doc["cwe_version"], len(entries),
          "; fix the problems below, then run the check" if problems else ""))
else:
    cur = open(out_path, encoding="utf-8").read() if os.path.exists(out_path) else ""
    cur_deny = open(DENY).read() if os.path.exists(DENY) else ""
    if cur_deny != deny_text:
        problems.append("%s: differs from the names of CWE %s; rerun with --write" % (DENY, doc["cwe_version"]))
    if cur != new_text:
        problems.append("%s: facts or id set differ from CWE %s; rerun with --write and review the diff" % (out_path, doc["cwe_version"]))
for p in problems:
    print("cwe-refresh: " + p, file=sys.stderr)
if problems:
    sys.exit(1)
if mode != "write":
    print("cwe-refresh: OK (CWE %s, %d ids; summaries are Tartarus's own)" % (doc["cwe_version"], len(entries)))
PYEOF
)
LOCAL_DIR=${CWE_LOCAL_DIR:-$HOME/Documents/CWE}
LOCAL="$LOCAL_DIR/cwec_v${VERSION}.xml.zip"
if [ ! -f "$LOCAL" ]; then
	mkdir -p "$LOCAL_DIR"
	curl -sSfL --proto '=https' --retry 2 --max-time 300 -o "$LOCAL.part" "https://cwe.mitre.org/data/xml/cwec_v${VERSION}.xml.zip" || {
		rm -f "$LOCAL.part"; echo "cwe-refresh: download of CWE $VERSION FAILED" >&2; exit 1; }
	mv "$LOCAL.part" "$LOCAL" || { rm -f "$LOCAL.part"; echo "cwe-refresh: cannot install $LOCAL" >&2; exit 1; }
	# Trust on first use: MITRE publishes no hash, so the first download's
	# SHA-256 becomes the pin and every later check proves the copy unchanged.
	echo "cwe-refresh: saved CWE $VERSION to $LOCAL"
fi
ZIP_SHA=$(sha256sum "$LOCAL" | cut -d' ' -f1)
python3 -I -c "$PY" "$MODE" "$OUT" "$ZIP_SHA" < "$LOCAL" || { echo "cwe-refresh: FAILED" >&2; exit 1; }
