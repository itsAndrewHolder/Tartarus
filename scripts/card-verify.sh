#!/bin/sh
# scripts/card-verify.sh (CP 7.19k, Rev 8.3 Q16): extract a checkpoint card's
# single fenced bash Verify block from docs/v0.4.0/checkpoints/M<n>.md, run it
# under `bash -euo pipefail` from the repo root, and print one result line.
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
#   - Never runs a block from anything other than docs/v0.4.0/checkpoints/M<n>.md
#     (verified with O_NOFOLLOW at every path component under --root).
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
*" -timeout="* | *" --timeout="*) ;;
*) export GOFLAGS="${GOFLAGS:+$GOFLAGS }-timeout=20m" ;;
esac
# A Verify block runs `make image`, then commands that may omit --image: they
# must test that image (the Makefile's IMAGE, tartarus:dev), not the pinned
# published release the binary falls back to (CP 8.19). A caller's
# TARTARUS_IMAGE wins.
: "${TARTARUS_IMAGE:=tartarus:dev}"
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

exec python3 - "$DEFAULT_ROOT" "$@" <<'PY'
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
import time
from pathlib import Path

CP_ID_RE = re.compile(r"^[0-9]{1,6}\.[0-9]{1,4}[a-z]?$")
MILESTONE_FILE_RE = re.compile(r"^M(?:0|[1-9][0-9]*)\.md$")
CARD_HEADING_RE = re.compile(r"^### CP ([0-9]{1,6}\.[0-9]{1,4}[a-z]?):(?:\s|$)")
FENCE_OPEN_RE = re.compile(r"^(`{3,}|~{3,})(.*)$")
BOLD_SECTION_RE = re.compile(r"^\*\*[A-Z]")


class CardVerifyError(Exception):
    def __init__(self, msg: str, code: int = 1) -> None:
        super().__init__(msg)
        self.code = code


class UsageParser(argparse.ArgumentParser):
    def error(self, message: str) -> None:
        sys.stderr.write(f"card-verify: {message}\n")
        self.print_usage(sys.stderr)
        sys.exit(2)


def read_card_exact(root: Path, card_name: str) -> str:
    """Open <root>/docs/v0.4.0/checkpoints/<card_name> with O_NOFOLLOW at every step."""
    rel_parts = ("docs", "v0.4.0", "checkpoints")
    dir_flags = os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0)
    file_flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    rel_path = f"docs/v0.4.0/checkpoints/{card_name}"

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


def is_closing_fence(line: str, fence_char: str, fence_len: int) -> bool:
    stripped = line.rstrip(" \t")
    return len(stripped) >= fence_len and set(stripped) == {fence_char}


def extract_verify_block(
    text: str, cp: str, rel_path: str
) -> tuple[int, list[str]]:
    lines = split_lf_lines(text)
    n = len(lines)

    # First pass: locate all card headings and section boundaries outside fences.
    card_matches: list[int] = []
    boundary_indices: list[int] = []
    in_fence = False
    fence_char = ""
    fence_len = 0

    for idx, line in enumerate(lines):
        if not in_fence:
            fm = FENCE_OPEN_RE.match(line)
            if fm:
                in_fence = True
                fence_char = fm.group(1)[0]
                fence_len = len(fm.group(1))
                continue
            hm = CARD_HEADING_RE.match(line)
            if hm:
                boundary_indices.append(idx)
                if hm.group(1) == cp:
                    card_matches.append(idx)
            elif line.startswith("## ") or line.startswith("# "):
                boundary_indices.append(idx)
        else:
            if is_closing_fence(line, fence_char, fence_len):
                in_fence = False
                fence_char = ""
                fence_len = 0

    if len(card_matches) == 0:
        raise CardVerifyError(f"no card '### CP {cp}:' in {rel_path}")
    if len(card_matches) > 1:
        raise CardVerifyError(
            f"duplicate card heading '### CP {cp}:' ({len(card_matches)} matches) in {rel_path}"
        )

    card_start = card_matches[0]
    card_end = n
    for b_idx in boundary_indices:
        if b_idx > card_start:
            card_end = b_idx
            break

    # Second pass: locate **Verify.** inside the card body (outside fences).
    verify_headers: list[int] = []
    in_fence = False
    fence_char = ""
    fence_len = 0
    for idx in range(card_start + 1, card_end):
        line = lines[idx]
        if not in_fence:
            fm = FENCE_OPEN_RE.match(line)
            if fm:
                in_fence = True
                fence_char = fm.group(1)[0]
                fence_len = len(fm.group(1))
                continue
            if line.rstrip(" \t") == "**Verify.**":
                verify_headers.append(idx)
        else:
            if is_closing_fence(line, fence_char, fence_len):
                in_fence = False
                fence_char = ""
                fence_len = 0

    if len(verify_headers) == 0:
        raise CardVerifyError(
            f"missing **Verify.** section (expected a line that is exactly '**Verify.**') in {rel_path}"
        )
    if len(verify_headers) > 1:
        raise CardVerifyError(
            f"duplicate **Verify.** sections ({len(verify_headers)}) in {rel_path}"
        )

    # Third pass: extract every fenced block between **Verify.** and the next section.
    blocks: list[tuple[str, int, list[str]]] = []
    in_fence = False
    fence_char = ""
    fence_len = 0
    cur_lang = ""
    cur_start_line = 0
    cur_lines: list[str] = []

    for idx in range(verify_headers[0] + 1, card_end):
        line = lines[idx]
        if not in_fence:
            if BOLD_SECTION_RE.match(line) or line.rstrip(" \t") == "---":
                break
            fm = FENCE_OPEN_RE.match(line)
            if fm:
                in_fence = True
                fence_char = fm.group(1)[0]
                fence_len = len(fm.group(1))
                cur_lang = fm.group(2).strip()
                cur_start_line = idx + 2  # 1-based line number of first block line
                cur_lines = []
        else:
            if is_closing_fence(line, fence_char, fence_len):
                in_fence = False
                fence_char = ""
                fence_len = 0
                blocks.append((cur_lang, cur_start_line, cur_lines))
            else:
                cur_lines.append(line)

    if in_fence:
        raise CardVerifyError(f"unterminated fenced block in **Verify.** in {rel_path}")
    if len(blocks) != 1:
        raise CardVerifyError(
            f"expected 1 fenced bash block after **Verify.**, found {len(blocks)} in {rel_path}"
        )

    lang, start_line, block_lines = blocks[0]
    if lang != "bash":
        raise CardVerifyError(
            f"expected fenced bash block after **Verify.**, found '{lang}' in {rel_path}"
        )
    if not any(ln.strip() for ln in block_lines):
        raise CardVerifyError(f"empty Verify block in {rel_path}")

    return start_line, block_lines


def build_prologue(diag_path: str, timing_path: str) -> str:
    quoted_diag = shlex.quote(diag_path)
    quoted_timing = shlex.quote(timing_path)
    return f"""\
set -E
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


def build_spine(cp: str, state_dir: str, full: bool) -> list[str]:
    q_state = shlex.quote(state_dir)
    q_cp = shlex.quote(cp)
    head = [
        f"_cv_state={q_state}",
        # A trailing verify-run's timing step must not share the host with the
        # spine (CP 8.21j: a busy host fails it as inconclusive, which reopens
        # its card), so the spine starts once no trailing run is going.
        "echo 'card-verify: spine 0/4: wait while a trailing verify-run is going'",
        "scripts/trailing-verify.sh wait-idle",
        f"echo 'card-verify: spine 1/4: scripts/card-preflight.sh '{q_cp}",
        f"scripts/card-preflight.sh {q_cp}",
        "echo 'card-verify: spine 2/4: make image'",
        "make image",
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
    for i, ln in enumerate(block_lines, start=1):
        reason = spine_skip_command(ln, cp, full)
        if reason is not None:
            skipped[i] = reason
            msg = f"card-verify: {reason}: {ln.strip()}"
            out.append(f"printf '%s\\n' {shlex.quote(msg)}")
        else:
            out.append(ln)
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


def run_verify_block(
    root: Path,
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
    spine_lines = build_spine(cp, state_dir, FULL_SPINE)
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
        payload = prologue + "".join(line + "\n" for line in spine_lines + run_lines)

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
        child_env = dict(os.environ)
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
        finish_timing(cp, "pass" if rc == 0 else "fail", started, island_spec, island,
                      timing_path, prologue_line_count, spine_lines, block_lines,
                      start_line, skipped)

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
        help="Repository root containing docs/v0.4.0/checkpoints/M<n>.md",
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

    rel_path = f"docs/v0.4.0/checkpoints/{card_name}"

    try:
        text = read_card_exact(root, card_name)
        start_line, block_lines = extract_verify_block(text, cp, rel_path)
    except CardVerifyError as exc:
        sys.stderr.write(f"card-verify {cp}: fail ({exc})\n")
        sys.stderr.flush()
        return exc.code

    return run_verify_block(root, cp, rel_path, start_line, block_lines, default_root)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
PY
