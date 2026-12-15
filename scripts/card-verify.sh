#!/bin/sh
# scripts/card-verify.sh (CP 7.19k, Rev 8.3 Q16): extract a checkpoint card's
# single fenced bash Verify block from docs/v0.4.0/checkpoints/M<n>.md, run it
# under `bash -euo pipefail` from the repo root, and print one result line.
#
# Usage:
#   scripts/card-verify.sh <cp> [--root <dir>]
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
# The Verify block runs with TARTARUS_FORMAL_TIMEOUT=120 (nightly's value)
# unless the caller sets one (Andrew 2026-12-16, ledger L-032), as the
# Makefile's verification targets do.
: "${TARTARUS_FORMAL_TIMEOUT:=120}"
export TARTARUS_FORMAL_TIMEOUT
# A Verify block runs `make image`, then commands that may omit --image: they
# must test that image (the Makefile's IMAGE, tartarus:dev), not the pinned
# published release the binary falls back to (CP 8.19). A caller's
# TARTARUS_IMAGE wins.
: "${TARTARUS_IMAGE:=tartarus:dev}"
export TARTARUS_IMAGE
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


def build_prologue(diag_path: str) -> str:
    quoted_diag = shlex.quote(diag_path)
    return f"""\
set -E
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
"""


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
) -> int:
    tmp_dir = tempfile.mkdtemp(prefix="card-verify.")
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
        prologue = build_prologue(diag_path)
        prologue_line_count = len(split_lf_lines(prologue))
        payload = prologue + "\n".join(block_lines) + "\n"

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
        proc = subprocess.Popen(
            ["bash", "-euo", "pipefail", script_path],
            cwd=str(root),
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

        if rc == 0:
            try:
                sys.stdout.write(f"card-verify {cp}: pass\n")
                sys.stdout.flush()
            except BrokenPipeError:
                pass
            return 0

        diag_line = None
        if os.path.isfile(diag_path):
            try:
                with open(diag_path, "r", encoding="utf-8", errors="replace") as dfh:
                    raw = split_lf_lines(dfh.read())
                if raw:
                    parts = raw[-1].split("\t", 3)
                    if len(parts) == 4 and parts[0] == "ERR":
                        raw_ln = int(parts[1])
                        block_ln = raw_ln - prologue_line_count
                        if 1 <= block_ln <= len(block_lines):
                            diag_line = block_ln
            except (OSError, ValueError):
                diag_line = None

        try:
            if diag_line is not None:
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
        try:
            sys.stderr.write(f"card-verify {cp}: fail (interrupted)\n")
            sys.stderr.flush()
        except BrokenPipeError:
            pass
        return 1
    finally:
        signal.signal(signal.SIGTERM, prev_term)
        signal.signal(signal.SIGHUP, prev_hup)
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
    args = parser.parse_args(argv[2:])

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

    return run_verify_block(root, cp, rel_path, start_line, block_lines)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
PY
