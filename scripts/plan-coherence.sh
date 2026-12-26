#!/usr/bin/env bash
# scripts/plan-coherence.sh (CP 8.21g): every known bug class has a catcher in or
# before the gate release (v0.4.1) or an exception Andrew ruled on, and every
# scheduled item has exactly one home in the plan. Every open card serves a step
# of the path to OlympOS, and every step has what it needs (CP 9.13d).
#
# Usage:
#   scripts/plan-coherence.sh [--root <dir>]   check (exit 0 = pass, 1 = fail)
#   scripts/plan-coherence.sh --write-md        regenerate docs/bug-classes.md
#                                               and docs/path.md
#   scripts/plan-coherence.sh --self-test       seeded defects are each caught
#   scripts/plan-coherence.sh --fixture <dir>   write a clean fixture into <dir>
#                                               (for other scripts' tests)
#
# Reads <root>/docs/bug-classes.json and <root>/docs/path.json and prints one
# line per finding:
#   FAIL <check>: <detail>
# then "plan-coherence: pass (...)" or "plan-coherence: FAIL (<n> findings)".
#
# Checks:
#   schema      ids unique; every referenced item, decision, axis and release
#               exists; every item's home path exists
#   anchor      each decision's anchor text occurs in its source file, and a
#               source row marked "Superseded" is recorded as superseded
#   no-catcher  a class has no catcher (status exists or planned) landing in
#               or before gate_release, and no exception
#   dropped     an item with the status "dropped" has no decision, or another
#               item comes after it; it catches nothing and delivers nothing
#   dependency  an item that needs a class lands before the class's first
#               catcher; an item lands before an item it comes "after"
#   superseded  an item placement or an exception cites a superseded decision
#   double-home two items share a name; or a plan-file sentence (a table row
#               is one sentence) names an item together with a release or
#               wave other than the item's home, with no marker word
#               ("moved", "Superseded", "Kept", ...) saying it is a pointer
#   stale       a plan-file sentence still carries a superseded phrase (the
#               C89 host port, the after-Go-retirement hold) with no marker
#   risk        every design risk (for example a proof-latency cliff) has an
#               owner item that lands by the risk's deadline
#   spine       the release spine rows appear in order in the spine source
#   md          docs/bug-classes.md and docs/path.md are the generated views
#
# Checks on the path (docs/path.json) and the card files it names. A card says
# what it serves in its field table: "| Serves | E2; olympos-poc.switch: why |",
# the exit criterion, the step and the need of that step. "none" in place of the
# step needs a ruling in the reason: "(Andrew, YYYY-MM-DD)".
#   path        path.json is well formed; steps are in order; sources exist
#   card-home   an open card has no Serves row, or says "none" with no ruling
#   home        a card names a criterion, step or need that does not exist
#   undelivered a step needs something that no card, item, draft row or earlier
#               step gives it
#   deliverer   a "from" entry of a need does not exist, was dropped, moved or is
#               only a candidate, or lands after the step that needs it
#   item-status an item "card:<id>", or one that names its "card", is "exists"
#               while that card is open or moved, or "planned" while it is done
#   moved       a card with the status "moved" (CP 9.13i) has no item that names
#               it with the key "card", or two; or its item has no decision; or
#               the item's home belongs to another release, does not name the
#               card, or says only that the card went elsewhere
#   unplaced    a plan file names a gate or lane ("L3-xtensa") that neither
#               internal/gates nor an item knows
#   criterion   an exit criterion of plan.md is served by no open card, and "met"
#               in docs/path.json names no finished card for it
#   guideline   a MISRA guideline that docs/misra/coverage.json does not call
#               enforced or disapplied is not named in the "| Guidelines |" row
#               of exactly one open card, or such a row names an unknown one
#   cite        an open card names a path that does not exist and that no open
#               card says is *(new)*, or cites a line number: lines move, so a
#               card names the function or the type
set -uo pipefail

ROOT=""
MODE=check
while [ $# -gt 0 ]; do
	case "$1" in
	--root) ROOT="${2:?--root needs a directory}"; shift 2 ;;
	--write-md) MODE=write-md; shift ;;
	--self-test) MODE=self-test; shift ;;
	--fixture) MODE=fixture; FIXDIR="${2:?--fixture needs a directory}"; shift 2 ;;
	-h | --help) sed -n '2,/^set -uo/{/^#/p}' "$0"; exit 0 ;;
	*) echo "plan-coherence: unknown argument: $1" >&2; exit 2 ;;
	esac
done
SELF="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$(basename "${BASH_SOURCE[0]}")"
[ -n "$ROOT" ] || ROOT="$(cd "$(dirname "$SELF")/.." && pwd)"
JSON="$ROOT/docs/bug-classes.json"
MD="$ROOT/docs/bug-classes.md"
PATHMD="$ROOT/docs/path.md"

command -v jq >/dev/null 2>&1 || { echo "plan-coherence: jq not found" >&2; exit 2; }
command -v python3 >/dev/null 2>&1 || { echo "plan-coherence: python3 not found" >&2; exit 2; }

# path_tool check|md reads docs/path.json with the cards, the index and the bug
# class table. "check" prints FAIL lines and then "PATH <counts>"; "md" prints the
# Markdown view. Exit 0 unless it cannot run.
path_tool() {
	python3 -I - "$1" "$ROOT" <<'PY'
import fnmatch, json, os, re, sys
from pathlib import Path

mode, root = sys.argv[1], Path(sys.argv[2])
fails = []
fail = lambda check, msg: fails.append(f"FAIL {check}: {msg}")
OPEN = ("todo", "active", "blocked", "in progress")
MOVED = "moved"


def finish(counts=""):
    if mode == "check":
        print("\n".join(fails + ([f"PATH {counts}"] if counts else [])))
    sys.exit(0)


try:
    path = json.loads((root / "docs/path.json").read_text())
    bugs = json.loads((root / "docs/bug-classes.json").read_text())
    plan = (root / path["criteria"]).read_text()
    index = (root / path["index"]).read_text()
    steps = path["steps"]
    order = {s["id"]: i for i, s in enumerate(steps)}
    need_ids = {f'{s["id"]}.{n["id"]}' for s in steps for n in s["needs"]}
    [(s["source"], [(n["need"], n["from"]) for n in s["needs"]]) for s in steps]
    [(q["step"], q["question"]) for q in path["open"]]
except (OSError, ValueError, KeyError, TypeError) as e:
    fail("path", f"docs/path.json cannot be used: {type(e).__name__}: {e}")
    finish()

criteria = dict(re.findall(r"^\| (E\d+) \| (.*?) \|", plan, re.M))
status, title = {}, {}
for line in index.splitlines():
    cells = [c.strip() for c in line.strip().strip("|").split(" | ")]
    if len(cells) >= 6 and re.fullmatch(r"\d+\.\w+", cells[0]):
        status[cells[0]], title[cells[0]] = cells[-1], cells[1]
if not criteria or not status:
    fail("path", "no exit criteria or no cards found: check \"criteria\" and \"index\"")

# What each card says it serves.
serves, homes, texts = {}, {}, {}
for f in sorted((root / path["cards"]).glob("M*.md")):
    card = None
    body = f.read_text()
    for part in re.split(r"(?m)^(?=### CP |## )", body):
        m = re.match(r"### CP (\S+?):", part)
        if m and m[1] not in status:
            fail("home", f"{f.name} has card {m[1]}, but {path['index']} has no row for it")
        elif m and status[m[1]] in OPEN:
            texts[m[1]] = part
    for line in body.splitlines():
        m = re.match(r"### CP (\S+?):", line)
        if m or line.startswith("## "):
            card = m and m[1]
        elif card and line.startswith("| Serves |"):
            if card in serves:
                fail("card-home", f"{card} has two Serves rows")
            serves[card] = line[len("| Serves |"):].strip().rstrip("|").strip()
for card, st in status.items():
    row = serves.get(card)
    if row is None:
        if st in OPEN:
            fail("card-home", f"open card {card} has no Serves row")
        continue
    m = re.fullmatch(r"(E\d+); (none|[\w.-]+): (\S.*)", row)
    if not m:
        fail("card-home", f"{card}: \"{row}\" is not \"E<n>; <step>.<need>: <why>\"")
        continue
    crit, home, why = m.groups()
    if crit not in criteria:
        fail("home", f"{card} serves exit criterion {crit}, which {path['criteria']} does not have")
    if home == "none":
        if not re.search(r"\(Andrew, \d{4}-\d\d-\d\d\)", why):
            fail("card-home", f"{card} serves no step and cites no ruling")
    elif home not in need_ids:
        fail("home", f"{card} serves {home}, which docs/path.json does not have")
    elif st in ("moved", "superseded"):
        fail("home", f"{card} is {st} but still serves {home}")
    homes[card] = (crit, home, why)

# An exit criterion needs a card that serves it: an open one, or the finished
# card docs/path.json names under "met".
served = {homes[c][0] for c in homes if status.get(c) in OPEN}
for crit, text in criteria.items():
    by = path.get("met", {}).get(crit)
    if by is not None and status.get(by) != "done":
        fail("criterion", f"{crit} is met by {by}, which is {status.get(by) or 'not a card'}")
    elif by is None and crit not in served:
        fail("criterion", f"{crit} ({text[:60].strip()}...): no open card serves it, and docs/path.json names no finished card that met it")

# A MISRA guideline that is not proven yet has one open card that proves it.
g = path.get("guidelines")
if not g:
    fail("guideline", "docs/path.json does not say where the guidelines and their coverage are")
else:
    known = [x["id"] for x in json.loads((root / g["table"]).read_text())["guidelines"]]
    proven = {r["id"] for r in json.loads((root / g["coverage"]).read_text())["rows"] if r["status"] in ("enforced", "disapplied")}
    if not known:
        fail("guideline", f"{g['table']} lists no guideline")
    claims = [(x.strip(), card) for card, text in texts.items()
              for row in re.findall(r"(?m)^\| Guidelines \| (.*) \|$", text) for x in row.split(",")]
    for x, card in claims:
        if x not in known:
            fail("guideline", f"{card} names {x}, which {g['table']} does not have")
    for x in known:
        at = [card for y, card in claims if y == x]
        if x not in proven and len(at) != 1:
            fail("guideline", f"{x} is not proven, and " + (f"cards {', '.join(at)} all name it" if at else "no open card names it"))

# What each step needs, and what gives it that.
items = {i["id"]: i for i in bugs["items"]}
token = lambda r: bugs.get("release_tokens", {}).get(r, r)
if not steps:
    fail("path", "docs/path.json has no steps")
if len(order) != len(steps):
    fail("path", "two steps share an id")


def bad(ref, at):
    """Why a deliverer does not count, or None."""
    kind, _, name = ref.partition(":")
    when = None
    if kind == "card":
        if name not in status:
            return "is not a card"
        if status[name] in ("moved", "superseded"):
            return f"is {status[name]}"
    elif kind == "item":
        if name not in items:
            return "is not in docs/bug-classes.json"
        if items[name]["status"] == "candidate":
            return "is only a candidate"
        if items[name]["status"] == "dropped":
            return "was dropped"
        when = token(items[name]["release"])
    elif kind == "step":
        if name not in order:
            return "is not a step"
        if order[name] >= at:
            return "is not an earlier step"
    elif kind == "text":
        file, _, phrase = name.partition("#")
        if not phrase or not (root / file).is_file():
            return "names no text in a file that exists"
        hits = [l for l in (root / file).read_text().splitlines() if phrase in l]
        if not hits:
            return "is not in the file"
        if all(re.search(r"\*\*(Dropped|Superseded)\b", l) for l in hits):
            return "was dropped or superseded"
        m = re.search(r"docs/(v[\d.]+)/", file)
        when = token(m[1]) if m else None
    else:
        return "is not card:, item:, step: or text:"
    if when is not None and when not in order:
        return f"lands in {when}, which is not a step"
    if when is not None and order[when] > at:
        return f"lands in {when}, after it is needed"
    return None


delivered = {}
for at, s in enumerate(steps):
    if not (root / s["source"]).is_file():
        fail("path", f"step {s['id']}: source {s['source']} does not exist")
    if at and not s["needs"]:
        fail("path", f"step {s['id']} says nothing about what it needs")
    if len({n["id"] for n in s["needs"]}) != len(s["needs"]):
        fail("path", f"step {s['id']}: two needs share an id")
    for n in s["needs"]:
        key, good = f'{s["id"]}.{n["id"]}', []
        for ref in n["from"]:
            why = bad(ref, at)
            if why:
                fail("deliverer", f"{key}: {ref} {why}")
            else:
                good.append(ref)
        good += [f"card:{c}" for c, h in homes.items() if h[1] == key and status[c] not in ("moved", "superseded")]
        if not good:
            fail("undelivered", f"{key}: nothing gives \"{n['need']}\"")
        delivered[key] = good
for q in path.get("open", []):
    if q["step"] not in order:
        fail("path", f"open question on unknown step {q['step']}")

# A card's item says what its card says.
for i in items.values():
    m = re.fullmatch(r"card:(\d+\.\w+)", i["id"])
    if not m and "card" not in i:
        continue
    st = status.get(i.get("card") or m[1])
    want = {"done": "exists"}.get(st, "planned" if st in OPEN + (MOVED,) else None)
    if i["status"] != want:
        fail("item-status", f"item {i['id']} is {i['status']}, but its card is {st or 'not in the index'}")

# A card that moved has one item, and the item's home names it (CP 9.13i). A card
# without one goes under: three lanes did, from 2026-12-12 to 2026-12-23.
RELEASE = re.compile(r"\bv\d+\.\d+(?:\.\d+|\.x)?\b")
MARKER = re.compile(r"\b(?:" + "|".join(map(re.escape, bugs["markers"])) + r")\b")


def names_card(line, card):
    """The line is about the card: a cell is its id, or it says "CP <id>"."""
    ident = re.escape(card)
    cells = [c.strip() for c in line.strip().strip("|").split("|")] if line.lstrip().startswith("|") else []
    return any(re.fullmatch(r"(?:v[\d.]+ card |CP )?" + ident, c) for c in cells) or \
        re.search(r"\bCP (?:\d+\.\d+[a-z]?(?:, | and |, and ))*" + ident + r"(?![\w]|\.\d)", line) is not None


moved = {}
for i in bugs["items"]:
    if status.get(i.get("card")) == MOVED:
        moved.setdefault(i["card"], []).append(i)
for card in (c for c in status if status[c] == MOVED):
    its = moved.get(card, [])
    if len(its) != 1:
        fail("moved", f"card {card} has moved, and " + (f"{' and '.join(i['id'] for i in its)} both name it" if its else "no item of docs/bug-classes.json names it with the key \"card\""))
        continue
    i = its[0]
    if not i.get("decision"):
        fail("moved", f"{i['id']} does not say which decision moved card {card}")
    m = re.match(r"docs/(v[\d.]+)/", i["home"])
    here = token(m[1]) if m else i["release"]
    if here != i["release"]:
        fail("moved", f"card {card}: {i['id']} lands in {i['release']}, and its home {i['home']} belongs to {here}")
    lines = [l for l in (root / i["home"]).read_text().splitlines() if names_card(l, card)] if (root / i["home"]).is_file() else []
    # "Returned to v0.4.1": a marker word and another release after it.
    stays = [l for l in lines if not any(token(r) != here for m in MARKER.finditer(l) for r in RELEASE.findall(l[m.end():m.end() + 40]))]
    if not stays:
        fail("moved", f"card {card}: the home of {i['id']}, {i['home']}, " + ("says only that the card went elsewhere" if lines else "does not name the card"))

# Every gate and lane of the plan is known to the code or has an item.
known = {n for i in bugs["items"] for n in [i["id"].partition(":")[2]] + (i["names"] if isinstance(i.get("names"), list) else [])}
for f in sorted((root / "internal/gates").glob("*.go")):
    known |= set(re.findall(r'"(L[0-5]-[\w-]+)"', f.read_text()))
for file in bugs["plan_files"]:
    for n, line in enumerate((root / file).read_text().splitlines() if (root / file).is_file() else [], 1):
        for x in re.findall(r"(?<![\w-])L[0-5]-[a-z0-9]+(?:-[a-z0-9]+)*(?![\w-])", line):
            if x not in known:
                fail("unplaced", f"{file} names {x}, which is no gate of internal/gates and no item of docs/bug-classes.json")

# An open card names only files that exist, or that an open card says it makes:
# "*(new" or "*(generated" after the path, or after a folder above it. It names a
# function or a type, never a line: a line number is wrong after the next edit.
top = {p.name for p in root.iterdir() if p.is_dir()} - {".git", ".tartarus", "bin", "build"}
PATHS = re.compile(r"(?<![\w./~$-])((?:[\w.<>*+-]*(?:\{[^{}`\n]*\})?[\w.<>*+-]*/)+(?:\{[^{}`\n]*\}|[\w.<>*+-])*)")
LINES = re.compile(r"([\w-]+\.(?:go|c|h|S|asm|sh|py|md|json|cpp|hpp|yml|ld)):~?\d+|\blines? ~?\d+(?:[-–]\d+)?\b(?! (?:or|lines))", re.I)


def braces(s):
    m = re.search(r"\{([^{}]*,[^{}]*)\}", s)
    return [y for x in m[1].split(",") for y in braces(s[:m.start()] + x.strip() + s[m.end():])] if m else [s]


def paths(text):
    for m in PATHS.finditer(text):
        for q in braces(m[1].rstrip(".")):
            q = q.removeprefix("./").rstrip("/")
            if "/" in q and q.split("/")[0] in top:
                yield q, bool(re.match(r"`?\s*\*?\((?:new|generated)", text[m.end():m.end() + 16]))


files = lambda tops: {n for t in tops for _, _, names in os.walk(root / t) for n in names}
sources, fixtures = files(top - {"testdata"}), files(top & {"testdata"})
glob = lambda q: re.sub(r"<[^>]*>|\.\.\.", "*", q)
made = {glob(q) for t in texts.values() for q, new in paths(t) if new}


def there(q):
    if glob(q) == q and (root / q).exists():
        return True
    q = glob(q)
    if any(q == m or q.startswith(m + "/") or m.startswith(q + "/") or fnmatch.fnmatch(q, m) or fnmatch.fnmatch(q, m + "/*") or fnmatch.fnmatch(m, q) for m in made):
        return True
    return "*" in q and next(root.glob(q.replace("**", "*")), None) is not None


if mode == "check":
    for card, text in texts.items():
        for q in sorted({q for q, _ in paths(text)}):
            if not there(q):
                fail("cite", f"open card {card} names {q}, which does not exist and which no open card says is *(new)*")
        for m in LINES.finditer(text):
            if m[1] in fixtures - sources:  # what a fixture's report must say
                continue
            fail("cite", f"open card {card} cites a line (\"{m[0]}\"): name the function or the type")

todo = [c for c in status if status[c] in OPEN]
if mode == "check":
    finish(f"{len(steps)} steps, {len(need_ids)} needs, {len(todo)} open cards, {sum(st == MOVED for st in status.values())} moved cards, {len(path.get('open', []))} open questions")

show = lambda ref: re.sub(r"^text:([^#]+)#(.*)$", r"`\1`: \2", ref) if ref.startswith("text:") else f"`{ref}`"
out = ["# The path to Ambrosia and OlympOS", "",
       "<!-- Generated from docs/path.json and the cards by scripts/plan-coherence.sh --write-md; do not edit. -->", "",
       path["about"], "", "## Steps", ""]
for s in steps:
    out += [f"### `{s['id']}`: {s['title']}", "", f"Source: [`{s['source']}`]({s['source'].removeprefix('docs/')})", ""]
    if s["needs"]:
        out += ["| Need | What | Given by |", "| :- | :- | :- |"]
        out += [f"| `{n['id']}` | {n['need']} | {'; '.join(show(r) for r in delivered[s['id'] + '.' + n['id']]) or 'nothing'} |" for n in s["needs"]]
        out.append("")
    asked = [q["question"] for q in path.get("open", []) if q["step"] == s["id"]]
    if asked:
        out += ["**Open, not decided:**", ""] + [f"- {q}" for q in asked] + [""]
out += ["## Open cards and what they serve", "", "| Card | Title | Exit criterion | Serves | Why |", "| :- | :- | :- | :- | :- |"]
out += [f"| {c} | {title[c]} | {homes[c][0]} | `{homes[c][1]}` | {homes[c][2]} |" if c in homes else f"| {c} | {title[c]} | | | |" for c in todo]

# What lands after the gate release, with the decision that put it there.
place = {r: n for n, r in enumerate(bugs["releases"])}
decided = {x["id"]: x for x in bugs["decisions"]}
later = [i for i in bugs["items"] if place.get(i["release"], 0) > place.get(bugs["gate_release"], 0)
         and i["status"] != "dropped" and (i["kind"] in ("lane", "gate") or status.get(i.get("card")) == MOVED)]
out += ["", f"## Lanes, gates and moved cards after {bugs['gate_release']}", "",
        "Read this list at every close: what stands here waits for a later release, and nothing else says so.", "",
        "| Item | Card | What | Release | Decided by |", "| :- | :- | :- | :- | :- |"]
for i in sorted(later, key=lambda i: (place[i["release"]], i["id"])):
    by, card = decided.get(i.get("decision")), i.get("card", "")
    ruling = f"`{by['id']}`: {by['summary']} ([source]({os.path.relpath(by['source'], 'docs')}))" if by else "**no ruling**"
    out.append(f"| `{i['id']}` | {card} | {i.get('note') or title.get(card, '')} | {i['release']} | {ruling} |")
print("\n".join(out))
PY
}

# gen_md prints the Markdown view of the JSON on stdout.
gen_md() {
	jq -r '
	def rel($id): (.items[] | select(.id == $id) | .release) // "?";
	. as $d
	| ($d.items | map({key: .id, value: .}) | from_entries) as $it
	| "# Bug classes and their catchers",
	"",
	"<!-- Generated from docs/bug-classes.json by scripts/plan-coherence.sh --write-md; do not edit. -->",
	"",
	"Every known bug class, the gates and lanes that catch it and the release each lands in (CP 8.21g). The rule: every class has a catcher in or before **\($d.gate_release)**, or an exception Andrew has ruled on; `scripts/plan-coherence.sh` checks it, with the placement rules (one home per item, no superseded citation, no dependency landing before its catcher). Ids, facts and own words only.",
	"",
	"Counts: \($d.classes | length) classes, \($d.items | length) items, \($d.decisions | length) decisions, \(($d.risks // []) | length) risks; \([$d.classes[] | select(.exception)] | length) classes are ruled exceptions.",
	"",
	"## Axes",
	"",
	"| Axis | What it contorts |",
	"| :- | :- |",
	($d.axes | to_entries[] | "| \(.key) | \(.value) |"),
	"",
	($d.axes | keys_unsorted[] as $ax
	 | ([$d.classes[] | select(.axis == $ax)]) as $cs
	 | if ($cs | length) == 0 then empty else
	   "## \($ax)", "",
	   "| Class | Definition | Catchers (release) | Also proposed | Exception | Needed by |",
	   "| :- | :- | :- | :- | :- | :- |",
	   ($cs[] | "| `\(.id)` | \(.definition) | \([.catchers[] | "`\(.item)` (\($it[.item].release)): \(.how)"] | join("; ") | if . == "" then "none" else . end) | \([(.candidates // [])[] | "`\(.item)`: \(.how)"] | join("; ") | if . == "" then "" else . end)\(if .pack then " (pack \(.pack))" else "" end) | \(if .exception then "`\(.exception.decision)`: \(.exception.why)\(if .exception.reopen then "; reopens when \(.exception.reopen)" else "" end)" else "" end) | \([(.needed_by // [])[] | "`\(.)` (\($it[.].release))"] | join(", ")) |"),
	   "" end),
	"## Risks and their owners",
	"",
	"Design risks that must have an owner landing by a given point (`by`). `plan-coherence.sh` fails if the owner is missing or lands later.",
	"",
	"| Risk | Definition | Owner (release) | By |",
	"| :- | :- | :- | :- |",
	(($d.risks // [])[] | "| `\(.id)` | \(.definition) | `\(.owner)` (\($it[.owner].release // "?")) | \(.by) |"),
	"",
	"## Decisions cited",
	"",
	"| Id | Source | Summary | Superseded by |",
	"| :- | :- | :- | :- |",
	($d.decisions[] | "| `\(.id)` | `\(.source)` | \(.summary) | \(.superseded_by // "") |")
	' "$1"
}

if [ "$MODE" = write-md ]; then
	{ gen_md "$JSON" >"$MD.tmp" && mv "$MD.tmp" "$MD"; } || { echo "plan-coherence: write-md FAILED" >&2; rm -f "$MD.tmp"; exit 1; }
	echo "plan-coherence: wrote $MD"
	{ path_tool md >"$PATHMD.tmp" && [ -s "$PATHMD.tmp" ] && mv "$PATHMD.tmp" "$PATHMD"; } || { echo "plan-coherence: write-md FAILED for docs/path.md (run the check for the reason)" >&2; rm -f "$PATHMD.tmp"; exit 1; }
	echo "plan-coherence: wrote $PATHMD"
	exit 0
fi

# mkfix <dir> writes a clean fixture repository (used by --self-test, and by
# --fixture for other scripts' tests, such as scripts/test-drift-check.sh).
	mkfix() { # mkfix <dir>: a clean fixture repository
		local d="$1"
		mkdir -p "$d/docs/rel1" "$d/docs/rel2" "$d/docs/research" "$d/src"
		: >"$d/src/gate.c"
		printf '| D1 | ruled one |\n| D2 | ruled two |\n| D0 | **[Superseded by D2]** old |\n' >"$d/docs/research/decisions.md"
		printf '## The spine\n\n| Step | When |\n| :- | :- |\n| r1 | now |\n| r2 | later |\n' >"$d/docs/research/spine.md"
		# shellcheck disable=SC2016
		printf 'The `lane-a` lane lands in v9.1.0.\n' >"$d/docs/rel1/draft.md"
		# shellcheck disable=SC2016
		printf 'Pilot uses `lane-a` from v9.1.0.\n\n| 1.3 | Lane C |\n' >"$d/docs/rel2/draft.md"
		cat >"$d/docs/bug-classes.json" <<-'EOF'
		{"schema": 1, "gate_release": "v9.1.0", "releases": ["v9.1.0", "v9.2.0"], "release_tokens": {},
		 "spine": {"source": "docs/research/spine.md", "rows": ["r1", "r2"]},
		 "plan_files": ["docs/rel1/draft.md", "docs/rel2/draft.md"],
		 "markers": ["moved", "Returned"],
		 "stale_phrases": [{"text": "host port", "decision": "D1"}],
		 "axes": {"ax": "an axis"},
		 "decisions": [
		  {"id": "D0", "source": "docs/research/decisions.md", "anchor": "| D0 |", "summary": "old", "superseded_by": "D2"},
		  {"id": "D1", "source": "docs/research/decisions.md", "anchor": "| D1 |", "summary": "one"},
		  {"id": "D2", "source": "docs/research/decisions.md", "anchor": "| D2 |", "summary": "two"}],
		 "items": [
		  {"id": "lane-a", "kind": "lane", "release": "v9.1.0", "status": "planned", "home": "src/gate.c", "decision": "D1", "names": ["lane-a"]},
		  {"id": "pilot", "kind": "pilot", "release": "v9.2.0", "status": "planned", "home": "src/gate.c", "decision": "D1"},
		  {"id": "lane-c", "kind": "lane", "release": "v9.2.0", "status": "planned", "home": "docs/rel2/draft.md", "decision": "D1", "card": "1.3"}],
		 "classes": [
		  {"id": "C1", "axis": "ax", "definition": "a class", "catchers": [{"item": "lane-a", "how": "runs it"}], "needed_by": ["pilot"]},
		  {"id": "C2", "axis": "ax", "definition": "an excepted class", "catchers": [], "exception": {"decision": "D2", "why": "ruled"}}],
		 "risks": [{"id": "R1", "definition": "a risk", "owner": "lane-a", "by": "v9.1.0"}]}
		EOF
		printf '| E1 | it works | a test |\n' >"$d/docs/rel1/plan.md"
		printf '| 1.1 | Build it | none | x | new | done |\n| 1.2 | Use it | 1.1 | x | new | todo |\n| 1.3 | Lane C | 1.1 | x | new | moved |\n' >"$d/docs/rel1/index.md"
		# shellcheck disable=SC2016
		printf '### CP 1.1: Build it\n\n### CP 1.2: Use it\n\n| Field | Value |\n| :- | :- |\n| Serves | E1; v9.2.0.lane: it runs the lane |\n| Guidelines | Rule 2 |\n\nChange `src/gate.c` (`main`) and add `src/{use,lane}.c` *(new)* and `src/<n>_ok/` *(new)*; test `src/3_ok/a.c`.\n\n### CP 1.3: Lane C\n' >"$d/docs/rel1/M1.md"
		printf '{"guidelines": [{"id": "Rule 1"}, {"id": "Rule 2"}]}\n' >"$d/docs/rel1/table.json"
		printf '{"rows": [{"id": "Rule 1", "status": "enforced"}, {"id": "Rule 2", "status": "partial"}]}\n' >"$d/docs/rel1/coverage.json"
		cat >"$d/docs/path.json" <<-'EOF'
		{"schema": 1, "about": "a path", "guidelines": {"table": "docs/rel1/table.json", "coverage": "docs/rel1/coverage.json"}, "criteria": "docs/rel1/plan.md", "index": "docs/rel1/index.md", "cards": "docs/rel1",
		 "steps": [
		  {"id": "v9.1.0", "title": "first", "source": "docs/rel1/draft.md", "needs": []},
		  {"id": "v9.2.0", "title": "second", "source": "docs/rel2/draft.md", "needs": [
		   {"id": "lane", "need": "a lane", "from": []},
		   {"id": "base", "need": "a base", "from": ["step:v9.1.0", "card:1.1", "item:lane-a", "text:docs/rel1/draft.md#lands in"]}]}],
		 "open": [{"step": "v9.2.0", "question": "what comes next"}]}
		EOF
		bash "$SELF" --root "$d" --write-md >/dev/null || return 1
	}

if [ "$MODE" = fixture ]; then
	mkfix "$FIXDIR" || { echo "plan-coherence: fixture FAILED in $FIXDIR" >&2; exit 1; }
	echo "plan-coherence: wrote a clean fixture in $FIXDIR"
	exit 0
fi

# ---------------------------------------------------------------- self-test
if [ "$MODE" = self-test ]; then
	tmp="$(mktemp -d)" || exit 2
	trap 'rm -rf "$tmp"' EXIT
	# expect <name> <check> <jq filter or empty> [plan edit command]: four cases run
	# at once, each in its own copy of one clean fixture; results print in order.
	table=bug-classes.json # the table the filter edits
	mkfix "$tmp/.clean" || { echo "plan-coherence self-test: FAILED to build the fixture"; exit 1; }
	names=()
	expect() {
		names+=("$1")
		while [ "$(jobs -rp | wc -l)" -ge 4 ]; do wait -n; done
		run_case "$@" >"$tmp/$1.out" 2>&1 &
	}
	run_case() {
		local name="$1" check="$2" filter="$3" edit="${4:-}" d="$tmp/$1" out
		cp -R "$tmp/.clean" "$d" || { echo "self-test $name: FAILED to copy the fixture"; return; }
		if [ -n "$filter" ]; then
			jq "$filter" "$d/docs/$table" >"$d/j.tmp" && mv "$d/j.tmp" "$d/docs/$table"
			bash "$SELF" --root "$d" --write-md >/dev/null 2>&1
		fi
		[ -n "$edit" ] && (cd "$d" && eval "$edit")
		out="$(bash "$SELF" --root "$d" 2>&1)"
		if [ "$check" = pass ]; then
			if grep -q '^plan-coherence: pass' <<<"$out"; then echo "self-test $name: ok (clean fixture passes)"; else echo "self-test $name: FAILED (clean fixture did not pass)"; printf '%s\n' "$out" | sed 's/^/    /'; fi
			return
		fi
		if grep -q "^FAIL $check:" <<<"$out"; then
			echo "self-test $name: ok ($(printf '%s\n' "$out" | grep -m1 "^FAIL $check:"))"
		else
			echo "self-test $name: FAILED (no 'FAIL $check:' line)"; printf '%s\n' "$out" | sed 's/^/    /'
		fi
	}
	expect clean pass ''
	expect no-catcher no-catcher '.classes[1].exception = null'
	expect no-catcher-late no-catcher '.items[0].release = "v9.2.0"'
	expect no-catcher-candidate no-catcher '.items[0].status = "candidate"'
	expect no-catcher-dropped no-catcher '.items[0].status = "dropped"'
	expect dropped-ruled pass '.items[1].status = "dropped" | .classes[0].needed_by = []'
	expect dropped-no-decision dropped '.items[1].status = "dropped" | del(.items[1].decision)'
	expect dropped-before dropped '.items[1].status = "dropped" | .items[2].after = ["pilot"]'
	expect dependency dependency '.items[1].release = "v9.1.0" | .gate_release = "v9.2.0" | .items[0].release = "v9.2.0"'
	expect after-inversion dependency '.items[1].after = ["lane-a"] | .items[1].release = "v9.1.0" | .items[0].release = "v9.2.0" | .gate_release = "v9.2.0"'
	expect double-home-name double-home '.items += [{"id": "lane-b", "kind": "lane", "release": "v9.1.0", "status": "planned", "home": "src/gate.c", "names": ["lane-a"]}]'
	expect double-home-plan double-home '' "printf 'The \`lane-a\` lane also lands in v9.2.0.\\n' >>docs/rel2/draft.md"
	expect double-home-id double-home '.items += [.items[0]]'
	expect superseded-item superseded '.items[0].decision = "D0"'
	expect superseded-exception superseded '.classes[1].exception.decision = "D0"'
	expect anchor-missing anchor '.decisions[1].anchor = "| D9 |"'
	expect anchor-unrecorded anchor 'del(.decisions[0].superseded_by)'
	expect stale stale '' "printf 'The gate waits for the host port.\\n' >>docs/rel1/draft.md"
	expect stale-marked pass '' "printf 'The gate moved: no host port.\\n' >>docs/rel1/draft.md"
	expect pointer-marked pass '' "printf 'The \`lane-a\` lane moved out of v9.2.0.\\n' >>docs/rel2/draft.md"
	expect bracket-marked pass '' "printf 'The \`lane-a\` lane lands in v9.2.0 [moved back to v9.1.0].\\n' >>docs/rel2/draft.md"
	expect bracket-unmarked double-home '' "printf 'The \`lane-a\` lane lands in v9.2.0 [see the table].\\n' >>docs/rel2/draft.md"
	expect marker-in-word double-home '' "printf 'The \`lane-a\` lane stays unmoved in v9.2.0.\\n' >>docs/rel2/draft.md"
	expect note-buried double-home '' "printf 'The \`lane-a\` lane lands in v9.2.0. Other text [see the table, not moved].\\n' >>docs/rel2/draft.md"
	expect risk-late risk '.items[0].release = "v9.2.0" | .classes[0].catchers = [] | .classes[0].exception = {"decision": "D1", "why": "fixture"} | del(.classes[0].needed_by)'
	expect risk-unowned risk '.risks[0].owner = "nobody"'
	expect spine spine '.spine.rows = ["r2", "r1"]'
	expect schema schema '.classes[0].catchers[0].item = "nope"'
	# A check whose input is gone is no check (CP 9.13h).
	for key in releases gate_release axes items classes decisions plan_files markers risks stale_phrases release_tokens; do
		expect "no-$key" schema "del(.$key)"
	done
	expect empty-plan-files schema '.plan_files = []'
	expect no-spine-rows schema 'del(.spine.rows)'
	expect no-table schema '[]'
	expect broken-row schema '.items[0].names = 7'
	expect md md '' "printf 'edited\\n' >>docs/bug-classes.md"
	expect item-open item-status '.items += [{"id": "card:1.2", "kind": "card", "release": "v9.1.0", "status": "exists", "home": "src/gate.c"}]'
	expect item-done item-status '.items += [{"id": "card:1.1", "kind": "card", "release": "v9.1.0", "status": "planned", "home": "src/gate.c"}]'
	expect item-names-card item-status '.items[0].card = "1.1"'
	expect item-no-card item-status '.items += [{"id": "card:1.9", "kind": "card", "release": "v9.1.0", "status": "planned", "home": "src/gate.c"}]'
	expect item-agrees pass '.items += [{"id": "card:1.1", "kind": "card", "release": "v9.1.0", "status": "exists", "home": "src/gate.c"}, {"id": "card:1.2", "kind": "card", "release": "v9.1.0", "status": "planned", "home": "src/gate.c"}]'
	# Every card that moved has its item (CP 9.13i).
	expect moved-no-item moved 'del(.items[2].card)'
	expect moved-two-items moved '.items[1].card = "1.3"'
	expect moved-no-decision moved 'del(.items[2].decision)'
	expect moved-exists item-status '.items[2].status = "exists"'
	expect moved-wrong-home moved '.items[2].home = "docs/rel1/draft.md"'
	expect moved-other-card moved '' "sed -i 's/^| 1.3 |/| 1.33 | after 1.3 |/' docs/rel2/draft.md"
	expect moved-went-elsewhere moved '' "sed -i 's/^| 1.3 .*/| 1.3 | Lane C | Returned to v9.1.0; the row stays |/' docs/rel2/draft.md"
	expect moved-in-a-sentence pass '' "sed -i 's/^| 1.3 .*/The lanes of CP 1.9, 1.3 and 1.4 land here./' docs/rel2/draft.md"
	expect moved-release moved '.items[2].home = "docs/v9.1.0/draft.md"' "mkdir -p docs/v9.1.0 && echo '| 1.3 | Lane C |' >docs/v9.1.0/draft.md"
	expect unplaced-gate unplaced '' "printf 'The gate L4-nobody lands in v9.2.0.\\n' >>docs/rel2/draft.md"
	expect placed-gate pass '' "mkdir -p internal/gates && echo '\"L4-nobody\"' >internal/gates/a.go && printf 'The gate L4-nobody lands in v9.2.0.\\n' >>docs/rel2/draft.md"
	expect empty-plan-file schema '' ': >docs/rel2/draft.md'
	# The path (CP 9.13d).
	expect card-homeless card-home '' "sed -i '/^| Serves/d' docs/rel1/M1.md"
	expect card-malformed card-home '' "sed -i 's/^| Serves .*/| Serves | the lane |/' docs/rel1/M1.md"
	expect card-two-rows card-home '' "sed -i '/^| Serves/{p}' docs/rel1/M1.md"
	expect card-unlisted home '' "sed -i '/^| 1.2/d' docs/rel1/index.md"
	expect card-none card-home '' "sed -i 's/^| Serves .*/| Serves | E1; none: users like it |/' docs/rel1/M1.md"
	expect card-no-criterion home '' "sed -i 's/E1; /E7; /' docs/rel1/M1.md"
	expect card-no-step home '' "sed -i 's/v9.2.0.lane/v9.3.0.lane/' docs/rel1/M1.md"
	expect card-moved home '' "sed -i '/^| 1.2/s/todo |/moved |/' docs/rel1/index.md"
	expect criterion-unserved criterion '' "printf '| E2 | it is fast | a test |\\n' >>docs/rel1/plan.md"
	expect guideline-homeless guideline '' "sed -i '/^| Guidelines/d' docs/rel1/M1.md"
	expect guideline-no-row guideline '' "printf '{\"rows\": []}\\n' >docs/rel1/coverage.json"
	expect guideline-unread guideline '' "jq 'del(.guidelines)' docs/path.json >j && mv j docs/path.json"
	expect guideline-empty guideline '' "jq '.guidelines = []' \"\$(jq -r .guidelines.table docs/path.json)\" >j && mv j \"\$(jq -r .guidelines.table docs/path.json)\" && sed -i '/^| Guidelines/d' docs/rel1/M1.md"
	expect guideline-twice guideline '' "sed -i 's/^| Guidelines | Rule 2/&, Rule 2/' docs/rel1/M1.md"
	expect guideline-unknown guideline '' "sed -i 's/^| Guidelines | Rule 2/&, Rule 9/' docs/rel1/M1.md"
	expect guideline-proven pass '' "sed -i 's/partial/enforced/' docs/rel1/coverage.json && sed -i '/^| Guidelines/d' docs/rel1/M1.md"
	expect cite-gone cite '' "sed -i 's,src/gate.c,src/gone.c,' docs/rel1/M1.md"
	expect cite-not-new cite '' "sed -i 's/ \\*(new)\\*//' docs/rel1/M1.md"
	expect cite-line cite '' "sed -i 's/(.main.)/(line 12)/' docs/rel1/M1.md"
	expect cite-file-line cite '' "sed -i 's,src/gate.c,src/gate.c:7,' docs/rel1/M1.md"
	expect cite-fixture-line pass '' "mkdir -p testdata/neg && touch testdata/neg/bad.c && sed -i 's/(.main.)/(reported at \`bad.c:5\`)/' docs/rel1/M1.md"
	expect cite-typo-line cite '' "sed -i 's/(.main.)/(see \`bad.c:5\`)/' docs/rel1/M1.md"
	expect cite-done-card pass '' "sed -i 's/### CP 1.1: Build it/&\\n\\nSee \`src\\/gone.c:7\`./' docs/rel1/M1.md"
	expect path-md md '' "printf 'edited\\n' >>docs/path.md"
	expect path-gone path '' 'mv docs/path.json docs/gone.json'
	table=path.json
	expect need-undelivered undelivered '.steps[1].needs += [{"id": "tool", "need": "a tool", "from": []}]'
	expect need-card-moved undelivered '' "sed -i '/^| 1.2/s/todo |/moved |/' docs/rel1/index.md"
	expect from-no-card deliverer '.steps[1].needs[1].from += ["card:1.9"]'
	expect from-no-item deliverer '.steps[1].needs[1].from += ["item:nope"]'
	expect from-late-item deliverer '.steps[0].needs = [{"id": "x", "need": "x", "from": ["item:pilot"]}]'
	expect from-later-step deliverer '.steps[1].needs[1].from += ["step:v9.2.0"]'
	expect from-no-text deliverer '.steps[1].needs[1].from += ["text:docs/rel1/draft.md#not there"]'
	expect from-dropped deliverer '' "sed -i 's/lands in v9.1.0/**Dropped (x):** lands in v9.1.0/' docs/rel1/draft.md"
	expect from-item-dropped deliverer '' "jq '.items[0].status = \"dropped\"' docs/bug-classes.json >j && mv j docs/bug-classes.json"
	expect from-candidate deliverer '' "jq '.items[0].status = \"candidate\"' docs/bug-classes.json >j && mv j docs/bug-classes.json"
	expect criterion-met-open criterion '.met = {"E1": "1.2"}'
	expect criterion-met pass '.met = {"E2": "1.1"}' "printf '| E2 | it is fast | a test |\\n' >>docs/rel1/plan.md"
	expect from-no-step deliverer '.steps[1].needs[1].from += ["step:nope"]'
	expect from-no-file deliverer '.steps[1].needs[1].from += ["text:docs/rel1/gone.md#lane"]'
	expect from-no-kind deliverer '.steps[1].needs[1].from += ["lane:a"]'
	expect from-no-release deliverer '' "mkdir -p docs/v7.7 && echo 'a lane' >docs/v7.7/draft.md && jq '.steps[1].needs[1].from += [\"text:docs/v7.7/draft.md#a lane\"]' docs/path.json >j && mv j docs/path.json"
	expect path-no-cards path '' ': >docs/rel1/index.md'
	expect path-no-steps path '.steps = []'
	expect path-needless path '.steps[1].needs = []'
	expect path-no-from path 'del(.steps[1].needs[1].from)'
	expect path-no-source path '.steps[1].source = "docs/rel2/gone.md"'
	expect path-two-steps path '.steps += [.steps[1]]'
	expect path-two-needs path '.steps[1].needs += [.steps[1].needs[1]]'
	expect path-question path '.open[0].step = "v9.9.9"'
	wait
	fails=0
	for name in "${names[@]}"; do
		cat "$tmp/$name.out"
		grep -q "^self-test $name: ok" "$tmp/$name.out" || fails=$((fails + 1))
	done
	if [ "$fails" -eq 0 ]; then echo "plan-coherence self-test: pass"; exit 0; fi
	echo "plan-coherence self-test: FAIL ($fails)"; exit 1
fi

# ---------------------------------------------------------------- check
[ -f "$JSON" ] || { echo "FAIL schema: $JSON not found"; echo "plan-coherence: FAIL (1 findings)"; exit 1; }
jq -e . "$JSON" >/dev/null 2>&1 || { echo "FAIL schema: $JSON is not valid JSON"; echo "plan-coherence: FAIL (1 findings)"; exit 1; }

# A key that is gone or empty would leave its check nothing to look at, and the
# check would pass (CP 9.13h).
shape="$(jq -r '. as $d
	| {releases: "array", gate_release: "string", axes: "object", items: "array", classes: "array",
	   decisions: "array", plan_files: "array", markers: "array", spine: "object", risks: "array",
	   stale_phrases: "array", release_tokens: "object"} | to_entries[]
	| select(($d[.key] | type) != .value or (($d[.key] | length) == 0 and .key != "release_tokens")) | "FAIL schema: \(.key) is missing, empty or no \(.value)"' "$JSON" &&
	jq -r 'select(((.spine | type) == "object") and ((.spine.rows | type) != "array" or (.spine.rows | length) == 0)) | "FAIL schema: spine.rows is missing or empty"' "$JSON")" ||
	shape="FAIL schema: $JSON cannot be read"
if [ -n "$shape" ]; then
	printf '%s\n' "$shape"
	echo "plan-coherence: FAIL ($(printf '%s\n' "$shape" | wc -l) findings)"
	exit 1
fi

work="$(mktemp -d)" || exit 2
trap 'rm -rf "$work"' EXIT
findings="$work/findings"
: >"$findings"
fail() { printf 'FAIL %s\n' "$*" >>"$findings"; }
# rows <file> <jq filter>: the rows a check reads, in a file of their own, so
# that a filter that breaks halfway is a finding and not a short list.
rows() {
	jq -r "$2" "$JSON" >"$work/$1" 2>"$work/jq.err" ||
		fail "schema: $JSON: the rows for the $1 check cannot be read: $(head -n 1 "$work/jq.err")"
}

# Checks that need only the JSON.
# shellcheck disable=SC2016
rows json '
. as $d
| ($d.releases) as $rel
| ($rel | to_entries | map({key: .value, value: .key}) | from_entries) as $ri
| ($d.items | map({key: .id, value: .}) | from_entries) as $it
| ($d.decisions | map({key: .id, value: .}) | from_entries) as $dec
| ($ri[$d.gate_release]) as $gate
| def counted: select($it[.item] and ($it[.item].status == "exists" or $it[.item].status == "planned") and ($ri[$it[.item].release] // 999) <= $gate);
  # schema
  ( ($d.classes | group_by(.id)[] | select(length > 1) | "schema: class id \(.[0].id) defined \(length) times"),
    ($d.decisions | group_by(.id)[] | select(length > 1) | "schema: decision id \(.[0].id) defined \(length) times"),
    ($d.items | group_by(.id)[] | select(length > 1) | "double-home: item \(.[0].id) defined \(length) times"),
    ([$d.items[] | .id as $i | (.names // [])[] | {n: ., i: $i}] | group_by(.n)[] | select(length > 1) | "double-home: name \(.[0].n) belongs to \(map(.i) | join(" and "))"),
    ($d.items[] | select(($ri[.release]) == null) | "schema: item \(.id) has unknown release \(.release)"),
    ($d.items[] | select(.decision and ($dec[.decision] == null)) | "schema: item \(.id) cites unknown decision \(.decision)"),
    ($d.items[] | .id as $i | (.after // [])[] | select($it[.] == null) | "schema: item \($i) comes after unknown item \(.)"),
    ($d.items[] | select((.status | IN("exists", "planned", "candidate", "dropped")) | not) | "schema: item \(.id) has unknown status \(.status)"),
    ($d.items[] | select(.status == "dropped" and (.decision == null)) | "dropped: item \(.id) does not say which decision dropped it"),
    ($d.items[] | .id as $i | (.after // [])[] | select($it[.] and $it[.].status == "dropped") | "dropped: \($i) comes after \(.), which was dropped"),
    ($d.classes[] | select($d.axes[.axis] == null) | "schema: class \(.id) has unknown axis \(.axis)"),
    ($d.classes[] | .id as $c | ((.catchers // []) + (.candidates // []))[] | select($it[.item] == null) | "schema: class \($c) names unknown item \(.item)"),
    ($d.classes[] | .id as $c | (.needed_by // [])[] | select($it[.] == null) | "schema: class \($c) is needed by unknown item \(.)"),
    ($d.classes[] | select(.exception and ($dec[.exception.decision] == null)) | "schema: class \(.id) exception cites unknown decision \(.exception.decision)"),
    ($d.decisions[] | select(.superseded_by and ($dec[.superseded_by] == null)) | "schema: decision \(.id) superseded by unknown decision \(.superseded_by)"),
    ($d.stale_phrases[]? | select($dec[.decision] == null) | "schema: stale phrase \(.text) cites unknown decision \(.decision)"),
    (if $gate == null then "schema: gate_release \($d.gate_release) is not a release" else empty end)
  ),
  # no-catcher
  ( $d.classes[] | select(.exception == null) | select([.catchers[] | counted] | length == 0)
    | "no-catcher: \(.id) has no catcher in or before \($d.gate_release) and no ruled exception\(if .pack then " (decision pack \(.pack))" else "" end)" ),
  # dependency
  ( $d.classes[] | . as $c | ([$c.catchers[] | counted | $ri[$it[.item].release]] | min) as $first
    | select($first != null) | ($c.needed_by // [])[] | select($it[.] and ($ri[$it[.].release] < $first))
    | "dependency: \(.) (\($it[.].release)) needs \($c.id), whose first catcher lands in \($rel[$first])" ),
  ( $d.items[] | . as $i | ($i.after // [])[] | select($it[.] and ($ri[$i.release] < $ri[$it[.].release]))
    | "dependency: \($i.id) (\($i.release)) lands before \(.) (\($it[.].release)), which it comes after" ),
  # superseded
  ( $d.items[] | select(.decision and $dec[.decision].superseded_by)
    | "superseded: item \(.id) is placed in \(.release) by \(.decision), superseded by \($dec[.decision].superseded_by)" ),
  ( $d.classes[] | select(.exception and $dec[.exception.decision].superseded_by)
    | "superseded: class \(.id) exception cites \(.exception.decision), superseded by \($dec[.exception.decision].superseded_by)" ),
  # risk: every design risk has an owner landing by its deadline
  ( ($d.risks // [])[] | select($it[.owner] == null) | "risk: \(.id) names unknown owner \(.owner)" ),
  ( ($d.risks // [])[] | select(($ri[.by]) == null) | "schema: risk \(.id) has unknown deadline \(.by)" ),
  ( ($d.risks // [])[] | select($it[.owner] and $ri[.by] and ((($it[.owner].status == "exists") or ($it[.owner].status == "planned")) | not)) | "risk: \(.id) owner \(.owner) is only a \($it[.owner].status)" ),
  ( ($d.risks // [])[] | select($it[.owner] and $ri[.by] and ($ri[$it[.owner].release] > $ri[.by])) | "risk: \(.id) owner \(.owner) lands in \($it[.owner].release), after its deadline \(.by)" ),
  ( ($d.risks // [])[] | select(.decision and $dec[.decision] == null) | "schema: risk \(.id) cites unknown decision \(.decision)" )
'
sed 's/^/FAIL /' "$work/json" >>"$findings"

# Item homes exist.
rows homes '.items[] | [.id, .home] | @tsv'
while IFS=$'\t' read -r id home; do
	[ -e "$ROOT/$home" ] || fail "schema: item $id home $home does not exist"
done <"$work/homes"

# Decision anchors.
rows anchors '.decisions[] | [.id, .source, .anchor, (.superseded_by // "")] | @tsv'
while IFS=$'\t' read -r id src anchor sup; do
	if [ ! -f "$ROOT/$src" ]; then fail "anchor: decision $id source $src does not exist"; continue; fi
	n="$(grep -c -F -- "$anchor" "$ROOT/$src")"
	if [ "$n" -eq 0 ]; then fail "anchor: decision $id: '$anchor' not found in $src"; continue; fi
	if [ "$n" -gt 1 ]; then fail "anchor: decision $id: '$anchor' occurs $n times in $src"; continue; fi
	line="$(grep -F -- "$anchor" "$ROOT/$src")"
	case "$line" in
	*'[Superseded'* | *'**Superseded'*)
		[ -n "$sup" ] || fail "anchor: decision $id is marked Superseded in $src but recorded as current" ;;
	esac
done <"$work/anchors"

# Spine order.
spine_src="$(jq -r '.spine.source' "$JSON")"
if [ -f "$ROOT/$spine_src" ]; then
	prev=0
	rows spine '.spine.rows[]'
	while IFS= read -r row; do
		ln="$(awk -v r="$row" 'BEGIN{FS=" \\| "} /^## The spine/{s=1} s && /^\| /{c=$1; sub(/^\| /,"",c); if (c==r){print NR; exit}}' "$ROOT/$spine_src")"
		if [ -z "$ln" ]; then fail "spine: row '$row' not in the spine table of $spine_src"; continue; fi
		[ "$ln" -gt "$prev" ] || fail "spine: row '$row' is out of order in $spine_src"
		prev="$ln"
	done <"$work/spine"
else
	fail "spine: source $spine_src does not exist"
fi

# Plan-file scans: double homes and stale phrases, one sentence at a time.
# shellcheck disable=SC2016
rows names '.items[] | .release as $r | .id as $i | (.names // [])[] | [., $r, $i] | @tsv'
rows tokens '.release_tokens // {} | to_entries[] | [.key, .value] | @tsv'
rows markers '.markers[]'
rows stale '.stale_phrases[]? | .text'
rows files '.plan_files[]'
while IFS= read -r pf; do
	[ -s "$ROOT/$pf" ] || { fail "schema: plan file $pf does not exist or is empty"; continue; }
	awk -v file="$pf" -v NAMES="$work/names" -v TOKENS="$work/tokens" -v MARKERS="$work/markers" -v STALE="$work/stale" '
	BEGIN {
		FS = "\t"
		while ((getline l < NAMES) > 0) { split(l, a, "\t"); nn++; nm[nn] = a[1]; nr[nn] = a[2]; ni[nn] = a[3] }
		while ((getline l < TOKENS) > 0) { split(l, a, "\t"); tok[a[1]] = a[2] }
		while ((getline l < MARKERS) > 0) { nmk++; mk[nmk] = l }
		while ((getline l < STALE) > 0) { nst++; st[nst] = tolower(l) }
		FS = " "
	}
	function bounded(s, n,   p, q, b, a, off) {
		off = 0
		while ((p = index(substr(s, off + 1), n)) > 0) {
			q = off + p
			b = (q > 1) ? substr(s, q - 1, 1) : ""
			a = substr(s, q + length(n), 1)
			if (b !~ /[A-Za-z0-9_-]/ && a !~ /[A-Za-z0-9_-]/) return 1
			off = q
		}
		return 0
	}
	# A marker counts only as a whole word ("moved", not "unmoved").
	function marked(s,   k) { for (k = 1; k <= nmk; k++) if (bounded(s, mk[k])) return 1; return 0 }
	# A note leads with its marker: "[**Moved ...", "*[Changed ...", "**Kept ...".
	function leadmarked(s,   t, k) {
		t = s
		sub(/^[ \t*[_(]+/, "", t)
		for (k = 1; k <= nmk; k++)
			if (index(t, mk[k]) == 1 && substr(t, length(mk[k]) + 1, 1) !~ /[A-Za-z0-9_-]/) return 1
		return 0
	}
	function releases(s, out,   t, m, n, w) {
		n = 0; t = s
		while (match(t, /v[0-9]+\.[0-9]+(\.[0-9]+|\.x)?/)) {
			m = substr(t, RSTART, RLENGTH); t = substr(t, RSTART + RLENGTH)
			if (m in tok) m = tok[m]
			out[++n] = m
		}
		t = s
		while (match(t, /[Ww]ave [0-3]/)) {
			m = tolower(substr(t, RSTART, RLENGTH)); t = substr(t, RSTART + RLENGTH)
			if (m in tok) out[++n] = tok[m]
		}
		return n
	}
	# A sentence is marked when it, or a note right after it on the same line
	# ("X. **Changed (...):** Y", "X. [**Dropped ...]"), carries a marker word.
	function scan(s, lineno, nxt,   i, n, k, ok, rs, list, low, m) {
		m = marked(s) || (nxt ~ /^[ \t]*(\*|\[)/ && leadmarked(nxt))
		for (i = 1; i <= nn; i++) {
			if (!bounded(s, nm[i])) continue
			delete rs
			n = releases(s, rs)
			if (n == 0) continue
			ok = 0; list = ""
			for (k = 1; k <= n; k++) { if (rs[k] == nr[i]) ok = 1; list = list (k > 1 ? "," : "") rs[k] }
			if (!ok && !m) printf "FAIL double-home: %s (home %s) placed in %s at %s:%d with no marker\n", ni[i], nr[i], list, file, lineno
		}
		low = tolower(s)
		for (i = 1; i <= nst; i++)
			if (index(low, st[i]) > 0 && !m) printf "FAIL stale: \"%s\" without a marker at %s:%d\n", st[i], file, lineno
	}
	# A bracketed note on the line that opens with a marker word
	# ("[**Moved ...**]", "*[Changed ...]*") marks the whole line as a pointer;
	# a marker word later inside a bracket ("[see the table, not moved]") does not.
	function notemarked(s,   t, o, c) {
		t = s
		while ((o = index(t, "[")) > 0) {
			t = substr(t, o + 1)
			c = index(t, "]")
			if (c == 0) return leadmarked(t)
			if (leadmarked(substr(t, 1, c - 1))) return 1
			t = substr(t, c + 1)
		}
		return 0
	}
	{
		line = $0
		if (notemarked(line)) next
		if (line ~ /^[ \t]*\|/) { scan(line, NR, ""); next }
		gsub(/\. |; /, "\n", line)
		n = split(line, parts, "\n")
		for (j = 1; j <= n; j++) scan(parts[j], NR, (j < n) ? parts[j + 1] : "")
	}' "$ROOT/$pf" >>"$findings"
done <"$work/files"

# Generated Markdown.
if ! gen_md "$JSON" | cmp -s - "$MD"; then
	fail "md: docs/bug-classes.md is stale (run scripts/plan-coherence.sh --write-md)"
fi

# The path to OlympOS (CP 9.13d).
path_out="$(path_tool check)" || { echo "plan-coherence: the path check cannot run" >&2; exit 2; }
printf '%s\n' "$path_out" | grep '^FAIL ' >>"$findings"
path_counts="$(printf '%s\n' "$path_out" | sed -n 's/^PATH //p')"
if ! path_tool md 2>/dev/null | cmp -s - "$PATHMD"; then
	fail "md: docs/path.md is stale (run scripts/plan-coherence.sh --write-md)"
fi

n="$(grep -c '^FAIL ' "$findings" || true)"
sort -u "$findings"
classes="$(jq '.classes | length' "$JSON")"
items="$(jq '.items | length' "$JSON")"
if [ "$n" -eq 0 ]; then
	echo "plan-coherence: pass ($classes classes, $items items, $(wc -l <"$work/anchors") decisions, $(wc -l <"$work/files") plan files, every listed class caught by $(jq -r .gate_release "$JSON") or ruled; path: $path_counts)"
	exit 0
fi
echo "plan-coherence: FAIL ($(sort -u "$findings" | grep -c '^FAIL ') findings)"
exit 1
