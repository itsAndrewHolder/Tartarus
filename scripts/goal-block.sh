#!/bin/sh
# scripts/goal-block.sh (CP 7.19l, Rev 8.3 Q15): print the next short /goal
# block from STATE.md Next plus the checkpoint card.
#
# Usage:
#   scripts/goal-block.sh [--root <dir>] [<cp>]
#
# Output:
#   Line 1 starts with `/goal `; no later line does. No markdown fences.
#
# Exit codes:
#   0  block printed
#   1  unreadable file, drift, or an unparseable carry-forward cell
#   2  bad CLI usage or missing python3
#
# Invariants:
#   - Every read under --root walks path components with O_NOFOLLOW, requires
#     S_ISREG and UTF-8, and refuses CRLF.
#   - Never evaluates tool output; prints STATE.md and card text only.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
DEFAULT_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)

command -v python3 >/dev/null 2>&1 || {
    printf 'goal-block: python3 is required\n' >&2
    exit 2
}

exec python3 - "$DEFAULT_ROOT" "$@" <<'PY'
import argparse
import errno
import os
import re
import shlex
import stat
import sys
from pathlib import Path

CP_ID_RE = re.compile(r"^[0-9]+\.[0-9]+[a-z]?$")
MILESTONE_HEADING_RE = re.compile(r"^## M(?:0|[1-9][0-9]*):")
MCLOSE_RE = re.compile(r"^M(?:0|[1-9][0-9]*)\s+close$")
MCLOSE_TOKEN_RE = re.compile(r"^M(0|[1-9][0-9]*)\s+close$")
MCLOSE_ANY_RE = re.compile(r"\bM(0|[1-9][0-9]*)\s+close\b")
NEXT_CP_RE = re.compile(r"\*\*CP ([0-9]+\.[0-9]+[a-z]?):\s*(.+?)\*\*")
NEXT_MCLOSE_RE = re.compile(r"\*\*(M(?:0|[1-9][0-9]*)\s+close)\b(?:[:\s]+(.+?))?\*\*")
CONTROL_RE = re.compile(r"[\x00-\x1f\x7f]+")
WS_RE = re.compile(r"\s+")
PAREN_TAIL_RE = re.compile(r"\(([^()]*)\)\s*$")
ONWARD_RE = re.compile(r"^([0-9]+\.[0-9]+[a-z]?)\s+onward$")
RANGE_RE = re.compile(r"^([0-9]+\.[0-9]+[a-z]?)\s*-\s*([0-9]+\.[0-9]+[a-z]?)$")


class GoalError(Exception):
    def __init__(self, msg: str, code: int = 1) -> None:
        super().__init__(msg)
        self.code = code


class UsageParser(argparse.ArgumentParser):
    def error(self, message: str) -> None:
        sys.stderr.write(f"goal-block: {message}\n")
        self.print_usage(sys.stderr)
        sys.exit(2)


def sanitize(value: object) -> str:
    cleaned = CONTROL_RE.sub(" ", str(value))
    return WS_RE.sub(" ", cleaned).strip()


def strip_trailing_dot(text: str) -> str:
    t = text.strip()
    while t.endswith("."):
        t = t[:-1].rstrip()
    return t


def strip_parens(text: str) -> str:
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


def read_exact(root: Path, rel: str) -> str:
    """Open <root>/<rel> walking every path component with O_NOFOLLOW."""
    parts = rel.split("/")
    dir_flags = os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0)
    file_flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    cur_fd = -1
    fh = None
    file_fd = -1
    try:
        try:
            cur_fd = os.open(root, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
        except OSError as exc:
            raise GoalError(f"cannot open root directory {root}: {exc}", code=2)
        walked = root
        for comp in parts[:-1]:
            walked = walked / comp
            try:
                next_fd = os.open(comp, dir_flags, dir_fd=cur_fd)
            except FileNotFoundError:
                raise GoalError(f"missing directory {walked}")
            except OSError as exc:
                if exc.errno in (errno.ELOOP, errno.ENOTDIR) or walked.is_symlink():
                    raise GoalError(f"refusing symlink or non-directory {walked}")
                raise GoalError(f"cannot open directory {walked}: {exc}")
            os.close(cur_fd)
            cur_fd = next_fd
        full_path = root / rel
        try:
            file_fd = os.open(parts[-1], file_flags, dir_fd=cur_fd)
        except FileNotFoundError:
            raise GoalError(f"missing file {full_path}")
        except OSError as exc:
            if exc.errno == errno.ELOOP or full_path.is_symlink():
                raise GoalError(f"refusing symlink {full_path}")
            raise GoalError(f"cannot open {full_path}: {exc}")
        st = os.fstat(file_fd)
        if not stat.S_ISREG(st.st_mode):
            raise GoalError(f"refusing non-regular file {full_path}")
        fh = os.fdopen(file_fd, "r", encoding="utf-8", newline="")
        file_fd = -1
        try:
            text = fh.read()
        except (OSError, UnicodeDecodeError) as exc:
            raise GoalError(f"cannot read UTF-8 text from {full_path}: {exc}")
        if "\r" in text:
            raise GoalError(f"refusing CRLF line endings in {full_path}")
        return text
    finally:
        if fh is not None:
            fh.close()
        if file_fd >= 0:
            os.close(file_fd)
        if cur_fd >= 0:
            os.close(cur_fd)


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


def cp_key(cp: str) -> tuple[int, int, int]:
    m = re.match(r"^([0-9]+)\.([0-9]+)([a-z]?)$", cp)
    if not m:
        raise GoalError(f"invalid checkpoint id {cp!r}")
    major = int(m.group(1))
    minor = int(m.group(2))
    letter = m.group(3)
    return (major, minor, 0 if not letter else ord(letter) - 96)


def parse_state(raw: str):
    lines = raw.split("\n")
    top: dict[str, list[str]] = {}
    carry: list[tuple[int, str, str, str]] = []
    section = "top"
    for idx, line in enumerate(lines):
        if line.startswith("## Done log"):
            section = "done_log"
            continue
        if line.startswith("### Carry-forward index"):
            section = "carry"
            continue
        if line.startswith("### "):
            if section == "carry":
                section = "other"
            continue
        if line.startswith("## "):
            section = "other"
            continue
        if section == "top":
            cells = split_md_row(line)
            if len(cells) >= 2 and cells[0] not in ("Field", ":-", "---"):
                top.setdefault(cells[0], []).append(cells[1])
        elif section == "carry":
            cells = split_md_row(line)
            if len(cells) >= 3 and cells[0] not in ("Checkpoint", ":-", "---"):
                carry.append((idx + 1, cells[0], cells[1], cells[2]))
    return top, carry


def parse_index_status(raw: str, cp: str):
    matches = []
    in_milestone = False
    for line in raw.split("\n"):
        if line.startswith("## "):
            in_milestone = bool(MILESTONE_HEADING_RE.match(line))
            continue
        if not in_milestone or not line.lstrip().startswith("|"):
            continue
        cells = split_md_row(line)
        if len(cells) >= 4 and cells[0] == cp:
            matches.append((cells[1], last_nonempty_cell(cells)))
    if len(matches) == 0:
        raise GoalError(f"checkpoint {cp} not found in docs/v0.4.0/checkpoints/index.md")
    if len(matches) > 1:
        raise GoalError(f"checkpoint {cp} appears {len(matches)} times in index.md")
    return matches[0]


def parse_card(raw: str, cp: str, cp_rel: str):
    lines = raw.split("\n")
    heading_re = re.compile(r"^### CP " + re.escape(cp) + r":\s*(.+)$")
    heading_idx: list[int] = []
    boundaries: list[int] = []
    for idx, line in enumerate(lines):
        if heading_re.match(line):
            heading_idx.append(idx)
        if line.startswith("### ") or line.startswith("## ") or line.startswith("# "):
            boundaries.append(idx)
    if len(heading_idx) == 0:
        raise GoalError(f"no card '### CP {cp}:' in {cp_rel}")
    if len(heading_idx) > 1:
        raise GoalError(f"duplicate card heading '### CP {cp}:' ({len(heading_idx)}) in {cp_rel}")
    start = heading_idx[0]
    title = strip_trailing_dot(heading_re.match(lines[start]).group(1))
    end = len(lines)
    for b_idx in boundaries:
        if b_idx > start:
            end = b_idx
            break

    fields: dict[str, str] = {}
    files_lines: list[str] = []
    in_files = False
    in_header_table = False
    header_done = False
    for line in lines[start + 1 : end]:
        stripped = line.strip()
        if line.startswith("**Files.**"):
            in_files = True
            files_lines.append(line)
        elif in_files:
            if line.startswith("**") or stripped.startswith("```") or stripped.startswith("~~~"):
                in_files = False
            else:
                files_lines.append(line)
        if not header_done:
            if stripped.startswith("```") or stripped.startswith("~~~"):
                header_done = True
            elif stripped.startswith("|"):
                in_header_table = True
                cells = split_md_row(line)
                if len(cells) >= 2 and cells[0] in ("Previous / Next", "Depends on"):
                    fields.setdefault(cells[0], cells[1])
            elif in_header_table:
                header_done = True

    after = None
    if "Previous / Next" in fields:
        tail = fields["Previous / Next"].split("/")[-1].strip().replace("`", "")
        if CP_ID_RE.match(tail) or MCLOSE_RE.match(tail):
            after = tail

    deps = fields.get("Depends on", "").strip()
    deps_clean = strip_parens(deps).replace("**", "").replace("`", "").strip()
    if deps_clean.lower() in ("", "none", "—", "-", "n/a"):
        deps = ""
    else:
        deps = sanitize(deps_clean)

    files_text = " ".join(files_lines)
    new_slice = "core/" in files_text and bool(re.search(r"\(\s*new\s*\)", files_text, re.IGNORECASE))
    return title, after, deps, new_slice


def normalize_dashes(text: str) -> str:
    return text.replace("–", "-").replace("—", "-")


def split_top_commas(text: str) -> list[str]:
    items: list[str] = []
    buf: list[str] = []
    depth = 0
    for ch in text:
        if ch == "(":
            depth += 1
        elif ch == ")":
            if depth > 0:
                depth -= 1
        if ch == "," and depth == 0:
            items.append("".join(buf))
            buf = []
            continue
        buf.append(ch)
    items.append("".join(buf))
    return [item.strip() for item in items if item.strip()]


def match_carry(carry, kind: str, target_cp: str, milestone: str, new_slice: bool):
    matched = []
    for lineno, cell0, cell1, _cell2 in carry:
        items = split_top_commas(cell0)
        if not items:
            raise GoalError(f"STATE.md:{lineno}: empty carry-forward cell")
        hit = False
        for raw_item in items:
            item = raw_item.strip()
            paren = ""
            m = PAREN_TAIL_RE.search(item)
            if m:
                paren = m.group(1)
                item = item[: m.start()].strip()
            if paren:
                for mm in MCLOSE_ANY_RE.finditer(normalize_dashes(paren)):
                    if kind == "mclose" and mm.group(1) == milestone:
                        hit = True

            token = normalize_dashes(item).strip()
            low = token.lower()
            if low == "every checkpoint":
                hit = True
                continue
            if low == "every new slice":
                if kind == "cp" and new_slice:
                    hit = True
                continue
            mt = MCLOSE_TOKEN_RE.match(token)
            if mt:
                if kind == "mclose" and mt.group(1) == milestone:
                    hit = True
                continue
            mo = ONWARD_RE.match(token)
            if mo:
                if kind == "cp" and cp_key(target_cp) >= cp_key(mo.group(1)):
                    hit = True
                continue
            mr = RANGE_RE.match(token)
            if mr:
                lo, hi = cp_key(mr.group(1)), cp_key(mr.group(2))
                if lo > hi:
                    raise GoalError(
                        f"STATE.md:{lineno}: inverted carry-forward range {sanitize(cell0)!r}"
                    )
                if kind == "cp" and lo <= cp_key(target_cp) <= hi:
                    hit = True
                continue
            if CP_ID_RE.match(token):
                if kind == "cp" and target_cp == token:
                    hit = True
                continue
            raise GoalError(
                f"STATE.md:{lineno}: unparseable carry-forward cell {sanitize(cell0)!r}"
            )
        if hit:
            matched.append((lineno, sanitize(cell0), sanitize(cell1)))
    return matched


def main(argv: list[str]) -> int:
    if len(argv) < 2:
        sys.stderr.write("goal-block: internal error (missing default root)\n")
        return 2
    default_root = argv[1]
    parser = UsageParser(
        prog="scripts/goal-block.sh",
        allow_abbrev=False,
        description="Print the next short /goal block (CP 7.19l).",
    )
    parser.add_argument("--root", default=default_root)
    parser.add_argument("cp", nargs="?", default=None)
    args = parser.parse_args(argv[2:])

    root_arg = Path(args.root)
    if not root_arg.is_dir():
        sys.stderr.write(f"goal-block: --root is not a directory: {args.root}\n")
        return 2
    root = root_arg.resolve()

    try:
        state_raw = read_exact(root, "docs/v0.4.0/STATE.md")
        top, carry = parse_state(state_raw)

        next_rows = top.get("**Next**", [])
        if len(next_rows) != 1:
            raise GoalError(
                f"expected exactly 1 '| **Next** |' row in STATE.md, found {len(next_rows)}"
            )
        next_cell = next_rows[0]

        branch = "the milestone branch"
        branch_rows = top.get("Branch", [])
        if len(branch_rows) == 1:
            cleaned = strip_parens(branch_rows[0]).replace("`", "").strip()
            if cleaned:
                branch = sanitize(cleaned)

        requested = args.cp
        if requested is not None:
            requested = requested.strip()
            if not (CP_ID_RE.match(requested) or MCLOSE_RE.match(requested)):
                sys.stderr.write(
                    f"goal-block: invalid target {requested!r} (expected a CP id or 'M<n> close')\n"
                )
                return 2
            from_next = False
        else:
            from_next = True
            m = NEXT_CP_RE.search(next_cell)
            if m:
                requested = m.group(1)
            else:
                m = NEXT_MCLOSE_RE.search(next_cell)
                if not m:
                    raise GoalError(f"cannot parse STATE.md Next cell: {sanitize(next_cell)!r}")
                requested = re.sub(r"\s+", " ", m.group(1).strip())
            if not (CP_ID_RE.match(requested) or MCLOSE_RE.match(requested)):
                raise GoalError(f"STATE.md Next names an invalid target {sanitize(requested)!r}")

        if MCLOSE_RE.match(requested):
            milestone = re.match(r"^M([0-9]+)\s+close$", requested).group(1)
            card_rel = f"docs/v0.4.0/checkpoints/M{milestone}.md"
            index_raw = read_exact(root, "docs/v0.4.0/checkpoints/index.md")
            if not re.search(r"^## M" + re.escape(milestone) + r":", index_raw, re.M):
                raise GoalError(f"{card_rel}: milestone heading M{milestone} missing from index.md")
            read_exact(root, card_rel)
            notes = match_carry(carry, "mclose", "", milestone, False)
            out = [
                f"/goal Complete the M{milestone} close.",
                f"Target: M{milestone} close done and committed on {branch} ({card_rel}).",
                "Recipe: follow docs/v0.4.0/RESUME.md §1-§4 and "
                "~/.local/share/agent-brain/docs/PROCEDURES.md §5.5.",
            ]
            if notes:
                out.append("STATE.md carry-forward notes (override the card where they differ):")
                for lineno, c0, c1 in notes:
                    out.append(f"- {c0} — {c1} (STATE.md:{lineno})")
            out.append(
                "End with the three-part report (PROCEDURES §5.3) and: "
                f"Goal condition met: M{milestone} close (<commit>)"
            )
        else:
            cp = requested
            major = cp.split(".", 1)[0]
            card_rel = f"docs/v0.4.0/checkpoints/M{major}.md"
            index_title, index_status = parse_index_status(
                read_exact(root, "docs/v0.4.0/checkpoints/index.md"), cp
            )
            if from_next and index_status != "todo":
                raise GoalError(
                    f"drift: STATE.md Next names CP {cp} but index.md status is "
                    f"{index_status!r} (expected 'todo')"
                )
            card_title, after, deps, new_slice = parse_card(
                read_exact(root, card_rel), cp, card_rel
            )
            if from_next:
                def norm_title(s: str) -> str:
                    return WS_RE.sub(" ", strip_trailing_dot(s).replace("`", "")).strip()

                m = NEXT_CP_RE.search(next_cell)
                next_title = strip_trailing_dot(m.group(2)) if m else ""
                candidates = {norm_title(card_title), norm_title(index_title)}
                if next_title and norm_title(next_title) not in candidates:
                    raise GoalError(
                        f"title drift for CP {cp}: STATE.md says {sanitize(next_title)!r}, "
                        f"card says {sanitize(card_title)!r}, index.md says "
                        f"{sanitize(index_title)!r}"
                    )
            title = sanitize(strip_trailing_dot(card_title))

            close_arg = f" --next {shlex.quote(after)}" if after else ""
            recipe = (
                "Recipe: follow docs/v0.4.0/RESUME.md §1-§4 and "
                "~/.local/share/agent-brain/docs/PROCEDURES.md §5.5 (preflight, "
                f"DeepSeek delegation, scripts/card-verify.sh {cp}, scripts/drift-check.sh, "
                f"host-bounded go test ./..., lints, scripts/checkpoint-close.sh {cp}{close_arg}, "
                "scripts/report-figures.sh, scripts/goal-block.sh, commit, "
                "scripts/trailing-verify.sh start HEAD, backup-push)."
            )
            out = [
                f"/goal Complete CP {cp}: {title}.",
                f"Target: CP {cp} done and committed on {branch} (card: {card_rel}).",
                recipe,
            ]
            if deps:
                out.append(f"Depends on: {sanitize(deps)} (stop if any is not done in STATE.md).")
            notes = match_carry(carry, "cp", cp, "", new_slice)
            if notes:
                out.append("STATE.md carry-forward notes (override the card where they differ):")
                for lineno, c0, c1 in notes:
                    out.append(f"- {c0} — {c1} (STATE.md:{lineno})")
            out.append(
                "End with the three-part report (PROCEDURES §5.3) and: "
                f"Goal condition met: CP {cp} (<commit>)"
            )
    except GoalError as exc:
        sys.stderr.write(f"goal-block: {exc}\n")
        return exc.code

    for line in out:
        sys.stdout.write(line + "\n")
    sys.stdout.flush()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
PY
