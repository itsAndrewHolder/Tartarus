#!/bin/sh
# scripts/report-figures.sh (CP 7.19l, Rev 8.3 Q15): print the fixed six-line
# report-figures block (counts, verify time, image delta, orphans, top L5,
# loosening from scripts/strictness-check.sh).
#
# Usage:
#   scripts/report-figures.sh [--root <dir>] [--verify-log <path>]
#                             [--image-report <path>] [--cleanup-json <path>]
#                             [--l5-timing <path>] [--top <N>] [--run-live]
#                             [--image <name>] [--budget-file <path>] [--strict]
#
# Output (always these six lines, in this order):
#   Counts:      ...
#   Verify time: ...
#   Image delta: ...
#   Orphans:     ...
#   Top L5:      ...
#   Loosening:   ...
#
# Exit codes:
#   0  figures printed
#   1  unreadable file, malformed input, or (with --strict) a failing figure
#   2  bad CLI usage or missing python3
#
# Invariants:
#   - Side-effect free by default: ./bin/tartarus runs only with --run-live, as
#     an argv list with no shell and a 120 s timeout.
#   - Every supplied file is opened with O_NOFOLLOW, must be S_ISREG and UTF-8,
#     and CRLF is refused.
#   - Untrusted strings are sanitised (control characters and whitespace runs
#     collapse to single spaces) so one figure always stays on one line.
#   - The Loosening figure cannot be bypassed (no flag, no environment
#     variable): scripts/strictness-check.sh --root <root> --json always runs,
#     as an argv list with no shell, stdin /dev/null and a 120 s timeout. If it
#     cannot yield JSON the figure reads "unknown"; --strict counts that, and a
#     strictness-check FAIL, as a failing figure like any other.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
DEFAULT_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)

command -v python3 >/dev/null 2>&1 || {
    printf 'report-figures: python3 is required\n' >&2
    exit 2
}

exec python3 - "$DEFAULT_ROOT" "$@" <<'PY'
import argparse
import errno
import json
import os
import re
import stat
import subprocess
import sys
from pathlib import Path

VALID_STATUSES = ("done", "todo", "superseded", "moved")
CP_ID_RE = re.compile(r"^[0-9]+\.[0-9]+[a-z]?$")
MILESTONE_HEADING_RE = re.compile(r"^## M(?:0|[1-9][0-9]*):")
# CP 8.21e: make dogfood's side-by-side check prints "=== Checking <dir> ===".
DOGFOOD_RE = re.compile(r"^=== (?:Dogfood verifying (\S+) \(([0-9]+) gates\)|Checking (\S+)) ===\s*$")
VERIFY_STATUS_RE = re.compile(r"^Tartarus \[verify\] status=(PASS|FAIL)\b")
GATE_LINE_RE = re.compile(
    r"^\s*-\s+([A-Za-z0-9_.-]+)\s+(PASS|FAIL|SKIP|SKIPPED|WARN|pass|fail|skip|skipped|warn)\s+\(([0-9]+)ms\)"
)
GO_TEST_RE = re.compile(
    r"^(ok|FAIL)\s+(\S+)\s+(?:([0-9.]+)s|\(cached\)|\[[^\]]+failed\])"
)
TEST_LINE_RE = re.compile(r"^\s*---\s+(PASS|FAIL|SKIP):\s+(\S+)\s+\(([0-9.]+)s\)")
TEXT_IMAGE_RE = re.compile(
    r"^\s*(total_bytes|release_bytes|allowed_bytes|cap_bytes)\s+([0-9]+)\b"
)
IMAGE_STATUS_RE = re.compile(r"Tartarus \[doctor\] status=(PASS|FAIL)\b")
CLEANUP_SUMMARY_RE = re.compile(
    r"removed ([0-9]+) orphaned ephemeral container\(s\)(?:; kept ([0-9]+) of live runs)?"
)
CONTROL_RE = re.compile(r"[\x00-\x1f\x7f]+")
WS_RE = re.compile(r"\s+")
LIVE_TIMEOUT = 120


class ReportError(Exception):
    def __init__(self, msg: str, code: int = 1) -> None:
        super().__init__(msg)
        self.code = code


class UsageParser(argparse.ArgumentParser):
    def error(self, message: str) -> None:
        sys.stderr.write(f"report-figures: {message}\n")
        self.print_usage(sys.stderr)
        sys.exit(2)


def sanitize(value: object) -> str:
    cleaned = CONTROL_RE.sub(" ", str(value))
    return WS_RE.sub(" ", cleaned).strip()


def format_signed(value: int) -> str:
    return f"+{value}" if value > 0 else str(value)


def format_mib(value: int) -> str:
    if value == 0:
        return "0.0 MiB"
    mib = value / (1024.0 * 1024.0)
    if round(abs(mib), 1) == 0.0:
        return "+<0.1 MiB" if value > 0 else "-<0.1 MiB"
    sign = "+" if value > 0 else ""
    return f"{sign}{mib:.1f} MiB"


def read_text(path: Path, label: str) -> str:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    try:
        fd = os.open(path, flags)
    except FileNotFoundError:
        raise ReportError(f"missing {label}: {path}")
    except OSError as exc:
        if exc.errno == errno.ELOOP or path.is_symlink():
            raise ReportError(f"refusing symlink {label}: {path}")
        raise ReportError(f"cannot open {label} ({path}): {exc}")

    fh = None
    fd_owned = True
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode):
            raise ReportError(f"refusing non-regular file {label}: {path}")
        fh = os.fdopen(fd, "r", encoding="utf-8", newline="")
        fd_owned = False
        try:
            raw = fh.read()
        except (OSError, UnicodeDecodeError) as exc:
            raise ReportError(f"cannot read UTF-8 text from {path}: {exc}")
    finally:
        if fh is not None:
            fh.close()
        elif fd_owned:
            os.close(fd)

    if "\r" in raw:
        raise ReportError(f"refusing CRLF line endings in {label}: {path}")
    return raw


def read_index_optional(root: Path):
    """Read <root>/docs/v0.4.0/checkpoints/index.md with O_NOFOLLOW at every step; None if absent."""
    parts = ("docs", "v0.4.0", "checkpoints", "index.md")
    dir_flags = os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0)
    file_flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    cur_fd = -1
    file_fd = -1
    fh = None
    try:
        try:
            cur_fd = os.open(root, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
        except OSError as exc:
            raise ReportError(f"cannot open root directory {root}: {exc}", code=2)

        walked = root
        for comp in parts[:-1]:
            walked = walked / comp
            try:
                next_fd = os.open(comp, dir_flags, dir_fd=cur_fd)
            except FileNotFoundError:
                return None
            except OSError as exc:
                if exc.errno in (errno.ELOOP, errno.ENOTDIR) or walked.is_symlink():
                    raise ReportError(f"refusing symlink or non-directory in index path: {walked}")
                raise ReportError(f"cannot open directory {walked}: {exc}")
            os.close(cur_fd)
            cur_fd = next_fd

        full_path = root / "docs/v0.4.0/checkpoints/index.md"
        try:
            file_fd = os.open(parts[-1], file_flags, dir_fd=cur_fd)
        except FileNotFoundError:
            return None
        except OSError as exc:
            if exc.errno == errno.ELOOP or full_path.is_symlink():
                raise ReportError(f"refusing symlink index.md: {full_path}")
            raise ReportError(f"cannot open index.md ({full_path}): {exc}")

        st = os.fstat(file_fd)
        if not stat.S_ISREG(st.st_mode):
            raise ReportError(f"refusing non-regular file index.md: {full_path}")
        fh = os.fdopen(file_fd, "r", encoding="utf-8", newline="")
        file_fd = -1
        try:
            raw = fh.read()
        except (OSError, UnicodeDecodeError) as exc:
            raise ReportError(f"cannot read UTF-8 text from {full_path}: {exc}")
        if "\r" in raw:
            raise ReportError(f"refusing CRLF line endings in index.md: {full_path}")
        return raw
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


def parse_index_counts(raw: str) -> dict:
    counts = {status: 0 for status in VALID_STATUSES}
    in_milestone = False
    for line in raw.split("\n"):
        if line.startswith("## "):
            in_milestone = bool(MILESTONE_HEADING_RE.match(line))
            continue
        if not in_milestone or not line.lstrip().startswith("|"):
            continue
        cells = split_md_row(line)
        if len(cells) < 4 or not CP_ID_RE.match(cells[0]):
            continue
        status = last_nonempty_cell(cells)
        if status in counts:
            counts[status] += 1
    counts["total"] = sum(counts[s] for s in VALID_STATUSES)
    counts["active"] = counts["done"] + counts["todo"]
    return counts


def parse_verify(raw: str, path: Path):
    """Return (counts_summary, time_summary, fail_count)."""
    stripped = raw.strip()
    if stripped.startswith("{"):
        try:
            data = json.loads(raw)
        except json.JSONDecodeError as exc:
            raise ReportError(f"malformed JSON in verify log {path}: {exc}")
        if not isinstance(data, dict) or not isinstance(data.get("gates"), list):
            raise ReportError(f"verify log {path} is not a diag.Report with gates[]")
        counts = {"pass": 0, "fail": 0, "skip": 0, "warn": 0}
        duration_ms = 0
        slowest_gate = None
        top_diags = data.get("diagnostics")
        diag_count = len(top_diags) if isinstance(top_diags, list) else 0
        for gate in data["gates"]:
            if not isinstance(gate, dict):
                raise ReportError(f"verify log {path}: gate entry is not an object")
            status = str(gate.get("status", "")).lower()
            if status == "skipped":
                status = "skip"
            if status in ("pass", "fail", "skip", "warn"):
                counts[status] += 1
            raw_ms = gate.get("duration_ms", 0)
            if isinstance(raw_ms, bool) or not isinstance(raw_ms, (int, float)):
                raise ReportError(f"verify log {path}: bad duration_ms for gate")
            ms = int(raw_ms)
            if ms < 0:
                raise ReportError(f"verify log {path}: negative duration_ms for gate")
            duration_ms += ms
            name = sanitize(gate.get("name", "?"))
            if slowest_gate is None or ms > slowest_gate[1]:
                slowest_gate = (name, ms)
            gate_diags = gate.get("diagnostics")
            if isinstance(gate_diags, list):
                diag_count += len(gate_diags)
        report_status = sanitize(data.get("status", "")).lower()
        status_fail = 1 if report_status == "fail" else 0
        slow_text = "n/a" if slowest_gate is None else f"{slowest_gate[0]}@{slowest_gate[1]}ms"
        counts_part = (
            f"slices=1 gates={counts['pass']} pass/{counts['fail']} fail"
            f"/{counts['skip']} skip/{counts['warn']} warn diag={diag_count}"
        )
        time_part = f"gates={duration_ms}ms slowest_gate={slow_text}"
        return counts_part, time_part, counts["fail"] + status_fail

    slices = 0
    verify_status_fail = 0
    gate_counts = {"pass": 0, "fail": 0, "skip": 0, "warn": 0}
    gate_ms = 0
    slowest_gate = None
    go_ok = 0
    go_fail = 0
    go_seconds = 0.0
    test_counts = {"pass": 0, "fail": 0, "skip": 0}
    slowest_test = None
    recognized = 0

    for line in raw.split("\n"):
        if DOGFOOD_RE.match(line):
            slices += 1
            recognized += 1
            continue
        vm = VERIFY_STATUS_RE.match(line)
        if vm:
            recognized += 1
            if vm.group(1) == "FAIL":
                verify_status_fail += 1
            continue
        gm = GATE_LINE_RE.match(line)
        if gm:
            recognized += 1
            st = gm.group(2).lower()
            if st == "skipped":
                st = "skip"
            gate_counts[st] += 1
            ms = int(gm.group(3))
            gate_ms += ms
            gname = sanitize(gm.group(1))
            if slowest_gate is None or ms > slowest_gate[1]:
                slowest_gate = (gname, ms)
            continue
        pm = GO_TEST_RE.match(line)
        if pm:
            recognized += 1
            if pm.group(1) == "ok":
                go_ok += 1
            else:
                go_fail += 1
            if pm.group(3) is not None:
                go_seconds += float(pm.group(3))
            continue
        tm = TEST_LINE_RE.match(line)
        if tm:
            recognized += 1
            st = tm.group(1).lower()
            test_counts[st] += 1
            secs = float(tm.group(3))
            tname = sanitize(tm.group(2))
            if slowest_test is None or secs > slowest_test[1]:
                slowest_test = (tname, secs)

    if recognized == 0:
        return "verify=n/a", "n/a", 0

    counts_part = (
        f"slices={slices} gates={gate_counts['pass']} pass/{gate_counts['fail']} fail"
        f"/{gate_counts['skip']} skip/{gate_counts['warn']} warn"
        f" go_test={go_ok} ok/{go_fail} fail"
        f" tests={test_counts['pass']} pass/{test_counts['fail']} fail/{test_counts['skip']} skip"
    )
    slow_g = "n/a" if slowest_gate is None else f"{slowest_gate[0]}@{slowest_gate[1]}ms"
    slow_t = "n/a" if slowest_test is None else f"{slowest_test[0]}@{slowest_test[1]:.2f}s"
    time_part = f"gates={gate_ms}ms slowest_gate={slow_g} go_test={go_seconds:.2f}s slowest_test={slow_t}"
    fails = verify_status_fail + gate_counts["fail"] + go_fail + test_counts["fail"]
    return counts_part, time_part, fails


def parse_image(raw: str, path: Path):
    stripped = raw.strip()
    if stripped.startswith("{"):
        try:
            data = json.loads(raw)
        except json.JSONDecodeError as exc:
            raise ReportError(f"malformed JSON in image report {path}: {exc}")
        if not isinstance(data, dict):
            raise ReportError(f"image report {path} is not a JSON object")
        status = sanitize(data.get("status", ""))
        values = {}
        for key in ("total_bytes", "release_bytes", "allowed_bytes", "cap_bytes"):
            if key not in data:
                raise ReportError(f"image report {path} is missing {key}")
            val = data[key]
            if isinstance(val, bool) or not isinstance(val, int):
                raise ReportError(f"image report {path}: {key} is not an integer")
            values[key] = val
    else:
        status = ""
        m = IMAGE_STATUS_RE.search(raw)
        if m:
            status = m.group(1)
        values = {}
        for line in raw.split("\n"):
            m = TEXT_IMAGE_RE.match(line)
            if m and m.group(1) not in values:
                values[m.group(1)] = int(m.group(2))
        if not status or len(values) != 4:
            raise ReportError(
                f"image report {path} is incomplete (need status and total/release/allowed/cap_bytes)"
            )

    if status.lower() not in ("pass", "fail"):
        raise ReportError(f"image report {path}: unexpected status {status!r}")

    delta_release = values["total_bytes"] - values["release_bytes"]
    headroom = values["allowed_bytes"] - values["total_bytes"]
    text = (
        f"status={status.lower()} total={values['total_bytes']} B ({format_mib(values['total_bytes']).lstrip('+')})"
        f" release={values['release_bytes']} B delta={format_signed(delta_release)} B ({format_mib(delta_release)})"
        f" allowed={values['allowed_bytes']} B headroom={format_signed(headroom)} B"
        f" cap={values['cap_bytes']} B"
    )
    return text, status.lower()


def parse_cleanup(raw: str, path: Path):
    try:
        data = json.loads(raw)
    except json.JSONDecodeError as exc:
        raise ReportError(f"malformed JSON in cleanup report {path}: {exc}")
    if not isinstance(data, dict):
        raise ReportError(f"cleanup report {path} is not a JSON object")
    status = sanitize(data.get("status", "")).lower()
    if status not in ("pass", "fail"):
        raise ReportError(f"cleanup report {path}: status must be pass or fail")
    gates = data.get("gates")
    if not isinstance(gates, list) or not gates or not isinstance(gates[0], dict):
        raise ReportError(f"cleanup report {path}: gates must be a non-empty list")
    summary = gates[0].get("summary")
    if not isinstance(summary, str):
        raise ReportError(f"cleanup report {path}: gates[0].summary is missing")
    m = CLEANUP_SUMMARY_RE.search(summary)
    if not m:
        if status == "fail":
            text = f"status=fail removed=? kept=? err={sanitize(summary)[:200]}"
            return text, status, 0
        raise ReportError(f"cleanup report {path}: unparseable summary {sanitize(summary)!r}")
    removed = int(m.group(1))
    kept = 0 if m.group(2) is None else int(m.group(2))
    extras = {}
    for gate in gates:
        if isinstance(gate, dict):
            name = sanitize(gate.get("name", ""))
            if name in ("temp-cleanup", "cache-cleanup"):
                extras[name] = sanitize(gate.get("summary", "")) or "n/a"
    text = (
        f"status={status} removed={removed} kept={kept}"
        f" temp={extras.get('temp-cleanup', 'n/a')}"
        f" cache={extras.get('cache-cleanup', 'n/a')}"
    )
    return text, status, removed


def l5_label(rec: dict) -> str:
    slice_name = sanitize(rec.get("slice", "?"))
    harness = sanitize(rec.get("harness", "?"))
    backend = sanitize(rec.get("backend", ""))
    if backend and backend != "default":
        return f"{slice_name}/{harness}[{backend}]"
    return f"{slice_name}/{harness}"


def parse_l5(raw: str, path: Path, top_n: int):
    started: dict[tuple, int] = {}
    counts = {"pass": 0, "fail": 0, "listed": 0, "skipped": 0, "other": 0}
    elapsed_total = 0
    records = []
    lineno = 0
    for line in raw.split("\n"):
        lineno += 1
        if not line.strip():
            continue
        try:
            rec = json.loads(line)
        except json.JSONDecodeError as exc:
            raise ReportError(f"malformed JSONL in L5 timing {path}:{lineno}: {exc}")
        if not isinstance(rec, dict):
            raise ReportError(f"L5 timing {path}:{lineno}: line is not a JSON object")
        event = rec.get("event")
        if event not in ("start", "end"):
            raise ReportError(f"L5 timing {path}:{lineno}: event must be start or end")
        rec_id = rec.get("id")
        id_key = str(rec_id) if rec_id is not None else ""
        key = (
            id_key,
            sanitize(rec.get("slice", "")),
            sanitize(rec.get("harness", "")),
            sanitize(rec.get("backend", "")),
            sanitize(rec.get("form", "")),
        )
        if event == "start":
            started[key] = started.get(key, 0) + 1
            continue
        if started.get(key, 0) > 0:
            started[key] -= 1
            if started[key] == 0:
                del started[key]
        status = sanitize(rec.get("status", "")).lower()
        if status in counts:
            counts[status] += 1
        else:
            counts["other"] += 1
        if status in ("pass", "fail"):
            raw_el = rec.get("elapsed_ms", 0)
            if isinstance(raw_el, bool) or not isinstance(raw_el, (int, float)):
                raise ReportError(f"L5 timing {path}:{lineno}: bad elapsed_ms")
            elapsed = int(raw_el)
            if elapsed < 0:
                raise ReportError(f"L5 timing {path}:{lineno}: negative elapsed_ms")
            elapsed_total += elapsed
            records.append((elapsed, key[1:], rec))

    unfinished = sum(started.values())
    records.sort(key=lambda item: (-item[0], item[1][0], item[1][1], item[1][2], item[1][3]))
    top_items = [f"{l5_label(rec)}@{elapsed}ms" for elapsed, _k, rec in records[:top_n]]
    programs = counts["pass"] + counts["fail"]
    extra_parts = []
    if counts["skipped"] > 0:
        extra_parts.append(f", skipped={counts['skipped']}")
    if counts["other"] > 0:
        extra_parts.append(f", other={counts['other']}")
    extra = "".join(extra_parts)
    text = (
        f"programs={programs} (pass={counts['pass']}, fail={counts['fail']},"
        f" listed={counts['listed']}{extra}, unfinished={unfinished})"
        f" elapsed_ms={elapsed_total}"
        f" top={', '.join(top_items) if top_items else 'n/a'}"
    )
    return text, counts["fail"], unfinished


def run_live(root: Path, argv: list[str], label: str) -> str:
    try:
        proc = subprocess.run(
            argv,
            cwd=str(root),
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=LIVE_TIMEOUT,
            check=False,
        )
    except FileNotFoundError:
        raise ReportError(f"missing executable for {label}: {argv[0]}")
    except subprocess.TimeoutExpired:
        raise ReportError(f"{label} timed out after {LIVE_TIMEOUT}s")
    except OSError as exc:
        raise ReportError(f"cannot run {label}: {exc}")
    try:
        out = proc.stdout.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise ReportError(f"{label} produced non-UTF-8 output: {exc}")
    err = proc.stderr.decode("utf-8", "replace")
    if proc.returncode != 0 and not out.strip():
        raise ReportError(f"{label} exited {proc.returncode}: {sanitize(err)[:200]}")
    return out


def run_strictness(default_root: Path, root: Path):
    """Run scripts/strictness-check.sh --json; never raises.

    Returns (returncode, parsed-json-object). Both are None when the helper
    could not be spawned or timed out; the json is None when the output is
    unparseable or not a JSON object.
    """
    argv = [
        str(default_root / "scripts" / "strictness-check.sh"),
        "--root",
        str(root),
        "--json",
    ]
    try:
        proc = subprocess.run(
            argv,
            cwd=str(root),
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=LIVE_TIMEOUT,
            check=False,
        )
    except (OSError, subprocess.TimeoutExpired, ValueError):
        return None, None
    try:
        raw = proc.stdout.decode("utf-8")
    except UnicodeDecodeError:
        return proc.returncode, None
    try:
        data = json.loads(raw)
    except json.JSONDecodeError:
        return proc.returncode, None
    if not isinstance(data, dict):
        return proc.returncode, None
    return proc.returncode, data


def format_loosening(code, data) -> tuple[str, bool]:
    """Return (text, unknown) for the Loosening figure."""
    if code is None:
        return "unknown (strictness-check error)", True
    if code not in (0, 1) or data is None:
        return f"unknown (strictness-check exit {code})", True
    added = data.get("added_ids")
    if not isinstance(added, list):
        return f"unknown (strictness-check exit {code})", True
    ids = [sanitize(item) for item in added]
    text = ", ".join(item for item in ids if item) or ("none" if code == 0 else "no new entry")
    # CP 8.13: every free dependency re-pin is named, never summarised away.
    repins = data.get("repins")
    if isinstance(repins, list) and repins:
        named = []
        for r in repins:
            if isinstance(r, dict):
                moved = r.get("moved") if isinstance(r.get("moved"), list) else []
                note = "; " + sanitize(str(r["note"])) if r.get("note") else ""
                named.append("%s (%s%s)" % (sanitize(str(r.get("slice", "?"))),
                                            ", ".join(sanitize(str(m)) for m in moved), note))
        text = f"{text}; dependency re-pins: {'; '.join(named)}"
    if code == 1:
        loosening = data.get("loosening")
        problems = data.get("problems")
        count = (len(loosening) if isinstance(loosening, list) else 0) + (
            len(problems) if isinstance(problems, list) else 0
        )
        text = f"{text} (strictness-check FAIL: {count} problem(s))"
    return text, False


def main(argv: list[str]) -> int:
    if len(argv) < 2:
        sys.stderr.write("report-figures: internal error (missing default root)\n")
        return 2
    default_root = argv[1]
    parser = UsageParser(
        prog="scripts/report-figures.sh",
        allow_abbrev=False,
        description="Print the six-line report-figures block (CP 7.19l).",
    )
    parser.add_argument("--root", default=default_root)
    parser.add_argument("--verify-log", default=None)
    parser.add_argument("--image-report", default=None)
    parser.add_argument("--cleanup-json", default=None)
    parser.add_argument("--l5-timing", default=None)
    parser.add_argument("--top", default="5")
    parser.add_argument("--run-live", action="store_true")
    parser.add_argument("--image", default=None)
    parser.add_argument("--budget-file", default=None)
    parser.add_argument("--strict", action="store_true")
    args = parser.parse_args(argv[2:])

    try:
        top_n = int(args.top)
    except ValueError:
        sys.stderr.write(f"report-figures: --top must be an integer >= 1, got {args.top!r}\n")
        return 2
    if top_n < 1:
        sys.stderr.write(f"report-figures: --top must be >= 1, got {top_n}\n")
        return 2

    root_arg = Path(args.root)
    if not root_arg.is_dir():
        sys.stderr.write(f"report-figures: --root is not a directory: {args.root}\n")
        return 2
    root = root_arg.resolve()

    image = args.image or os.environ.get("TARTARUS_IMAGE") or "tartarus:dev"
    budget_file = args.budget_file or "docker/image-budget.json"
    l5_timing = args.l5_timing or os.environ.get("TARTARUS_L5_TIMING_FILE") or None

    cp_counts_text = "checkpoints=n/a"
    verify_counts_text = None
    verify_time_text = "n/a"
    image_text = "n/a"
    orphans_text = "n/a"
    l5_text = "n/a"

    verify_fail = 0
    image_status = "n/a"
    cleanup_status = "n/a"
    cleanup_removed = 0
    l5_fail = 0
    l5_unfinished = 0

    try:
        index_raw = read_index_optional(root)
        if index_raw is not None:
            c = parse_index_counts(index_raw)
            cp_counts_text = (
                f"checkpoints={c['done']} done, {c['todo']} todo"
                f" ({c['total']} rows / {c['active']} active;"
                f" {c['superseded']} superseded, {c['moved']} moved)"
            )

        if args.verify_log:
            verify_path = Path(args.verify_log)
            if not verify_path.is_absolute():
                verify_path = root / verify_path
            verify_raw = read_text(verify_path, "--verify-log")
            verify_counts_text, verify_time_text, verify_fail = parse_verify(verify_raw, verify_path)

        image_raw = None
        image_path = Path("<none>")
        if args.image_report:
            image_path = Path(args.image_report)
            if not image_path.is_absolute():
                image_path = root / image_path
            image_raw = read_text(image_path, "--image-report")
        elif args.run_live:
            image_path = Path("<live: tartarus doctor --image-report>")
            image_raw = run_live(
                root,
                [
                    str(root / "bin/tartarus"),
                    "doctor",
                    "--image",
                    image,
                    "--image-report",
                    "--budget-file",
                    budget_file,
                    "--json",
                ],
                "tartarus doctor --image-report",
            )
        if image_raw is not None:
            image_text, image_status = parse_image(image_raw, image_path)

        cleanup_raw = None
        cleanup_path = Path("<none>")
        if args.cleanup_json:
            cleanup_path = Path(args.cleanup_json)
            if not cleanup_path.is_absolute():
                cleanup_path = root / cleanup_path
            cleanup_raw = read_text(cleanup_path, "--cleanup-json")
        elif args.run_live:
            cleanup_path = Path("<live: tartarus cleanup>")
            cleanup_raw = run_live(
                root,
                [str(root / "bin/tartarus"), "cleanup", "--json"],
                "tartarus cleanup",
            )
        if cleanup_raw is not None:
            orphans_text, cleanup_status, cleanup_removed = parse_cleanup(cleanup_raw, cleanup_path)

        if l5_timing:
            l5_path = Path(l5_timing)
            if not l5_path.is_absolute():
                l5_path = root / l5_path
            l5_text, l5_fail, l5_unfinished = parse_l5(
                read_text(l5_path, "--l5-timing"), l5_path, top_n
            )
    except ReportError as exc:
        sys.stderr.write(f"report-figures: {exc}\n")
        return exc.code

    strictness_code, strictness_json = run_strictness(Path(default_root), root)
    loosening_text, loosening_unknown = format_loosening(strictness_code, strictness_json)

    counts_line = (
        f"{cp_counts_text} | {verify_counts_text}"
        if verify_counts_text is not None
        else cp_counts_text
    )
    block = [
        f"Counts:      {sanitize(counts_line)}",
        f"Verify time: {sanitize(verify_time_text)}",
        f"Image delta: {sanitize(image_text)}",
        f"Orphans:     {sanitize(orphans_text)}",
        f"Top L5:      {sanitize(l5_text)}",
        f"Loosening:   {sanitize(loosening_text)}",
    ]
    for line in block:
        sys.stdout.write(line + "\n")
    sys.stdout.flush()

    if not args.strict:
        return 0

    failures = []
    if verify_fail > 0:
        failures.append(f"verify fails={verify_fail}")
    if image_status not in ("pass", "n/a"):
        failures.append(f"image status={image_status}")
    if cleanup_status not in ("pass", "n/a"):
        failures.append(f"cleanup status={cleanup_status}")
    if cleanup_removed > 0:
        failures.append(f"cleanup removed={cleanup_removed}")
    if l5_fail > 0:
        failures.append(f"L5 failed={l5_fail}")
    if l5_unfinished > 0:
        failures.append(f"L5 unfinished={l5_unfinished}")
    if loosening_unknown or strictness_code == 1:
        failures.append(f"loosening {sanitize(loosening_text)}")
    if failures:
        sys.stderr.write("report-figures: strict failure: " + "; ".join(failures) + "\n")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
PY
