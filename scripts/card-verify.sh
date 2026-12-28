#!/bin/sh
# scripts/card-verify.sh (CP 7.19k, Rev 8.3 Q16): extract a checkpoint card's
# single fenced bash Verify block from docs/<plan>/checkpoints/M<n>.md, run it
# under `bash -euo pipefail` from the repo root, leave a stamp when it passed,
# and print one result line.
#
# Usage:
#   scripts/card-verify.sh <cp> [--full] [--root <dir>]
#
# Output:
#   Pass: stdout ends with `card-verify <cp>: pass`
#   Fail: stderr ends with `card-verify <cp>: fail ...` (naming the failing line)
#
# Exit codes:
#   0  card Verify block passed
#   1  card parsing refusal or Verify block failed
#   2  bad CLI usage or missing python3/bash
#
# Invariants:
#   - Never runs a block from anything other than docs/<plan>/checkpoints/M<n>.md
#     (verified with O_NOFOLLOW at every path component under --root).
#   - A pass needs more than exit code 0 (CP 9.19a). The runner's own last line,
#     behind the block's, leaves a token of this run when errexit and pipefail
#     are still on; `exit 0`, `exec` or an exit trap in the block leave none, and
#     the run failed. A block without a command, or with errexit or pipefail
#     switched off, is refused before it runs; `set +e; <command>; rc=$?; set -e`
#     on one line stays allowed.
#   - A pass leaves the stamp that scripts/checkpoint-close.sh and
#     scripts/trailing-verify.sh start ask for (scripts/closelib.py): the digest
#     of the block, git's id of the tree and the id of the image. Each run first
#     removes the stamp of the run before. A tree (without the paperwork that
#     closelib.py lists) or an image that changed while the checks ran fails.
#   - Never evaluates tool output.
#   - Refuses 0 or >=2 fenced blocks after **Verify.** (and missing/duplicate
#     card headings, missing/duplicate **Verify.** sections, or non-bash fences).
#   - Handles the CP 7.19k carry-forward SIGPIPE/pipefail rule cleanly: `grep -q`
#     drains stdin (`grep ... >/dev/null`) so upstream `go test`/`tee` processes
#     never die on SIGPIPE while genuine producer or match failures still fail
#     `pipefail`; child stdout/stderr are pipe-backed so `tee /dev/stderr` never
#     truncates a caller's redirected log file. Because `grep -q` drains stdin,
#     never pipe a non-terminating producer into `grep -q` inside a Verify block.
#
# The spine (CP 8.21d; fast by default since CP 8.21j): before the card's own
# lines, card-verify runs, from the root and in this order, stopping at the
# first failure:
#   scripts/trailing-verify.sh wait-idle   (CP 8.21j: a trailing run's
#     timing step never shares the host with the spine)
#   scripts/closelib.py tree   (CP 9.19a: the tree the checks run on; behind
#     make image, "closelib.py image" does the same for the image)
#   scripts/card-preflight.sh <cp>   (the five-minute check; CP 8.21d)
#   make image
#   make build
#   make test-e2e-affected BASE=<the newest commit on HEAD's first-parent
#     line with a trailing pass stamp>, or make test-e2e when none has one
#     (the E2E tests the change reaches, CP 7.19b/7.19e, on the warm cache)
#   scripts/trailing-verify.sh wait-idle   (the card's lines, timing lines
#     included, never run beside a trailing verify-run)
# No fresh-cache verify-run runs inside the close (Andrew 2026-12-16, CP
# 8.21j, ledger L-052): it trails on the commit that closes the card
# (scripts/trailing-verify.sh start <commit>, after the commit), and the next
# close, PR, merge or tag waits for its pass stamp. A card line `make
# verify-run` is deferred to that trailing run; a card line `make test-e2e` is
# done by the spine's affected run (the CP 7.19b rule).
#
# --full keeps the CP 8.21d spine: preflight, make image, make build,
# VERIFY_RUN_KEEP=1 make verify-run (dogfood + e2e on one fresh gate cache),
# then the wait, and exports TARTARUS_CACHE_DIR to the kept fresh cache for
# the card's lines, so they reuse what the fresh run computed; the kept cache
# is removed when card-verify exits, pass, fail or signal. Use it when the
# close itself must be the full run (CP 8.21j's own close).
#
# In either spine, a card line that is exactly one of the spine commands
# (optionally behind `timeout <n>`) is skipped with "done by the spine"; every
# other line runs unchanged.
#
# Timing (CP 8.21d): every top-level line's wall time and the CPU island's use
# ((user+nice+system) jiffies over wall, from /proc/stat) are written to
# ${TARTARUS_CARD_TIMING_DIR:-$HOME/.cache/tartarus/card-timing}/<cp>-<date>.json
# and printed as a table on stdout before the result line, with each line's
# gate cache use (gates reused of gates reported, from TARTARUS_CACHE_LOG,
# which card-verify sets for every check the block runs).
# The Verify block runs with TARTARUS_FORMAL_TIMEOUT=210 and the slow-proof
# note at 28% of it unless the caller sets them (Andrew 2026-12-18, ledger
# L-071; 120 s before, L-032), as the Makefile's verification targets do.
: "${TARTARUS_FORMAL_TIMEOUT:=210}"
export TARTARUS_FORMAL_TIMEOUT
: "${TARTARUS_L5_BUDGET_SHARE:=28}"
export TARTARUS_L5_BUDGET_SHARE
# The same for go's limit on a test binary (ledger L-072), as
# scripts/host-bounded.sh sets it: a block line may run go directly.
case " ${GOFLAGS:-}" in
*" -run"* | *" --run"* | *" -short"* | *" --short"* | *" -skip"* | *" --skip"* | *" -list"* | *" --list"*)
    printf 'card-verify: GOFLAGS=%s leaves tests out; unset it\n' "$GOFLAGS" >&2
    exit 2
    ;;
*" -timeout="* | *" --timeout="*) ;;
*) export GOFLAGS="${GOFLAGS:+$GOFLAGS }-timeout=20m" ;;
esac
# A Verify block runs `make image`, then commands that may omit --image: they
# must test that image (the Makefile's IMAGE, tartarus:dev), not the pinned
# published release the binary falls back to (CP 8.19). A caller's IMAGE wins, but
# what make builds, what the block tests and what the stamp names is one image.
: "${TARTARUS_IMAGE:=${IMAGE:-tartarus:dev}}"
if [ "$TARTARUS_IMAGE" != "${IMAGE:-tartarus:dev}" ]; then
    printf 'card-verify: make builds the image %s and the checks would use %s; unset IMAGE and TARTARUS_IMAGE\n' \
        "${IMAGE:-tartarus:dev}" "$TARTARUS_IMAGE" >&2
    exit 2
fi
export TARTARUS_IMAGE
# CP 8.27a: no git status behind a build (go's version stamp, docker buildx)
# refreshes the index: that changes .git's mtime, which the tests that walk
# the repo key on, so Go would run them again with nothing changed.
export GIT_OPTIONAL_LOCKS=0
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
DEFAULT_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)

command -v python3 >/dev/null 2>&1 || {
    printf 'card-verify: python3 is required\n' >&2
    exit 2
}
command -v bash >/dev/null 2>&1 || {
    printf 'card-verify: bash is required\n' >&2
    exit 2
}

exec python3 -I - "$DEFAULT_ROOT" "$@" <<'PY'
import argparse
import errno
import os
import re
import shlex
import shutil
import signal
import stat
import subprocess
import sys
import tempfile
import threading
import json
import secrets
import time
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(sys.argv[1], "scripts"))
import closelib  # noqa: E402  the reader of the plan and the stamp of a card

CP_ID_RE = re.compile(r"^[0-9]{1,6}\.[0-9]{1,4}[a-z]?$")
MILESTONE_FILE_RE = re.compile(r"^M(?:0|[1-9][0-9]*)\.md$")


class CardVerifyError(Exception):
    def __init__(self, msg: str, code: int = 1) -> None:
        super().__init__(msg)
        self.code = code


class UsageParser(argparse.ArgumentParser):
    def error(self, message: str) -> None:
        sys.stderr.write(f"card-verify: {message}\n")
        self.print_usage(sys.stderr)
        sys.exit(2)


def read_card_exact(root: Path, plan: str, card_name: str) -> str:
    """Open <root>/docs/<plan>/checkpoints/<card_name> with O_NOFOLLOW at every step."""
    rel_parts = ("docs", plan, "checkpoints")
    dir_flags = os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0)
    file_flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    rel_path = f"docs/{plan}/checkpoints/{card_name}"

    cur_fd = -1
    fh = None
    file_fd = -1
    try:
        try:
            cur_fd = os.open(root, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
        except OSError as exc:
            raise CardVerifyError(f"cannot open root directory {root}: {exc}", code=2)

        walked = root
        for comp in rel_parts:
            walked = walked / comp
            try:
                next_fd = os.open(comp, dir_flags, dir_fd=cur_fd)
            except FileNotFoundError:
                raise CardVerifyError(f"missing card file {root / rel_path}")
            except OSError as exc:
                if exc.errno in (errno.ELOOP, errno.ENOTDIR) or walked.is_symlink():
                    raise CardVerifyError(f"refusing symlink or non-directory {walked}")
                raise CardVerifyError(f"cannot open directory {walked}: {exc}")
            os.close(cur_fd)
            cur_fd = next_fd

        full_path = root / rel_path
        try:
            file_fd = os.open(card_name, file_flags, dir_fd=cur_fd)
        except FileNotFoundError:
            raise CardVerifyError(f"missing card file {full_path}")
        except OSError as exc:
            if exc.errno == errno.ELOOP or full_path.is_symlink():
                raise CardVerifyError(f"refusing symlink {full_path}")
            raise CardVerifyError(f"cannot open {full_path}: {exc}")

        st = os.fstat(file_fd)
        if not stat.S_ISREG(st.st_mode):
            raise CardVerifyError(f"refusing non-regular file {full_path}")
        fh = os.fdopen(file_fd, "r", encoding="utf-8", newline="")
        file_fd = -1
        try:
            text = fh.read()
        except (OSError, UnicodeDecodeError) as exc:
            raise CardVerifyError(f"cannot read UTF-8 text from {full_path}: {exc}")
        if "\r" in text:
            raise CardVerifyError(f"refusing CRLF line endings in {full_path}")
        return text
    finally:
        if fh is not None:
            fh.close()
        if file_fd >= 0:
            os.close(file_fd)
        if cur_fd >= 0:
            os.close(cur_fd)


def split_lf_lines(text: str) -> list[str]:
    if not text:
        return []
    if text.endswith("\n"):
        return text[:-1].split("\n")
    return text.split("\n")


# CP 9.19a: what is no command of a card, and what lets a failure pass unseen.
NO_COMMAND_RE = re.compile(r"\s*(?:#.*|(?:set|trap|echo|printf)\s[^;&|]*|(?:true|:)\s*(?:#.*)?)?$")
ERREXIT_OFF_RE = re.compile(r"\bset\s(?:[^;&|\n]*\s)?\+(?:[a-zA-Z]*e[a-zA-Z]*\b|o\s+(?:errexit|pipefail)\b)"
                            r"|\bshopt\s[^;&|\n]*-[a-z]*u[^;&|\n]*\b(?:errexit|pipefail)\b")
CODE_KEPT_RE = re.compile(r"\n *set \+e;\n[^\n]*;\n *(\w+)=\$\?;\n *set -\w*e\w*;?(?=\n|$)")
GO_TEST_RE = re.compile(r"\bgo(?:\s+-C[\s=]*(\S+))?\s+test\b([^\n]*)")
GO_TEST_NAME_RE = re.compile(r"^func ((?:Test|Fuzz|Example)\w*)\(", re.M)
# These read the lines of commands().
JOB_RE = re.compile(r"(?<![&<>|;])&(?![&>])")
ONLY_PRINTS = r"(?:true|:|echo|printf|cat|head|tail)(?![\w./-])(?:[^;&|{}()]|[<>]&)*"
ONLY_PRINTS_RE = re.compile(rf"{ONLY_PRINTS}(?:\| *{ONLY_PRINTS})*;?$")
HIDES_FAILURE_RE = re.compile(rf"\|\| *{ONLY_PRINTS}(?:\| *{ONLY_PRINTS})*(?=;|\)|&&|\|\||$)")
LEAVES_RE = re.compile(r"(?:exit|return|continue|break|false)\b")
CLOSES_RE = re.compile(r"(\}|fi|done|esac)(?!\w)")
ASKS_RE = re.compile(r"(?:if|elif|while|until) ")
# An "if" or a loop as the condition of another, and a condition over several rows that begins behind an operator.
ODD_CONDITION_RE = re.compile(r"(?:^|[|&({!] |\b(?:if|elif|while|until|time) )(?:if|elif|while|until) (?:! )?(?:if|while|until|for|case|select) "
                              r"|(?:[|&({!]|\btime) (?:if|while|until) (?!.*\b(?:then|do)$)")
NO_COMMAND_ROW_RE = re.compile(r"(?:for|case|select|function|else|do|then)\b[^&|]*$|[{;]")
CANNOT_FAIL_RE = re.compile(rf"\w+=[\w./-]*;?$|{ONLY_PRINTS}$")


def bash_reads(lines: list[str], *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(["bash", "--norc", "--noprofile", *(args or ("-n",))], input="\n".join(lines) + "\n",
                          capture_output=True, encoding="utf-8", errors="backslashreplace", timeout=30,
                          env={"PATH": os.environ.get("PATH", "/usr/bin:/bin"), "LC_ALL": "C"})


def unfinished(lines: list[str]) -> str:
    """Why these lines do not end with a whole command, as bash sees it, or ""."""
    last = next((ln for ln in reversed(lines) if ln.strip()), "")
    if (len(last) - len(last.rstrip("\\"))) % 2 and not last.lstrip().startswith("#"):
        return "the last line ends with a backslash"
    p = bash_reads(lines)
    said = p.stderr.strip().splitlines()
    return said[0] if said else "" if p.returncode == 0 else f"bash -n ends with {p.returncode}"


def whole_commands(block_lines: list[str]) -> list[int]:
    """The index of each line where a command begins while no other is open."""
    return [i for i, ln in enumerate(block_lines)
            if ln.strip() and not ln.lstrip().startswith("#") and not unfinished(block_lines[:i])]


def printed(command: list[str]) -> str:
    """The command as bash prints the body of a function, which runs nothing of it:
    no comments, no line that goes on, each list on a line of its own, four columns
    more for each level. unfinished() has accepted the block, so the command cannot
    end the function."""
    p = bash_reads(["_cv () {", ":", *command, "}", "declare -f _cv"], "-s")
    if p.returncode or p.stderr:
        raise CardVerifyError(f"bash cannot print this command: {command[0].strip()}: {p.stderr.strip()}")
    return "\n" + "\n".join(p.stdout.split("\n")[3:-2])


def part_end(text: str, i: int, close: str) -> int:
    """The index behind the quote or the bracket that begins at i, inside of one
    that ends with close ("" for a command of the block); 0 when none begins."""
    if text[i] == "\\":
        return i + 2
    if close == "`":
        return 0
    if text[i] == "'" and close != '"':
        return text.index("'", i + 1) + 1
    for begin, end in (('"', '"'), ("`", "`"), ("${", "}"), ("$[", "]"), ("$(", ")")):
        if text.startswith(begin, i):
            return behind(text, i + len(begin), end)
    if close != '"' and text.startswith(("<(", ">("), i):
        return behind(text, i + 2, ")")
    if text[i] == "(" and (close == ")" or not close and (text[i + 1:i + 2] == "(" or re.search(r"\w[]+]*=$", text[:i]))):
        return behind(text, i + 1, ")")
    if not close and text.startswith("[[ ", i):
        return behind(text, i + 3, " ]]")
    return 0


def behind(text: str, i: int, close: str) -> int:
    while not text.startswith(close, i):
        if i >= len(text):
            raise ValueError("no end")
        i = part_end(text, i, close) or i + 1
    return i + len(close)


def commands(text: str) -> list[tuple[int, str]]:
    """Each line of printed() with its indentation, and '' in place of what is no
    command of the block itself: quotes, $( ), ${ }, sums, [[ ]]. The text of
    here-documents is left out. bash says where a line begins in one of them, and
    a line that this function reads otherwise than bash is refused."""
    lines, state = text.strip("\n").split("\n"), [""]
    for k in range(1, len(lines)):
        said = bash_reads(["_cv () {", *lines[:k]]).stderr
        state.append("document" if "here-document" in said else "quote" if "looking for matching" in said else "")
    kept = [(ln, st) for ln, st in zip(lines, state) if st != "document"]
    whole, out, begins, i = "\n".join(ln for ln, _ in kept), "", [""], 0
    try:
        while i < len(whole):
            end = part_end(whole, i, "")
            out += "''" if end else whole[i]
            begins += (["quote" if end else ""]) * whole.count("\n", i, end or i + 1)
            i = end or i + 1
    except (ValueError, RecursionError):
        begins = []
    if begins != [st for _, st in kept]:
        raise CardVerifyError(f"the quotes of this command cannot be followed, write it in a simpler way: {lines[0].strip()}")
    joined = re.sub(r"(&&|\|\|?) *\n *", r"\1 ", out)
    return [(len(ln) - len(ln.lstrip()), ln.strip()) for ln in joined.split("\n") if ln.strip()]


def no_such_test(root: Path, text: str) -> str:
    """"go test -run <names>" passes when no test has such a name: the first name
    without a test function in the packages of the command, or ""."""
    for folder_of, rest in GO_TEST_RE.findall(text):
        try:
            words = shlex.split(rest)
        except ValueError:  # it stands in a quote itself
            words = [w.strip("'\"") for w in rest.split()]
        end = next((i for i, w in enumerate(words) if w in ("&&", "||", "|") or w.endswith(";")), len(words))
        words = words[:end + 1]
        names = [words[i + 1].rstrip(";") for i, w in enumerate(words[:-1]) if w in ("-run", "--run")] + \
                [m.group(1).rstrip(";") for m in (re.match(r"--?run=(.*)", w) for w in words) if m]
        if not names or "$" in folder_of + re.sub(r"\$(?=$|[|)/])", "", names[-1]):
            continue  # all tests, or a name that a variable holds
        if names[-1] == "^$" and any(re.match(r"--?(?:bench|fuzz)\b", w) for w in words):
            continue  # no test on purpose
        pkgs = [w.rstrip("\"');") for w in words if w.startswith("./")]
        have: set[str] = set()
        for pkg in pkgs or ["./..."]:
            folder = root / folder_of.strip("'\"") / pkg.removesuffix("...")
            for path in folder.glob("**/*_test.go" if pkg.endswith("...") else "*_test.go"):
                if path.is_file():
                    have.update(GO_TEST_NAME_RE.findall(path.read_text(encoding="utf-8", errors="replace")))
        whole = re.fullmatch(r"\^?\(([^()]*)\)(\$?)", names[-1])
        parts = whole.group(1).split("|") if whole else [names[-1]] if "(" in names[-1] else names[-1].split("|")
        for part in parts:
            first = part.split("/")[0]
            first = f"^(?:{first})$" if whole and whole.group(2) else first
            try:
                if not any(re.search(first, name) for name in have):
                    return part
            except re.error:
                pass
    return ""


def without_groups(row: str) -> str:
    """The row with '' for each ( ) that begins and ends in it."""
    was = ""
    while row != was:
        row, was = re.sub(r"\([^()]*\)", "''", row), row
    return row


def unseen_command(rows: list[tuple[int, str]]) -> str:
    """The first command that can fail unseen because only the last one of its
    ( ), { }, loop or condition counts: bash switches errexit off in front of
    && and ||, behind ! and in the condition of an if or a while; or ""."""
    # Without the ")" of a case, each ( and ) that is left is one of a ( ) over several rows.
    flat = ["" if re.search(r"[^ ]\)$", row) else row for row in (without_groups(row) for _, row in rows)]
    spans = []  # what only its last command decides: from a row and a column to a row and a column
    for k, (indent, row) in enumerate(rows):
        if ODD_CONDITION_RE.search(row):
            return row
        closes, asks = CLOSES_RE.match(row), ASKS_RE.match(row)
        if closes:
            begin = next((j for j in range(k - 1, -1, -1) if rows[j][0] == indent and not re.match("else|elif ", rows[j][1])), 0)
            if re.search(r"&&|\|\|", flat[k][closes.end():]) or \
                    re.search(r"(?:^| )! (?:\{$|(?:if|for|while|until|case|select) )", rows[begin][1]):
                spans.append((begin + 1, 0, k, 0))
        if asks and not re.search(r"\b(?:then|do)$", row):
            word = r"\bdo$" if asks[0] in ("while ", "until ") else r"\bthen$"
            end = next((j for j in range(k, len(rows)) if rows[j][0] == indent and re.search(word, rows[j][1])), k)
            spans.append((k, asks.end(), end, len(flat[end])))
        for at in [m.start() for m in re.finditer(r"\(", flat[k])]:
            depth = 0
            for j in range(k, len(rows)):
                for m in re.compile(r"[()]").finditer(flat[j], at if j == k else 0):
                    depth += 1 if m[0] == "(" else -1
                    if depth == 0:
                        break
                if depth == 0:
                    if re.search(r"&&|\|\|", flat[j][m.end():]) or flat[k][:at].endswith("! "):
                        spans.append((k, at + 1, j, m.start()))
                    break
    for first, begin, last, end in spans:
        inner, depth = [], 0
        for j in range(first, last + 1):
            for part in re.split(r"([()])", flat[j][begin if j == first else 0:end if j == last else None]):
                depth += {"(": 1, ")": -1}.get(part, 0)
                command = re.sub(r"^(?:! |if |elif |while |until )+|(?:;|\bthen|\bdo)+$", "", part.strip(" ;")).strip(" ;")
                if command not in ("", "(", ")") and not CLOSES_RE.match(command) and not NO_COMMAND_ROW_RE.match(command):
                    inner.append((j, command, depth))
        if inner and not any(re.match("done", rows[j][1]) for j in range(inner[-1][0], last + 1)):
            inner.pop()
        for j, command, depth in inner:
            command = command.split("||")[-1].strip()
            if not (depth == 0 and re.match(r"(?:.*&& )?(?:exit|return|continue|break)\b", command)) and \
                    not CANNOT_FAIL_RE.match(command):
                return rows[j][1]
    return ""


def blind_spot(root: Path, text: str, later: str) -> str:
    """What lets this command of a block pass without having looked, or "".
    text is what printed() gives, later the rest of the block."""
    for m in ERREXIT_OFF_RE.finditer(text):  # also in a quote: it may be for eval or another shell
        # "set +e; <command>; rc=$?; set -e" looks at the code itself, when a later command reads rc
        kept = CODE_KEPT_RE.match(text, text.rfind("\n", 0, m.start()))
        if not kept or not re.search(r"\$\{?%s\b" % kept.group(1), text[kept.end():] + "\n" + later):
            return "the Verify block switches errexit or pipefail off (one command may: set +e; <command>; rc=$?; set -e, " \
                   "when a later line reads rc)"
    rows = commands(text)
    row = unseen_command(rows)
    if row:
        return "in front of && or ||, behind ! and in a condition only the last command of a ( ), a { } or a loop counts, " \
               f"and this one can fail unseen (end it with '|| exit 1', or take the list apart): {row}"
    top, last_top = rows[0][0], max(k for k, row in enumerate(rows) if row[0] == rows[0][0])
    condition = False
    for k, (indent, row) in enumerate(rows):
        shown = f": {row}" if len(rows) > 1 else ""
        # An "if" or a group goes to the next line with the same indentation that ends it.
        ends = r"fi(?!\w)" if row.startswith("if ") else r"\}"
        close = next((j for j in range(k + 1, len(rows)) if rows[j][0] <= indent and re.match(ends, rows[j][1])), k)
        if JOB_RE.search(row):
            return "this line starts a job in the background (&), whose failure nobody sees" + shown
        if row.startswith("if "):
            then = next((j for j in range(k, len(rows)) if re.search(r"\bthen$", rows[j][1])), close)
            if all(ONLY_PRINTS_RE.match(r) or re.match(r"(?:else|elif\b.*then)$", r) for _, r in rows[then + 1:close]):
                return "an 'if' that only prints decides nothing: give it an 'exit 1'" + shown
        ends_with = rows[close - 1][1] if row.endswith("{") else ""
        code = re.search(r"\|\| (\w+)=[^ ;]*;?$", row)
        if HIDES_FAILURE_RE.search(row) or row.endswith("|| {") and ONLY_PRINTS_RE.match(ends_with) or \
                code and not re.search(rf"\b{code.group(1)}\b(?!=)", text + "\n" + later):
            return "a failure of this line passes: end it with '|| { echo ...; exit 1; }'" + shown
        if condition or re.match(r"(?:if|elif|while|until) ", row):
            condition = not re.search(r"\b(?:then|do)$", row)
            continue
        # A ( ) of several commands opens in this row: what stands in front of it is the begin of a list,
        # what stands behind it is a list of its own. ( ) hands its exit code on.
        parts = [part.strip() for part in without_groups(row).split("( ")]
        for n, part in enumerate(parts):
            goes_on = n < len(parts) - 1
            if not (part.startswith("!") or "&&" in part) and not (goes_on and n and "||" in part) or \
                    "||" in part and not (goes_on and n) or re.search(r"\);*$", part):
                continue
            tail = part.rsplit("&&", 1)[-1].strip()
            leaves = not goes_on and LEAVES_RE.match(ends_with if tail == "{" else tail)
            # Behind the last line of a command the runner looks at the exit code (_cv_was).
            end = close if row.endswith("{") else k
            looked_at = indent == top and end == last_top and len(parts) == 1
            if leaves and (looked_at or all(CLOSES_RE.match(r) for _, r in rows[end + 1:])):
                return "a line 'a && exit 1' fails also when a does: write 'if a; then ...; exit 1; fi'" + shown
            if not looked_at and not leaves:
                return "a line 'a && b' or '! a' hides its failure when it is not a command of its own in the block: " \
                       "write 'if ...; then ...; exit 1; fi'" + shown
    name = no_such_test(root, text)
    return f"no test is called {name}, and go test passes without one" if name else ""


def refuse_blind_spots(root: Path, rel_path: str, start_line: int, block_lines: list[str]) -> None:
    """Refuse a block that could pass without having looked, before anything runs."""
    why = unfinished(block_lines)
    if why:
        raise CardVerifyError(f"the Verify block does not end with a whole command ({rel_path}: {why})")
    starts = whole_commands(block_lines)
    for at, end in zip(starts, starts[1:] + [len(block_lines)]):
        why = blind_spot(root, printed(block_lines[at:end]), "\n".join(block_lines[end:]))
        if why:
            raise CardVerifyError(f"{why} ({rel_path}:{start_line + at}: {block_lines[at].strip()})")
    left = closelib.left_out(str(root))
    if left:
        raise CardVerifyError("git ignores these files, so the commit will not have them; delete them or name them "
                              "otherwise: " + closelib.some(left))


def extract_verify_block(text: str, cp: str, rel_path: str) -> tuple[int, list[str]]:
    try:
        start_line, block_lines = closelib.verify_block(text, cp, rel_path)
    except closelib.PlanError as exc:
        raise CardVerifyError(str(exc))
    if not any(ln.strip() for ln in block_lines):
        raise CardVerifyError(f"empty Verify block in {rel_path}")
    if all(NO_COMMAND_RE.match(ln) or spine_skip_command(ln, cp, FULL_SPINE) == DEFERRED for ln in block_lines):
        raise CardVerifyError(f"the Verify block has no command that runs here in {rel_path}")
    return start_line, block_lines


def build_prologue(diag_path: str, timing_path: str) -> str:
    quoted_diag = shlex.quote(diag_path)
    quoted_timing = shlex.quote(timing_path)
    return f"""\
set -E
shopt -s inherit_errexit
_cv_at=0
_cv_was() {{
    # Before each whole command of the block, and behind the last one: the exit code
    # of the one before. "a && b" and "! a" end with one that errexit does not see.
    # Where another command follows them inside a loop, an "if" or a line, blind_spot() refuses them.
    if [ "$1" -ne 0 ]; then
        printf 'ERR\\t%s\\t%s\\t%s\\n' "$_cv_at" "$1" "a list or a !" >"$_cv_diag"
        exit "$1"
    fi
    _cv_at=${{BASH_LINENO[0]}}
}}
_cv_timing={quoted_timing}
_cv_last_ln=0
_cv_on_debug() {{
    if [ "${{BASHPID:-$$}}" != "$$" ] || [ "$1" = "$_cv_last_ln" ]; then
        return 0
    fi
    _cv_last_ln="$1"
    local -a _cv_st=()
    local _cv_l
    mapfile -t _cv_st </proc/stat 2>/dev/null || _cv_st=()
    {{
        printf 'L\t%s\t%s\n' "$1" "$EPOCHREALTIME"
        for _cv_l in "${{_cv_st[@]}}"; do
            case "$_cv_l" in
                cpu[0-9]*) printf 'S\t%s\n' "$_cv_l" ;;
            esac
        done
    }} >>"$_cv_timing" 2>/dev/null || true
    return 0
}}
_cv_diag={quoted_diag}
_cv_on_err() {{
    local _ln="$1" _rc="$2" _cmd="$3"
    if [ "${{BASHPID:-$$}}" != "$$" ]; then
        return 0
    fi
    case "$-" in
        *e*)
            _cmd="${{_cmd//$'\\n'/ }}"
            _cmd="${{_cmd//$'\\t'/ }}"
            printf 'ERR\\t%s\\t%s\\t%s\\n' "$_ln" "$_rc" "$_cmd" >"$_cv_diag"
            ;;
    esac
}}
trap '_cv_on_err "$LINENO" "$?" "$BASH_COMMAND"' ERR
grep() {{
    local -a _cv_args=()
    local _cv_quiet=0
    local _cv_end_opts=0
    local _cv_expect_arg=0
    local _cv_rc=0
    local _cv_a _cv_i _cv_ch _cv_rest _cv_new
    for _cv_a in "$@"; do
        if [ "$_cv_end_opts" -eq 1 ]; then
            _cv_args+=("$_cv_a")
            continue
        fi
        if [ "$_cv_expect_arg" -eq 1 ]; then
            _cv_args+=("$_cv_a")
            _cv_expect_arg=0
            continue
        fi
        case "$_cv_a" in
            --)
                _cv_end_opts=1
                _cv_args+=("$_cv_a")
                ;;
            --quiet|--silent)
                _cv_quiet=1
                ;;
            --regexp|--file|--max-count|--after-context|--before-context|--context|--directories|--devices|--label|--binary-files|--exclude|--exclude-from|--exclude-dir|--include)
                _cv_args+=("$_cv_a")
                _cv_expect_arg=1
                ;;
            --*)
                _cv_args+=("$_cv_a")
                ;;
            -?*)
                _cv_new="-"
                _cv_i=1
                while [ "$_cv_i" -lt "${{#_cv_a}}" ]; do
                    _cv_ch="${{_cv_a:_cv_i:1}}"
                    case "$_cv_ch" in
                        q)
                            _cv_quiet=1
                            ;;
                        e|f|m|A|B|C|d|D)
                            _cv_rest="${{_cv_a:_cv_i}}"
                            _cv_new="${{_cv_new}}${{_cv_rest}}"
                            if [ "${{#_cv_rest}}" -eq 1 ]; then
                                _cv_expect_arg=1
                            fi
                            break
                            ;;
                        *)
                            _cv_new="${{_cv_new}}${{_cv_ch}}"
                            ;;
                    esac
                    _cv_i=$((_cv_i + 1))
                done
                if [ "$_cv_new" != "-" ]; then
                    _cv_args+=("$_cv_new")
                fi
                ;;
            *)
                _cv_args+=("$_cv_a")
                ;;
        esac
    done
    if [ "$_cv_quiet" -eq 1 ] && [ "$_cv_expect_arg" -eq 0 ] && [ "${{#_cv_args[@]}}" -gt 0 ]; then
        command grep "${{_cv_args[@]}}" >/dev/null || _cv_rc=$?
    else
        command grep "$@" || _cv_rc=$?
    fi
    return "$_cv_rc"
}}
trap '_cv_on_debug "$LINENO"' DEBUG
"""


# CP 8.21d: the fixed spine; CP 8.21j: fast by default, the CP 8.21d spine
# with --full. spine_commands are the card lines a spine replaces, each with
# the reason the timing table and the log show.
DONE_BY_SPINE = "done by the spine"
# --full (set once by main): the CP 8.21d spine instead of the fast one.
FULL_SPINE = False
DEFERRED = "deferred to the trailing run"


def spine_commands(cp: str, full: bool) -> dict[tuple[str, ...], str]:
    cmds = {
        ("scripts/card-preflight.sh", cp): DONE_BY_SPINE,
        ("make", "image"): DONE_BY_SPINE,
        ("make", "build"): DONE_BY_SPINE,
    }
    if full:
        cmds[("make", "verify-run")] = DONE_BY_SPINE
    else:
        cmds[("make", "test-e2e")] = DONE_BY_SPINE
        cmds[("make", "verify-run")] = DEFERRED
    return cmds


WAIT_IDLE = [
    "echo 'card-verify: the card lines run with no trailing verify-run beside them'",
    "scripts/trailing-verify.sh wait-idle",
]


def build_spine(cp: str, state_dir: str, full: bool, lib: str) -> list[str]:
    q_state = shlex.quote(state_dir)
    q_lib = shlex.quote(lib)
    q_cp = shlex.quote(cp)
    head = [
        f"_cv_state={q_state}",
        # A trailing verify-run's timing step must not share the host with the
        # spine (CP 8.21j: a busy host fails it as inconclusive, which reopens
        # its card), so the spine starts once no trailing run is going.
        "echo 'card-verify: spine 0/4: wait while a trailing verify-run is going'",
        "scripts/trailing-verify.sh wait-idle",
        f"python3 -I {q_lib} tree --root . >\"$_cv_state/tree\"",
        f"echo 'card-verify: spine 1/4: scripts/card-preflight.sh '{q_cp}",
        f"scripts/card-preflight.sh {q_cp}",
        "echo 'card-verify: spine 2/4: make image'",
        "make image",
        f"python3 -I {q_lib} image \"$TARTARUS_IMAGE\" >\"$_cv_state/image\"",
        "echo 'card-verify: spine 3/4: make build'",
        "make build",
    ]
    if not full:
        return head + [
            "_cv_base=$(scripts/trailing-verify.sh last-pass) || { echo 'card-verify: spine: scripts/trailing-verify.sh last-pass FAILED' >&2; false; }",
            "if [ -n \"$_cv_base\" ]; then echo \"card-verify: spine 4/4: make test-e2e-affected BASE=$_cv_base (the E2E tests the change since the newest commit with a trailing pass stamp reaches; warm gate cache)\"; make test-e2e-affected BASE=\"$_cv_base\"; else echo 'card-verify: spine 4/4: make test-e2e (no commit on this line has a trailing pass stamp; warm gate cache)'; make test-e2e; fi",
            "echo 'card-verify: spine done (fast close): the fresh-cache make verify-run trails on the commit that closes the card (scripts/trailing-verify.sh start <commit>)'",
        ] + WAIT_IDLE
    return head + [
        "echo 'card-verify: spine 4/4: VERIFY_RUN_KEEP=1 make verify-run'",
        "VERIFY_RUN_KEEP=1 make verify-run 2>&1 | awk -v f=\"$_cv_state/cache_dir\" '{ print; fflush() } /^verify-run: gate cache / { d = $0; sub(/^verify-run: gate cache /, \"\", d); print d > f; close(f) }'",
        "TARTARUS_CACHE_DIR=$(cat \"$_cv_state/cache_dir\" 2>/dev/null || true)",
        "[ -n \"$TARTARUS_CACHE_DIR\" ] && [ -d \"$TARTARUS_CACHE_DIR\" ] || { echo 'card-verify: spine: verify-run kept no gate cache FAILED' >&2; false; }",
        "export TARTARUS_CACHE_DIR",
        "echo \"card-verify: spine done; the card's lines reuse the fresh gate cache $TARTARUS_CACHE_DIR\"",
    ] + WAIT_IDLE


def spine_skip_command(line: str, cp: str, full: bool) -> str | None:
    """The skip reason when the whole line is one spine command, optionally behind timeout."""
    try:
        toks = shlex.split(line, comments=True)
    except ValueError:
        return None
    if toks and toks[0] == "timeout":
        toks = toks[1:]
        while toks and toks[0].startswith("-"):
            toks = toks[1:]
        if not toks:
            return None
        toks = toks[1:]  # the duration
    return spine_commands(cp, full).get(tuple(toks))


def rewrite_block(block_lines: list[str], cp: str, full: bool) -> tuple[list[str], dict[int, str]]:
    out: list[str] = []
    skipped: dict[int, str] = {}
    starts = whole_commands(block_lines)
    for i, ln in enumerate(block_lines, start=1):
        reason = spine_skip_command(ln, cp, full)
        if reason is not None:
            skipped[i] = reason
            msg = f"card-verify: {reason}: {ln.strip()}"
            ln = f"printf '%s\\n' {shlex.quote(msg)}"
        # On the same line, so that every line keeps its number.
        out.append(('_cv_was "$?"; ' if i - 1 in starts else "") + ln)
    return out, skipped


def island_cpus(default_root: str) -> tuple[str, list[int]]:
    spec = ""
    try:
        res = subprocess.run(
            ["bash", os.path.join(default_root, "scripts", "host-budget.sh"), "island"],
            capture_output=True, text=True, timeout=10, check=False,
        )
        if res.returncode == 0:
            spec = res.stdout.strip()
    except (OSError, subprocess.TimeoutExpired):
        spec = ""
    cpus: list[int] = []
    for part in spec.split(","):
        part = part.strip()
        if not part:
            continue
        try:
            if "-" in part:
                a, b = part.split("-", 1)
                cpus.extend(range(int(a), int(b) + 1))
            else:
                cpus.append(int(part))
        except ValueError:
            cpus = []
            break
    if not cpus:
        n = os.cpu_count() or 1
        cpus = list(range(n))
        spec = f"0-{n - 1}" if n > 1 else "0"
    return spec, cpus


def read_proc_stat() -> dict[int, int]:
    """CPU id -> user+nice+system jiffies."""
    out: dict[int, int] = {}
    try:
        with open("/proc/stat", "r", encoding="ascii", errors="replace") as fh:
            lines = fh.read().splitlines()
    except OSError:
        return out
    return parse_stat_lines(lines)


def parse_stat_lines(lines: list[str]) -> dict[int, int]:
    out: dict[int, int] = {}
    for ln in lines:
        parts = ln.split()
        if len(parts) < 4 or not parts[0].startswith("cpu") or parts[0] == "cpu":
            continue
        try:
            out[int(parts[0][3:])] = int(parts[1]) + int(parts[2]) + int(parts[3])
        except ValueError:
            continue
    return out


def summarize_timing(
    timing_path: str,
    end_t: float,
    end_stat: dict[int, int],
    island: list[int],
    prologue_n: int,
    spine_lines: list[str],
    block_lines: list[str],
    block_start_line: int,
    skipped: dict[int, str],
) -> list[dict]:
    events: list[tuple[int, float, dict[int, int]]] = []
    try:
        with open(timing_path, "r", encoding="utf-8", errors="replace") as fh:
            cur = None
            stat_lines: list[str] = []
            for raw in fh.read().splitlines():
                if raw.startswith("L\t"):
                    if cur is not None:
                        events.append((cur[0], cur[1], parse_stat_lines(stat_lines)))
                    parts = raw.split("\t")
                    try:
                        cur = (int(parts[1]), float(parts[2]))
                    except (IndexError, ValueError):
                        cur = None
                    stat_lines = []
                elif raw.startswith("S\t"):
                    stat_lines.append(raw[2:])
            if cur is not None:
                events.append((cur[0], cur[1], parse_stat_lines(stat_lines)))
    except OSError:
        return []
    try:
        hz = os.sysconf("SC_CLK_TCK")
    except (ValueError, OSError):
        hz = 100
    # CP 8.21d: gate cache use, one JSON line per check run (TARTARUS_CACHE_LOG),
    # attributed to the line whose time segment holds it.
    cache_recs: list[tuple[float, int, int]] = []
    try:
        with open(os.path.join(os.path.dirname(timing_path), "state", "cache.jsonl"), "r",
                  encoding="utf-8", errors="replace") as fh:
            for raw in fh:
                try:
                    rec = json.loads(raw)
                    cache_recs.append((float(rec["time"]), int(rec["cached"]), int(rec["gates"])))
                except (ValueError, KeyError, TypeError):
                    continue
    except OSError:
        pass
    rows: dict[int, dict] = {}
    order: list[int] = []
    spine_n = len(spine_lines)
    for idx, (ln, t0, st0) in enumerate(events):
        if idx + 1 < len(events):
            t1, st1 = events[idx + 1][1], events[idx + 1][2]
        else:
            t1, st1 = end_t, end_stat
        wall = max(0.0, t1 - t0)
        busy = 0
        for c in island:
            if c in st0 and c in st1:
                busy += max(0, st1[c] - st0[c])
        rel = ln - prologue_n
        if rel < 1:
            continue
        if ln not in rows:
            if rel <= spine_n:
                row = {"region": "spine", "line": rel, "card_line": None,
                       "command": spine_lines[rel - 1].strip(), "skipped": False}
            else:
                b = rel - spine_n
                if b > len(block_lines):
                    continue
                row = {"region": "card", "line": b, "card_line": block_start_line + b - 1,
                       "command": block_lines[b - 1].strip(), "skipped": b in skipped,
                       "skip_reason": skipped.get(b)}
            row.update({"wall_s": 0.0, "busy_jiffies": 0, "runs": 0,
                        "cache_checks": 0, "cache_hits": 0, "cache_gates": 0})
            rows[ln] = row
            order.append(ln)
        rows[ln]["wall_s"] += wall
        rows[ln]["busy_jiffies"] += busy
        rows[ln]["runs"] += 1
        for (ct, hit, total) in cache_recs:
            if t0 <= ct < t1 or (idx + 1 == len(events) and ct >= t0):
                rows[ln]["cache_checks"] += 1
                rows[ln]["cache_hits"] += hit
                rows[ln]["cache_gates"] += total
    out: list[dict] = []
    for ln in order:
        r = rows[ln]
        wall = r["wall_s"]
        r["wall_s"] = round(wall, 3)
        # Jiffies tick at 1/CLK_TCK s: under a second of wall the ratio is
        # noise, so it is not reported (null).
        if wall >= 1.0 and island:
            cores = r["busy_jiffies"] / hz / wall
            r["island_cpus_busy"] = round(cores, 2)
            r["island_cpu_pct"] = round(100.0 * cores / len(island), 1)
        else:
            r["island_cpus_busy"] = None
            r["island_cpu_pct"] = None
        del r["busy_jiffies"]
        out.append(r)
    return out


def write_timing(cp: str, status: str, started: float, finished: float,
                 island_spec: str, island: list[int], rows: list[dict]) -> str | None:
    base = os.environ.get("TARTARUS_CARD_TIMING_DIR") or os.path.join(
        os.path.expanduser("~"), ".cache", "tartarus", "card-timing")
    stamp = time.strftime("%Y-%m-%dT%H%M%S", time.localtime(started))
    doc = {
        "schema": 1,
        "cp": cp,
        "spine": "full" if FULL_SPINE else "fast",
        "status": status,
        "started": time.strftime("%Y-%m-%dT%H:%M:%S%z", time.localtime(started)),
        "total_wall_s": round(finished - started, 3),
        "island": island_spec,
        "island_cpus": len(island),
        "cpu_measure": "(user+nice+system) jiffies over wall, island CPUs, /proc/stat",
        "lines": rows,
    }
    try:
        os.makedirs(base, exist_ok=True)
        path = os.path.join(base, f"{cp}-{stamp}.json")
        tmp = path + ".tmp"
        with open(tmp, "w", encoding="utf-8") as fh:
            json.dump(doc, fh, indent=2)
            fh.write("\n")
        os.replace(tmp, path)
        return path
    except OSError as exc:
        sys.stderr.write(f"card-verify {cp}: warning: timing not written ({exc})\n")
        return None


def print_timing_table(cp: str, island_spec: str, island: list[int], rows: list[dict],
                       total: float, path: str | None) -> None:
    lines = [f"card-verify {cp}: timing (island {island_spec}, {len(island)} CPUs)"]
    lines.append(f"  {'line':<7} {'wall s':>9} {'island CPUs':>12} {'gate cache':>12}  command")
    for r in rows:
        tag = ("S" if r["region"] == "spine" else "") + str(r["line"])
        cmd = r["command"]
        if len(cmd) > 90:
            cmd = cmd[:87] + "..."
        if r["skipped"]:
            cmd = f"({r.get('skip_reason') or DONE_BY_SPINE}) " + cmd
        busy = "-" if r["island_cpus_busy"] is None else f"{r['island_cpus_busy']:.1f} ({r['island_cpu_pct']:.0f}%)"
        cache = f"{r['cache_hits']}/{r['cache_gates']}" if r["cache_checks"] else "-"
        lines.append(f"  {tag:<7} {r['wall_s']:>9.1f} {busy:>12} {cache:>12}  {cmd}")
    lines.append(f"  {'total':<7} {total:>9.1f}")
    lines.append("  gate cache: gates reused / gates reported, summed over the line's check runs")
    if path:
        lines.append(f"  timing json: {path}")
    try:
        sys.stdout.write("\n".join(lines) + "\n")
        sys.stdout.flush()
    except BrokenPipeError:
        pass


def remove_kept_cache(state_dir: str) -> None:
    marker = os.path.join(state_dir, "cache_dir")
    try:
        with open(marker, "r", encoding="utf-8") as fh:
            cand = fh.read().strip()
    except OSError:
        return
    if not cand:
        return
    runs = os.path.realpath(os.path.join(os.path.expanduser("~"), ".cache", "tartarus", "runs"))
    real = os.path.realpath(cand)
    if os.path.dirname(real) != runs or not os.path.basename(real).startswith("run-"):
        sys.stderr.write(f"card-verify: not removing unexpected cache path {cand}\n")
        return
    shutil.rmtree(real, ignore_errors=True)


def finish_timing(cp: str, status: str, started: float, island_spec: str,
                  island: list[int], timing_path: str, prologue_n: int,
                  spine_lines: list[str], block_lines: list[str],
                  block_start_line: int, skipped: dict[int, str]) -> None:
    end_t = time.time()
    rows = summarize_timing(timing_path, end_t, read_proc_stat(), island, prologue_n,
                            spine_lines, block_lines, block_start_line, skipped)
    path = write_timing(cp, status, started, end_t, island_spec, island, rows)
    print_timing_table(cp, island_spec, island, rows, end_t - started, path)


def pump_stream(src, dst) -> None:
    try:
        while True:
            chunk = src.read(8192)
            if not chunk:
                break
            try:
                dst.write(chunk)
                dst.flush()
            except (BrokenPipeError, OSError):
                break
    except OSError:
        pass
    finally:
        try:
            src.close()
        except OSError:
            pass


def terminate_process_group(proc: subprocess.Popen) -> None:
    if proc.poll() is not None:
        return
    try:
        os.killpg(proc.pid, signal.SIGTERM)
    except ProcessLookupError:
        return
    except OSError:
        proc.terminate()
    try:
        proc.wait(timeout=5)
    except subprocess.TimeoutExpired:
        try:
            os.killpg(proc.pid, signal.SIGKILL)
        except OSError:
            proc.kill()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            pass


def end_line(state_dir: str, token: str) -> str:
    """The runner's last line, behind the block's: only a block that ran to its
    end, with its failures still fatal, leaves the token of this run."""
    end = shlex.quote(os.path.join(state_dir, "end"))
    return (f"_cv_was \"$?\"; trap - DEBUG; if [ -o errexit ] && [ -o pipefail ]; then builtin printf '%s' {token} >{end}; "
            f"else builtin printf off >{end}; fi")


def read_state(state_dir: str, name: str) -> str:
    try:
        with open(os.path.join(state_dir, name), encoding="utf-8", errors="replace") as fh:
            return fh.read().strip()
    except OSError:
        return ""


def judge_pass(root: Path, plan: str, cp: str, block_lines: list[str], state_dir: str, token: str) -> str | None:
    """Exit code 0 is not yet a pass: why it is none, or None after the stamp is written."""
    end = read_state(state_dir, "end")
    if end == "off":
        return "the block ended with errexit or pipefail off, so a failure in it went unseen"
    if end != token:
        return "the block did not run to its end: something in it ended the shell first with exit code 0"
    image = os.environ["TARTARUS_IMAGE"]
    try:
        tree = closelib.tree_id(str(root))
        changed = closelib.changed_files(closelib.Git(str(root)), read_state(state_dir, "tree"), tree, plan, cp)
        if changed:
            return "changed while the checks ran: " + closelib.some(changed)
        digest = closelib.image_id(image)
        if digest != read_state(state_dir, "image"):
            return f"the image {image} changed while the checks ran"
        closelib.write_stamp(plan, cp, block_lines, tree, image, digest, "full" if FULL_SPINE else "fast")
    except (closelib.PlanError, OSError) as exc:
        return f"no stamp: {exc}"
    return None


def run_verify_block(
    root: Path,
    plan: str,
    cp: str,
    rel_path: str,
    start_line: int,
    block_lines: list[str],
    default_root: str,
) -> int:
    tmp_dir = tempfile.mkdtemp(prefix="card-verify.")
    island_spec, island = island_cpus(default_root)
    started = time.time()
    timing_path = os.path.join(tmp_dir, "timing.tsv")
    state_dir = os.path.join(tmp_dir, "state")
    os.mkdir(state_dir, 0o700)
    token = secrets.token_hex(16)
    spine_lines = build_spine(cp, state_dir, FULL_SPINE, closelib.__file__)
    run_lines, skipped = rewrite_block(block_lines, cp, FULL_SPINE)
    prologue_line_count = 0
    proc = None
    t_out = None
    t_err = None
    prev_term = signal.getsignal(signal.SIGTERM)
    prev_hup = signal.getsignal(signal.SIGHUP)

    def _on_signal(signum, _frame):
        raise KeyboardInterrupt(f"signal {signum}")

    signal.signal(signal.SIGTERM, _on_signal)
    signal.signal(signal.SIGHUP, _on_signal)

    try:
        diag_path = os.path.join(tmp_dir, "diag.tsv")
        script_path = os.path.join(tmp_dir, "verify.sh")
        prologue = build_prologue(diag_path, timing_path)
        prologue_line_count = len(split_lf_lines(prologue))
        if not prologue.endswith("\n"):
            prologue += "\n"
        payload = prologue + "".join(line + "\n" for line in spine_lines + run_lines + [end_line(state_dir, token)])

        fd = os.open(script_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        try:
            with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as fh:
                fh.write(payload)
        except Exception:
            try:
                os.close(fd)
            except OSError:
                pass
            raise

        # Child runs in its own session so SIGTERM/SIGINT terminates the entire
        # process group cleanly, and stdout/stderr use pipes drained by threads
        # so `tee /dev/stderr` opens a FIFO (POSIX ignores O_TRUNC) and never
        # truncates a caller's redirected log file.
        # What the caller's shell says about bash and make is not part of the card.
        child_env = {k: v for k, v in os.environ.items() if not k.startswith("BASH_FUNC_") and k not in (
            "BASH_ENV", "ENV", "SHELLOPTS", "BASHOPTS", "CDPATH", "GLOBIGNORE", "MAKEFLAGS", "MFLAGS", "GNUMAKEFLAGS", "MAKEFILES")}
        child_env["TARTARUS_CACHE_LOG"] = os.path.join(state_dir, "cache.jsonl")
        proc = subprocess.Popen(
            ["bash", "-euo", "pipefail", script_path],
            cwd=str(root),
            env=child_env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            start_new_session=True,
        )
        t_out = threading.Thread(
            target=pump_stream, args=(proc.stdout, sys.stdout.buffer)
        )
        t_err = threading.Thread(
            target=pump_stream, args=(proc.stderr, sys.stderr.buffer)
        )
        t_out.start()
        t_err.start()
        rc = proc.wait()
        t_out.join()
        t_err.join()
        no_pass = judge_pass(root, plan, cp, block_lines, state_dir, token) if rc == 0 else None
        finish_timing(cp, "pass" if rc == 0 and no_pass is None else "fail", started, island_spec, island,
                      timing_path, prologue_line_count, spine_lines, block_lines,
                      start_line, skipped)

        if no_pass is not None:
            sys.stderr.write(f"card-verify {cp}: fail ({no_pass})\n")
            sys.stderr.flush()
            return 1
        if rc == 0:
            try:
                sys.stdout.write(f"card-verify {cp}: pass\n")
                sys.stdout.flush()
            except BrokenPipeError:
                pass
            return 0

        diag_line = None
        spine_fail = None
        if os.path.isfile(diag_path):
            try:
                with open(diag_path, "r", encoding="utf-8", errors="replace") as dfh:
                    raw = split_lf_lines(dfh.read())
                if raw:
                    parts = raw[-1].split("\t", 3)
                    if len(parts) == 4 and parts[0] == "ERR":
                        raw_ln = int(parts[1])
                        rel_ln = raw_ln - prologue_line_count
                        if 1 <= rel_ln <= len(spine_lines):
                            spine_fail = spine_lines[rel_ln - 1].strip()
                        block_ln = rel_ln - len(spine_lines)
                        if 1 <= block_ln <= len(block_lines):
                            diag_line = block_ln
            except (OSError, ValueError):
                diag_line = None

        try:
            if spine_fail is not None:
                sys.stderr.write(
                    f"card-verify {cp}: fail spine step: {spine_fail} [exit {rc}]\n"
                )
            elif diag_line is not None:
                card_ln = start_line + diag_line - 1
                src_line = block_lines[diag_line - 1].strip()
                sys.stderr.write(
                    f"card-verify {cp}: fail line {diag_line} ({rel_path}:{card_ln}): {src_line} [exit {rc}]\n"
                )
            else:
                sys.stderr.write(
                    f"card-verify {cp}: fail ({rel_path}:{start_line}, exit {rc})\n"
                )
            sys.stderr.flush()
        except BrokenPipeError:
            pass
        return 1
    except KeyboardInterrupt:
        if proc is not None:
            terminate_process_group(proc)
        if t_out is not None:
            t_out.join(timeout=2)
        if t_err is not None:
            t_err.join(timeout=2)
        finish_timing(cp, "interrupted", started, island_spec, island,
                      timing_path, prologue_line_count, spine_lines, block_lines,
                      start_line, skipped)
        try:
            sys.stderr.write(f"card-verify {cp}: fail (interrupted)\n")
            sys.stderr.flush()
        except BrokenPipeError:
            pass
        return 1
    finally:
        signal.signal(signal.SIGTERM, prev_term)
        signal.signal(signal.SIGHUP, prev_hup)
        remove_kept_cache(state_dir)
        shutil.rmtree(tmp_dir, ignore_errors=True)


def main(argv: list[str]) -> int:
    if len(argv) < 2:
        sys.stderr.write("card-verify: internal error (missing default root)\n")
        return 2
    default_root = argv[1]
    parser = UsageParser(
        prog="scripts/card-verify.sh",
        allow_abbrev=False,
        description="Extract and run a checkpoint card's Verify block.",
    )
    parser.add_argument("cp", help="Checkpoint id (e.g. 7.19k)")
    parser.add_argument(
        "--root",
        default=default_root,
        help="Repository root containing docs/<plan>/checkpoints/M<n>.md",
    )
    parser.add_argument(
        "--full",
        action="store_true",
        help="Run the CP 8.21d spine (a fresh-cache make verify-run inside the close) instead of the fast one",
    )
    args = parser.parse_args(argv[2:])
    global FULL_SPINE
    FULL_SPINE = args.full

    cp = args.cp
    if not CP_ID_RE.fullmatch(cp):
        sys.stderr.write(
            f"card-verify: invalid checkpoint id '{cp}' (expected <milestone>.<num>[a-z])\n"
        )
        return 2

    root_arg = Path(args.root)
    if not root_arg.is_dir():
        sys.stderr.write(f"card-verify: --root is not a directory: {args.root}\n")
        return 2
    root = root_arg.resolve()

    try:
        milestone = int(cp.split(".", 1)[0])
    except ValueError:
        sys.stderr.write(f"card-verify: invalid checkpoint id '{cp}'\n")
        return 2
    card_name = f"M{milestone}.md"
    if not MILESTONE_FILE_RE.fullmatch(card_name):
        sys.stderr.write(f"card-verify: invalid milestone file name '{card_name}'\n")
        return 2

    try:
        plan = closelib.card_plan(str(root), cp)
        closelib.drop_stamp(plan, cp)
        rel_path = closelib.cards_rel(plan, cp)
        text = read_card_exact(root, plan, card_name)
        start_line, block_lines = extract_verify_block(text, cp, rel_path)
        refuse_blind_spots(root, rel_path, start_line, block_lines)
    except (CardVerifyError, closelib.PlanError, OSError, ValueError, subprocess.SubprocessError) as exc:
        sys.stderr.write(f"card-verify {cp}: fail ({exc})\n")
        sys.stderr.flush()
        return getattr(exc, "code", 1)

    return run_verify_block(root, plan, cp, rel_path, start_line, block_lines, default_root)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
PY
