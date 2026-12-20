#!/usr/bin/env bash
# scripts/plan-coherence.sh (CP 8.21g): every known bug class has a catcher in or
# before the gate release (v0.4.1) or an exception Andrew ruled on, and every
# scheduled item has exactly one home in the plan.
#
# Usage:
#   scripts/plan-coherence.sh [--root <dir>]   check (exit 0 = pass, 1 = fail)
#   scripts/plan-coherence.sh --write-md        regenerate docs/bug-classes.md
#   scripts/plan-coherence.sh --self-test       seeded defects are each caught
#   scripts/plan-coherence.sh --fixture <dir>   write a clean fixture into <dir>
#                                               (for other scripts' tests)
#
# Reads <root>/docs/bug-classes.json and prints one line per finding:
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
#   md          docs/bug-classes.md is the generated view of the JSON
set -uo pipefail

ROOT=""
MODE=check
while [ $# -gt 0 ]; do
	case "$1" in
	--root) ROOT="${2:?--root needs a directory}"; shift 2 ;;
	--write-md) MODE=write-md; shift ;;
	--self-test) MODE=self-test; shift ;;
	--fixture) MODE=fixture; FIXDIR="${2:?--fixture needs a directory}"; shift 2 ;;
	-h | --help) sed -n '2,36p' "$0"; exit 0 ;;
	*) echo "plan-coherence: unknown argument: $1" >&2; exit 2 ;;
	esac
done
SELF="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$(basename "${BASH_SOURCE[0]}")"
[ -n "$ROOT" ] || ROOT="$(cd "$(dirname "$SELF")/.." && pwd)"
JSON="$ROOT/docs/bug-classes.json"
MD="$ROOT/docs/bug-classes.md"

command -v jq >/dev/null 2>&1 || { echo "plan-coherence: jq not found" >&2; exit 2; }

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
	gen_md "$JSON" >"$MD.tmp" && mv "$MD.tmp" "$MD" || { echo "plan-coherence: write-md FAILED" >&2; rm -f "$MD.tmp"; exit 1; }
	echo "plan-coherence: wrote $MD"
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
		printf 'The `lane-a` lane lands in v9.1.0.\n' >"$d/docs/rel1/draft.md"
		printf 'Pilot uses `lane-a` from v9.1.0.\n' >"$d/docs/rel2/draft.md"
		cat >"$d/docs/bug-classes.json" <<-'EOF'
		{"schema": 1, "gate_release": "v9.1.0", "releases": ["v9.1.0", "v9.2.0"], "release_tokens": {},
		 "spine": {"source": "docs/research/spine.md", "rows": ["r1", "r2"]},
		 "plan_files": ["docs/rel1/draft.md", "docs/rel2/draft.md"],
		 "markers": ["moved"],
		 "stale_phrases": [{"text": "host port", "decision": "D1"}],
		 "axes": {"ax": "an axis"},
		 "decisions": [
		  {"id": "D0", "source": "docs/research/decisions.md", "anchor": "| D0 |", "summary": "old", "superseded_by": "D2"},
		  {"id": "D1", "source": "docs/research/decisions.md", "anchor": "| D1 |", "summary": "one"},
		  {"id": "D2", "source": "docs/research/decisions.md", "anchor": "| D2 |", "summary": "two"}],
		 "items": [
		  {"id": "lane-a", "kind": "lane", "release": "v9.1.0", "status": "planned", "home": "src/gate.c", "decision": "D1", "names": ["lane-a"]},
		  {"id": "pilot", "kind": "pilot", "release": "v9.2.0", "status": "planned", "home": "src/gate.c", "decision": "D1"}],
		 "classes": [
		  {"id": "C1", "axis": "ax", "definition": "a class", "catchers": [{"item": "lane-a", "how": "runs it"}], "needed_by": ["pilot"]},
		  {"id": "C2", "axis": "ax", "definition": "an excepted class", "catchers": [], "exception": {"decision": "D2", "why": "ruled"}}],
		 "risks": [{"id": "R1", "definition": "a risk", "owner": "lane-a", "by": "v9.1.0"}]}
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
	# expect <name> <check> <jq filter or empty> [plan edit command]
	fails=0
	expect() {
		local name="$1" check="$2" filter="$3" edit="${4:-}" d="$tmp/$1" out
		mkfix "$d" || { echo "self-test $name: FAILED to build fixture"; fails=$((fails + 1)); return; }
		if [ -n "$filter" ]; then
			jq "$filter" "$d/docs/bug-classes.json" >"$d/j.tmp" && mv "$d/j.tmp" "$d/docs/bug-classes.json"
			bash "$SELF" --root "$d" --write-md >/dev/null
		fi
		[ -n "$edit" ] && (cd "$d" && eval "$edit")
		out="$(bash "$SELF" --root "$d" 2>&1)"
		if [ "$check" = pass ]; then
			if printf '%s\n' "$out" | grep -q '^plan-coherence: pass'; then echo "self-test $name: ok (clean fixture passes)"; else echo "self-test $name: FAILED (clean fixture did not pass)"; printf '%s\n' "$out" | sed 's/^/    /'; fails=$((fails + 1)); fi
			return
		fi
		if printf '%s\n' "$out" | grep -q "^FAIL $check:"; then
			echo "self-test $name: ok ($(printf '%s\n' "$out" | grep -m1 "^FAIL $check:"))"
		else
			echo "self-test $name: FAILED (no 'FAIL $check:' line)"; printf '%s\n' "$out" | sed 's/^/    /'; fails=$((fails + 1))
		fi
	}
	expect clean pass ''
	expect no-catcher no-catcher '.classes[1].exception = null'
	expect no-catcher-late no-catcher '.items[0].release = "v9.2.0"'
	expect no-catcher-candidate no-catcher '.items[0].status = "candidate"'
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
	expect md md '' "printf 'edited\\n' >>docs/bug-classes.md"
	if [ "$fails" -eq 0 ]; then echo "plan-coherence self-test: pass"; exit 0; fi
	echo "plan-coherence self-test: FAIL ($fails)"; exit 1
fi

# ---------------------------------------------------------------- check
[ -f "$JSON" ] || { echo "FAIL schema: $JSON not found"; echo "plan-coherence: FAIL (1 findings)"; exit 1; }
jq -e . "$JSON" >/dev/null 2>&1 || { echo "FAIL schema: $JSON is not valid JSON"; echo "plan-coherence: FAIL (1 findings)"; exit 1; }

findings="$(mktemp)" || exit 2
trap 'rm -f "$findings"' EXIT
fail() { printf 'FAIL %s\n' "$*" >>"$findings"; }

# Checks that need only the JSON.
jq -r '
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
    ($d.items[] | select((.status | IN("exists", "planned", "candidate")) | not) | "schema: item \(.id) has unknown status \(.status)"),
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
' "$JSON" | sed 's/^/FAIL /' >>"$findings"

# Item homes exist.
while IFS=$'\t' read -r id home; do
	[ -e "$ROOT/$home" ] || fail "schema: item $id home $home does not exist"
done < <(jq -r '.items[] | [.id, .home] | @tsv' "$JSON")

# Decision anchors.
while IFS=$'\t' read -r id src anchor sup; do
	if [ ! -f "$ROOT/$src" ]; then fail "anchor: decision $id source $src does not exist"; continue; fi
	n="$(grep -c -F -- "$anchor" "$ROOT/$src")"
	if [ "$n" -eq 0 ]; then fail "anchor: decision $id: '$anchor' not found in $src"; continue; fi
	if [ "$n" -gt 1 ]; then fail "anchor: decision $id: '$anchor' occurs $n times in $src"; continue; fi
	line="$(grep -F -- "$anchor" "$ROOT/$src")"
	case "$line" in
	*'[Superseded'* | *'**Superseded'* | *'[**Superseded'*)
		[ -n "$sup" ] || fail "anchor: decision $id is marked Superseded in $src but recorded as current" ;;
	esac
done < <(jq -r '.decisions[] | [.id, .source, .anchor, (.superseded_by // "")] | @tsv' "$JSON")

# Spine order.
spine_src="$(jq -r '.spine.source' "$JSON")"
if [ -f "$ROOT/$spine_src" ]; then
	prev=0
	while IFS= read -r row; do
		ln="$(awk -v r="$row" 'BEGIN{FS=" \\| "} /^## The spine/{s=1} s && /^\| /{c=$1; sub(/^\| /,"",c); if (c==r){print NR; exit}}' "$ROOT/$spine_src")"
		if [ -z "$ln" ]; then fail "spine: row '$row' not in the spine table of $spine_src"; continue; fi
		[ "$ln" -gt "$prev" ] || fail "spine: row '$row' is out of order in $spine_src"
		prev="$ln"
	done < <(jq -r '.spine.rows[]' "$JSON")
else
	fail "spine: source $spine_src does not exist"
fi

# Plan-file scans: double homes and stale phrases, one sentence at a time.
names_tsv="$(mktemp)"; tokens_tsv="$(mktemp)"; markers_txt="$(mktemp)"; stale_txt="$(mktemp)"
trap 'rm -f "$findings" "$names_tsv" "$tokens_tsv" "$markers_txt" "$stale_txt"' EXIT
jq -r '.items[] | .release as $r | .id as $i | (.names // [])[] | [., $r, $i] | @tsv' "$JSON" >"$names_tsv"
jq -r '.release_tokens // {} | to_entries[] | [.key, .value] | @tsv' "$JSON" >"$tokens_tsv"
jq -r '.markers[]' "$JSON" >"$markers_txt"
jq -r '.stale_phrases[]? | .text' "$JSON" >"$stale_txt"
while IFS= read -r pf; do
	[ -f "$ROOT/$pf" ] || { fail "schema: plan file $pf does not exist"; continue; }
	awk -v file="$pf" -v NAMES="$names_tsv" -v TOKENS="$tokens_tsv" -v MARKERS="$markers_txt" -v STALE="$stale_txt" '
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
done < <(jq -r '.plan_files[]' "$JSON")

# Generated Markdown.
if ! gen_md "$JSON" | cmp -s - "$MD"; then
	fail "md: docs/bug-classes.md is stale (run scripts/plan-coherence.sh --write-md)"
fi

n="$(grep -c '^FAIL ' "$findings" || true)"
sort -u "$findings"
classes="$(jq '.classes | length' "$JSON")"
items="$(jq '.items | length' "$JSON")"
if [ "$n" -eq 0 ]; then
	echo "plan-coherence: pass ($classes classes, $items items, every class caught by $(jq -r .gate_release "$JSON") or ruled)"
	exit 0
fi
echo "plan-coherence: FAIL ($(sort -u "$findings" | grep -c '^FAIL ') findings)"
exit 1
