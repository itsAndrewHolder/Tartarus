#!/bin/sh
# scripts/checkpoint-close.sh (CP 7.19h, Rev 8.3 Q16): mechanical checkpoint
# closing bookkeeping.
#
# Usage:
#   scripts/checkpoint-close.sh <cp> --next <next-cp> [options]
#   scripts/checkpoint-close.sh <cp> --reopen --reason "<text>"   (CP 8.21j)
#
# Updates (atomically via same-directory temp file + rename):
#   - docs/v0.4.0/checkpoints/index.md (flip <cp> todo->done, refresh Totals
#     and every milestone heading count from the rows by status)
#   - docs/v0.4.0/STATE.md (Plan revision counts, Current, Next, Done log row)
#   - docs/path.md, the table of open cards, and docs/bug-classes.md, the
#     generated views scripts/plan-coherence.sh --write-md writes (CP 9.13d)
#   - docker/image-budget.json (only when --image-budget is passed; bytes are
#     always measured via `docker image inspect`, never supplied manually)
#
# Refuses to close (exit 1, no file touched) while scripts/strictness-check.sh
# (CP 8.11a), run first with --root <root>, reports an unsigned loosening or a
# bad ledger entry.
#
# CP 9.13c: refuses to close a card that is missing from checkpoints/M<n>.md,
# has an open box ("- [ ]"), no ticked box, or no Evidence paragraph with text.
#
# CP 8.21j: then refuses to close while the previous card's close commit has
# no trailing verify-run pass stamp (scripts/trailing-verify.sh gate): it
# waits while that run is going, and on a failed run refuses naming its log.
# After the close is committed, start its own trailing run:
#   scripts/trailing-verify.sh start HEAD
# --reopen undoes a close whose trailing run failed: the index row goes back
# to todo, STATE.md Current says so, Next becomes that card and the Done log
# gets a "<cp> (reopened)" row; the card closes again (once its fix is in)
# with an ordinary close. A reopen needs no stamp.
#
# Never infers Next. Never writes in place. Never edits prose sections other
# than the appended Done log row. Never runs git commit.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
DEFAULT_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)

command -v python3 >/dev/null 2>&1 || {
    printf 'checkpoint-close: python3 is required\n' >&2
    exit 2
}

exec python3 - "$DEFAULT_ROOT" "$@" <<'PY'
import argparse
import datetime
import errno
import json
import os
import re
import stat
import subprocess
import sys
import tempfile
from pathlib import Path

VALID_STATUSES = ("done", "todo", "superseded", "moved")
CP_ID_RE = re.compile(r"^[0-9]+\.[0-9]+[a-z]?$")
MILESTONE_CLOSE_RE = re.compile(r"^(M(?:0|[1-9][0-9]*)) close$")
MILESTONE_HEADING_RE = re.compile(r"^(## (M(?:0|[1-9][0-9]*)): .+ \()(\d+)(\))$")
TOTALS_PREFIX_RE = re.compile(
    r"^\*\*Totals:\*\* \*\*\d+ checkpoint rows \([^)]+\)\*\* in \d+ milestones: .*?\.(?=(?: |$))"
)
DATE_RE = re.compile(r"^\d{4}-\d{2}-\d{2}$")
CURRENT_PREV_CP_RE = re.compile(r"\*\*CP ([0-9]+\.[0-9]+[a-z]?) done\b")


class CloseError(Exception):
    def __init__(self, msg: str, code: int = 1) -> None:
        super().__init__(msg)
        self.code = code


def die(msg: str, code: int = 1) -> None:
    raise CloseError(msg, code)


STRICTNESS_TIMEOUT = 300


def run_strictness_check(default_root: Path, root: Path) -> None:
    """CP 8.11a: refuse to close while scripts/strictness-check.sh fails."""
    script = default_root / "scripts" / "strictness-check.sh"
    try:
        proc = subprocess.run(
            [str(script), "--root", str(root)],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=STRICTNESS_TIMEOUT,
            text=True,
        )
    except (OSError, subprocess.TimeoutExpired) as exc:
        die(f"strictness-check could not run ({exc}); refusing to close")
    if proc.returncode != 0:
        for line in (proc.stdout + proc.stderr).splitlines():
            print(f"checkpoint-close: {line}", file=sys.stderr)
        die(f"strictness-check failed (exit {proc.returncode}); refusing to close")


def check_card(checkpoints: Path, cp: str) -> None:
    """CP 9.13c: a card closes only when every box of it is ticked and it says
    on what evidence. Boxes and labels inside a code fence do not count."""
    name = f"M{cp.split('.')[0]}.md"
    raw, _, _ = read_text_exact(checkpoints / name, f"checkpoints/{name}")
    found = fence = inside = False
    ticked = 0
    evidence = False
    open_boxes: list[str] = []
    for n, line in enumerate(raw.split("\n"), 1):
        if line.lstrip().startswith("```"):
            fence = not fence
            continue
        if fence:
            continue
        if re.match(r"#{1,3} ", line):
            inside = line.startswith(f"### CP {cp}:")
            if inside and found:
                die(f"checkpoints/{name}:{n}: a second card for CP {cp}")
            found = found or inside
            continue
        if not inside:
            continue
        box = re.match(r"[\s>]*(?:[-*+]|\d+[.)])\s+\[\s*(\S{0,2})\s*\](?!\()", line)
        if box and box.group(1) in ("x", "X"):
            ticked += 1
        elif box:
            open_boxes.append(f"{name}:{n}: {line.strip()[:100]}")
        if re.match(r"\*\*Evidence(?: \([^)]*\))?\.\*\*\s+\S", line):
            evidence = True
    if not found:
        die(f"checkpoints/{name} has no card for CP {cp}; refusing to close")
    if fence:
        die(f"checkpoints/{name} has a code fence that never ends; refusing to close")
    if open_boxes:
        for box_line in open_boxes:
            print(f"checkpoint-close: open box: {box_line}", file=sys.stderr)
        die(f"CP {cp} has {len(open_boxes)} open box(es); tick each on evidence, refusing to close")
    if ticked == 0:
        die(f"CP {cp} has no ticked box; refusing to close")
    if not evidence:
        die(f'CP {cp} has no "**Evidence.**" paragraph (its text starts on the same line); refusing to close')


def run_trailing_gate(default_root: Path, root: Path) -> None:
    """CP 8.21j: refuse to close while the previous card's close commit has no
    trailing verify-run pass stamp; while that run is going, wait for it
    (scripts/trailing-verify.sh gate, at most TARTARUS_TRAILING_WAIT seconds)."""
    script = default_root / "scripts" / "trailing-verify.sh"
    try:
        wait_s = int(os.environ.get("TARTARUS_TRAILING_WAIT", "7200"))
    except ValueError:
        die("TARTARUS_TRAILING_WAIT must be whole seconds", code=2)
    try:
        proc = subprocess.run(
            [str(script), "gate", "--root", str(root)],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=wait_s + 600,
            text=True,
        )
    except (OSError, subprocess.TimeoutExpired) as exc:
        die(f"trailing-verify gate could not run ({exc}); refusing to close")
    for line in (proc.stdout + proc.stderr).splitlines():
        print(f"checkpoint-close: {line}", file=sys.stderr)
    if proc.returncode != 0:
        die("the previous card's trailing verify-run has no pass stamp; refusing to close")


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


def read_text_exact(path: Path, label: str) -> tuple[str, bool, os.stat_result]:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags)
    except FileNotFoundError:
        die(f"missing {label}: {path}")
    except OSError as exc:
        if exc.errno == errno.ELOOP or path.is_symlink():
            die(f"refusing symlink for {label}: {path}")
        die(f"cannot open {label} ({path}): {exc}")

    fh = None
    fd_owned = True
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode):
            die(f"refusing non-regular file for {label}: {path}")
        fh = os.fdopen(fd, "r", encoding="utf-8", newline="")
        fd_owned = False
        raw = fh.read()
    finally:
        if fh is not None:
            fh.close()
        elif fd_owned:
            os.close(fd)

    if "\r\n" in raw:
        die(f"{label} contains CRLF line endings (expected LF): {path}")
    ends_nl = raw.endswith("\n")
    return raw, ends_nl, st


def validate_cell_text(val: str, flag: str) -> str:
    if "\n" in val or "\r" in val:
        die(f"{flag} must be a single line (no newlines)", code=2)
    # Reject unescaped pipe outside backticks would break Markdown table rows.
    # For safety, reject any unescaped '|'.
    i = 0
    while i < len(val):
        if val[i] == "\\" and i + 1 < len(val):
            i += 2
            continue
        if val[i] == "|":
            die(f"{flag} must not contain unescaped '|' (escape as '\\|')", code=2)
        i += 1
    cleaned = val.strip()
    if not cleaned:
        die(f"{flag} must not be empty", code=2)
    return cleaned


def parse_args(argv: list[str], default_root: str) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        prog="scripts/checkpoint-close.sh",
        description="Close a v0.4.0 checkpoint atomically from explicit arguments.",
        allow_abbrev=False,
    )
    parser.add_argument("cp", help="Checkpoint ID to close (e.g. 7.19h)")
    parser.add_argument(
        "--next",
        dest="next_cp",
        default=None,
        help="Explicit next checkpoint ID (e.g. 7.19i) or 'M<n> close' (required; never inferred)",
    )
    parser.add_argument(
        "--summary",
        default=None,
        help="One-line result for the Done log (and Current unless --current is also given)",
    )
    parser.add_argument(
        "--current",
        default=None,
        help="One-line summary for STATE.md Current (defaults to --summary or checkpoint title)",
    )
    parser.add_argument(
        "--date",
        default=None,
        help="Override date YYYY-MM-DD (default: today)",
    )
    parser.add_argument(
        "--root",
        default=default_root,
        help="Repository root directory (default: repo containing this script)",
    )
    parser.add_argument(
        "--reopen",
        action="store_true",
        help="Reopen a done checkpoint whose trailing verify-run failed (CP 8.21j): index row back to todo, STATE.md Next to it; needs --reason",
    )
    parser.add_argument(
        "--reason",
        default=None,
        help="One-line reason for --reopen (the failing trailing run and its log)",
    )
    parser.add_argument(
        "--image-budget",
        action="store_true",
        help="Measure the Docker image and append a budget entry to docker/image-budget.json",
    )
    parser.add_argument(
        "--image",
        default=None,
        help="Docker image name to measure with --image-budget (default: TARTARUS_IMAGE or tartarus:dev)",
    )
    parser.add_argument(
        "--image-reason",
        default=None,
        help="Reason note for the image-budget addition (required with --image-budget)",
    )
    parser.add_argument(
        "--image-name",
        default=None,
        help="Optional component 'name' field for the image-budget entry (with --image-budget)",
    )

    args = parser.parse_args(argv)

    if not CP_ID_RE.match(args.cp):
        die(f"invalid checkpoint id {args.cp!r}", code=2)

    if args.reopen:
        if args.next_cp is not None or args.summary is not None or args.current is not None or args.image_budget:
            die("--reopen takes only --reason (and --date, --root): Next becomes the reopened card", code=2)
        if args.reason is None or not args.reason.strip():
            die("--reopen requires a non-empty --reason", code=2)
        args.reason = validate_cell_text(args.reason, "--reason")
    else:
        if args.reason is not None:
            die("--reason goes with --reopen", code=2)
        if args.next_cp is None or not args.next_cp.strip():
            die("--next is required (Next is never inferred)", code=2)
        args.next_cp = args.next_cp.strip()
        if args.next_cp == args.cp:
            die(f"--next ({args.next_cp}) must differ from the closed checkpoint ({args.cp})", code=2)

    if args.date is None:
        args.date = datetime.date.today().isoformat()
    elif not DATE_RE.match(args.date):
        die(f"--date must be YYYY-MM-DD, got {args.date!r}", code=2)
    else:
        try:
            datetime.date.fromisoformat(args.date)
        except ValueError as exc:
            die(f"invalid --date {args.date!r}: {exc}", code=2)

    if args.summary is not None:
        args.summary = validate_cell_text(args.summary, "--summary")
    if args.current is not None:
        args.current = validate_cell_text(args.current, "--current")

    if not args.image_budget:
        if args.image is not None or args.image_reason is not None or args.image_name is not None:
            die("--image, --image-reason and --image-name require --image-budget", code=2)
    else:
        if args.image_reason is None or not args.image_reason.strip():
            die("--image-budget requires a non-empty --image-reason", code=2)
        if "\n" in args.image_reason or "\r" in args.image_reason:
            die("--image-reason must be a single line", code=2)
        args.image_reason = args.image_reason.strip()
        if args.image is None:
            args.image = os.environ.get("TARTARUS_IMAGE") or "tartarus:dev"
        args.image = args.image.strip()
        if not args.image:
            die("--image must not be empty", code=2)
        if args.image_name is not None:
            if "\n" in args.image_name or "\r" in args.image_name or not args.image_name.strip():
                die("--image-name must be a non-empty single line", code=2)
            args.image_name = args.image_name.strip()

    return args


def format_ms_summary(ms: str, counts: dict[str, int]) -> str:
    total = sum(counts.values())
    active = counts["done"] + counts["todo"]
    sup = counts["superseded"]
    mov = counts["moved"]
    if sup == 0 and mov == 0:
        return f"{ms} {total}"
    if sup > 0 and mov > 0:
        return f"{ms} {total} ({active} active; {sup} superseded, {mov} moved)"
    if mov > 0:
        return f"{ms} {total} ({active} active, {mov} moved)"
    return f"{ms} {total} ({active} active, {sup} superseded)"


def update_index(
    raw: str, ends_nl: bool, cp: str, next_cp: str
) -> tuple[str, dict, dict, dict[str, int]]:
    lines = raw.split("\n")
    if ends_nl:
        lines = lines[:-1]

    totals_indices: list[int] = []
    ms_order: list[str] = []
    ms_heading_idx: dict[str, int] = {}
    rows_by_id: dict[str, list[dict]] = {}

    current_ms: str | None = None
    in_table = False

    for idx, line in enumerate(lines):
        if line.startswith("**Totals:**"):
            totals_indices.append(idx)
        m_head = MILESTONE_HEADING_RE.match(line)
        if m_head:
            current_ms = m_head.group(2)
            if current_ms in ms_heading_idx:
                die(f"duplicate milestone heading {current_ms} in index.md")
            ms_order.append(current_ms)
            ms_heading_idx[current_ms] = idx
            in_table = False
            continue
        if re.match(r"^## M\d+\b", line):
            die(f"index.md:{idx + 1}: malformed milestone heading (expected '## M<n>: <title> (<count>)'): {line}")
        if current_ms is None:
            continue
        if line.startswith("## "):
            current_ms = None
            in_table = False
            continue
        if line.startswith("| ID |"):
            in_table = True
            continue
        if in_table:
            if line.startswith("| :-"):
                continue
            if not line.startswith("|"):
                in_table = False
                continue
            cells = split_md_row(line)
            if len(cells) < 6:
                die(f"index.md:{idx + 1}: malformed checkpoint row ({len(cells)} cells)")
            row_id = cells[0]
            status = last_nonempty_cell(cells)
            if status not in VALID_STATUSES:
                die(f"index.md:{idx + 1}: unknown status {status!r} for row {row_id!r}")
            info = {
                "line_idx": idx,
                "id": row_id,
                "title": cells[1],
                "decisions": cells[3],
                "milestone": current_ms,
                "status": status,
            }
            rows_by_id.setdefault(row_id, []).append(info)

    if len(totals_indices) != 1:
        die(f"expected exactly 1 '**Totals:**' line in index.md, found {len(totals_indices)}")
    if not ms_order:
        die("no milestone headings found in index.md")

    cp_matches = rows_by_id.get(cp, [])
    if len(cp_matches) == 0:
        die(f"checkpoint {cp} not found in index.md")
    if len(cp_matches) > 1:
        die(f"checkpoint {cp} appears {len(cp_matches)} times in index.md")
    cp_info = cp_matches[0]
    expect = "done" if next_cp is None else "todo"
    if cp_info["status"] != expect:
        die(f"checkpoint {cp} has status {cp_info['status']!r} in index.md, expected {expect!r}")

    # Validate --next explicitly against index.md (never inferred); a reopen
    # (CP 8.21j) has none: its Next is the reopened card.
    m_close = MILESTONE_CLOSE_RE.match(next_cp) if next_cp is not None else None
    if next_cp is None:
        next_info = {"kind": "reopen"}
    elif m_close:
        ms_name = m_close.group(1)
        if ms_name not in ms_heading_idx:
            die(f"--next milestone {ms_name} not found in index.md", code=2)
        next_info = {"kind": "milestone_close", "milestone": ms_name, "label": next_cp}
    else:
        if not CP_ID_RE.match(next_cp):
            die(f"invalid --next value {next_cp!r} (expected checkpoint id or 'M<n> close')", code=2)
        next_matches = rows_by_id.get(next_cp, [])
        if len(next_matches) == 0:
            die(f"--next checkpoint {next_cp} not found in index.md", code=2)
        if len(next_matches) > 1:
            die(f"--next checkpoint {next_cp} appears {len(next_matches)} times in index.md")
        row = next_matches[0]
        if row["status"] != "todo":
            die(
                f"--next checkpoint {next_cp} has status {row['status']!r} in index.md, expected 'todo'",
                code=2,
            )
        next_info = {
            "kind": "checkpoint",
            "id": row["id"],
            "title": row["title"],
            "decisions": row["decisions"],
            "milestone": row["milestone"],
        }

    # Flip the target row's final status cell (todo -> done; done -> todo for a
    # reopen), preserving all earlier columns.
    src, dst = ("done", "todo") if next_cp is None else ("todo", "done")
    target_idx = cp_info["line_idx"]
    target_line = lines[target_idx]
    flipped, count = re.subn(rf"(\|\s*){src}(\s*\|\s*)$", rf"\g<1>{dst}\g<2>", target_line, count=1)
    if count != 1:
        die(f"index.md:{target_idx + 1}: could not flip trailing '{src}' cell for checkpoint {cp}")
    lines[target_idx] = flipped

    # Recompute counts directly from the modified lines (never increment stale numbers).
    recounted_ms: dict[str, dict[str, int]] = {}
    totals = {s: 0 for s in VALID_STATUSES}
    current_ms = None
    in_table = False
    for idx, line in enumerate(lines):
        m_head = MILESTONE_HEADING_RE.match(line)
        if m_head:
            current_ms = m_head.group(2)
            recounted_ms[current_ms] = {s: 0 for s in VALID_STATUSES}
            in_table = False
            continue
        if current_ms is None:
            continue
        if line.startswith("## "):
            current_ms = None
            in_table = False
            continue
        if line.startswith("| ID |"):
            in_table = True
            continue
        if in_table:
            if line.startswith("| :-"):
                continue
            if not line.startswith("|"):
                in_table = False
                continue
            cells = split_md_row(line)
            st = last_nonempty_cell(cells)
            if st not in VALID_STATUSES:
                die(f"index.md:{idx + 1}: unknown status {st!r} on recount")
            recounted_ms[current_ms][st] += 1
            totals[st] += 1

    # Refresh every milestone heading count from recounted rows.
    for ms in ms_order:
        h_idx = ms_heading_idx[ms]
        m_head = MILESTONE_HEADING_RE.match(lines[h_idx])
        assert m_head is not None
        ms_total = sum(recounted_ms[ms].values())
        lines[h_idx] = f"{m_head.group(1)}{ms_total}{m_head.group(4)}"

    # Refresh the Totals line prefix while preserving trailing revision prose verbatim.
    t_idx = totals_indices[0]
    t_line = lines[t_idx]
    m_tot = TOTALS_PREFIX_RE.match(t_line)
    if not m_tot:
        die(f"index.md:{t_idx + 1}: '**Totals:**' line does not match expected format")
    grand_total = sum(totals.values())
    active_total = totals["done"] + totals["todo"]
    ms_parts = " · ".join(format_ms_summary(ms, recounted_ms[ms]) for ms in ms_order)
    new_prefix = (
        f"**Totals:** **{grand_total} checkpoint rows "
        f"({active_total} active, {totals['superseded']} superseded, {totals['moved']} moved)** "
        f"in {len(ms_order)} milestones: {ms_parts}."
    )
    lines[t_idx] = new_prefix + t_line[m_tot.end() :]

    out = "\n".join(lines) + ("\n" if ends_nl else "")
    totals["total"] = grand_total
    totals["active"] = active_total
    return out, cp_info, next_info, totals


def ensure_sentence(text: str) -> str:
    t = text.strip()
    if t and t[-1] not in ".!?":
        return t + "."
    return t


def update_state(
    raw: str,
    ends_nl: bool,
    cp_info: dict,
    next_info: dict,
    totals: dict[str, int],
    date_str: str,
    summary_arg: str | None,
    current_arg: str | None,
    reopen_reason: str | None = None,
) -> str:
    lines = raw.split("\n")
    reopen = next_info["kind"] == "reopen"
    if ends_nl:
        lines = lines[:-1]

    cp = cp_info["id"]
    cp_title = cp_info["title"]

    # Locate '## Done log' heading and top summary table rows (strictly before first '## ').
    plan_idx: int | None = None
    curr_idx: int | None = None
    next_idx: int | None = None
    done_log_heading_idx: int | None = None

    for idx, line in enumerate(lines):
        if line.strip() == "## Done log":
            if done_log_heading_idx is not None:
                die("multiple '## Done log' sections in STATE.md")
            done_log_heading_idx = idx

    first_h2 = next((i for i, l in enumerate(lines) if l.startswith("## ")), len(lines))
    for idx in range(first_h2):
        line = lines[idx]
        if line.startswith("| Plan revision |"):
            if plan_idx is not None:
                die("multiple 'Plan revision' rows in STATE.md top table")
            plan_idx = idx
        elif line.startswith("| **Current** |"):
            if curr_idx is not None:
                die("multiple '**Current**' rows in STATE.md top table")
            curr_idx = idx
        elif line.startswith("| **Next** |"):
            if next_idx is not None:
                die("multiple '**Next**' rows in STATE.md top table")
            next_idx = idx

    if plan_idx is None:
        die("missing '| Plan revision |' row in STATE.md top table")
    if curr_idx is None:
        die("missing '| **Current** |' row in STATE.md top table")
    if next_idx is None:
        die("missing '| **Next** |' row in STATE.md top table")
    if done_log_heading_idx is None:
        die("missing '## Done log' section in STATE.md")

    # 1. Plan revision counts (derived strictly from index.md recount).
    plan_line = lines[plan_idx]
    if not plan_line.rstrip().endswith("|"):
        die(f"STATE.md:{plan_idx + 1}: malformed Plan revision row")
    plan_body = plan_line.rstrip()[:-1].rstrip()
    after = f"after reopening CP {cp}" if reopen else f"after CP {cp}"
    if re.search(rf"\b{re.escape(after)}$", plan_body):
        die(f"STATE.md Plan revision already ends with '{after}'")
    count_clause = (
        f"; {totals['done']} done, {totals['todo']} to do "
        f"({totals['total']} rows / {totals['active']} active; "
        f"{totals['superseded']} superseded, {totals['moved']} moved) "
        f"{after}"
    )
    lines[plan_idx] = f"{plan_body}{count_clause} |"

    if reopen:
        return reopen_state(lines, ends_nl, cp_info, date_str, reopen_reason or "",
                            curr_idx, next_idx, done_log_heading_idx)

    # 2. Current row.
    prev_match = CURRENT_PREV_CP_RE.search(lines[curr_idx])
    prev_cp = prev_match.group(1) if prev_match else None
    curr_body = current_arg if current_arg is not None else (
        summary_arg if summary_arg is not None else cp_title
    )
    curr_sentence = ensure_sentence(curr_body)
    if prev_cp and prev_cp != cp and "Before that:" not in curr_sentence:
        curr_text = f"**CP {cp} done ({date_str}).** {curr_sentence} Before that: CP {prev_cp} (done log)."
    else:
        curr_text = f"**CP {cp} done ({date_str}).** {curr_sentence}"
    lines[curr_idx] = f"| **Current** | {curr_text} |"

    # 3. Next row (strictly from explicit --next).
    if next_info["kind"] == "milestone_close":
        ms = next_info["milestone"]
        next_text = f"**{next_info['label']}** (see `checkpoints/{ms}.md`)."
    else:
        nid = next_info["id"]
        ntitle = next_info["title"]
        ndec = next_info["decisions"].strip()
        nms = next_info["milestone"]
        if ndec and ndec not in ("—", "-"):
            next_text = f"**CP {nid}: {ntitle}** ({ndec}; card in `checkpoints/{nms}.md`)."
        else:
            next_text = f"**CP {nid}: {ntitle}** (card in `checkpoints/{nms}.md`)."
    lines[next_idx] = f"| **Next** | {next_text} |"

    # 4. Done log row: locate last dated Done-log table row inside '## Done log'
    # before the next '## ' (skipping any '###' prose notes or non-dated sub-tables).
    done_log_end = next(
        (i for i in range(done_log_heading_idx + 1, len(lines)) if lines[i].startswith("## ")),
        len(lines),
    )
    last_row_idx: int | None = None
    sep_row_idx: int | None = None
    closes = reopens = 0
    dup_idx = None
    for idx in range(done_log_heading_idx + 1, done_log_end):
        line = lines[idx]
        if not line.startswith("|"):
            continue
        cells = split_md_row(line)
        if len(cells) >= 3:
            if DATE_RE.match(cells[0]):
                if cells[1] == cp:
                    closes += 1
                    dup_idx = idx
                elif cells[1] == f"{cp} (reopened)":
                    reopens += 1
                last_row_idx = idx
            elif cells[0] == ":-" and sep_row_idx is None:
                sep_row_idx = idx
    # A card closes again only after a reopen (CP 8.21j) for each earlier close.
    if closes > reopens:
        die(f"STATE.md:{dup_idx + 1}: Done log already contains an entry for CP {cp}")

    if last_row_idx is None:
        last_row_idx = sep_row_idx
    if last_row_idx is None:
        die("could not find table rows inside '## Done log' in STATE.md")

    done_result = (
        summary_arg
        if summary_arg is not None
        else f"TODO: summarize CP {cp} ({cp_title})."
    )
    done_line = f"| {date_str} | {cp} | {done_result} |"
    lines.insert(last_row_idx + 1, done_line)

    return "\n".join(lines) + ("\n" if ends_nl else "")


def reopen_state(lines: list[str], ends_nl: bool, cp_info: dict, date_str: str, reason: str,
                 curr_idx: int, next_idx: int, done_log_heading_idx: int) -> str:
    """CP 8.21j: a failed trailing run reopens its card; the fix is the next work."""
    cp = cp_info["id"]
    lines[curr_idx] = f"| **Current** | **CP {cp} reopened ({date_str}).** {ensure_sentence(reason)} |"
    lines[next_idx] = (
        f"| **Next** | **CP {cp}: {cp_info['title']}** (reopened {date_str}: fix what its trailing "
        f"verify-run found, then close it again; card in `checkpoints/{cp_info['milestone']}.md`). |"
    )
    done_log_end = next(
        (i for i in range(done_log_heading_idx + 1, len(lines)) if lines[i].startswith("## ")),
        len(lines),
    )
    closes = reopens = 0
    last_row_idx = None
    for idx in range(done_log_heading_idx + 1, done_log_end):
        if not lines[idx].startswith("|"):
            continue
        cells = split_md_row(lines[idx])
        if len(cells) >= 3 and DATE_RE.match(cells[0]):
            if cells[1] == cp:
                closes += 1
            elif cells[1] == f"{cp} (reopened)":
                reopens += 1
            last_row_idx = idx
    if closes <= reopens or last_row_idx is None:
        die(f"STATE.md Done log has no open close of CP {cp} to reopen")
    lines.insert(last_row_idx + 1, f"| {date_str} | {cp} (reopened) | {ensure_sentence(reason)} |")
    return "\n".join(lines) + ("\n" if ends_nl else "")


def measure_docker_image(image: str) -> tuple[int, str]:
    try:
        proc = subprocess.run(
            ["docker", "image", "inspect", "--format", "{{.Size}} {{.Id}}", image],
            capture_output=True,
            text=True,
            timeout=60,
            check=False,
        )
    except FileNotFoundError:
        die("docker binary not found in PATH")
    except subprocess.TimeoutExpired:
        die(f"docker image inspect timed out after 60s for {image}")
    if proc.returncode != 0:
        detail = (proc.stderr or proc.stdout).strip()
        die(f"docker image inspect {image} failed (exit {proc.returncode}): {detail}")

    parts = proc.stdout.strip().split()
    if len(parts) < 1:
        die(f"docker image inspect {image} returned empty output")
    try:
        size_bytes = int(parts[0], 10)
    except ValueError:
        die(f"docker image inspect {image} returned non-integer size {parts[0]!r}")
    if size_bytes <= 0:
        die(f"docker image inspect {image} returned non-positive size {size_bytes}")

    raw_id = parts[1] if len(parts) >= 2 else ""
    if raw_id.startswith("sha256:"):
        raw_id = raw_id[len("sha256:") :]
    short_id = raw_id[:12] if raw_id else "unknown"
    return size_bytes, short_id


def update_image_budget(
    raw: str,
    cp: str,
    date_str: str,
    image: str,
    image_reason: str,
    image_name: str | None,
) -> tuple[str, int, int, int]:
    try:
        data = json.loads(raw)
    except json.JSONDecodeError as exc:
        die(f"invalid JSON in docker/image-budget.json: {exc}")
    if not isinstance(data, dict):
        die("docker/image-budget.json root must be a JSON object")

    for req_int in ("cap_bytes", "release_bytes", "wine_allowance_bytes"):
        val = data.get(req_int)
        if not isinstance(val, int) or isinstance(val, bool):
            die(f"docker/image-budget.json: {req_int} must be an integer")

    additions = data.get("additions")
    if not isinstance(additions, list):
        die("docker/image-budget.json: additions must be a list")

    # CP 8.12: the image recorded last is release + every addition, savings
    # included (drift-check's "expected"); a new entry is measured against
    # that, never against the positive-only ratchet allowance.
    net_sum = 0
    for idx, entry in enumerate(additions):
        if not isinstance(entry, dict):
            die(f"docker/image-budget.json: additions[{idx}] must be an object")
        existing_cp = str(entry.get("checkpoint", "")).strip()
        if existing_cp == cp:
            die(f"duplicate image-budget entry for checkpoint {cp}")
        ebytes = entry.get("bytes")
        if not isinstance(ebytes, int) or isinstance(ebytes, bool):
            die(f"docker/image-budget.json: additions[{idx}].bytes must be an integer")
        net_sum += ebytes

    measured_bytes, short_id = measure_docker_image(image)

    cap_ceiling = data["cap_bytes"] + data["wine_allowance_bytes"]
    recorded_bytes = data["release_bytes"] + net_sum
    if measured_bytes > cap_ceiling:
        die(
            f"measured image {image} ({measured_bytes} bytes) exceeds cap ceiling "
            f"{cap_ceiling} (cap {data['cap_bytes']} + wine allowance {data['wine_allowance_bytes']})"
        )

    delta = measured_bytes - recorded_bytes
    if delta == 0:
        die(
            f"measured image {image} ({measured_bytes} bytes) matches the recorded size "
            f"{recorded_bytes}; no budget addition needed"
        )
    if delta > 0:
        direction = f"up from {recorded_bytes}"
    else:
        direction = f"down from {recorded_bytes}"

    if image_reason.startswith("Measured "):
        full_reason = image_reason
    else:
        full_reason = (
            f"Measured {date_str} on {image} rebuilt for CP {cp} "
            f"({short_id}, {measured_bytes} bytes, {direction}). {image_reason}"
        )

    new_entry: dict[str, object] = {}
    if image_name is not None:
        new_entry["name"] = image_name
    new_entry["checkpoint"] = cp
    new_entry["bytes"] = delta
    new_entry["reason"] = full_reason
    additions.append(new_entry)

    out = json.dumps(data, indent=2, ensure_ascii=False) + "\n"
    return out, measured_bytes, delta, cap_ceiling


def fsync_dir(path: Path) -> None:
    o_dir = getattr(os, "O_DIRECTORY", 0)
    try:
        dfd = os.open(path, os.O_RDONLY | o_dir)
    except OSError:
        return
    try:
        os.fsync(dfd)
    except OSError:
        pass
    finally:
        os.close(dfd)


def write_single_atomic(target: Path, content: str, mode: int) -> None:
    fd, tmp_name = tempfile.mkstemp(
        prefix=".checkpoint-close.",
        suffix=".tmp",
        dir=str(target.parent),
    )
    tmp_path = Path(tmp_name)
    fh = None
    fd_owned = True
    try:
        os.fchmod(fd, mode)
        fh = os.fdopen(fd, "w", encoding="utf-8", newline="")
        fd_owned = False
        fh.write(content)
        fh.flush()
        os.fsync(fh.fileno())
        fh.close()
        fh = None
        os.replace(tmp_path, target)
        fsync_dir(target.parent)
    except BaseException:
        if fh is not None:
            try:
                fh.close()
            except OSError:
                pass
        elif fd_owned:
            try:
                os.close(fd)
            except OSError:
                pass
        try:
            tmp_path.unlink()
        except OSError:
            pass
        raise


def write_files_atomically(
    writes: list[tuple[Path, str, str, os.stat_result]]
) -> None:
    """Stage every target via same-dir temp + fsync, then rename with rollback."""
    staged: list[tuple[Path, Path, str, int]] = []
    replaced: list[tuple[Path, str, int]] = []
    try:
        for target, content, orig_content, st in writes:
            mode = stat.S_IMODE(st.st_mode)
            fd, tmp_name = tempfile.mkstemp(
                prefix=".checkpoint-close.",
                suffix=".tmp",
                dir=str(target.parent),
            )
            tmp_path = Path(tmp_name)
            staged.append((tmp_path, target, orig_content, mode))
            fh = None
            try:
                os.fchmod(fd, mode)
                fh = os.fdopen(fd, "w", encoding="utf-8", newline="")
                fh.write(content)
                fh.flush()
                os.fsync(fh.fileno())
            finally:
                if fh is not None:
                    fh.close()
                else:
                    os.close(fd)

        # All temp files are written and fsynced; rename in fixed order.
        synced_dirs: set[Path] = set()
        remaining = list(staged)
        staged.clear()
        try:
            for idx, (tmp_path, target, orig_content, mode) in enumerate(remaining):
                os.replace(tmp_path, target)
                replaced.append((target, orig_content, mode))
                synced_dirs.add(target.parent)
                remaining[idx] = (Path(), target, orig_content, mode)
        except BaseException:
            # Clean up any un-renamed temp files.
            for tmp_path, _, _, _ in remaining:
                if str(tmp_path) not in ("", "."):
                    try:
                        tmp_path.unlink()
                    except OSError:
                        pass
            # Best-effort rollback of already-replaced files.
            rollback_failed: list[str] = []
            for target, orig_content, mode in reversed(replaced):
                try:
                    write_single_atomic(target, orig_content, mode)
                except BaseException as rb_exc:
                    rollback_failed.append(f"{target} ({rb_exc})")
            if rollback_failed:
                print(
                    "checkpoint-close: partial rename; rollback failed for: "
                    + ", ".join(rollback_failed),
                    file=sys.stderr,
                )
            raise

        for parent in synced_dirs:
            fsync_dir(parent)
    finally:
        for tmp_path, _, _, _ in staged:
            try:
                tmp_path.unlink()
            except OSError:
                pass


def refresh_path_table(root: Path) -> None:
    """docs/path.md lists the open cards, so a close or a reopen changes it
    (CP 9.13d). The table is made from the row on disk, so it comes after the
    write; when it cannot be made, the caller takes the write back."""
    if not (root / "docs" / "path.json").is_file():
        return
    script = Path(sys.argv[1]) / "scripts" / "plan-coherence.sh"
    try:
        r = subprocess.run(
            ["bash", str(script), "--root", str(root), "--write-md"],
            stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, text=True, timeout=60,
        )
        failure = "" if r.returncode == 0 else r.stderr.strip() or f"exit {r.returncode}"
    except (OSError, subprocess.SubprocessError) as e:
        failure = str(e)
    if failure:
        die(f"docs/path.md could not be refreshed ({failure}); nothing is closed")


def main() -> int:
    default_root = sys.argv[1]
    args = parse_args(sys.argv[2:], default_root)

    root = Path(args.root).resolve()
    index_path = root / "docs" / "v0.4.0" / "checkpoints" / "index.md"
    if not args.reopen:
        # The card first: the trailing gate below can wait for hours. Both
        # files are read again after it.
        raw, ends_nl, _ = read_text_exact(index_path, "checkpoints/index.md")
        update_index(raw, ends_nl, args.cp, args.next_cp)
        check_card(index_path.parent, args.cp)
    run_strictness_check(Path(default_root), root)
    if not args.reopen:
        run_trailing_gate(Path(default_root), root)
        check_card(index_path.parent, args.cp)
    state_path = root / "docs" / "v0.4.0" / "STATE.md"
    budget_path = root / "docker" / "image-budget.json"

    index_raw, index_nl, index_st = read_text_exact(index_path, "checkpoints/index.md")
    state_raw, state_nl, state_st = read_text_exact(state_path, "STATE.md")

    new_index, cp_info, next_info, totals = update_index(
        index_raw, index_nl, args.cp, args.next_cp
    )
    new_state = update_state(
        state_raw,
        state_nl,
        cp_info,
        next_info,
        totals,
        args.date,
        args.summary,
        args.current,
        args.reason,
    )

    writes: list[tuple[Path, str, str, os.stat_result]] = [
        (index_path, new_index, index_raw, index_st),
    ]

    budget_msg = ""
    if args.image_budget:
        budget_raw, _, budget_st = read_text_exact(budget_path, "docker/image-budget.json")
        new_budget, measured_bytes, delta, _ = update_image_budget(
            budget_raw,
            args.cp,
            args.date,
            args.image,
            args.image_reason,
            args.image_name,
        )
        writes.append((budget_path, new_budget, budget_raw, budget_st))
        sign = "+" if delta > 0 else ""
        budget_msg = f"; image-budget {measured_bytes} B ({sign}{delta} B)"

    # Rename STATE.md last so index and budget are already in place.
    writes.append((state_path, new_state, state_raw, state_st))

    write_files_atomically(writes)
    try:
        refresh_path_table(root)
    except BaseException:
        write_files_atomically([(p, old, new, st) for p, new, old, st in reversed(writes)])
        raise

    if args.reopen:
        print(
            f"checkpoint-close: reopened CP {args.cp}; Next is CP {args.cp} "
            f"({totals['done']} done, {totals['todo']} to do, "
            f"{totals['superseded']} superseded, {totals['moved']} moved; "
            f"{totals['total']} rows / {totals['active']} active)"
        )
        return 0
    next_label = (
        next_info["label"]
        if next_info["kind"] == "milestone_close"
        else f"CP {next_info['id']}"
    )
    print(
        "checkpoint-close: after committing the close, start its trailing run: "
        "scripts/trailing-verify.sh start HEAD",
        file=sys.stderr,
    )
    print(
        f"checkpoint-close: closed CP {args.cp} -> next {next_label} "
        f"({totals['done']} done, {totals['todo']} to do, "
        f"{totals['superseded']} superseded, {totals['moved']} moved; "
        f"{totals['total']} rows / {totals['active']} active){budget_msg}"
    )
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except CloseError as err:
        print(f"checkpoint-close: {err}", file=sys.stderr)
        sys.exit(err.code)
PY
