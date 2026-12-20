#!/bin/sh
# scripts/drift-check.sh (CP 7.19j, Rev 8.3 Q16 & Q17): check every remaining
# sync edge from plan-of-attack §12 with section-aware parsing.
#
# Usage:
#   scripts/drift-check.sh [--root <dir>] [--mirrors-dir <dir>]
#                          [--image <name>] [--no-docker]
#
# Prints exactly one line per sync edge:
#   <STATUS> <edge-name>: <detail>
# where <STATUS> is OK, DRIFT, or UNCHECKED.
#
# Edges (and trailing-verify, CP 8.21j; plan-coherence, below): index-cards-state, index-headings,
# index-narrative-deps,
# roadmap-decisions, timing-wording, image-budget, manifest-fields,
# standalone-mirrors and strictness. The strictness edge (CP 8.11a) runs the
# sibling scripts/strictness-check.sh that sits next to this script:
#   <this script's dir>/strictness-check.sh --root <root>
# as an argv list (no shell, stdin /dev/null, 300 s timeout) and prints
#   OK strictness: <its last stdout line>
#   DRIFT strictness: <first stdout line> (+<k> more)
#   DRIFT strictness: cannot run (exit <N or error>)
# (k = the further LOOSENING, UNSIGNED, BAD and EXPIRED lines; TIGHTENED lines
# and the final FAIL summary are not counted).
# No flag or environment variable skips this edge.
#
# The trailing-verify edge (CP 8.21j) runs the sibling
#   <this script's dir>/trailing-verify.sh drift --root <root>
# the same way (argv list, stdin /dev/null, 60 s timeout) and prints its line:
#   OK trailing-verify: ... (the previous card's close commit has a pass
#     stamp, or its trailing run is going, or there is no close yet)
#   DRIFT trailing-verify: ... (the run failed, stopped, or was never started)
# No flag or environment variable skips this edge either.
#
# The plan-coherence edge (CP 8.21g follow-up, Andrew 2026-12-17) runs the
# sibling
#   <this script's dir>/plan-coherence.sh --root <root>
# the same way (argv list, stdin /dev/null, 120 s timeout) and prints
#   OK plan-coherence: <its pass line>
#   DRIFT plan-coherence: <its first FAIL line> (+<k> more)
#   DRIFT plan-coherence: cannot run (exit <N or error>)
# so every card catches plan drift (a class without a catcher by v0.4.1, an
# item with two homes, a stale phrase), not only release closes. No flag or
# environment variable skips this edge.
#
# The verify-globs edge (CP 8.12) reports a card whose fenced Verify block
# lists core/* or examples/* bare (no trailing slash): since CP 7.19
# core/embed.go sits beside the slices and such a loop fails on it first.
#
# Exit codes:
#   0  all edges are OK or UNCHECKED (zero DRIFT)
#   1  one or more edges reported DRIFT
#   2  bad CLI usage or missing python3
#
# Invariants:
#   - Read-only: never modifies any file (no auto-fixing).
#   - Section-aware parsing only: never reads the first matching number in a file.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
DEFAULT_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)

command -v python3 >/dev/null 2>&1 || {
    printf 'drift-check: python3 is required\n' >&2
    exit 2
}

exec python3 - "$DEFAULT_ROOT" "$@" <<'PY'
import argparse
import errno
import hashlib
import json
import os
import re
import stat
import subprocess
import sys
from pathlib import Path

VALID_STATUSES = ("done", "todo", "superseded", "moved")
CP_ID_RE = re.compile(r"^[0-9]+\.[0-9]+[a-z]?$")
CP_ID_TOKEN_RE = re.compile(r"\b([0-9]+\.[0-9]+[a-z]?)\b")
MILESTONE_HEADING_RE = re.compile(r"^## (M(?:0|[1-9][0-9]*)): .+ \((\d+)\)\s*$")
MILESTONE_ANY_HEADING_RE = re.compile(r"^## (M(?:0|[1-9][0-9]*)):")
TOTALS_LINE_RE = re.compile(
    r"^\*\*Totals:\*\* \*\*(\d+) checkpoint rows \((\d+) active, (\d+) superseded, (\d+) moved\)\*\* in (\d+) milestones: ([^.\n]+)\."
)
CURRENT_CP_RE = re.compile(r"\*\*CP ([0-9]+\.[0-9]+[a-z]?) done\b")
CURRENT_REOPENED_RE = re.compile(r"\*\*CP ([0-9]+\.[0-9]+[a-z]?) reopened\b")
CURRENT_MCLOSE_RE = re.compile(r"\*\*M(?:0|[1-9][0-9]*) (?:close|closed)\b")
NEXT_CP_RE = re.compile(r"\*\*CP ([0-9]+\.[0-9]+[a-z]?):")
NEXT_MCLOSE_RE = re.compile(r"\*\*M(?:0|[1-9][0-9]*) close\b")
RATIO_RE = re.compile(r"(?:≥|>=)\s*1\.00[×x]")

# Registered standalone slice mirrors (authoritative list: STATE.md &
# agent-brain PROCEDURES.md §2). Add a tuple here whenever a new standalone
# tartarus-* repo is created.
MIRROR_REGISTRY = (
    ("core/t_json", "tartarus-json"),
    ("core/t_sha256", "tartarus-sha256"),
)
MIRROR_IGNORED_FILES = frozenset({".tartarus-state.json"})


class ReadError(Exception):
    pass


def read_text_exact(path: Path) -> str:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags)
    except FileNotFoundError:
        raise ReadError(f"missing file: {path}")
    except OSError as exc:
        if exc.errno == errno.ELOOP or path.is_symlink():
            raise ReadError(f"refusing symlink: {path}")
        raise ReadError(f"cannot open {path}: {exc}")

    fh = None
    fd_owned = True
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode):
            raise ReadError(f"refusing non-regular file: {path}")
        fh = os.fdopen(fd, "r", encoding="utf-8", newline="")
        fd_owned = False
        try:
            return fh.read()
        except (OSError, UnicodeDecodeError) as exc:
            raise ReadError(f"cannot read UTF-8 text from {path}: {exc}")
    finally:
        if fh is not None:
            fh.close()
        elif fd_owned:
            os.close(fd)


def read_bytes_exact(path: Path) -> bytes:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags)
    except FileNotFoundError:
        raise ReadError(f"missing file: {path}")
    except OSError as exc:
        if exc.errno == errno.ELOOP or path.is_symlink():
            raise ReadError(f"refusing symlink: {path}")
        raise ReadError(f"cannot open {path}: {exc}")

    fh = None
    fd_owned = True
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode):
            raise ReadError(f"refusing non-regular file: {path}")
        fh = os.fdopen(fd, "rb")
        fd_owned = False
        try:
            return fh.read()
        except OSError as exc:
            raise ReadError(f"cannot read bytes from {path}: {exc}")
    finally:
        if fh is not None:
            fh.close()
        elif fd_owned:
            os.close(fd)


def split_md_row(line: str) -> list[str]:
    """Split a Markdown table row into stripped cells, respecting backticks and \\|."""
    s = line.strip()
    if not s.startswith("|") or not s.endswith("|"):
        return []
    inner = s[1:-1]
    cells: list[str] = []
    buf: list[str] = []
    in_code = False
    i = 0
    n = len(inner)
    while i < n:
        ch = inner[i]
        if ch == "\\" and not in_code and i + 1 < n and inner[i + 1] == "|":
            buf.append("\\|")
            i += 2
            continue
        if ch == "`":
            in_code = not in_code
            buf.append(ch)
            i += 1
            continue
        if ch == "|" and not in_code:
            cells.append("".join(buf).strip())
            buf = []
            i += 1
            continue
        buf.append(ch)
        i += 1
    cells.append("".join(buf).strip())
    return cells


def last_nonempty_cell(cells: list[str]) -> str:
    for c in reversed(cells):
        if c:
            return c
    return ""


def strip_parens(text: str) -> str:
    """Remove parenthetical prose notes (one or nested levels) without regex backtracking."""
    out: list[str] = []
    depth = 0
    for ch in text:
        if ch == "(":
            depth += 1
        elif ch == ")":
            if depth > 0:
                depth -= 1
        elif depth == 0:
            out.append(ch)
    return "".join(out)


def parse_dep_ids(cell: str) -> set[str]:
    cleaned = strip_parens(cell)
    cleaned = cleaned.replace("**", "").replace("`", "")
    low = cleaned.strip().lower()
    if low in ("", "none", "—", "-", "n/a"):
        return set()
    return set(CP_ID_TOKEN_RE.findall(cleaned))


def parse_index(root: Path):
    path = root / "docs/v0.4.0/checkpoints/index.md"
    raw = read_text_exact(path)
    lines = raw.splitlines()

    totals_matches = []
    for idx, ln in enumerate(lines, 1):
        if ln.startswith("**Totals:**"):
            totals_matches.append((idx, ln))

    rows: dict[str, dict[str, str]] = {}
    row_order: list[str] = []
    dup_ids: list[str] = []
    bad_statuses: list[str] = []
    headings: dict[str, int | None] = {}
    section_counts: dict[str, int] = {}
    section_statuses: dict[str, dict[str, int]] = {}
    milestone_order: list[str] = []

    cur_m: str | None = None
    for ln in lines:
        hm = MILESTONE_HEADING_RE.match(ln)
        if hm:
            cur_m = hm.group(1)
            if cur_m not in section_counts:
                milestone_order.append(cur_m)
                section_counts[cur_m] = 0
                section_statuses[cur_m] = {s: 0 for s in VALID_STATUSES}
            headings[cur_m] = int(hm.group(2))
            continue
        any_m = MILESTONE_ANY_HEADING_RE.match(ln)
        if any_m:
            cur_m = any_m.group(1)
            if cur_m not in section_counts:
                milestone_order.append(cur_m)
                section_counts[cur_m] = 0
                section_statuses[cur_m] = {s: 0 for s in VALID_STATUSES}
            headings[cur_m] = None
            continue
        if ln.startswith("## "):
            cur_m = None
            continue
        if cur_m is None or not ln.lstrip().startswith("|"):
            continue
        cells = split_md_row(ln)
        if len(cells) < 4:
            continue
        cid = cells[0]
        if not CP_ID_RE.match(cid):
            continue
        status = last_nonempty_cell(cells)
        if cid in rows:
            dup_ids.append(cid)
            continue
        if status not in VALID_STATUSES:
            bad_statuses.append(f"{cid}={status!r}")
        rows[cid] = {
            "milestone": cur_m,
            "title": cells[1],
            "deps": cells[2],
            "status": status,
        }
        row_order.append(cid)
        section_counts[cur_m] += 1
        if status in section_statuses[cur_m]:
            section_statuses[cur_m][status] += 1

    return {
        "raw": raw,
        "lines": lines,
        "totals_matches": totals_matches,
        "rows": rows,
        "row_order": row_order,
        "dup_ids": dup_ids,
        "bad_statuses": bad_statuses,
        "headings": headings,
        "section_counts": section_counts,
        "section_statuses": section_statuses,
        "milestone_order": milestone_order,
    }


def parse_cards(root: Path):
    cp_dir = root / "docs/v0.4.0/checkpoints"
    cards: dict[str, dict[str, str | None]] = {}
    dup_cards: list[str] = []
    for p in sorted(cp_dir.glob("M*.md")):
        if not re.match(r"^M(?:0|[1-9][0-9]*)\.md$", p.name):
            continue
        mname = p.stem
        lines = read_text_exact(p).splitlines()
        cur_id: str | None = None
        in_header_table = False
        header_done = False
        for ln in lines:
            cm = re.match(r"^### CP ([0-9]+\.[0-9]+[a-z]?):\s*(.+)$", ln)
            if cm:
                cur_id = cm.group(1)
                if cur_id in cards:
                    dup_cards.append(cur_id)
                else:
                    cards[cur_id] = {"milestone": mname, "deps": None}
                in_header_table = False
                header_done = False
                continue
            if cur_id is None or header_done:
                continue
            stripped = ln.strip()
            if stripped.startswith("|"):
                in_header_table = True
                cells = split_md_row(ln)
                if len(cells) >= 2 and cells[0] == "Depends on":
                    cards[cur_id]["deps"] = cells[1]
            elif in_header_table:
                header_done = True
    return cards, dup_cards


def parse_state_sections(root: Path):
    raw = read_text_exact(root / "docs/v0.4.0/STATE.md")
    lines = raw.splitlines()
    top_rows: dict[str, list[str]] = {}
    # Per card: closes minus "<cp> (reopened)" rows (checkpoint-close.sh
    # --reopen). 1 is a closed card, 0 a reopened one.
    done_log: dict[str, int] = {}
    carry_rows: list[list[str]] = []

    section = "top"
    for ln in lines:
        if ln.startswith("## Done log"):
            section = "done_log"
            continue
        if ln.startswith("## "):
            section = "other"
            continue
        if ln.startswith("### Carry-forward index"):
            section = "carry"
            continue
        if ln.startswith("### "):
            if section == "carry":
                section = "other"
            continue

        if section == "top":
            cells = split_md_row(ln)
            if len(cells) >= 2 and cells[0] not in ("Field", ":-", "---"):
                top_rows.setdefault(cells[0], []).append(cells[1])
        elif section == "done_log":
            cells = split_md_row(ln)
            if len(cells) >= 2:
                cp = cells[1].removesuffix(" (reopened)")
                if CP_ID_RE.match(cp):
                    done_log[cp] = done_log.get(cp, 0) + (1 if cp == cells[1] else -1)
        elif section == "carry":
            cells = split_md_row(ln)
            if len(cells) >= 3 and cells[0] not in ("Checkpoint", ":-", "---"):
                carry_rows.append(cells)

    return top_rows, done_log, carry_rows


def check_index_cards_state(root: Path, idx_data) -> tuple[str, str]:
    drifts: list[str] = []
    rows = idx_data["rows"]
    if idx_data["dup_ids"]:
        drifts.append(f"duplicate index ids {','.join(idx_data['dup_ids'])}")
    if idx_data["bad_statuses"]:
        drifts.append(f"invalid status {','.join(idx_data['bad_statuses'])}")

    total = len(rows)
    done = sum(1 for r in rows.values() if r["status"] == "done")
    todo = sum(1 for r in rows.values() if r["status"] == "todo")
    sup = sum(1 for r in rows.values() if r["status"] == "superseded")
    moved = sum(1 for r in rows.values() if r["status"] == "moved")
    active = done + todo

    # Check index.md **Totals:** line
    tm_list = idx_data["totals_matches"]
    if len(tm_list) != 1:
        drifts.append(f"expected 1 **Totals:** line in index.md, found {len(tm_list)}")
    else:
        tm = TOTALS_LINE_RE.match(tm_list[0][1])
        if not tm:
            drifts.append("malformed **Totals:** line in index.md")
        else:
            t_total, t_act, t_sup, t_mov, t_ms = (int(tm.group(i)) for i in range(1, 6))
            if (t_total, t_act, t_sup, t_mov) != (total, active, sup, moved):
                drifts.append(
                    f"index Totals says {t_total}/{t_act}/{t_sup}/{t_mov}, rows have {total}/{active}/{sup}/{moved}"
                )
            if t_ms != len(idx_data["milestone_order"]):
                drifts.append(
                    f"index Totals says {t_ms} milestones, found {len(idx_data['milestone_order'])}"
                )
            per_m_text = tm.group(6)
            per_m_seen: dict[str, tuple[int, str | None]] = {}
            for pm in re.finditer(r"(M(?:0|[1-9][0-9]*))\s+(\d+)(?:\s*\(([^)]*)\))?", per_m_text):
                per_m_seen[pm.group(1)] = (int(pm.group(2)), pm.group(3))
            for mname in idx_data["milestone_order"]:
                actual_n = idx_data["section_counts"][mname]
                if mname not in per_m_seen:
                    drifts.append(f"index Totals missing {mname}")
                    continue
                stated_n, detail = per_m_seen[mname]
                if stated_n != actual_n:
                    drifts.append(f"index Totals {mname}={stated_n} != {actual_n}")
                if detail:
                    st_map = idx_data["section_statuses"][mname]
                    m_act = st_map["done"] + st_map["todo"]
                    want_map = {
                        "active": m_act,
                        "superseded": st_map["superseded"],
                        "moved": st_map["moved"],
                    }
                    seen_labels: set[str] = set()
                    for part in re.split(r"[,;]", detail):
                        part_s = part.strip()
                        if not part_s:
                            continue
                        pm_part = re.fullmatch(r"(\d+)\s+(active|superseded|moved)", part_s)
                        if not pm_part:
                            drifts.append(f"index Totals {mname} unparseable detail {part_s!r}")
                            continue
                        val_n, lbl = int(pm_part.group(1)), pm_part.group(2)
                        if lbl in seen_labels:
                            drifts.append(f"index Totals {mname} duplicate {lbl}")
                            continue
                        seen_labels.add(lbl)
                        if val_n != want_map[lbl]:
                            drifts.append(f"index Totals {mname} {lbl}={val_n} != {want_map[lbl]}")

    # Check M*.md cards bijection and Depends on cells
    cards, dup_cards = parse_cards(root)
    if dup_cards:
        drifts.append(f"duplicate cards {','.join(dup_cards)}")
    missing_cards = [cid for cid in idx_data["row_order"] if cid not in cards]
    extra_cards = sorted(cid for cid in cards if cid not in rows)
    if missing_cards:
        drifts.append(f"missing cards {','.join(missing_cards[:5])}")
    if extra_cards:
        drifts.append(f"orphan cards {','.join(extra_cards[:5])}")
    for cid, r in rows.items():
        if cid not in cards:
            continue
        if cards[cid]["milestone"] != r["milestone"]:
            drifts.append(f"card {cid} in {cards[cid]['milestone']}.md, index has {r['milestone']}")
        if r["status"] != "superseded":
            c_deps = cards[cid]["deps"]
            if c_deps is None:
                drifts.append(f"card {cid} missing Depends on row")
            elif parse_dep_ids(c_deps) != parse_dep_ids(r["deps"]):
                drifts.append(f"deps mismatch on {cid}: index={sorted(parse_dep_ids(r['deps']))} card={sorted(parse_dep_ids(c_deps))}")

    # Check STATE.md top metadata table and Done log
    top_rows, done_log, _ = parse_state_sections(root)
    done_log_ids = {cid for cid, n in done_log.items() if n > 0}
    reopened_ids = {cid for cid, n in done_log.items() if n == 0}
    unmatched = sorted(cid for cid, n in done_log.items() if n < 0)
    if unmatched:
        drifts.append(f"STATE.md Done log reopens without a close: {','.join(unmatched[:5])}")

    pr_vals = top_rows.get("Plan revision", [])
    if len(pr_vals) != 1:
        drifts.append(f"expected 1 Plan revision row in STATE.md, found {len(pr_vals)}")
    else:
        pr = pr_vals[0]
        # Anchor after the latest 'Rev X.Y' revision marker when present so
        # retracted counts from earlier revisions can never be matched.
        rev_marks = list(re.finditer(r"Rev\s+\d+\.\d+\b", pr))
        pr_scope = pr[rev_marks[-1].end():] if rev_marks else pr
        dt_matches = list(re.finditer(r"(\d+)\s+done,\s+(\d+)\s+to\s+do", pr_scope))
        if not dt_matches:
            drifts.append("STATE.md Plan revision missing '<N> done, <M> to do'")
        else:
            last_dt = dt_matches[-1]
            s_done, s_todo = int(last_dt.group(1)), int(last_dt.group(2))
            if (s_done, s_todo) != (done, todo):
                drifts.append(f"STATE.md Plan revision says {s_done} done/{s_todo} to do, index has {done}/{todo}")
            tail = pr_scope[last_dt.end():]
            full_m = re.match(
                r"\s*\((\d+)\s+rows\s*/\s*(\d+)\s+active;\s*(\d+)\s+superseded,\s*(\d+)\s+moved\)",
                tail,
            )
            if full_m:
                st_tuple = tuple(int(full_m.group(i)) for i in range(1, 5))
                if st_tuple != (total, active, sup, moved):
                    drifts.append(f"STATE.md Plan revision totals {st_tuple} != {(total, active, sup, moved)}")
        now_matches = list(re.finditer(r"now\s+\*\*(\d+)\s+rows\s*/\s*(\d+)\s+active\*\*", pr_scope))
        if now_matches:
            last_now = now_matches[-1]
            if (int(last_now.group(1)), int(last_now.group(2))) != (total, active):
                drifts.append(
                    f"STATE.md Plan revision 'now' says {last_now.group(1)}/{last_now.group(2)}, index has {total}/{active}"
                )

    cur_vals = top_rows.get("**Current**", [])
    if len(cur_vals) != 1:
        drifts.append(f"expected 1 Current row in STATE.md, found {len(cur_vals)}")
    else:
        cur = cur_vals[0]
        cm = CURRENT_CP_RE.search(cur)
        rm = CURRENT_REOPENED_RE.search(cur)
        if rm:
            # A card its failed trailing run reopened (CP 8.21j): open in the
            # index, reopened in the Done log, and the next work.
            cur_cp = rm.group(1)
            if cur_cp not in rows or rows[cur_cp]["status"] != "todo":
                drifts.append(f"STATE.md Current says CP {cur_cp} is reopened, index.md does not have it as todo")
            if cur_cp not in reopened_ids:
                drifts.append(f"STATE.md Current says CP {cur_cp} is reopened, the Done log does not")
            nm = NEXT_CP_RE.search(" ".join(top_rows.get("**Next**", [])))
            if not nm or nm.group(1) != cur_cp:
                drifts.append(f"STATE.md Current says CP {cur_cp} is reopened, Next is another item")
        elif cm:
            cur_cp = cm.group(1)
            if cur_cp not in rows or rows[cur_cp]["status"] != "done":
                drifts.append(f"STATE.md Current CP {cur_cp} is not done in index.md")
            if cur_cp not in done_log_ids:
                drifts.append(f"STATE.md Current CP {cur_cp} missing from Done log")
        elif not CURRENT_MCLOSE_RE.search(cur):
            drifts.append("STATE.md Current names neither a done CP nor a milestone close")

    nxt_vals = top_rows.get("**Next**", [])
    if len(nxt_vals) != 1:
        drifts.append(f"expected 1 Next row in STATE.md, found {len(nxt_vals)}")
    else:
        nxt = nxt_vals[0]
        nm = NEXT_CP_RE.search(nxt)
        if nm:
            nxt_cp = nm.group(1)
            if nxt_cp not in rows:
                drifts.append(f"STATE.md Next CP {nxt_cp} not in index.md")
            elif rows[nxt_cp]["status"] != "todo":
                drifts.append(f"STATE.md Next CP {nxt_cp} has status {rows[nxt_cp]['status']} (expected todo)")
        elif not NEXT_MCLOSE_RE.search(nxt):
            drifts.append("STATE.md Next names neither a todo CP nor a milestone close")

    not_done_in_log = sorted(cid for cid in done_log_ids if cid not in rows or rows[cid]["status"] != "done")
    if not_done_in_log:
        drifts.append(f"STATE.md Done log CPs not done in index: {','.join(not_done_in_log[:5])}")
    done_but_reopened = sorted(cid for cid in reopened_ids if cid in rows and rows[cid]["status"] == "done")
    if done_but_reopened:
        drifts.append(f"STATE.md Done log reopened CPs still done in index: {','.join(done_but_reopened[:5])}")

    if drifts:
        return "DRIFT", "; ".join(drifts)
    return "OK", f"{total} rows ({done} done, {todo} todo, {sup} superseded, {moved} moved), {len(cards)} cards"


def check_index_headings(root: Path, idx_data) -> tuple[str, str]:
    drifts: list[str] = []
    for mname in idx_data["milestone_order"]:
        stated = idx_data["headings"].get(mname)
        actual = idx_data["section_counts"][mname]
        if stated is None:
            drifts.append(f"index.md heading {mname} missing (<N>) count")
        elif stated != actual:
            drifts.append(f"index.md heading {mname} says ({stated}), has {actual} rows")

    ms_path = root / "docs/v0.4.0/checkpoints/milestones.md"
    ms_raw = read_text_exact(ms_path)
    cur_ms: str | None = None
    ms_found: dict[str, tuple[int, int | None]] = {}
    for ln in ms_raw.splitlines():
        mm = MILESTONE_ANY_HEADING_RE.match(ln)
        if mm:
            cur_ms = mm.group(1)
            continue
        if ln.startswith("## "):
            cur_ms = None
            continue
        if cur_ms and ln.startswith("**Checkpoints.**"):
            cm = re.search(r"\((\d+)(?:\s+rows)?([;)])", ln)
            if not cm:
                drifts.append(f"milestones.md {cur_ms} Checkpoints line missing count")
            else:
                ms_total = int(cm.group(1))
                act_m = re.search(r"\([^)]*?(\d+)\s+active\b", ln)
                ms_active = int(act_m.group(1)) if act_m else None
                ms_found[cur_ms] = (ms_total, ms_active)

    for mname in idx_data["milestone_order"]:
        actual = idx_data["section_counts"][mname]
        st_map = idx_data["section_statuses"][mname]
        actual_active = st_map["done"] + st_map["todo"]
        if mname not in ms_found:
            drifts.append(f"milestones.md missing Checkpoints count for {mname}")
            continue
        ms_total, ms_active = ms_found[mname]
        if ms_total != actual:
            drifts.append(f"milestones.md {mname} says {ms_total}, index has {actual}")
        if ms_active is not None and ms_active != actual_active:
            drifts.append(f"milestones.md {mname} says {ms_active} active, index has {actual_active}")

    if drifts:
        return "DRIFT", "; ".join(drifts)
    return "OK", f"{len(idx_data['milestone_order'])} milestone headings match row counts in index.md and milestones.md"


def check_index_narrative_deps(idx_data) -> tuple[str, str]:
    lines = idx_data["lines"]
    rows = idx_data["rows"]
    in_sec = False
    bullets: list[str] = []
    for ln in lines:
        if ln.strip() == "**Placement decisions taken in this index.**":
            in_sec = True
            continue
        if in_sec:
            if MILESTONE_ANY_HEADING_RE.match(ln) or ln.startswith("## "):
                break
            if ln.startswith("- "):
                bullets.append(ln[2:].strip())

    if not bullets:
        return "DRIFT", "missing 'Placement decisions taken in this index.' bullets in index.md"

    pairs: list[tuple[str, str]] = []
    for b in bullets:
        # Pattern 1: "... lands early (3.4), and everything written in .S comes after it: ... (3.5), ... (5.1)..."
        m1 = re.search(r"lands early \(([0-9]+\.[0-9]+[a-z]?)\).*?comes after it:([^.\n]+)", b)
        if m1:
            prereq = m1.group(1)
            for tm in re.finditer(r"\(([0-9]+\.[0-9]+[a-z]?)\)", m1.group(2)):
                pairs.append((tm.group(1), prereq))

        # Pattern 2: "... lands in **M9 as 9.12**, after ... (9.5), ... (9.8), ... (9.9), ... (9.10, ...), ... (9.11); ... (7.14)."
        m2 = re.search(r"lands in \*\*M\d+ as ([0-9]+\.[0-9]+[a-z]?)\*\*, after ([^\n]+)", b)
        if m2:
            target = m2.group(1)
            for pm in re.finditer(r"\(([0-9]+\.[0-9]+[a-z]?)(?:[,)])", m2.group(2)):
                pairs.append((target, pm.group(1)))

        # Pattern 3: "... (7.7) lands right after ... (7.6)"
        m3 = re.search(r"\(([0-9]+\.[0-9]+[a-z]?)\) lands right after [^\n]*?\(([0-9]+\.[0-9]+[a-z]?)\)", b)
        if m3:
            pairs.append((m3.group(1), m3.group(2)))

        # Pattern 4: "so 12.22 is re-cut to 6.5, 12.8, 12.9, 12.12, 12.19 and 12.20."
        m4 = re.search(r"\bso ([0-9]+\.[0-9]+[a-z]?) is re-cut to ([^.\n]+)", b)
        if m4:
            target = m4.group(1)
            for pm in CP_ID_TOKEN_RE.finditer(m4.group(2)):
                pairs.append((target, pm.group(1)))

        # Pattern 5: "... in 13.20; ... (13.22, ...) depends on it, and the release (14.11) re-runs it."
        m5 = re.search(
            r"\bin ([0-9]+\.[0-9]+[a-z]?);[^\n]*?\(([0-9]+\.[0-9]+[a-z]?)[,)][^\n]*?depends on it",
            b,
        )
        if m5:
            pairs.append((m5.group(2), m5.group(1)))
            m5b = re.search(r"release \(([0-9]+\.[0-9]+[a-z]?)\) re-runs it", b)
            if m5b:
                pairs.append((m5b.group(1), m5.group(2)))

        # Pattern 6: "(14.1) now precedes ... (14.2)"
        m6 = re.search(r"\(([0-9]+\.[0-9]+[a-z]?)\) now precedes [^\n]*?\(([0-9]+\.[0-9]+[a-z]?)\)", b)
        if m6:
            pairs.append((m6.group(2), m6.group(1)))

    if not pairs:
        return "DRIFT", "no narrative dependency assertions parsed from Placement decisions"

    # Deduplicate preserving order
    seen: set[tuple[str, str]] = set()
    uniq_pairs: list[tuple[str, str]] = []
    for pair in pairs:
        if pair not in seen:
            seen.add(pair)
            uniq_pairs.append(pair)

    drifts: list[str] = []
    for target, prereq in uniq_pairs:
        if target not in rows:
            drifts.append(f"narrative target {target} missing from index.md")
            continue
        deps = parse_dep_ids(rows[target]["deps"])
        if prereq not in deps:
            drifts.append(f"{prereq} in narrative for {target} but missing from {target}'s Depends on cell")

    if drifts:
        return "DRIFT", "; ".join(drifts)
    return "OK", f"{len(uniq_pairs)} narrative dependency assertions verified against index.md cells"


def check_roadmap_decisions(root: Path) -> tuple[str, str]:
    drifts: list[str] = []

    # 1. Read authoritative A3 milestone from the LAST A3 row in v0.4.1 decision log (never first-match)
    dec_raw = read_text_exact(root / "docs/v0.4.1/grill_me_questions_decisions.md")
    a3_rows: list[tuple[str, str]] = []
    for ln in dec_raw.splitlines():
        cells = split_md_row(ln)
        if len(cells) >= 2 and re.match(r"^A3\b", cells[0]):
            a3_rows.append((cells[0], cells[1]))
    if not a3_rows:
        return "DRIFT", "no A3 row found in docs/v0.4.1/grill_me_questions_decisions.md"

    a3_label, a3_body = a3_rows[-1]
    a3_m = re.search(
        r"\(m(\d+)\)[^;]*?(?:L5 baseline|measurement and baselines)",
        a3_body,
        re.IGNORECASE,
    )
    if not a3_m:
        return "DRIFT", f"cannot locate L5 baseline milestone in latest {a3_label} row"
    want_m = f"m{a3_m.group(1)}"

    # 2. Scan ONLY ## v0.5.0 and ## v0.5.1 sections in docs/roadmap.md
    rm_raw = read_text_exact(root / "docs/roadmap.md")
    section = ""
    found_brackets: list[tuple[int, str]] = []
    roadmap_cppcheck: str | None = None
    for lineno, ln in enumerate(rm_raw.splitlines(), 1):
        if ln.startswith("## "):
            if ln.startswith("## v0.5.0"):
                section = "v0.5.0"
            elif ln.startswith("## v0.5.1"):
                section = "v0.5.1"
            else:
                section = "other"
            continue
        if section in ("v0.5.0", "v0.5.1"):
            if re.search(r"l5-baseline\.json|L5 baseline", ln):
                # Strip historical parentheticals like '(A3 reordered; the earlier "at m2" predates that reorder)'
                cleaned = re.sub(r"\([^)]*predates[^)]*\)", "", ln)
                cleaned = re.sub(r'"[^"]*"', "", cleaned)
                for fm in re.finditer(r"frozen in v0\.4\.1\s+(?:at\s+)?(m\d+)\b", cleaned):
                    found_brackets.append((lineno, fm.group(1)))
        if section == "v0.5.0":
            cm = re.search(r"Cppcheck replace target is (v\d+\.\d+\.\d+)\b", ln)
            if cm:
                roadmap_cppcheck = cm.group(1)

    if not found_brackets:
        drifts.append("no active L5-baseline freeze bracket found in roadmap.md v0.5.0/v0.5.1")
    else:
        for lineno, got_m in found_brackets:
            if got_m != want_m:
                drifts.append(f"roadmap.md:{lineno} freezes L5 baseline at {got_m}, {a3_label} says {want_m}")

    # 3. Cross-check Cppcheck replace target against docs/foreign-deps.json
    fd_path = root / "docs/foreign-deps.json"
    if roadmap_cppcheck is not None and fd_path.is_file():
        fd = json.loads(read_text_exact(fd_path))
        deps_list = fd.get("dependencies", fd.get("entries", fd if isinstance(fd, list) else []))
        cpp_target = None
        for item in deps_list:
            if isinstance(item, dict) and str(item.get("id", item.get("name", ""))).lower() == "cppcheck":
                cpp_target = item.get("replace_target") or item.get("target")
                break
        if cpp_target and cpp_target != roadmap_cppcheck:
            drifts.append(f"roadmap.md Cppcheck replace target {roadmap_cppcheck} != foreign-deps.json {cpp_target}")

    if drifts:
        return "DRIFT", "; ".join(drifts)
    checked_cpp = f", cppcheck={roadmap_cppcheck}" if roadmap_cppcheck else ""
    return "OK", f"L5 baseline={want_m} ({a3_label}, {len(found_brackets)} roadmap refs){checked_cpp}"


def line_has_paired_rule(line: str, ceiling_pct: int) -> tuple[bool, str | None]:
    has_paired = "paired" in line.lower() and (
        "a/a" in line.lower() or "internal/timing/timing.go" in line
    )
    if not has_paired:
        return False, "missing paired A/A qualification"
    pct_vals = [
        int(m.group(1) or m.group(2) or m.group(3))
        for m in re.finditer(r"at most (\d+)%|≤\s*(\d+)%|<=\s*(\d+)%", line)
    ]
    bad_pcts = [v for v in pct_vals if v != ceiling_pct]
    if bad_pcts:
        return False, f"spread ceiling {bad_pcts[0]}% != timing.go {ceiling_pct}%"
    return True, None


def check_timing_wording(root: Path, idx_data) -> tuple[str, str]:
    drifts: list[str] = []

    # 1. Read internal/timing/timing.go
    t_raw = read_text_exact(root / "internal/timing/timing.go")
    cm = re.search(r"const\s+AASpreadCeiling\s*=\s*([0-9.]+)", t_raw)
    if not cm:
        return "DRIFT", "cannot parse AASpreadCeiling from internal/timing/timing.go"
    ceiling_pct = int(round(float(cm.group(1)) * 100))
    if not re.search(r"r\.Ratio\s*<\s*1\.0\s*-\s*r\.Noise", t_raw):
        return "DRIFT", "expected paired rule 'r.Ratio < 1.0-r.Noise' missing from internal/timing/timing.go"

    # 2. Parse STATE.md carry-forward row referencing internal/timing/timing.go
    _, _, carry_rows = parse_state_sections(root)
    overridden_cards: set[str] = set()
    for crow in carry_rows:
        if "internal/timing/timing.go" in crow[2]:
            overridden_cards.update(CP_ID_TOKEN_RE.findall(crow[0]))
            ok, err = line_has_paired_rule(crow[2], ceiling_pct)
            if not ok:
                drifts.append(f"STATE.md carry-forward timing row: {err}")

    # 3. Check active normative timing statements in plan.md, roadmap.md, v0.6.0/draft.md
    plan_raw = read_text_exact(root / "docs/v0.4.0/plan.md")
    e5_found = False
    for ln in plan_raw.splitlines():
        cells = split_md_row(ln)
        if len(cells) >= 2 and cells[0] == "E5":
            e5_found = True
            if RATIO_RE.search(cells[1]):
                ok, err = line_has_paired_rule(cells[1], ceiling_pct)
                if not ok:
                    drifts.append(f"plan.md E5: {err}")
    if not e5_found:
        drifts.append("plan.md missing E5 row")

    rm_raw = read_text_exact(root / "docs/roadmap.md")
    rm_sub = ""
    tier1_found = False
    twin_found = False
    for ln in rm_raw.splitlines():
        if ln.startswith("## ") or ln.startswith("### "):
            rm_sub = ln.strip()
            continue
        if rm_sub.startswith("### Performance ceiling") and ln.lstrip().startswith("1."):
            tier1_found = True
            if RATIO_RE.search(ln):
                ok, err = line_has_paired_rule(ln, ceiling_pct)
                if not ok:
                    drifts.append(f"roadmap.md Tier -1 rule 1: {err}")
        elif rm_sub.startswith("### Reference and target twins") and ln.lstrip().startswith("3."):
            twin_found = True
            if RATIO_RE.search(ln):
                ok, err = line_has_paired_rule(ln, ceiling_pct)
                if not ok:
                    drifts.append(f"roadmap.md twin rule 3: {err}")
    if not tier1_found:
        drifts.append("roadmap.md missing Tier -1 rule 1 under Performance ceiling")
    if not twin_found:
        drifts.append("roadmap.md missing twin rule 3 under Reference and target twins")

    v060_raw = read_text_exact(root / "docs/v0.6.0/draft.md")
    v060_found = False
    for ln in v060_raw.splitlines():
        if "Zero penalty applied to Tartarus itself" in ln:
            v060_found = True
            if RATIO_RE.search(ln):
                ok, err = line_has_paired_rule(ln, ceiling_pct)
                if not ok:
                    drifts.append(f"docs/v0.6.0/draft.md zero-penalty bullet: {err}")
    if not v060_found:
        drifts.append("docs/v0.6.0/draft.md missing 'Zero penalty applied to Tartarus itself' bullet")

    # 4. Scan every todo checkpoint card for bare >= 1.00x outside Context/On completion
    rows = idx_data["rows"]
    cp_dir = root / "docs/v0.4.0/checkpoints"
    checked_todo_cards = 0
    for p in sorted(cp_dir.glob("M*.md")):
        if not re.match(r"^M(?:0|[1-9][0-9]*)\.md$", p.name):
            continue
        cur_id: str | None = None
        skip_block = False
        for ln in read_text_exact(p).splitlines():
            cm = re.match(r"^### CP ([0-9]+\.[0-9]+[a-z]?):\s*(.+)$", ln)
            if cm:
                cur_id = cm.group(1)
                skip_block = False
                if cur_id in rows and rows[cur_id]["status"] == "todo":
                    checked_todo_cards += 1
                    if RATIO_RE.search(ln):
                        ok, _ = line_has_paired_rule(ln, ceiling_pct)
                        if not ok and cur_id not in overridden_cards:
                            drifts.append(f"todo card CP {cur_id} heading has bare >=1.00x without carry-forward override")
                continue
            if cur_id is None or cur_id not in rows or rows[cur_id]["status"] != "todo":
                continue
            if ln.startswith("**Context for a cold start.**") or ln.startswith("**On completion.**"):
                skip_block = True
                continue
            if re.match(r"^\*\*[A-Z]", ln) or ln.startswith("---"):
                skip_block = False
            if skip_block:
                continue
            if RATIO_RE.search(ln):
                ok, _ = line_has_paired_rule(ln, ceiling_pct)
                if not ok and cur_id not in overridden_cards:
                    drifts.append(f"todo card CP {cur_id} has bare >=1.00x without carry-forward override")
                    break

    if drifts:
        return "DRIFT", "; ".join(drifts)
    return (
        "OK",
        f"timing.go ceiling={ceiling_pct}%, 4 normative docs aligned, {len(overridden_cards)} frozen todo cards overridden ({checked_todo_cards} todo cards checked)",
    )


def check_image_budget(root: Path, image: str, no_docker: bool) -> tuple[str, str]:
    budget_path = root / "docker/image-budget.json"
    if not budget_path.exists() and not budget_path.is_symlink():
        return "UNCHECKED", "docker/image-budget.json absent"
    try:
        data = json.loads(read_text_exact(budget_path))
    except (ReadError, json.JSONDecodeError) as exc:
        return "DRIFT", f"invalid docker/image-budget.json: {exc}"

    for key in ("cap_bytes", "release_bytes", "additions"):
        if key not in data:
            return "DRIFT", f"docker/image-budget.json missing {key}"

    cap_bytes = int(data["cap_bytes"])
    wine_bytes = int(data.get("wine_allowance_bytes", 0))
    release_bytes = int(data["release_bytes"])
    additions = data["additions"]
    if not isinstance(additions, list):
        return "DRIFT", "docker/image-budget.json additions is not a list"

    seen_cps: set[str] = set()
    dup_cps: list[str] = []
    pos_sum = 0
    net_sum = 0
    for entry in additions:
        if not isinstance(entry, dict) or "bytes" not in entry:
            return "DRIFT", "malformed entry in docker/image-budget.json additions"
        cp = str(entry.get("checkpoint", "")).strip()
        if cp:
            if cp in seen_cps:
                dup_cps.append(cp)
            seen_cps.add(cp)
        bval = int(entry["bytes"])
        net_sum += bval
        if bval > 0:
            pos_sum += bval

    if dup_cps:
        return "DRIFT", f"duplicate checkpoint(s) in image-budget.json: {','.join(dup_cps)}"

    cap = cap_bytes + wine_bytes
    allowed = min(cap, release_bytes + pos_sum)
    expected = release_bytes + net_sum
    if expected <= 0 or expected > allowed or release_bytes + pos_sum > cap:
        return "DRIFT", f"budget arithmetic invalid: expected={expected} allowed={allowed} cap={cap}"

    env_bytes = os.environ.get("DRIFT_IMAGE_BYTES", "").strip()
    measured: int | None = None
    if env_bytes:
        try:
            measured = int(env_bytes)
        except ValueError:
            return "DRIFT", f"invalid DRIFT_IMAGE_BYTES={env_bytes!r}"
    elif no_docker:
        return "UNCHECKED", f"--no-docker (budget JSON ok: expected={expected} allowed={allowed})"
    else:
        try:
            proc = subprocess.run(
                ["docker", "image", "inspect", "--format", "{{.Size}}", image],
                capture_output=True,
                text=True,
                timeout=2,
                check=False,
            )
        except FileNotFoundError:
            return "UNCHECKED", f"docker not on PATH (budget JSON ok: expected={expected})"
        except subprocess.TimeoutExpired:
            return "UNCHECKED", f"docker inspect timed out (budget JSON ok: expected={expected})"
        if proc.returncode != 0:
            return "UNCHECKED", f"image {image} not inspected (budget JSON ok: expected={expected})"
        size_str = proc.stdout.strip().split()[0] if proc.stdout.strip() else ""
        if not size_str.isdigit():
            return "UNCHECKED", f"unparseable docker size for {image} (budget JSON ok: expected={expected})"
        measured = int(size_str)

    if measured > allowed:
        return "DRIFT", f"measured={measured} exceeds allowed={allowed} (cap={cap})"
    if measured != expected:
        return "DRIFT", f"measured={measured} != budget expected={expected} (delta={measured - expected:+d})"
    return "OK", f"measured={measured} == expected={expected} (allowed={allowed}, cap={cap})"


def check_manifest_fields(root: Path) -> tuple[str, str]:
    go_raw = read_text_exact(root / "internal/contract/manifest.go")
    go_lines = go_raw.splitlines()

    # 1. Extract JSON tags ONLY inside `type Manifest struct { ... }`
    in_struct = False
    go_fields: set[str] = set()
    for ln in go_lines:
        if not in_struct:
            if re.match(r"^type\s+Manifest\s+struct\s*\{", ln):
                in_struct = True
            continue
        if re.match(r"^\}", ln):
            in_struct = False
            break
        jm = re.search(r'`json:"([^",]+)', ln)
        if jm and jm.group(1) != "-":
            go_fields.add(jm.group(1))
    if not go_fields:
        return "DRIFT", "could not parse Manifest struct fields in internal/contract/manifest.go"

    # 2. Extract Mode* and Compliance* constants + ComplianceNames slice
    mode_vals: set[str] = set()
    comp_consts: dict[str, str] = {}
    for ln in go_lines:
        mm = re.match(r'^\s*(Mode[A-Z]\w*)\s*=\s*"([^"]+)"', ln)
        if mm:
            mode_vals.add(mm.group(2))
        cm = re.match(r'^\s*(Compliance[A-Z]\w*)\s*=\s*"([^"]+)"', ln)
        if cm:
            comp_consts[cm.group(1)] = cm.group(2)

    comp_vals: set[str] = set()
    in_comp_slice = False
    for ln in go_lines:
        if not in_comp_slice:
            if re.match(r"^var\s+ComplianceNames\s*=\s*\[\]string\s*\{", ln):
                in_comp_slice = True
            continue
        if re.match(r"^\}", ln):
            break
        ident = ln.split("//", 1)[0].strip().rstrip(",")
        if ident in comp_consts:
            comp_vals.add(comp_consts[ident])
        elif re.match(r'^"([^"]+)"$', ident):
            comp_vals.add(ident.strip('"'))

    # 3. Parse docs/manifest.md ONLY inside `## Common to v1 and v2` and `## v2 only` tables
    md_raw = read_text_exact(root / "docs/manifest.md")
    doc_fields: set[str] = set()
    mode_desc = ""
    comp_desc = ""
    in_field_sec = False
    for ln in md_raw.splitlines():
        if ln.startswith("## "):
            in_field_sec = ln.strip() in ("## Common to v1 and v2", "## v2 only")
            continue
        if ln.startswith("### "):
            in_field_sec = False
            continue
        if not in_field_sec:
            continue
        cells = split_md_row(ln)
        if len(cells) != 2 or cells[0] in ("Field", ":-", "---"):
            continue
        if not re.fullmatch(r"`[a-z0-9_]+`(?:,\s*`[a-z0-9_]+`)*", cells[0]):
            continue
        names = re.findall(r"`([a-z0-9_]+)`", cells[0])
        for name in names:
            doc_fields.add(name)
        if "mode" in names:
            mode_desc = cells[1]
        if "compliance" in names:
            comp_desc = cells[1]

    drifts: list[str] = []
    missing_in_doc = sorted(go_fields - doc_fields)
    extra_in_doc = sorted(doc_fields - go_fields)
    if missing_in_doc:
        drifts.append(f"undocumented fields in docs/manifest.md: {','.join(missing_in_doc)}")
    if extra_in_doc:
        drifts.append(f"unknown fields in docs/manifest.md: {','.join(extra_in_doc)}")

    if mode_vals:
        doc_modes = set(re.findall(r"`([a-z0-9_+-]+)`", mode_desc))
        missing_modes = sorted(mode_vals - doc_modes)
        if missing_modes:
            drifts.append(f"docs/manifest.md mode row missing: {','.join(missing_modes)}")
    if comp_vals:
        doc_comps = set(re.findall(r"`([a-z0-9_+-]+)`", comp_desc))
        missing_comps = sorted(comp_vals - doc_comps)
        if missing_comps:
            drifts.append(f"docs/manifest.md compliance row missing: {','.join(missing_comps)}")

    if drifts:
        return "DRIFT", "; ".join(drifts)
    return "OK", f"{len(go_fields)} Manifest fields, {len(mode_vals)} modes, {len(comp_vals)} compliance tiers match"


def sha256_file(path: Path) -> str:
    return hashlib.sha256(read_bytes_exact(path)).hexdigest()


def check_standalone_mirrors(root: Path, mirrors_dir: Path) -> tuple[str, str]:
    absent: list[str] = []
    drifts: list[str] = []
    checked_repos = 0
    checked_files = 0

    for slice_rel, repo_name in MIRROR_REGISTRY:
        dst_dir = mirrors_dir / repo_name
        if not dst_dir.is_dir():
            absent.append(repo_name)
            continue
        src_dir = root / slice_rel
        if not src_dir.is_dir():
            drifts.append(f"missing slice dir {slice_rel}")
            continue
        checked_repos += 1
        src_files = sorted(
            p for p in src_dir.rglob("*")
            if p.is_file() and not p.is_symlink() and p.name not in MIRROR_IGNORED_FILES
        )
        for sf in src_files:
            rel = sf.relative_to(src_dir)
            df = dst_dir / rel
            checked_files += 1
            if not df.exists():
                drifts.append(f"{repo_name}/{rel} (missing)")
                continue
            try:
                if sha256_file(sf) != sha256_file(df):
                    drifts.append(f"{repo_name}/{rel} (hash mismatch)")
            except ReadError as exc:
                drifts.append(f"{repo_name}/{rel} ({exc})")

    if checked_repos == 0 and not drifts:
        return "UNCHECKED", f"no sibling mirror repos in {mirrors_dir} ({','.join(absent)})"
    if drifts:
        return "DRIFT", "; ".join(drifts)
    extra = f" (absent: {','.join(absent)})" if absent else ""
    return "OK", f"{checked_repos} mirror repos, {checked_files} mirrored files hash-identical{extra}"


STRICTNESS_TIMEOUT_S = 300


def check_verify_globs(root: Path) -> tuple[str, str]:
    cards_dir = root / "docs/v0.4.0/checkpoints"
    if not cards_dir.is_dir():
        return "UNCHECKED", "docs/v0.4.0/checkpoints absent"
    heading = re.compile(r"^### CP ([0-9A-Za-z.]+):")
    bare = re.compile(r"(?<![\w/.])(core|examples)/\*(?![/\w.*])")
    fence = ("```", "~~~")

    def code_part(line: str) -> str:
        # Drop a shell comment: a '#' at line start or after whitespace,
        # outside single and double quotes.
        quote = ""
        for i, ch in enumerate(line):
            if quote:
                if ch == quote:
                    quote = ""
            elif ch in "'\"":
                quote = ch
            elif ch == "#" and (i == 0 or line[i - 1].isspace()):
                return line[:i]
        return line

    bad: list[str] = []
    blocks = 0
    for path in sorted(cards_dir.glob("M*.md")):
        cid, state = None, 0
        for ln, line in enumerate(read_text_exact(path).splitlines(), 1):
            m = heading.match(line)
            if m:
                cid, state = m.group(1), 0
                continue
            if cid is None:
                continue
            if state in (0, 3) and line.strip().startswith("**Verify.**"):
                state = 1
            elif state == 1 and line.strip().startswith(fence):
                state = 2
                blocks += 1
            elif state == 2:
                if line.strip().startswith(fence):
                    state = 3
                elif bare.search(code_part(line)):
                    bad.append(f"CP {cid} ({path.name}:{ln})")
    if bad:
        return "DRIFT", f"{len(bad)} Verify line(s) list core/* or examples/* without a trailing slash: " + ", ".join(bad[:8]) + (f" (+{len(bad) - 8} more)" if len(bad) > 8 else "")
    return "OK", f"{blocks} Verify blocks list slice directories only"


def check_strictness(root: Path, strictness_sh: Path) -> tuple[str, str]:
    """Run the sibling scripts/strictness-check.sh against <root> (no shell)."""
    if not strictness_sh.is_file():
        return "DRIFT", f"cannot run (missing {strictness_sh})"
    argv = [str(strictness_sh), "--root", str(root)]
    if not os.access(strictness_sh, os.X_OK):
        # No exec bit: use the shebang interpreter directly; still an argv
        # list with no shell involved.
        argv = ["/bin/sh", str(strictness_sh), "--root", str(root)]
    try:
        proc = subprocess.run(
            argv,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            errors="replace",
            timeout=STRICTNESS_TIMEOUT_S,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return "DRIFT", f"cannot run (timeout after {STRICTNESS_TIMEOUT_S}s)"
    except OSError as exc:
        return "DRIFT", f"cannot run ({exc})"

    lines = [ln.strip() for ln in proc.stdout.splitlines() if ln.strip()]
    if proc.returncode == 0:
        if not lines:
            return "DRIFT", "cannot run (exit 0 with no stdout)"
        return "OK", lines[-1]
    if proc.returncode == 1:
        if not lines:
            return "DRIFT", "cannot run (exit 1 with no stdout)"
        # Count failures only: TIGHTENED lines are informational and the
        # last line is the FAIL summary.
        bad = [ln for ln in lines if not ln.startswith(("TIGHTENED ", "FAIL", "OK"))]
        if not bad:
            return "DRIFT", lines[-1]
        return "DRIFT", f"{bad[0]} (+{len(bad) - 1} more)"
    return "DRIFT", f"cannot run (exit {proc.returncode})"


TRAILING_TIMEOUT_S = 60
PLAN_COHERENCE_TIMEOUT_S = 120


def check_plan_coherence(root: Path, pc_sh: Path) -> tuple[str, str]:
    """CP 8.21g follow-up: the bug-class table and the plan files agree."""
    if not pc_sh.is_file():
        return "DRIFT", f"cannot run (missing {pc_sh})"
    argv = ["/bin/bash", str(pc_sh), "--root", str(root)]
    try:
        proc = subprocess.run(
            argv,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            errors="replace",
            timeout=PLAN_COHERENCE_TIMEOUT_S,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return "DRIFT", f"cannot run (timeout after {PLAN_COHERENCE_TIMEOUT_S}s)"
    except OSError as exc:
        return "DRIFT", f"cannot run ({exc})"
    lines = [ln.strip() for ln in proc.stdout.splitlines() if ln.strip()]
    prefix = "plan-coherence: "
    if proc.returncode == 0 and lines and lines[-1].startswith(prefix + "pass"):
        return "OK", lines[-1][len(prefix):]
    fails = [ln[len("FAIL "):] for ln in lines if ln.startswith("FAIL ")]
    # A stale generated view follows most table edits: name the real finding first.
    fails.sort(key=lambda ln: ln.startswith("md:"))
    if proc.returncode == 1 and fails:
        more = f" (+{len(fails) - 1} more)" if len(fails) > 1 else ""
        return "DRIFT", fails[0] + more
    err = (proc.stderr.strip().splitlines() or lines[-1:] or ["no output"])[-1]
    return "DRIFT", f"cannot run (exit {proc.returncode}: {err})"


def check_trailing_verify(root: Path, trailing_sh: Path) -> tuple[str, str]:
    """CP 8.21j: the previous card's close commit has a trailing pass stamp."""
    if not trailing_sh.is_file():
        return "DRIFT", f"cannot run (missing {trailing_sh})"
    argv = ["/bin/bash", str(trailing_sh), "drift", "--root", str(root)]
    try:
        proc = subprocess.run(
            argv,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            errors="replace",
            timeout=TRAILING_TIMEOUT_S,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return "DRIFT", f"cannot run (timeout after {TRAILING_TIMEOUT_S}s)"
    except OSError as exc:
        return "DRIFT", f"cannot run ({exc})"
    lines = [ln.strip() for ln in proc.stdout.splitlines() if ln.strip()]
    if proc.returncode != 0 or len(lines) != 1:
        err = (proc.stderr.strip().splitlines() or ["no output"])[-1]
        return "DRIFT", f"cannot run (exit {proc.returncode}: {err})"
    st, _, msg = lines[0].partition(" ")
    if st not in ("OK", "DRIFT"):
        return "DRIFT", f"cannot read its line: {lines[0]}"
    return st, msg


def main() -> int:
    default_root = Path(sys.argv[1]).resolve()
    parser = argparse.ArgumentParser(
        prog="drift-check.sh",
        description="Check every remaining Tartarus sync edge (read-only, section-aware).",
    )
    parser.add_argument("--root", default=str(default_root), help="Tartarus repo root")
    parser.add_argument("--mirrors-dir", default=None, help="Directory holding sibling tartarus-* repos")
    parser.add_argument(
        "--image",
        default=os.environ.get("TARTARUS_IMAGE") or "tartarus:dev",
        help="Docker image tag to inspect for image-budget",
    )
    parser.add_argument("--no-docker", action="store_true", help="Skip docker image inspect")
    args = parser.parse_args(sys.argv[2:])

    # Resolve --root / --mirrors-dir once; individual file reads inside still
    # use O_NOFOLLOW to refuse symlinked files.
    root = Path(args.root).resolve()
    mirrors_dir = Path(args.mirrors_dir).resolve() if args.mirrors_dir else root.parent

    idx_data = None
    idx_err = None
    try:
        idx_data = parse_index(root)
    except ReadError as exc:
        idx_err = str(exc)

    def run_edge(name: str, fn):
        try:
            return fn()
        except ReadError as exc:
            return "DRIFT", str(exc)

    results: list[tuple[str, str, str]] = []
    if idx_err is not None:
        results.append(("DRIFT", "index-cards-state", idx_err))
        results.append(("DRIFT", "index-headings", idx_err))
        results.append(("DRIFT", "index-narrative-deps", idx_err))
    else:
        st, msg = run_edge("index-cards-state", lambda: check_index_cards_state(root, idx_data))
        results.append((st, "index-cards-state", msg))
        st, msg = run_edge("index-headings", lambda: check_index_headings(root, idx_data))
        results.append((st, "index-headings", msg))
        st, msg = run_edge("index-narrative-deps", lambda: check_index_narrative_deps(idx_data))
        results.append((st, "index-narrative-deps", msg))

    st, msg = run_edge("roadmap-decisions", lambda: check_roadmap_decisions(root))
    results.append((st, "roadmap-decisions", msg))

    if idx_err is not None:
        results.append(("DRIFT", "timing-wording", idx_err))
    else:
        st, msg = run_edge("timing-wording", lambda: check_timing_wording(root, idx_data))
        results.append((st, "timing-wording", msg))

    st, msg = run_edge("image-budget", lambda: check_image_budget(root, args.image, args.no_docker))
    results.append((st, "image-budget", msg))

    st, msg = run_edge("manifest-fields", lambda: check_manifest_fields(root))
    results.append((st, "manifest-fields", msg))

    st, msg = run_edge("standalone-mirrors", lambda: check_standalone_mirrors(root, mirrors_dir))
    results.append((st, "standalone-mirrors", msg))

    st, msg = run_edge("verify-globs", lambda: check_verify_globs(root))
    results.append((st, "verify-globs", msg))

    strictness_sh = default_root / "scripts" / "strictness-check.sh"
    st, msg = run_edge("strictness", lambda: check_strictness(root, strictness_sh))
    results.append((st, "strictness", msg))

    pc_sh = default_root / "scripts" / "plan-coherence.sh"
    st, msg = run_edge("plan-coherence", lambda: check_plan_coherence(root, pc_sh))
    results.append((st, "plan-coherence", msg))

    trailing_sh = default_root / "scripts" / "trailing-verify.sh"
    st, msg = run_edge("trailing-verify", lambda: check_trailing_verify(root, trailing_sh))
    results.append((st, "trailing-verify", msg))

    drift_count = 0
    for st, name, msg in results:
        print(f"{st} {name}: {msg}")
        if st == "DRIFT":
            drift_count += 1

    return 1 if drift_count > 0 else 0


if __name__ == "__main__":
    sys.exit(main())
PY
