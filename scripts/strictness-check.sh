#!/bin/sh
# scripts/strictness-check.sh (CP 8.11a, Andrew 2026-12-14, option B): the
# strictness ratchet. Any loosening of a test, gate, rule, coverage status,
# manifest cap or threshold since the base commit fails unless
# docs/loosening-ledger.json carries an entry signed with Andrew's SSH key.
#
# Usage:
#   scripts/strictness-check.sh [--root <dir>] [--base <commit>]
#       [--ledger <file>] [--allowed-signers <file>] [--json]
#
#   --root             repository to check (default: this script's repo)
#   --base             commit to compare with (default: git merge-base HEAD main;
#                      main moves only through PRs Andrew approves). Where that
#                      is HEAD itself, on main, the last release or milestone
#                      before HEAD counts beside it (CP 9.13h), by its annotated
#                      tag; a clone without that tag exits 2 (CP 9.13i).
#   --ledger           default <root>/docs/loosening-ledger.json
#   --allowed-signers  default docs/allowed_signers as of the base commit when
#                      it exists there (the key is pinned by main), else the
#                      tree's docs/allowed_signers
#   --json             one JSON document on stdout instead of lines
#
# Compares the working tree (every file on disk, ignored ones too) with the base
# (a file absent at base is empty). Prints one line per finding:
#   LOOSENING <kind> <path>:<line> <detail>   not covered by a valid entry
#   TIGHTENED <kind> <path>:<line> <detail>   needs nothing
#   UNSIGNED <id> | BAD SIGNATURE <id> | EXPIRED <id> | BAD LEDGER <detail>
#   REFUSED <id>: <detail> | BAD TABLE <file>: <detail>   (core sizes, below)
#   NOTHING READ <input>   an input of this check that is empty (CP 9.13i)
#   READ <how many files of each input>
# and a last line starting "OK: no loosening", "OK: no unsigned loosening"
# or "FAIL:".
#
# Kinds (card CP 8.11a): a coverage.json status/ids, b grp.json, c compiler or
# sanitizer flag literal removed from internal/gates, d gate removed from the
# registry, a new skip path, a Go test or a folder of testdata/negative that is
# gone, or a new name in the skips that image-tests.sh allows (CP 9.19a), e slice manifest relaxed (a new or changed
# proof_gaps or asm_writes entry too, CP 9.13m, 9.14a; a list that lost an
# entry or a lane that the slice no longer runs on, CP 9.19a), f a done card's
# Verify line lost or changed, g name-keyed rule/gate condition (absolute
# inventory, every site needs an entry), h own-findings entry added, or a file
# docs/gates-without-account.json: no gate may pass without an account (CP
# 9.13i), so the list that CP 9.13h had is gone and none may come back,
# i verdict constant loosened, j declared semantic narrowing (ledger only),
# k the guard or a script that closes a card changed (The guard, below), l a
# plan table or budget loosened (CP 8.21c,
# Andrew 2026-12-17): in docs/bug-classes.json a class or catcher removed, a
# new or changed exception, a new marker word, a stale phrase, a plan file or a
# risk removed, a risk with another owner or a later deadline; in
# docs/asm-budget.json a count raised; in docs/runtime-size-budget.json a
# lane's size raised or a lane removed; in docs/bench/assert-baseline.json a
# text_size row raised or removed; in scripts/runtime-sources.txt a runtime file
# no longer linted (CP 9.13i); docs/core-size.json: see Core sizes below.
#
# Free dependency re-pins (CP 8.13): every new dep_refresh record, and every
# slice lock whose dependency pins moved while everything the slice owns
# stayed as locked, is listed (REPIN lines, "repins" in --json) so each
# checkpoint report names them; a moved pin that does not equal the
# dependency's current lock is a LOOSENING (kind e). A lock is held to the last
# one that an amendment wrote, or the base's (CP 9.13l): a pin that joins or
# leaves without an amendment is a LOOSENING, in the tree or in any commit since,
# until it goes back.
#
# Spent amendments (CP 9.13a): every contract lock's amendments_spent is held
# to the highest number the base or any commit since recorded for that path. A
# lower or missing number, a deleted lock whose manifest is still there, or a
# slice that lost its count in a move is a LOOSENING (kind e): the state file that logs amendments is git-ignored, so
# this number is what keeps max_amendments from starting over.
#
# The guard (kind k, CP 9.19a). GUARD_FILES decide whether a card closes: any
# change of one is a finding, also of a single line far from the word
# "strictness" (until CP 9.19a only the lines with that word counted, and
# "if False:" on the line above was none). Two files change with every other
# card, so they are read for what they say: in the Makefile a target or a
# variable that changed (another core in a list and a new target are none), in
# internal/e2e/affected.json a file whose change selects fewer tests. In every
# other script of scripts/ a new line that drops an exit code is a finding, and
# fewer places that end with a failure than before.
# These, and the lists and tests of kinds d and e, are compared with the base and
# with HEAD, so what a milestone added cannot leave it again unseen.
#
# A ledger entry covers a finding when its kind matches and one of its
# "paths" items equals "<path>:<line> <detail>" with the line number ignored
# (each item covers one site). No allowlist, wildcard or bypass exists.
#
# Core sizes (CP 9.13g, kind l): in docs/core-size.json a core may grow with new
# code and a reason of its own. A section that grew while the core's code and
# the compiler stayed, and a removed row, are LOOSENINGS; every table since the
# base counts, and growth is owed until a later commit of the same line of
# history takes it back (CP 9.13i). A new compiler version and every row that changed with it are one
# group: one entry must list them all, and its "causes" ({"<core> <lane>":
# "<why>"}) must explain each row of which a section grew by more than 5%, else
# "REFUSED <id>: ...". "BAD TABLE ..." is a table that is not true of the tree
# (a digest, a reason, a core or a section is missing or wrong): it is put right
# with make core-sizes-record, not signed.
#
# Exit: 0 no uncovered loosening and every entry valid; 1 otherwise; 2 usage.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
DEFAULT_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)

command -v python3 >/dev/null 2>&1 || {
    printf 'strictness-check: python3 is required\n' >&2
    exit 2
}

exec python3 -I - "$DEFAULT_ROOT" "$@" <<'PY'
import argparse
import ast
import base64
import collections
import datetime
import glob
import hashlib
import json
import os
import posixpath
import re
import subprocess
import sys
import tempfile

NAMESPACE = "tartarus-loosening"
PRINCIPAL = "andrew"
KINDS = "abcdefghijkl"
LEDGER_REL = "docs/loosening-ledger.json"
SIGNERS_REL = "docs/allowed_signers"
GUARD_FILES = (
    "scripts/strictness-check.sh",
    "scripts/sign-loosening.sh",
    "docs/allowed_signers",
    "scripts/test-strictness-check.sh",
    # CP 9.19a: what closes a card, and what earns the stamp of a commit.
    "scripts/closelib.py",
    "scripts/card-verify.sh",
    "scripts/checkpoint-close.sh",
    "scripts/drift-check.sh",
    "scripts/report-figures.sh",
    "scripts/trailing-verify.sh",
)
MAKEFILE_REL = "Makefile"
AFFECTED_REL = "internal/e2e/affected.json"
GATE_DIR = "internal/gates"
INVENTORY_DIRS = ("tools/tartarus-lint/src", "internal/gates", "internal/contract")
CONST_DIRS = ("internal/gates", "internal/contract")
# Where kind g looks up the Go packages an inventory file imports (CP 8.21h).
GO_PACKAGE_DIRS = ("internal", "cmd", "tools")
ENTRY_FIELDS = {"id", "date", "checkpoint", "what", "kind", "paths", "reason",
                "expires_after", "expires_date", "signature", "causes"}


class Usage(Exception):
    pass


def norm(text):
    return " ".join(text.split())


class Repo:
    def __init__(self, root, base):
        self.root = root
        self.base = base
        out = self.git("ls-tree", "-r", "-z", "--name-only", base)
        self.base_files = set(p for p in out.decode("utf-8", "replace").split("\0") if p)
        self._base_cache = {}
        self._batch = None
        self._head_files = None
        self.locks = None  # lock_history, read once
        self.read = set()  # the files of the working tree that a check has read

    def git(self, *args, check=True):
        proc = subprocess.run(["git", "-C", self.root, "-c", "core.quotepath=off"] + list(args),
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        if check and proc.returncode != 0:
            raise Usage("git %s: %s" % (" ".join(args), proc.stderr.decode("utf-8", "replace").strip()))
        return proc.stdout

    def base_bytes(self, rel):
        if rel not in self.base_files:
            return None
        if rel not in self._base_cache:
            self._base_cache[rel] = self.git("cat-file", "blob", "%s:%s" % (self.base, rel))
        return self._base_cache[rel]

    def cur_bytes(self, rel):
        # Follows symlinks: the content the tools read is what is judged.
        path = os.path.join(self.root, rel)
        if not os.path.isfile(path):
            return None
        self.read.add(rel)
        with open(path, "rb") as fh:
            return fh.read()

    def bytes_at(self, commit, rel):
        # The file as of a commit, or None. One git process answers them all.
        if "\n" in rel:
            return None
        if self._batch is None:
            self._batch = subprocess.Popen(["git", "-C", self.root, "cat-file", "--batch"],
                                           stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        self._batch.stdin.write(("%s:%s\n" % (commit, rel)).encode("utf-8", "surrogateescape"))
        self._batch.stdin.flush()
        head = self._batch.stdout.readline().split()
        if len(head) != 3 or not head[2].isdigit():
            return None
        data = self._batch.stdout.read(int(head[2]) + 1)[:-1]
        return data if head[1] == b"blob" else None

    def base_text(self, rel):
        data = self.base_bytes(rel)
        return None if data is None else data.decode("utf-8", "replace")

    def cur_text(self, rel):
        data = self.cur_bytes(rel)
        return None if data is None else data.decode("utf-8", "replace")

    def head_files(self):
        if self._head_files is None:
            out = self.git("ls-tree", "-r", "-z", "--name-only", "HEAD").decode("utf-8", "replace")
            self._head_files = set(p for p in out.split("\0") if p)
        return self._head_files

    def before(self, rel):
        # The texts that a file had at the base and at HEAD, each once (CP 9.19a).
        out = []
        for data in (self.base_bytes(rel), self.bytes_at("HEAD", rel) if rel in self.head_files() else None):
            text = None if data is None else data.decode("utf-8", "replace")
            if text is not None and text not in out:
                out.append(text)
        return out

    def cur_files(self, top):
        # Every file on disk, ignored ones included: the Go and C++ builds
        # compile what is in the directory, not what git tracks.
        found = []
        start = os.path.join(self.root, top)
        for dirpath, dirnames, filenames in os.walk(start):
            dirnames[:] = sorted(d for d in dirnames if d != ".git")
            for name in filenames:
                full = os.path.join(dirpath, name)
                if os.path.isfile(full):
                    found.append(os.path.relpath(full, self.root).replace(os.sep, "/"))
        return sorted(found)

    def base_files_under(self, top):
        prefix = top.rstrip("/") + "/"
        return sorted(p for p in self.base_files if p.startswith(prefix))


class Findings:
    def __init__(self):
        self.items = []
        self.problems = []  # no signature settles these; each is put right in its file

    def add(self, status, kind, path, line, detail):
        self.items.append({"status": status, "kind": kind, "path": path,
                           "line": int(line), "detail": norm(detail)})

    def problem(self, text):
        self.problems.append(norm(text))

    def loose_once(self, kind, path, line, detail):
        # A loss against the base and against HEAD is one loss.
        if not any(x["kind"] == kind and x["path"] == path and x["detail"] == norm(detail) for x in self.items):
            self.loose(kind, path, line, detail)

    def loose(self, kind, path, line, detail, group=None, cause=None):
        # Findings of one group are signed together, by one entry (CP 9.13g);
        # cause is the key that entry's "causes" must explain.
        self.add("loosening", kind, path, line, detail)
        if group is not None:
            self.items[-1].update({"group": group, "cause": cause})

    def tight(self, kind, path, line, detail):
        self.add("tightened", kind, path, line, detail)


def load_json(text):
    if text is None:
        return None
    try:
        return json.loads(text)
    except ValueError:
        return "UNPARSEABLE"


def line_of(text, needle, default=0):
    if text is None:
        return default
    for i, line in enumerate(text.splitlines(), 1):
        if needle in line:
            return i
    return default


def is_test_source(rel):
    parts = rel.split("/")
    return rel.endswith("_test.go") or "testdata" in parts


# (a) docs/misra/coverage.json
COVERAGE_RANK = {"enforced": 2, "partial": 1, "unenforced": 0}


def check_coverage(repo, f):
    rel = "docs/misra/coverage.json"
    btext, ctext = repo.base_text(rel), repo.cur_text(rel)
    base, cur = load_json(btext), load_json(ctext)
    if base in (None, "UNPARSEABLE"):
        return
    if cur == "UNPARSEABLE" or cur is None:
        f.loose("a", rel, 0, "coverage.json %s" % ("unparseable" if cur else "removed"))
        return

    def rows(doc):
        out = {}
        for r in doc.get("rows", []) if isinstance(doc, dict) else []:
            if isinstance(r, dict) and isinstance(r.get("id"), str):
                if r["id"] in out and doc is cur:
                    f.loose("a", rel, line_of(ctext, '"id": "%s"' % r["id"]), "%s duplicate row" % r["id"])
                out[r["id"]] = r
        return out

    brow, crow = rows(base), rows(cur)
    for rid, b in sorted(brow.items()):
        c = crow.get(rid)
        if c is None:
            f.loose("a", rel, 0, "%s row removed" % rid)
            continue
        ln = line_of(ctext, '"id": "%s"' % rid)
        bs, cs = b.get("status"), c.get("status")
        br, cr = COVERAGE_RANK.get(bs, -1), COVERAGE_RANK.get(cs, -1)
        if cr < br:
            f.loose("a", rel, ln, "%s status %s -> %s" % (rid, bs, cs))
        elif cr > br:
            f.tight("a", rel, ln, "%s status %s -> %s" % (rid, bs, cs))
        def ids(row):
            v = row.get("enforcing_rule_ids", [])
            return set(x for x in v if isinstance(x, str)) if isinstance(v, list) else set()
        bids, cids = ids(b), ids(c)
        for lost in sorted(bids - cids):
            f.loose("a", rel, ln, "%s enforcing_rule_ids lost %s" % (rid, lost))
        for got in sorted(cids - bids):
            f.tight("a", rel, ln, "%s enforcing_rule_ids gained %s" % (rid, got))


# (b) docs/misra/grp.json
GRP_RANK = {"mandatory": 3, "required": 2, "advisory": 1, "disapplied": 0}


def check_grp(repo, f):
    rel = "docs/misra/grp.json"
    btext, ctext = repo.base_text(rel), repo.cur_text(rel)
    base, cur = load_json(btext), load_json(ctext)
    if base == "UNPARSEABLE":
        base = None
    if cur == "UNPARSEABLE" or (cur is None and base is not None):
        f.loose("b", rel, 0, "grp.json %s" % ("unparseable" if cur else "removed"))
        return
    base = base if isinstance(base, dict) else {}
    cur = cur if isinstance(cur, dict) else {}

    def keyed(doc, field, key):
        out = {}
        for r in doc.get(field, []) or []:
            if isinstance(r, dict):
                k = str(r.get(key))
                if k in out and doc is cur:
                    f.loose("b", rel, 0, "duplicate %s %s" % (field, k))
                out[k] = r
        return out

    brules, crules = keyed(base, "rules", "match"), keyed(cur, "rules", "match")
    for match, b in sorted(brules.items()):
        c = crules.get(match)
        if c is None:
            f.loose("b", rel, 0, "rule %s removed" % match)
            continue
        ln = line_of(ctext, '"match": "%s"' % match)
        br, cr = GRP_RANK.get(b.get("to"), -1), GRP_RANK.get(c.get("to"), -1)
        if cr < br:
            f.loose("b", rel, ln, "rule %s to %s -> %s" % (match, b.get("to"), c.get("to")))
        elif cr > br:
            f.tight("b", rel, ln, "rule %s to %s -> %s" % (match, b.get("to"), c.get("to")))
    for match, c in sorted(crules.items()):
        if match in brules:
            continue
        ln = line_of(ctext, '"match": "%s"' % match)
        m = re.fullmatch(r"category=(\w+)", match)
        frm = GRP_RANK.get(m.group(1), 99) if m else 99
        if GRP_RANK.get(c.get("to"), -1) < frm:
            f.loose("b", rel, ln, "new rule %s to %s" % (match, c.get("to")))
        else:
            f.tight("b", rel, ln, "new rule %s to %s" % (match, c.get("to")))
    bover, cover = keyed(base, "overrides", "id"), keyed(cur, "overrides", "id")
    for oid, c in sorted(cover.items()):
        ln = line_of(ctext, '"id": "%s"' % oid)
        b = bover.get(oid)
        if b is None:
            f.loose("b", rel, ln, "new override %s to %s" % (oid, c.get("to")))
        elif json.dumps(b, sort_keys=True) != json.dumps(c, sort_keys=True):
            f.loose("b", rel, ln, "override %s changed (to %s -> %s)" % (oid, b.get("to"), c.get("to")))
    for oid in sorted(set(bover) - set(cover)):
        f.tight("b", rel, 0, "override %s removed" % oid)


# (c) compiler and sanitizer flag literals in non-test internal/gates Go files
FLAG_RE = re.compile(r'"(-(?:fsanitize=|W|f)[^"\\]*)"')


def go_gate_files(repo, which):
    if which == "base":
        files = repo.base_files_under(GATE_DIR)
        read = repo.base_text
    else:
        files = repo.cur_files(GATE_DIR)
        read = repo.cur_text
    for rel in files:
        if rel.endswith(".go") and not is_test_source(rel):
            text = read(rel)
            if text is not None:
                yield rel, text


def check_flags(repo, f):
    def collect(which):
        found = {}
        for rel, text in go_gate_files(repo, which):
            for i, line in enumerate(text.splitlines(), 1):
                for m in FLAG_RE.finditer(strip_line_comment(line)):
                    found.setdefault(m.group(1), (rel, i))
        return found
    base, cur = collect("base"), collect("cur")
    for flag, (rel, ln) in sorted(base.items()):
        if flag not in cur:
            f.loose("c", rel, ln, 'flag "%s" removed' % flag)
    for flag, (rel, ln) in sorted(cur.items()):
        if flag not in base:
            f.tight("c", rel, ln, 'flag "%s" added' % flag)


# (d) gate registry and skip paths
GATE_LIT_RE = re.compile(r'"(L[0-5]-[A-Za-z0-9_.-]+)"')
GATE_IDENT_RE = re.compile(r"\b([a-z][A-Za-z0-9]*Gate)\b")


def registry_tokens(rel, text):
    if text is None:
        return {}
    lines = text.splitlines()
    if rel.endswith("verify.go"):
        start = None
        for i, line in enumerate(lines):
            if start is None and re.match(r"\s*var VerifyGateNames\b", line):
                start = i
            elif start is not None and line.startswith("}"):
                lines = [""] * start + lines[start:i + 1]
                break
        else:
            if start is None:
                return {}
    out = {}
    for i, line in enumerate(lines, 1):
        code = line.split("//", 1)[0]
        for m in GATE_LIT_RE.finditer(code):
            out.setdefault('"%s"' % m.group(1), i)
        for m in GATE_IDENT_RE.finditer(code):
            out.setdefault(m.group(1), i)
    return out


def check_registry(repo, f):
    for rel in ("internal/gates/catalogue.go", "internal/gates/verify.go"):
        base = registry_tokens(rel, repo.base_text(rel))
        cur = registry_tokens(rel, repo.cur_text(rel))
        for tok, ln in sorted(base.items()):
            if tok not in cur:
                f.loose("d", rel, ln, "gate %s removed from registry" % tok)
        for tok, ln in sorted(cur.items()):
            if tok not in base:
                f.tight("d", rel, ln, "gate %s added to registry" % tok)

    def skips(which):
        found = collections.defaultdict(list)
        for rel, text in go_gate_files(repo, which):
            for i, line in enumerate(text.splitlines(), 1):
                if "StatusSkipped" in line or "skip(" in line:
                    found[norm(line)].append((rel, i))
        return found
    base, cur = skips("base"), skips("cur")
    for key, sites in sorted(cur.items()):
        for rel, ln in sites[len(base.get(key, [])):]:
            f.loose("d", rel, ln, "new skip path: %s" % key)
    for key, sites in sorted(base.items()):
        for rel, ln in sites[len(cur.get(key, [])):]:
            f.tight("d", rel, ln, "skip path removed: %s" % key)


# (e) core/*/tartarus.json
MANIFEST_RE = re.compile(r"^(?:core|examples)/[^/]+/tartarus\.json$")
DEFAULT_MAX_AMENDMENTS = 3


def leaves(obj, prefix=""):
    out = {}
    if isinstance(obj, dict):
        for k, v in obj.items():
            out.update(leaves(v, "%s.%s" % (prefix, k) if prefix else k))
    elif isinstance(obj, (int, float)) and not isinstance(obj, bool):
        out[prefix] = obj
    return out


def proof_gaps(manifest):
    # The proof gaps of a slice (CP 9.13m): function -> the whole entry as text.
    # What is no list of objects with a name counts as one entry of its own.
    gaps = manifest.get("proof_gaps") or []
    out = {}
    for i, gap in enumerate(gaps if isinstance(gaps, list) else [gaps]):
        name = gap.get("function") if isinstance(gap, dict) else None
        key = name if isinstance(name, str) and name not in out else "entry %d" % i
        out[key] = json.dumps(gap, sort_keys=True)
    return out


def asm_writes(manifest):
    # What a proof takes as true about each assembly function (CP 9.14a): function ->
    # its pointers with their sizes as text. Another shape counts as one entry.
    frames = manifest.get("asm_writes") or {}
    if not isinstance(frames, dict):
        frames = {"entry 0": frames}
    return {name: json.dumps(frame, sort_keys=True) for name, frame in frames.items()}


def check_manifests(repo, f):
    rels = set(p for p in repo.base_files if MANIFEST_RE.match(p))
    rels |= set(p for p in repo.cur_files("core") if MANIFEST_RE.match(p))
    rels |= set(p for p in repo.cur_files("examples") if MANIFEST_RE.match(p))
    for rel in sorted(rels):
        btext, ctext = repo.base_text(rel), repo.cur_text(rel)
        if ctext is None:
            if btext is not None:
                f.loose("e", rel, 0, "manifest removed")
            continue
        base, cur = load_json(btext), load_json(ctext)
        if cur == "UNPARSEABLE" or not isinstance(cur, dict):
            f.loose("e", rel, 0, "manifest unparseable")
            continue
        base = base if isinstance(base, dict) else None
        b = base or {}
        bmax = b.get("max_amendments") or DEFAULT_MAX_AMENDMENTS
        cmax = cur.get("max_amendments") or DEFAULT_MAX_AMENDMENTS
        ln = line_of(ctext, '"max_amendments"')
        if isinstance(bmax, int) and isinstance(cmax, int):
            if cmax > bmax:
                f.loose("e", rel, ln, "max_amendments %d -> %d" % (bmax, cmax))
            elif cmax < bmax:
                f.tight("e", rel, ln, "max_amendments %d -> %d" % (bmax, cmax))
        for field, bad in (("triage", "foreign_quarantine"), ("memory", "paged")):
            if cur.get(field) == bad and b.get(field) != bad:
                f.loose("e", rel, line_of(ctext, '"%s"' % field),
                        "%s %s -> %s" % (field, b.get(field), bad))
        for key, read in (("proof_gaps", proof_gaps), ("asm_writes", asm_writes)):
            bg, cg = read(b), read(cur)
            for name in sorted(set(bg) | set(cg)):
                ln = line_of(ctext, '"%s"' % name)
                if name not in cg:
                    f.tight("e", rel, ln, "%s %s removed" % (key, name))
                elif bg.get(name) != cg[name]:
                    f.loose("e", rel, ln, "%s %s %s: %s" % (
                        key, name, "changed" if name in bg else "added", cg[name]))
        bl, cl = leaves(b), leaves(cur)
        for key in sorted(set(bl) | set(cl)):
            last = key.rsplit(".", 1)[-1]
            ln = line_of(ctext, '"%s"' % last)
            if key.startswith("quarantine_caps.") or key.startswith("size_budget."):
                bv, cv = bl.get(key), cl.get(key)
                if bv is not None and cv is None:
                    f.loose("e", rel, ln, "%s %s -> removed" % (key, bv))
                elif bv is not None and cv > bv:
                    f.loose("e", rel, ln, "%s %s -> %s" % (key, bv, cv))
                elif cv is not None and (bv is None or cv < bv):
                    f.tight("e", rel, ln, "%s %s -> %s" % (key, bv, cv))
            elif last == "min_throughput_ratio":
                bv, cv = bl.get(key, 1.0), cl.get(key, 1.0)
                if cv < bv:
                    f.loose("e", rel, ln, "%s %s -> %s" % (key, bv, cv))
                elif cv > bv:
                    f.tight("e", rel, ln, "%s %s -> %s" % (key, bv, cv))


# A list of a manifest names what is checked (sources, tests, harnesses, lanes), so
# it may only grow (CP 9.19a). Not these: a dependency that goes takes code with it,
# "generated" says how a file was made, and the others are compared above.
FREE_LISTS = {"source_when", "deps", "generated", "proof_gaps", "asm_writes", "quarantine_caps", "size_budget"}
# Fields that choose the lanes and rules: value -> how much runs. Another
# value than these counts as a loss when it changes.
LANE_RANK = {"concurrency": {"pure": 0, "concurrent": 1},
             "compliance": {}, "mode": {}, "env": {}, "kind": {}}


def entries(value):
    # The entries of a list, or the keys of an object and what they hold, each as text.
    if isinstance(value, list):
        value = [str(x.get("name") or x.get("file") or json.dumps(x, sort_keys=True)) if isinstance(x, dict)
                 else x if isinstance(x, str) else json.dumps(x) for x in value]
    elif isinstance(value, dict):
        kept = {k: v for k, v in value.items() if k not in FREE_LISTS and k != "min_throughput_ratio"}  # check_manifests compares that
        value = list(kept) + ["%s/%s" % (k, x) for k, v in kept.items()
                              for x in (entries(v).elements() if isinstance(v, (dict, list)) else [json.dumps(v)])]
    return collections.Counter(value if isinstance(value, list) else [])


def lanes_lost(old, cur):
    # source_when names the lanes of a file ("asm_arch": "dos16|dos32"); without a
    # condition it runs on all. A new condition or a lost alternative is a loss.
    was, now = old.get("source_when") or {}, cur.get("source_when") or {}
    known = set(was) | set(x for v in old.values() if isinstance(v, list) for x in v if isinstance(x, str))
    for name in sorted(set(now) & known):
        for key, value in sorted((now[name] if isinstance(now[name], dict) else {"": now[name]}).items()):
            before = (was.get(name) or {}).get(key) if isinstance(was.get(name) or {}, dict) else was[name]
            if before is None or set(str(before).split("|")) - set(str(value).split("|")):
                yield "source_when %s %s %s -> %s" % (name, key, before or "every lane", value)


def check_manifest_lists(repo, f):
    for rel in sorted(p for p in repo.base_files | repo.head_files() if MANIFEST_RE.match(p)):
        cur, ctext = load_json(repo.cur_text(rel)), repo.cur_text(rel)
        if not isinstance(cur, dict):
            if rel not in repo.base_files:
                f.loose_once("e", rel, 0, "manifest removed")
            continue  # check_manifests reports the rest
        for old in map(load_json, repo.before(rel)):
            if not isinstance(old, dict):
                continue
            for key, was in sorted(old.items()):
                ln = line_of(ctext, '"%s"' % key)
                if isinstance(was, (dict, list)) and key not in FREE_LISTS:
                    for name in sorted((entries(was) - entries(cur.get(key))).elements()):
                        f.loose_once("e", rel, ln, "%s lost %s" % (key, name))
                elif key in LANE_RANK and cur.get(key) != was:
                    rank = LANE_RANK[key]
                    if rank.get(cur.get(key), -1) <= rank.get(was, -1):
                        f.loose_once("e", rel, ln, "%s %s -> %s" % (key, was, cur.get(key)))
                elif key == "cbmc_unwind" and isinstance(was, int) and (cur.get(key) or 0) < was:
                    f.loose_once("e", rel, ln, "%s %s -> %s" % (key, was, cur.get(key)))
            for lost in lanes_lost(old, cur):
                f.loose_once("e", rel, line_of(ctext, '"source_when"'), lost)


# Free dependency re-pins (CP 8.13, contract.RepinDeps)
LOCK_RE = re.compile(r"^(?:core|examples)/[^/]+/\.tartarus-lock\.json$")
LOCK_PIN_KEYS = ("dep_locks", "lock_digest", "locked_at", "dep_refresh")


def pins(lock):
    deps = lock.get("dep_locks") if isinstance(lock, dict) else None
    return deps if isinstance(deps, dict) else {}


def same_but_pins(a, b):
    # Everything the slice owns is as locked: only pins, or the spent count
    # that CP 9.13a wrote into every lock, moved.
    return all(a.get(k) == b.get(k) for k in set(a) | set(b) if k not in LOCK_PIN_KEYS + (SPENT_KEY,))


def is_amended(before, new):
    # The new lock spent an amendment: its count is above every one that this
    # line had. The locks from before CP 9.13a hold no count: there it shows in
    # what the slice owns.
    if before.high is None:
        return not same_but_pins(before.lock, new)
    now = spent_count(new)
    return now is not None and now > before.high


# The lock of one slice after a commit. agreed: the pins that the base or an
# amendment gave it. ref: the last lock that the base or an amendment wrote.
# high: the highest count so far, or None.
Pinned = collections.namedtuple("Pinned", "lock agreed ref high")


def pinned_step(parents, locks):
    # The slices after a commit (or in the working tree) with these parents. A
    # pin that joins or leaves is agreed when the slice spent an amendment in
    # the same step. One that is not stays so, whatever is amended after it,
    # until it goes back. A merge keeps the pins of one line; those of two lines
    # together need an amendment of their own.
    out = {}
    for name in set(locks).union(*parents):
        before = [p[name] for p in parents if name in p]
        if name not in locks:
            out[name] = before[0]  # a lock that is gone and comes back is held to this one
            continue
        lock = locks[name][1]
        if not before:
            out[name] = Pinned(lock, set(pins(lock)), lock, spent_count(lock))
            continue
        paid = all(is_amended(b, lock) for b in before)
        counts = [n for n in [spent_count(lock)] + [b.high for b in before] if n is not None]
        line = min(before, key=lambda b: len(b.agreed ^ set(pins(lock))))
        agreed = set()
        for dep in set(pins(lock)).union(*(b.agreed for b in before)):
            here = dep in pins(lock)
            fine = (dep in line.agreed) == here or paid and (
                any((dep in b.agreed) == here for b in before) or
                all((dep in pins(b.lock)) != here for b in before))
            if fine == here:
                agreed.add(dep)
        same = [b.ref for b in before if b.lock == lock] + [before[0].ref]
        out[name] = Pinned(lock, agreed, lock if paid else same[0], max(counts, default=None))
    return out


def by_slice(tree):
    return dict((slice_name(lock), (rel, lock)) for rel, lock in sorted(tree.items())
                if LOCK_RE.match(rel) and slice_name(lock))


def check_repins(repo, f, repins):
    # Each lock is held to the last one that an amendment wrote, or the base's
    # (CP 9.13l): a pin that an amendment of this branch added is not added again
    # by the free re-pin after it.
    at = {}
    for commit, parents, tree in lock_history(repo):
        # Parents that are not known (another root, a shallow clone) are the base.
        at[commit] = pinned_step([at.get(p, at[repo.base]) for p in parents or [repo.base]] if at else [],
                                 by_slice(tree))
    tree = dict((rel, load_json(repo.cur_text(rel))) for top in ("core", "examples")
                for rel in repo.cur_files(top) if LOCK_RE.match(rel))
    locks = by_slice(tree)
    now = pinned_step([at[commit]], locks)
    for name, (rel, lock) in sorted(locks.items()):
        ref, agreed, here = now[name].ref, now[name].agreed, pins(lock)
        moved = sorted(d for d in set(pins(ref)) | set(here) if pins(ref).get(d) != here.get(d))
        # Listed: every new dep_refresh record, and every lock whose pins
        # moved while nothing it owns changed, record or not (a hand edit or
        # a budgeted amend of the pins alone is listed too).
        start = at[repo.base][name].lock if name in at[repo.base] else {}
        new_record = bool(lock.get("dep_refresh")) and lock.get("dep_refresh") != start.get("dep_refresh")
        if new_record or (moved and same_but_pins(ref, lock)):
            entry = {"path": rel, "slice": name, "moved": moved}
            if not new_record:
                entry["note"] = "no dep_refresh record"
            repins.append(entry)
        base = pins(start) if start else pins(ref)
        for dep in sorted(set(here) | agreed):
            if (dep in here) != (dep in agreed):
                f.loose("e", rel, 0, "dependency re-pin added or dropped %s" % dep)
            elif not here[dep] == pins(ref).get(dep) == base.get(dep) and (
                    here[dep] != locks.get(dep, (None, {}))[1].get("lock_digest")):
                # Also covers a dependency that never re-locked: its lock is
                # still the old pin, so the moved pin cannot match it.
                f.loose("e", rel, 0, "dependency re-pin of %s does not match %s's current lock" % (dep, dep))


# Spent amendments (CP 9.13a, contract.CountAmendments)
SPENT_KEY = "amendments_spent"


def is_lock(rel):
    return rel.rsplit("/", 1)[-1] == ".tartarus-lock.json"


def slice_name(lock):
    name = lock.get("slice") if isinstance(lock, dict) else None
    return name if isinstance(name, str) else None


def spent_count(lock):
    n = lock.get(SPENT_KEY) if isinstance(lock, dict) else None
    return n if isinstance(n, int) and not isinstance(n, bool) and n >= 0 else None


def lock_history(repo):
    # The base and every commit since, parents first: (commit, its parents,
    # {lock path: parsed lock}). The commits count too, so a count recorded on
    # this branch cannot drop before main has it. Whole blobs are parsed, never
    # diff text.
    if repo.locks is not None:
        return repo.locks
    lines = repo.git("rev-list", "--reverse", "--topo-order", "--parents", "%s..HEAD" % repo.base).decode()
    commits = [[repo.base]] + [line.split() for line in lines.splitlines()]
    trees = []
    for commit, *_ in commits:
        tree = {}
        for item in repo.git("ls-tree", "-r", "-z", commit).split(b"\0"):
            meta, _, path = item.partition(b"\t")
            rel = path.decode("utf-8", "replace")
            if is_lock(rel):
                tree[rel] = meta.split()[2].decode()
        trees.append(tree)
    shas = sorted(set(sha for tree in trees for sha in tree.values()))
    proc = subprocess.run(["git", "-C", repo.root, "cat-file", "--batch"], stdout=subprocess.PIPE,
                          input="".join(sha + "\n" for sha in shas).encode(), check=True)
    out, pos, locks = proc.stdout, 0, {}
    for sha in shas:
        end = out.index(b"\n", pos)
        head = out[pos:end].split()
        if len(head) != 3 or head[0].decode() != sha:
            raise Usage("git cat-file: no blob %s" % sha)
        size = int(head[2])
        locks[sha] = load_json(out[end + 1:end + 1 + size].decode("utf-8", "replace"))
        pos = end + 1 + size + 1
    repo.locks = [(c[0], c[1:], dict((rel, locks[sha]) for rel, sha in tree.items())) for c, tree in zip(commits, trees)]
    return repo.locks


def check_spent_amendments(repo, f):
    history = [tree for _, _, tree in lock_history(repo)]
    high, names = {}, {}
    for tree in history:
        for rel, lock in tree.items():
            n = spent_count(lock)
            if n is not None:
                high[rel] = max(high.get(rel, 0), n)
                names.setdefault(rel, set()).add(slice_name(lock))
    current = None
    for rel in sorted(high):
        text = repo.cur_text(rel)
        if text is not None:
            here = load_json(text)
            cur = spent_count(here)
            if cur is None:
                f.loose("e", rel, 0, "%s %d -> removed" % (SPENT_KEY, high[rel]))
            elif cur < high[rel]:
                f.loose("e", rel, line_of(text, '"%s"' % SPENT_KEY), "%s %d -> %d" % (SPENT_KEY, high[rel], cur))
            if slice_name(here) in names[rel]:
                continue
        elif repo.cur_bytes(rel[:-len(".tartarus-lock.json")] + "tartarus.json") is not None:
            f.loose("e", rel, 0, "%s %d -> lock removed" % (SPENT_KEY, high[rel]))
            continue
        # The slice is gone from here. If it moved (its name in a lock that
        # did not hold that name beside this one), its count moves along.
        beside = set(p for tree in history if rel in tree for p in tree if slice_name(tree[p]) in names[rel])
        if current is None:
            current = dict((p, load_json(repo.cur_text(p))) for p in repo.cur_files(".") if is_lock(p))
        for p, lock in sorted(current.items()):
            if p in beside or slice_name(lock) is None or slice_name(lock) not in names[rel]:
                continue
            cur = spent_count(lock)
            if cur is None or cur < high[rel]:
                f.loose("e", p, 0, "%s %d (as %s) -> %s" % (SPENT_KEY, high[rel], rel, "none" if cur is None else cur))


# (d) a test or a failing fixture that is gone (CP 9.19a)
GO_TEST_RE = re.compile(r"^func (Test\w+|Fuzz\w+)\(", re.M)
NEGATIVE_RE = re.compile(r"^(testdata/negative/[^/]+)/")


def check_tests_kept(repo, f):
    def is_test(rel):
        return rel.endswith("_test.go") and "testdata/" not in rel
    here = [rel for top in GO_PACKAGE_DIRS for rel in repo.cur_files(top)]
    have = collections.Counter(n for rel in here if is_test(rel) for n in GO_TEST_RE.findall(repo.cur_text(rel) or ""))
    kept = set(m.group(1) for m in map(NEGATIVE_RE.match, repo.cur_files("testdata/negative")) if m)
    for files, read in ((repo.base_files, repo.base_text),
                        (repo.head_files(), lambda rel: (repo.bytes_at("HEAD", rel) or b"").decode("utf-8", "replace"))):
        where = collections.defaultdict(list)
        for rel in sorted(x for x in files if is_test(x)):
            for name in GO_TEST_RE.findall(read(rel) or ""):
                where[name].append(rel)
        for name, rels in sorted(where.items()):
            for rel in rels[have[name]:]:
                f.loose_once("d", rel, 0, "test %s removed" % name)
        for path in sorted(set(m.group(1) for m in map(NEGATIVE_RE.match, files) if m) - kept):
            f.loose_once("d", path, 0, "failing fixture removed")


# (d) a test that the image run lets skip (scripts/image-tests.sh, CP 9.19a)
IMAGE_TESTS_REL = "scripts/image-tests.sh"


def check_allowed_skips(repo, f):
    def names(text):
        # The list, and each line that reads it: another list beside it is a new line.
        text = "\n".join(x for x in (text or "").splitlines() if not x.startswith("#"))
        m = re.search(r"^ALLOWED='\n(.*?)^'$", text, re.M | re.S)
        if m is None or len(re.findall(r"\bALLOWED\+?=", text)) != 1:
            return None
        return set(x.split()[0] for x in m.group(1).splitlines() if x.strip()) | set(
            "beside the list, by the line: " + norm(x) for x in text.splitlines() if "$ALLOWED" in x)
    before = [n for n in map(names, repo.before(IMAGE_TESTS_REL)) if n is not None]
    if not before:
        return
    now = names(repo.cur_text(IMAGE_TESTS_REL))
    if now is None:
        f.loose_once("d", IMAGE_TESTS_REL, 0, "the list ALLOWED of tests that may skip cannot be read")
        return
    # against each: a name that HEAD has and the base has not is still unsigned
    for old in before:
        for name in sorted(now - old):
            f.loose_once("d", IMAGE_TESTS_REL, line_of(repo.cur_text(IMAGE_TESTS_REL), name.split(": ", 1)[-1]), "test %s may skip" % name)


# (f) Verify blocks of done cards, of every plan (docs/v<X.Y.Z>/, CP 9.19a)
CARDS_RE = re.compile(r"^(docs/v[0-9]+(?:\.[0-9]+)+/checkpoints)/(?:index|M[0-9]+)\.md$")
CARD_RE = re.compile(r"^### CP ([0-9A-Za-z.]+):")
CARD_ID_RE = re.compile(r"[0-9]+\.[0-9A-Za-z.]+")


def done_ids(text):
    """The cards with the status done, and whether that is all: the columns ID and
    Status by their names, so that a plan may have other columns. False: a text with
    no such table, or with a row of a card outside one."""
    done, columns, found, whole = set(), {}, False, True
    for line in (text or "").splitlines():
        if not line.startswith("|"):
            columns = {}
            continue
        cells = [re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", c).strip(" *_`") for c in re.sub(r"\|$", "", line.strip()[1:]).split("|")]
        if not columns:
            columns = {c.lower(): i for i, c in enumerate(cells)}
            found = found or ("id" in columns and "status" in columns)
        if ("id" not in columns or "status" not in columns) and re.fullmatch(r"[0-9]+\.[0-9]+[a-z]?", cells[0]):
            whole = False
        elif "id" in columns and "status" in columns and len(cells) >= len(columns):
            # A title may hold a "|": what stands behind it is counted from the end.
            at = lambda name: cells[columns[name]] if columns[name] <= columns.get("title", len(columns)) \
                else cells[columns[name] - len(columns)]
            if CARD_ID_RE.fullmatch(at("id")) and at("status") == "done":
                done.add(at("id"))
    return done, whole and (found or not text)


def verify_blocks(text):
    """Map card id -> (heading line, [normalized Verify lines])."""
    out = {}
    cur_id, cur_ln, state, lines = None, 0, 0, []
    for i, line in enumerate((text or "").splitlines(), 1):
        m = CARD_RE.match(line)
        if m:
            cur_id, cur_ln, state = m.group(1), i, 0
            continue
        if cur_id is None:
            continue
        if state == 0 and line.strip() == "**Verify.**":
            state = 1
        elif state == 1 and line.strip().startswith("```"):
            state, lines = 2, []
        elif state == 2:
            if line.strip().startswith("```"):
                out.setdefault(cur_id, (cur_ln, lines))
                state = 3
                continue
            n = norm(line)
            if n and not n.startswith("#"):
                lines.append(n)
    return out


def card_dirs(repo):
    files = set(repo.base_files) | set(repo.head_files()) | set(repo.cur_files("docs"))
    return sorted(set(m.group(1) for m in map(CARDS_RE.match, files) if m))


def all_done_ids(repo):
    """Rows done in the tree or at base: un-marking a row never un-does it."""
    done = set()
    for top in card_dirs(repo):
        for text in (repo.cur_text(top + "/index.md"), repo.base_text(top + "/index.md")):
            done |= done_ids(text)[0]
    return done


def check_verify_blocks(repo, f):
    for top in card_dirs(repo):
        check_cards_of(repo, f, top)


def check_cards_of(repo, f, top):
    index = top + "/index.md"
    (cur_done, whole), (base_done, _) = done_ids(repo.cur_text(index)), done_ids(repo.base_text(index))
    if not whole:
        f.problem("%s: no table with the columns ID and Status, or a card outside one, so the done cards cannot be told" % index)
    if repo.cur_text(index) is None and index in repo.head_files() | set(repo.base_files):
        f.loose("f", index, 0, "the index of a plan is gone")
    for cid in sorted(base_done - cur_done):
        f.loose("f", index, line_of(repo.cur_text(index), "| %s |" % cid), "CP %s no longer done" % cid)
    done = cur_done | base_done
    card_re = re.compile(r"^" + re.escape(top) + r"/M[0-9]+\.md$")
    base_cards, cur_cards = {}, {}
    for rel in sorted(p for p in repo.base_files if card_re.match(p)):
        for cid, (ln, lines) in verify_blocks(repo.base_text(rel)).items():
            base_cards.setdefault(cid, (rel, ln, lines))
    headings = collections.Counter()
    for rel in sorted(p for p in repo.cur_files(top) if card_re.match(p)):
        text = repo.cur_text(rel)
        for line in (text or "").splitlines():
            m = CARD_RE.match(line)
            if m:
                headings[m.group(1)] += 1
        for cid, (ln, lines) in verify_blocks(text).items():
            cur_cards.setdefault(cid, (rel, ln, lines))
    for cid in sorted(done):
        if headings[cid] > 1:
            rel, ln, _ = cur_cards.get(cid, (top, 0, []))
            f.loose("f", rel, ln, "CP %s card heading appears %d times" % (cid, headings[cid]))
    for cid in sorted(done):
        if cid not in base_cards:
            continue
        brel, _, blines = base_cards[cid]
        crel, cln, clines = cur_cards.get(cid, (brel, 0, []))
        have = collections.Counter(clines)
        for line in blines:
            if have[line] > 0:
                have[line] -= 1
            else:
                f.loose("f", crel, cln, "CP %s Verify lost: %s" % (cid, line))
    # A card that this milestone closed keeps its lines too (CP 9.19a).
    at_head = lambda rel: (repo.bytes_at("HEAD", rel) or b"").decode("utf-8", "replace") if rel in repo.head_files() else ""
    head_done = done_ids(at_head(index))[0]
    for rel in sorted(p for p in repo.head_files() if card_re.match(p)):
        for cid, (_, lines) in sorted(verify_blocks(at_head(rel)).items()):
            if cid in head_done & cur_done:
                crel, cln, clines = cur_cards.get(cid, (rel, 0, []))
                for line in sorted((collections.Counter(lines) - collections.Counter(clines)).elements()):
                    f.loose_once("f", crel, cln, "CP %s Verify lost: %s" % (cid, line))


# (g) name-keyed conditions: absolute inventory
NAME_CMP_RE = re.compile(
    r'(?:\bslice_name\b|\bsliceName\b|\bSliceName\b|'
    r'\b(?:m|man|mf|manifest|Manifest|dep|staged|slice)\.Name\b)'
    r'\s*(?:==|!=)\s*"[^"]|"[^"]+"\s*(?:==|!=)\s*[\w.]*(?:slice_name|sliceName|SliceName|\.Name)\b|'
    r'(?:HasPrefix|HasSuffix|Contains|EqualFold)\(\s*[\w.]*(?:slice_name|sliceName|SliceName|\.Name)\b\s*,\s*"[^"]')
STR_LIT_RE = re.compile(r'"((?:[^"\\]|\\.)*)"')
# A file name ("t_os_posix.c", "signal.h") or a named path ("/include/tartarus"),
# not a bare extension (".c") or a path-safety token ("../", "/").
FILE_NAME_RE = re.compile(r'\w\.(?:c|h|S|s|cpp|cc|hpp|asm)$')
OPERAND_BEFORE_RE = re.compile(
    r'(?:==|!=)\s*$|\bcase\s+(?:"[^"]*"\s*,\s*)*$|'
    r'\b(?:HasSuffix|HasPrefix|Contains|EqualFold|ends_with|endswith|starts_with|startswith|find|compare)'
    r'\([^()]*$')
OPERAND_AFTER_RE = re.compile(r'^\s*(?:==|!=)')


def file_keyed(code):
    for m in STR_LIT_RE.finditer(code):
        lit = m.group(1)
        named_path = "/" in lit and re.search(r"[A-Za-z0-9_]{2,}", lit)
        if not (FILE_NAME_RE.search(lit) or named_path):
            continue
        if OPERAND_BEFORE_RE.search(code[:m.start()]) or OPERAND_AFTER_RE.match(code[m.end():]):
            return True
    return False


def slice_names(repo):
    names = set()
    for rel in repo.cur_files("core"):
        m = re.match(r"^core/([^/]+)/tartarus\.json$", rel)
        if m:
            names.add(m.group(1))
    for rel in repo.base_files:
        m = re.match(r"^core/([^/]+)/tartarus\.json$", rel)
        if m:
            names.add(m.group(1))
    return names


def strip_line_comment(line):
    quote = None
    i = 0
    while i < len(line):
        ch = line[i]
        if quote:
            if ch == "\\":
                i += 1
            elif ch == quote:
                quote = None
        elif ch in "\"'`":
            quote = ch
        elif line.startswith("//", i):
            return line[:i]
        i += 1
    return line


def name_keyed_code(code, names):
    return bool(NAME_CMP_RE.search(code)) \
        or any(lit in names for lit in STR_LIT_RE.findall(code)) \
        or file_keyed(code)


# (g) names held in Go constants (CP 8.21h). A `const` (any scope) or a
# package-level `var` assigned once, whose value is one string literal, is
# resolved where Go code names it: unqualified in its own package (directory),
# qualified (`pkg.Name`, exported) where a file imports that package. A line
# is then judged as if the literal stood there, and the finding's detail ends
# with the values it was judged on, so repointing a signed constant to another
# name is a new site. Kind g is an absolute inventory of the tree (every site
# needs an entry whatever the base holds), so only the tree's constants count.
GO_LIT = r'(?:"((?:[^"\\\n]|\\.)*)"|`([^`\n]*)`)'
GO_ITEM = r'(?:' + GO_LIT + r'|([A-Za-z_]\w*))'
GO_NAMES = r'[A-Za-z_]\w*(?:\s*,\s*[A-Za-z_]\w*)*'
GO_DECL_RE = re.compile(r'^(\s*)(?:(const|var)\s+)?(' + GO_NAMES + r')\s*(?:[A-Za-z_][\w.]*\s*)?=\s*(.+?)\s*;?\s*$')
GO_REPEAT_RE = re.compile(r'^\s*(' + GO_NAMES + r')\s*$')
GO_ITEM_RE = re.compile(r'\s*' + GO_ITEM + r'\s*(?:,|$)')
GO_BLOCK_RE = re.compile(r'^(\s*)(const|var)\s*\(\s*$')
GO_PACKAGE_RE = re.compile(r'^package\s+([A-Za-z_]\w*)')
GO_IMPORT_RE = re.compile(r'^\s*(?:import\s+)?(?:([A-Za-z_]\w*|\.)\s+)?"([^"]+)"\s*$')
GO_TOKEN_RE = re.compile(r'"(?:[^"\\]|\\.)*"|`[^`]*`|\'(?:[^\'\\]|\\.)*\'')


def go_lit_value(m, group):
    """The literal of a GO_LIT match as it would read inside double quotes."""
    if m.group(group) is not None:
        return m.group(group)
    return m.group(group + 1).replace("\\", "\\\\").replace('"', '\\"')


def go_items(rhs):
    """[("lit", value) | ("ref", ident)] for a list of string literals and
    plain identifiers, or None when the list holds anything else."""
    items, pos = [], 0
    while pos < len(rhs):
        m = GO_ITEM_RE.match(rhs, pos)
        if not m or m.end() == pos:
            return None
        items.append(("ref", m.group(3)) if m.group(3) else ("lit", go_lit_value(m, 1)))
        pos = m.end()
    return items or None


def go_blank_block_comments(text):
    """text with /* ... */ comments (outside literals and // comments) turned
    into spaces, newlines kept, so line numbers stay put."""
    out, i, n = [], 0, len(text)
    while i < n:
        ch = text[i]
        if text.startswith("//", i):
            j = text.find("\n", i)
            j = n if j < 0 else j
            out.append(text[i:j])
            i = j
        elif text.startswith("/*", i):
            j = text.find("*/", i + 2)
            j = n if j < 0 else j + 2
            out.append(re.sub(r"[^\n]", " ", text[i:j]))
            i = j
        elif ch in "\"'`":
            j = i + 1
            while j < n and text[j] != ch and not (ch != "`" and text[j] == "\n"):
                j += 2 if (ch != "`" and text[j] == "\\") else 1
            out.append(text[i:j + 1])
            i = j + 1
        else:
            out.append(ch)
            i += 1
    return "".join(out)


def go_string_decls(text):
    """{name: (line, item, is_var)} for const/var declarations whose value is
    one string literal or one identifier (vars only at package level), plus
    the package clause. Handles blocks, several names per line and a const
    block's implicit repetition of the previous value list."""
    out, pkg = {}, None
    block, prev = None, None
    for i, line in enumerate(go_blank_block_comments(text or "").splitlines(), 1):
        code = strip_line_comment(line).rstrip()
        m = GO_PACKAGE_RE.match(code)
        if m and pkg is None:
            pkg = m.group(1)
            continue
        m = GO_BLOCK_RE.match(code)
        if m:
            block, prev = (m.group(2), m.group(1) == ""), None
            continue
        if block and code.strip() == ")":
            block, prev = None, None
            continue
        if not code.strip():
            continue
        m = GO_DECL_RE.match(code)
        r = GO_REPEAT_RE.match(code) if not m else None
        if m:
            indent, keyword, names, rhs = m.group(1), m.group(2), m.group(3), m.group(4)
            if keyword:
                kind, top = keyword, indent == ""
            elif block:
                kind, top = block
            else:
                continue  # a plain assignment, not a declaration
            items = go_items(rhs)
            if kind == "const" and block and not keyword:
                prev = items
        elif r and block and block[0] == "const":
            names, items, (kind, top) = r.group(1), prev, block
        else:
            if block:
                prev = None
            continue
        names = [x.strip() for x in names.split(",")]
        if items is None or len(items) != len(names) or (kind == "var" and not top):
            continue
        for name, item in zip(names, items):
            if name != "_":
                out.setdefault(name, (i, item, kind == "var"))
    return out, pkg


def go_reassigned(name, texts, decl_sites):
    """True when a package-level var is assigned again or has its address taken
    in the package's non-test files."""
    n = re.escape(name)
    pats = [re.compile(r'(?<![\w.])%s\s*(?:\+)?=(?!=)' % n),
            re.compile(r'(?<![\w.])%s\s*,[\w\s.,]*=(?!=)' % n),
            re.compile(r',\s*%s\s*(?:,[\w\s.,]*)?=(?!=)' % n),
            re.compile(r'&\s*%s\b' % n)]
    for rel, text in texts:
        for i, line in enumerate(go_blank_block_comments(text).splitlines(), 1):
            if (rel, i) in decl_sites:
                continue
            code = GO_TOKEN_RE.sub('""', strip_line_comment(line))
            if any(p.search(code) for p in pats):
                return True
    return False


def go_packages(repo, module):
    """{dir: {"name": pkg, "consts": {ident: (rel, line, value)}, "path": import path}}
    over every non-test Go file of the tree."""
    files = collections.defaultdict(list)
    for top in GO_PACKAGE_DIRS:
        for rel in repo.cur_files(top):
            if rel.endswith(".go") and not is_test_source(rel):
                files[os.path.dirname(rel)].append(rel)
    pkgs = {}
    for d, rels in files.items():
        texts = [(rel, repo.cur_text(rel) or "") for rel in sorted(set(rels))]
        decls, name = {}, None
        for rel, text in texts:
            found, pkg = go_string_decls(text)
            name = name or pkg
            for ident, (ln, item, is_var) in found.items():
                decls.setdefault(ident, []).append((rel, ln, item, is_var))
        single = {}
        sites = set((rel, ln) for v in decls.values() for rel, ln, _, _ in v)
        for ident, defs in decls.items():
            if len(defs) != 1:
                continue  # declared in several scopes: ambiguous, left to review
            rel, ln, item, is_var = defs[0]
            if is_var and go_reassigned(ident, texts, sites):
                continue
            single[ident] = (rel, ln, item)
        # A constant named after another one (`const a = b`) takes its value.
        consts = {}
        for ident, (rel, ln, item) in single.items():
            seen = set()
            while item[0] == "ref" and item[1] in single and item[1] not in seen:
                seen.add(item[1])
                item = single[item[1]][2]
            if item[0] == "lit":
                consts[ident] = (rel, ln, item[1])
        pkgs[d] = {"name": name, "consts": consts,
                   "path": (module + "/" + d) if module else d}
    return pkgs


def go_imports(text):
    """{local name: import path}; a dot import maps "." to the path list."""
    out = {}
    block = False
    for line in go_blank_block_comments(text or "").splitlines():
        code = strip_line_comment(line).strip()
        if re.match(r'^import\s*\($', code):
            block = True
            continue
        if block and code == ")":
            block = False
            continue
        if not block and not code.startswith("import "):
            continue
        m = GO_IMPORT_RE.match(code)
        if m:
            out.setdefault(m.group(1) or "", []).append(m.group(2))
    return out


def go_scope(rel, text, pkgs):
    """{token: (shown name, value)} for the constants the file can name."""
    scope = {}
    by_path = dict((p["path"], p) for p in pkgs.values())
    own = pkgs.get(os.path.dirname(rel))
    if own:
        for ident, (_, _, value) in own["consts"].items():
            scope[ident] = (ident, value)
    for alias, paths in go_imports(text).items():
        for path in paths:
            p = by_path.get(path)
            if not p:
                continue
            exported = dict((k, v) for k, v in p["consts"].items() if k[:1].isupper())
            local = alias or p["name"] or path.rsplit("/", 1)[-1]
            for ident, (_, _, value) in exported.items():
                if alias == ".":
                    scope.setdefault(ident, (ident, value))
                elif alias != "_":
                    scope[local + "." + ident] = (local + "." + ident, value)
    return scope


def go_substitute(code, scope, only=None, blank=False):
    """code with the named constants replaced by their literals (outside
    literals); blank=True also empties the line's own literals. Returns the
    new code and the tokens replaced."""
    used = []

    def repl(m):
        tok = m.group(0)
        if tok not in scope or (only is not None and tok != only):
            return tok
        used.append(tok)
        return '"%s"' % scope[tok][1]
    out, pos = [], 0
    ident_re = re.compile(r'(?<![\w.])[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)?')
    for m in GO_TOKEN_RE.finditer(code):
        out.append(ident_re.sub(repl, code[pos:m.start()]))
        out.append('""' if blank and m.group(0)[0] != "'" else m.group(0))
        pos = m.end()
    out.append(ident_re.sub(repl, code[pos:]))
    return "".join(out), used


def go_module(repo):
    m = re.search(r'^module\s+(\S+)', repo.cur_text("go.mod") or "", re.M)
    return m.group(1) if m else ""


def check_name_keyed(repo, f):
    names = slice_names(repo)
    pkgs = None
    for top in INVENTORY_DIRS:
        for rel in repo.cur_files(top):
            if is_test_source(rel) or not re.search(r"\.(go|cpp|cc|h|hpp)$", rel):
                continue
            text = repo.cur_text(rel) or ""
            scope, decl_sites = {}, set()
            if rel.endswith(".go"):
                if pkgs is None:
                    pkgs = go_packages(repo, go_module(repo))
                scope = go_scope(rel, text, pkgs)
                decl_sites = set(ln for p in pkgs.values() for r, ln, _ in p["consts"].values() if r == rel)
            for i, line in enumerate(text.splitlines(), 1):
                s = line.strip()
                if s.startswith("//") or s.startswith("*") or s.startswith("/*"):
                    continue
                code = strip_line_comment(line)
                hit = name_keyed_code(code, names)
                held = []
                if scope and i not in decl_sites:
                    blanked, used = go_substitute(code, scope, blank=True)
                    if used and name_keyed_code(blanked, names):
                        for tok in sorted(set(used)):
                            one, _ = go_substitute(code, scope, only=tok, blank=True)
                            if name_keyed_code(one, names):
                                held.append('%s = "%s"' % scope[tok])
                if held:
                    f.loose("g", rel, i, "%s [held: %s]" % (s, "; ".join(held)))
                elif hit:
                    f.loose("g", rel, i, s)


# (h) docs/misra/own-findings.json
GATES_WITHOUT_ACCOUNT = "docs/gates-without-account.json"


def check_own_findings(repo, f):
    rel = "docs/misra/own-findings.json"
    check_shrinking(f, rel, entry_counts(load_json(repo.base_text(rel))), repo.cur_text(rel))
    # Until CP 9.13i a list named the gates that could pass without an account.
    rel = GATES_WITHOUT_ACCOUNT
    if repo.cur_bytes(rel) is not None:
        f.loose("h", rel, 0, "a list of gates that may pass without an account")
    elif rel in repo.base_files or repo.git("rev-list", "-1", "--full-history", repo.base + "..HEAD", "--", rel):
        f.loose("h", rel, 0, "gone")


def entry_counts(doc):
    c = collections.Counter()
    if isinstance(doc, dict):
        for e in doc.get("entries", []) or []:
            if isinstance(e, dict):
                c[tuple(v if isinstance(v, str) else json.dumps(v, sort_keys=True)
                        for v in (e.get("guideline", ""), e.get("file", ""), e.get("note", "")))] += 1
    return c


def check_shrinking(f, rel, b, ctext):
    cur = load_json(ctext)
    if cur == "UNPARSEABLE":
        f.loose("h", rel, 0, "%s unparseable" % rel.rsplit("/", 1)[-1])
        return
    c = entry_counts(cur)
    for key in sorted(set(b) | set(c)):
        g, fl, note = key
        ln = line_of(ctext, '"file": "%s"' % fl)
        for k in range(b[key] + 1, c[key] + 1):
            f.loose("h", rel, ln, "%s %s (%s) #%d" % (g, fl, note, k))
        for k in range(c[key] + 1, b[key] + 1):
            f.tight("h", rel, ln, "%s %s (%s) #%d" % (g, fl, note, k))


# (i) verdict constants
CONST_NAME_RE = re.compile(r"(?i)(ratio|threshold|ceiling|budget|timeout|limit|max|min)")
LOWER_IS_LOOSE_RE = re.compile(r"(?i)(min|ratio)")
HIGHER_IS_LOOSE_RE = re.compile(r"(?i)(max|ceiling|noise|limit|budget|timeout|threshold)")
DECL_RE = re.compile(r"^\s*(?:(?:const|var)\s+)?([A-Za-z_]\w*)\s*(?:[\w.*\[\]]+\s*)?=\s*(.+?)\s*$")
TIME_UNITS = {"time.Nanosecond": "1", "time.Microsecond": "1000", "time.Millisecond": "1000000",
              "time.Second": "1000000000", "time.Minute": "60000000000",
              "time.Hour": "3600000000000"}


def eval_const(expr):
    e = expr
    for unit, val in TIME_UNITS.items():
        e = e.replace(unit, "(%s)" % val)
    e = re.sub(r"\b(?:time\.Duration|int64|int|uint64|uint32|float64)\(", "(", e)
    e = re.sub(r"(?<=\d)_(?=\d)", "", e)
    try:
        tree = ast.parse(e, mode="eval")
    except SyntaxError:
        return None

    def ev(n):
        if isinstance(n, ast.Expression):
            return ev(n.body)
        if isinstance(n, ast.Constant) and isinstance(n.value, (int, float)) and not isinstance(n.value, bool):
            return n.value
        if isinstance(n, ast.UnaryOp) and isinstance(n.op, (ast.USub, ast.UAdd)):
            v = ev(n.operand)
            return -v if isinstance(n.op, ast.USub) else v
        if isinstance(n, ast.BinOp):
            a, b = ev(n.left), ev(n.right)
            ops = {ast.Add: lambda: a + b, ast.Sub: lambda: a - b, ast.Mult: lambda: a * b,
                   ast.Div: lambda: a / b, ast.FloorDiv: lambda: a // b,
                   ast.LShift: lambda: a << b, ast.RShift: lambda: a >> b}
            if type(n.op) in ops:
                return ops[type(n.op)]()
        raise ValueError("not constant")
    try:
        return ev(tree)
    except (ValueError, TypeError, ZeroDivisionError, OverflowError):
        return None


def go_consts(text):
    out = {}
    block = False
    lines = text.splitlines()
    for i, line in enumerate(lines, 1):
        code = strip_line_comment(line).rstrip()
        if re.match(r"^(const|var)\s*\($", code):
            block = True
            continue
        if block and code.startswith(")"):
            block = False
            continue
        if not block and not re.match(r"^(const|var)\s", code):
            continue
        m = DECL_RE.match(code)
        if m and CONST_NAME_RE.search(m.group(1)):
            expr, j = m.group(2), i
            # A value continued on the next lines: a trailing operator or an
            # open parenthesis joins them (gofmt breaks after the operator).
            while j < len(lines) and (re.search(r"[-+*/%&|^<>(,]$", expr.rstrip())
                                      or expr.count("(") > expr.count(")")):
                expr += " " + strip_line_comment(lines[j]).strip()
                j += 1
            out.setdefault(m.group(1), (i, norm(expr)))
    return out


def check_constants(repo, f):
    def collect(which):
        found = {}
        for top in CONST_DIRS:
            files = repo.base_files_under(top) if which == "base" else repo.cur_files(top)
            read = repo.base_text if which == "base" else repo.cur_text
            for rel in files:
                if not rel.endswith(".go") or is_test_source(rel):
                    continue
                pkg = os.path.dirname(rel)
                for name, (ln, expr) in go_consts(read(rel) or "").items():
                    found.setdefault((pkg, name), (rel, ln, expr))
        return found
    base, cur = collect("base"), collect("cur")
    for key, (brel, bln, bexpr) in sorted(base.items()):
        pkg, name = key
        if key not in cur:
            f.loose("i", brel, bln, "%s removed (was %s)" % (name, bexpr))
            continue
        crel, cln, cexpr = cur[key]
        if cexpr == bexpr:
            continue
        bv, cv = eval_const(bexpr), eval_const(cexpr)
        detail = "%s %s -> %s" % (name, bexpr, cexpr)
        if bv is None or cv is None:
            f.loose("i", crel, cln, detail + " (not evaluable)")
            continue
        lower_loose = bool(LOWER_IS_LOOSE_RE.search(name)) and not HIGHER_IS_LOOSE_RE.search(name)
        if cv == bv:
            continue
        if (cv < bv) == lower_loose:
            f.loose("i", crel, cln, detail)
        else:
            f.tight("i", crel, cln, detail)


# (k) the guard itself
def check_guard(repo, f):
    for rel in GUARD_FILES:
        b, c = repo.base_bytes(rel), repo.cur_bytes(rel)
        if b == c and (c is not None or rel not in repo.head_files()):
            continue
        if c is None:
            f.loose("k", rel, 0, "deleted")
        else:
            f.loose("k", rel, 0, "sha256=%s" % hashlib.sha256(c).hexdigest())
    check_makefile(repo, f)
    check_affected(repo, f)
    check_dropped_codes(repo, f)
    check_lost_failures(repo, f)


def make_targets(text):
    # Target -> its lines (prerequisites, then the recipe); "" holds the variables and
    # everything else outside a rule. Comments of the file are no part of it.
    out, at = {"": []}, [""]
    for line in text.replace("\\\n", " \\ ").splitlines():
        if not line.strip() or line.startswith("#"):
            continue
        m = re.match(r"([A-Za-z0-9][\w./ -]*?)\s*:(?![:=])(.*)$", line)
        if line.startswith("\t"):
            for name in at:
                out[name].append(norm(line))
        elif m:
            at = m.group(1).split()
            for name in at:
                out.setdefault(name, []).append(": " + norm(m.group(2)))
        else:
            at = [""]
            out[""].append(norm(line))
    return out


def same_line(was, now):
    # Another core in a list of cores, or another name of .PHONY, is no other line.
    # A prerequisite is one: it could be a target of its own that does anything.
    if was == now:
        return True
    a, b = was.split(), now.split()
    if a[:1] == [".PHONY:"]:
        return [w for w in b if w in a] == a
    a, b = ([re.sub(r"(?<=\w);$", " ;", w) for w in x] for x in (a, b))
    a, b = " ".join(a).split(), " ".join(b).split()
    core = re.compile(r"t_[a-z0-9_]+").fullmatch
    left = [w for i, w in enumerate(b) if w in a or not core(w) or not any(map(core, b[max(i - 1, 0):i] + b[i + 1:i + 2]))]
    return left == a and not was.startswith(": ")


def check_makefile(repo, f):
    text = repo.cur_text(MAKEFILE_REL)
    now = make_targets(text or "")
    for old in repo.before(MAKEFILE_REL):
        for name, was in sorted(make_targets(old).items()):
            what = "target %s" % name if name else "outside the targets"
            got = now.get(name)
            if got is None:
                f.loose_once("k", MAKEFILE_REL, 0, what + " removed")
            elif len(got) != len(was) or not all(map(same_line, was, got)):
                f.loose_once("k", MAKEFILE_REL, line_of(text, name + ":") if name else 0, "%s sha256=%s" % (
                    what, hashlib.sha256("\n".join(got).encode("utf-8")).hexdigest()))


def affected_rules(text):
    doc = load_json(text)
    if not isinstance(doc, dict) or not isinstance(doc.get("rules"), list):
        return None

    def compiled(globs):
        # As Glob of internal/e2e/affected/affected.go: "**" any folders, "*" within one.
        out = []
        for g in globs or []:
            rx = ""
            for part in re.split(r"(\*\*/|\*\*|\*|\?)", g):
                rx += {"**/": "(?:.*/)?", "**": ".*", "*": "[^/]*", "?": "[^/]"}.get(part, re.escape(part))
            out.append(rx)
        return re.compile("(?:%s)$" % "|".join(out)) if out else None
    return [(compiled(r.get("paths")), compiled(r.get("except")), r) for r in doc["rules"] if isinstance(r, dict)]


def affected_by(rules, rel):
    # The tests that a change of rel selects; None is the whole suite.
    tests, covered = set(), False
    for paths, but, r in rules:
        if paths and paths.match(rel) and not (but and but.match(rel)):
            covered = True
            if r.get("all"):
                return None
            tests.update(r.get("tests") or [])
    return tests if covered else None


def check_affected(repo, f):
    # Over the files of the base and of HEAD. A rule for a new file is no loss: each
    # new fixture has one, and until then a change of it selects the whole suite.
    now = affected_rules(repo.cur_text(AFFECTED_REL))
    for ref, files in (("base", repo.base_files), ("HEAD", repo.head_files())):
        if AFFECTED_REL not in files:
            continue
        was = affected_rules(repo.base_text(AFFECTED_REL) if ref == "base" else
                             (repo.bytes_at("HEAD", AFFECTED_REL) or b"").decode("utf-8", "replace"))
        if now is None or was is None:
            if now is None:
                f.loose_once("k", AFFECTED_REL, 0, "removed or unparseable")
            continue
        lost = []
        for rel in sorted(files):
            a, b = affected_by(was, rel), affected_by(now, rel)
            if b is not None and (a is None or a - b):
                lost.append("%s: %s" % (rel, "the whole suite" if a is None else " ".join(sorted(a - b))))
        if lost:
            f.loose_once("k", AFFECTED_REL, 0, "%d path(s) select fewer tests, sha256=%s, the first %s" % (
                len(lost), hashlib.sha256("\n".join(lost).encode("utf-8")).hexdigest(), lost[0]))


DROPS_CODE_RE = re.compile(r"\|\|\s*(?:true|:|return 0)\s*(?:[;)}\"'`]|$)|\|\|\s*(?:echo|printf|cat|head|tail)\b(?:[^;&|{}]|[<>]&)*$|"
                           r"\|\|\s*\{(?!.*\b(?:exit|return|false|break|continue|\w+=))[^{}]*\}|\bset\s+\+[a-z]*e|\bset\s+\+o\s+(?:errexit|pipefail)|"
                           r"\bexit\s+0\b|\bif\s+(?:!\s+)?(?:false|False|true|True)\b")


# What makes a script end with a failure: a number other than 0, or a variable.
FAILS_RE = re.compile(r"\b(?:exit|return)\s+(?:[1-9]|\"?\$)|\b(?:bad|rc|status|failed|fail)\s*=\s*(?:[1-9]|\$\?|True)|"
                      r"\braise\s|\bsys\.exit\((?!0\))|\bset\s+-[a-z]*e")


def check_lost_failures(repo, f):
    # Fewer places that can fail: a check that was taken out, or that only talks now.
    count = lambda text: sum(len(FAILS_RE.findall(x)) for x in text.splitlines() if not x.lstrip().startswith("#"))
    for rel in sorted(repo.base_files | repo.head_files()):
        text = repo.cur_text(rel)
        if text is None or rel in GUARD_FILES or not re.fullmatch(r"scripts/[^/]+\.(?:sh|py)", rel):
            continue
        had = max(map(count, repo.before(rel)), default=0)
        if count(text) < had:
            f.loose_once("k", rel, 0, "%d places that end with a failure, of %d" % (count(text), had))


def check_dropped_codes(repo, f):
    def drops(text):
        return collections.Counter(norm(x) for x in text.splitlines()
                                   if DROPS_CODE_RE.search(x) and not x.lstrip().startswith("#"))
    for rel in sorted(repo.base_files | repo.head_files()):
        if not re.fullmatch(r"scripts/(?!test-)[^/]+\.(?:sh|py)", rel) or rel in GUARD_FILES:
            continue
        text = repo.cur_text(rel)
        if text is None:
            continue  # its callers are the Makefile and the files above
        # A new script is read from the commit on that has it: what calls it changed too.
        for old in repo.before(rel):
            for line in sorted((drops(text) - drops(old)).elements()):
                f.loose_once("k", rel, line_of(text, line), "new line drops an exit code: " + line)


# (l) plan tables and budgets (CP 8.21c, Andrew 2026-12-17)
BUG_CLASSES_REL = "docs/bug-classes.json"
ASM_BUDGET_REL = "docs/asm-budget.json"
ASM_BUDGET_COUNTS = (("hand_written", "files"), ("hand_written", "lines"),
                     ("generated", "files"), ("generated", "lines"))


def plan_doc(repo, f, rel):
    # (base, cur, cur_text) as dicts, or None after reporting the file lost.
    btext, ctext = repo.base_text(rel), repo.cur_text(rel)
    base, cur = load_json(btext), load_json(ctext)
    if base is None and cur is None:
        return None
    if cur == "UNPARSEABLE" or (cur is None and base is not None) or \
            (cur is not None and not isinstance(cur, dict)):
        f.loose("l", rel, 0, "%s %s" % (rel.rsplit("/", 1)[-1], "removed" if cur is None else "unparseable"))
        return None
    if not isinstance(base, dict):
        base = {}
    return base, cur, ctext


def check_bug_classes(repo, f):
    rel = BUG_CLASSES_REL
    got = plan_doc(repo, f, rel)
    if got is None:
        return
    base, cur, ctext = got

    def classes(doc):
        out = {}
        for c in doc.get("classes", []) or []:
            if isinstance(c, dict) and isinstance(c.get("id"), str):
                out[c["id"]] = c
        return out

    def catchers(c):
        return set(str(x.get("item")) for x in c.get("catchers", []) or [] if isinstance(x, dict))

    def canon(v):
        return json.dumps(v, sort_keys=True)

    bcl, ccl = classes(base), classes(cur)
    for cid, b in sorted(bcl.items()):
        ln = line_of(ctext, '"id": "%s"' % cid)
        c = ccl.get(cid)
        if c is None:
            f.loose("l", rel, 0, "class %s removed" % cid)
            continue
        for item in sorted(catchers(b) - catchers(c)):
            f.loose("l", rel, ln, "class %s catcher %s removed" % (cid, item))
        for item in sorted(catchers(c) - catchers(b)):
            f.tight("l", rel, ln, "class %s catcher %s added" % (cid, item))
        be, ce = b.get("exception"), c.get("exception")
        if ce is not None and be is None:
            f.loose("l", rel, ln, "class %s new exception %s" % (cid, canon(ce)))
        elif ce is not None and canon(ce) != canon(be):
            f.loose("l", rel, ln, "class %s exception changed to %s" % (cid, canon(ce)))
        elif ce is None and be is not None:
            f.tight("l", rel, ln, "class %s exception removed" % cid)
    for cid, c in sorted(ccl.items()):
        if cid in bcl:
            continue
        ln = line_of(ctext, '"id": "%s"' % cid)
        if c.get("exception") is not None:
            f.loose("l", rel, ln, "class %s new exception %s" % (cid, canon(c.get("exception"))))
        else:
            f.tight("l", rel, ln, "class %s added" % cid)

    def strings(doc, field, key=None):
        out = set()
        for x in doc.get(field, []) or []:
            if key is None and isinstance(x, str):
                out.add(x)
            elif key is not None and isinstance(x, dict) and isinstance(x.get(key), str):
                out.add(x[key])
        return out

    bm, cm = strings(base, "markers"), strings(cur, "markers")
    for word in sorted(cm - bm):
        f.loose("l", rel, line_of(ctext, json.dumps(word)), "new marker %s" % json.dumps(word))
    for word in sorted(bm - cm):
        f.tight("l", rel, 0, "marker %s removed" % json.dumps(word))
    bs, cs = strings(base, "stale_phrases", "text"), strings(cur, "stale_phrases", "text")
    for text in sorted(bs - cs):
        f.loose("l", rel, 0, "stale phrase %s removed" % json.dumps(text))
    for text in sorted(cs - bs):
        f.tight("l", rel, line_of(ctext, json.dumps(text)), "stale phrase %s added" % json.dumps(text))
    bp, cp = strings(base, "plan_files"), strings(cur, "plan_files")
    for text in sorted(bp - cp):
        f.loose("l", rel, 0, "plan file %s removed" % text)
    for text in sorted(cp - bp):
        f.tight("l", rel, line_of(ctext, json.dumps(text)), "plan file %s added" % text)

    def risks(doc):
        return dict((x["id"], x) for x in doc.get("risks", []) or []
                    if isinstance(x, dict) and isinstance(x.get("id"), str))

    br, cr = risks(base), risks(cur)
    # Both orders: one that this same change turned round says nothing.
    orders = [[x for x in doc.get("releases", []) or [] if isinstance(x, str)] for doc in (base, cur)]
    for rid, b in sorted(br.items()):
        c, ln = cr.get(rid), line_of(ctext, '"id": "%s"' % rid)
        if c is None:
            f.loose("l", rel, 0, "risk %s removed" % rid)
            continue
        if c.get("owner") != b.get("owner"):
            f.loose("l", rel, ln, "risk %s owner %s -> %s" % (rid, b.get("owner"), c.get("owner")))
        was, now = b.get("by"), c.get("by")
        if was != now:
            sooner = all(was in o and now in o and o.index(now) < o.index(was) for o in orders)
            (f.tight if sooner else f.loose)("l", rel, ln, "risk %s by %s -> %s" % (rid, was, now))
    for rid in sorted(set(cr) - set(br)):
        f.tight("l", rel, line_of(ctext, '"id": "%s"' % rid), "risk %s added" % rid)


RUNTIME_SOURCES_REL = "scripts/runtime-sources.txt"


def check_runtime_sources(repo, f):
    # A runtime file that is linted as Tier 0 code stays so (CP 9.13i). One that
    # is gone from the tree needs no line; lint-runtimes.sh holds the two equal.
    texts = [repo.base_text(RUNTIME_SOURCES_REL), repo.cur_text(RUNTIME_SOURCES_REL)]
    base, cur = [set(x[5:].strip() for x in (t or "").splitlines() if x.startswith("lint ")) for t in texts]
    # The first list is where the rule begins; after it a file that is left out
    # needs a signature, also under a new name.
    was, now = [set(x.split()[1] for x in (t or "").splitlines() if x.startswith("other ") and len(x.split()) > 1) for t in texts]
    for path in sorted(now - was if texts[0] is not None else []):
        if path not in base:
            f.loose("l", RUNTIME_SOURCES_REL, 0, "%s is not linted" % path)
    for path in sorted(base - cur):
        if repo.cur_bytes(path) is not None:
            f.loose("l", RUNTIME_SOURCES_REL, 0, "%s is not linted any more" % path)
    for path in sorted(cur - base):
        f.tight("l", RUNTIME_SOURCES_REL, 0, "%s is linted" % path)


RUNTIME_BUDGET_REL = "docs/runtime-size-budget.json"
ASSERT_BASELINE_REL = "docs/bench/assert-baseline.json"
# CP 8.21c: the object-constants baseline has the same text_size shape (lane ->
# core -> slice-code bytes) and the same rules.
OBJ_CONST_BASELINE_REL = "docs/bench/obj-constants-baseline.json"


def whole(v):
    return isinstance(v, int) and not isinstance(v, bool)


def check_runtime_budget(repo, f):
    rel = RUNTIME_BUDGET_REL
    got = plan_doc(repo, f, rel)
    if got is None:
        return
    base, cur, ctext = got
    blanes = base.get("lanes") if isinstance(base.get("lanes"), dict) else {}
    clanes = cur.get("lanes") if isinstance(cur.get("lanes"), dict) else {}
    for lane in sorted(set(blanes) - set(clanes)):
        f.loose("l", rel, 0, "lane %s removed" % lane)
    for lane in sorted(clanes):
        b = blanes.get(lane) if isinstance(blanes.get(lane), dict) else None
        c = clanes[lane] if isinstance(clanes[lane], dict) else {}
        ln = line_of(ctext, '"%s"' % lane)
        for sec in ("text", "rodata", "data", "bss"):
            cv = c.get(sec)
            if not whole(cv) or cv < 0:
                f.loose("l", rel, ln, "lane %s %s missing or not a whole number" % (lane, sec))
                continue
            bv = None if b is None else b.get(sec)
            if not whole(bv):
                # A new budget only narrows: TestSiteAssertGate holds it to
                # the measured size exactly.
                f.tight("l", rel, ln, "lane %s %s new budget %d" % (lane, sec, cv))
            elif cv > bv:
                f.loose("l", rel, ln, "lane %s %s %d -> %d" % (lane, sec, bv, cv))
            elif cv < bv:
                f.tight("l", rel, ln, "lane %s %s %d -> %d" % (lane, sec, bv, cv))


def check_assert_baseline(repo, f, rel=ASSERT_BASELINE_REL):
    got = plan_doc(repo, f, rel)
    if got is None:
        return
    base, cur, ctext = got
    if base.get("schema") != cur.get("schema"):
        # A change of measurement form (CP 8.21c: whole binary -> slice code)
        # cannot be compared row by row, so the change itself needs a signed
        # entry: otherwise a schema bump would hide any raise.
        f.loose("l", rel, 0, "schema %s -> %s (rows not comparable across a change of form)" % (base.get("schema"), cur.get("schema")))
        return
    btab = base.get("text_size") if isinstance(base.get("text_size"), dict) else {}
    ctab = cur.get("text_size") if isinstance(cur.get("text_size"), dict) else {}
    for lane in sorted(set(btab) | set(ctab)):
        brow = btab.get(lane) if isinstance(btab.get(lane), dict) else {}
        crow = ctab.get(lane) if isinstance(ctab.get(lane), dict) else {}
        for core in sorted(set(brow) | set(crow)):
            bv, cv = brow.get(core), crow.get(core)
            name = "text_size %s %s" % (lane, core)
            if core not in crow or not whole(cv):
                f.loose("l", rel, 0, "%s removed or not a whole number" % name)
            elif not whole(bv):
                f.tight("l", rel, 0, "%s new row %d" % (name, cv))
            elif cv > bv:
                f.loose("l", rel, 0, "%s %d -> %d" % (name, bv, cv))
            elif cv < bv:
                f.tight("l", rel, 0, "%s %d -> %d" % (name, bv, cv))


def check_obj_const_baseline(repo, f):
    check_assert_baseline(repo, f, OBJ_CONST_BASELINE_REL)


# (l) docs/core-size.json: every core's own size (CP 9.13g). A row grows freely
# with new code of the core and a reason; the same code, compiled by the same
# compiler, may not grow without a signature. Every table since the base counts,
# so many small steps, a row left out for one commit or a detour over other code
# hide nothing. A new compiler is one group of findings that one entry signs.
CORE_SIZE_REL = "docs/core-size.json"
CORE_SECTIONS = ("text", "rodata", "data", "bss")
CORE_CAUSE_PERCENT = 5
DOS_LANES = ("dos16", "dos32")


class BadTable(Exception):
    pass


def core_table(text):
    # {"compilers": {lane: version}, "cores": {core: {"code", "reason", "lanes": {lane: 4 sizes}}}}
    def unique(pairs):
        out = {}
        for k, v in pairs:
            if k in out:
                raise BadTable("the key %r is there twice" % k)
            out[k] = v
        return out
    try:
        doc = json.loads(text, object_pairs_hook=unique)
    except (ValueError, RecursionError) as exc:
        raise BadTable("not JSON: %s" % exc)
    if not isinstance(doc, dict) or doc.get("schema") != 1 or doc.get("gate") != "L4-size":
        raise BadTable("need schema 1 of the gate L4-size")
    compilers, cores = doc.get("compilers"), doc.get("cores")
    if not isinstance(compilers, dict) or not isinstance(cores, dict):
        raise BadTable("need the objects compilers and cores")
    out = {}
    for name, core in cores.items():
        if not isinstance(core, dict) or not isinstance(core.get("lanes"), dict) \
                or not all(isinstance(core.get(k), str) for k in ("code", "reason")):
            raise BadTable("%s: need code, reason and lanes" % name)
        rows = {}
        for lane, row in core["lanes"].items():
            if not isinstance(row, dict) or set(row) != set(CORE_SECTIONS) \
                    or not all(whole(v) and v >= 0 for v in row.values()):
                raise BadTable("%s %s: need %s as whole numbers" % (name, lane, ", ".join(CORE_SECTIONS)))
            if not isinstance(compilers.get(lane), str) or not compilers[lane].strip():
                raise BadTable("%s: no compiler version" % lane)
            rows[lane] = tuple(row[k] for k in CORE_SECTIONS)
        out[name] = {"code": core["code"], "reason": norm(core["reason"]), "lanes": rows}
    return {"compilers": compilers, "cores": out}


# Growth of unchanged code (CP 9.13i). row: (core, lane, compiler, code); section:
# its place in CORE_SECTIONS; least: the smallest sizes of that code until then;
# before: the sizes the parents had; much: it needs a cause beside a new compiler.
Owed = collections.namedtuple("Owed", "row section least before detail much")


class CoreSizes:
    # What the tables up to a commit say. table: the table as read, or None.
    # codes: {core: digest}. rows: {(core, lane): (compiler, code, sizes)}; a row
    # that is left out stays known. least: {(core, lane, compiler, code): the
    # smallest sizes that code ever had there}. listed: {((core, lane), compiler,
    # code)}: the base's rows and what a listed change of the compiler made of them.
    # owed: {Owed}: the growth of unchanged code that no later commit of this line
    # of history took back.
    def __init__(self, table=None):
        self.table, self.codes, self.rows, self.least, self.listed = table, {}, {}, {}, set()
        self.owed = set()
        if table:
            self.take(dict((name, core["code"]) for name, core in table["cores"].items()))

    def take(self, codes, parents=()):
        self.codes = codes
        for name, core in self.table["cores"].items():
            for lane, sizes in core["lanes"].items():
                row = (self.table["compilers"][lane], codes[name], sizes)
                self.rows[(name, lane)] = row
                if any(p.rows.get((name, lane)) == row for p in parents):
                    continue  # carried along, not measured here
                key = (name, lane) + row[:2]
                self.least[key] = tuple(map(min, self.least.get(key, sizes), sizes))


def core_size_step(parents, table, read, today, said):
    # The sizes after a commit (or in the working tree) with these parents: they
    # hold the growth it owes. said collects the rows a new compiler moved.
    # today: the digests of the working tree.
    new = CoreSizes()
    for p in reversed(parents):
        new.rows.update(p.rows)
        for key, sizes in p.least.items():
            new.least[key] = tuple(map(min, new.least.get(key, sizes), sizes))
        new.listed |= p.listed
        new.owed |= p.owed
    new.table = table
    if table is None:
        return new
    codes = {}
    for name, core in table["cores"].items():
        # A digest that no parent had, and today's code has not, is computed
        # from the commit's own files, not believed.
        same = [p for p in parents if p.table and p.table["cores"].get(name, {}).get("code") == core["code"]]
        codes[name] = same[0].codes[name] if same else core["code"] if core["code"] == today.get(name) \
            else core_code(read, name) or core["code"]
    for name, core in sorted(table["cores"].items()):
        for lane, sizes in sorted(core["lanes"].items()):
            key, version = (name, lane), table["compilers"][lane]
            olds = [p.rows[key] for p in parents if key in p.rows]
            if olds and all(old[0] != version for old in olds):
                said["compilers"].setdefault((lane, olds[0][0], version), set()).add((key, olds[0][2], sizes))
                if (key,) + olds[0][:2] in new.listed and olds[0][1] == codes[name]:
                    new.listed.add((key, version, codes[name]))
            full = key + (version, codes[name])
            here = [x for x in new.owed if x.row == full]
            back = [x for x in here if sizes in x.before]
            if back:  # the row from before the growth, as if that never was
                new.least[full] = tuple(map(min, zip(*(x.least for x in back))))
            new.owed -= set(back + [x for x in here if sizes[x.section] <= x.least[x.section]])
            was = new.least.get(full, sizes)
            before = frozenset(old[2] for old in olds if old[:2] == full[2:])
            for i, (w, n) in enumerate(zip(was, sizes)):
                if n > w:
                    detail = "core size %s %s %s %d -> %d, code %s unchanged" % (
                        name, lane, CORE_SECTIONS[i], w, n, codes[name][:12])
                    new.owed.add(Owed(full, i, was, before, detail, much_larger((w,), (n,))))
    new.take(codes, parents)
    return new


def core_size_history(repo, f, today):
    # (every table since the base, oldest first; the sizes at the base and at
    # HEAD; what new compilers owe). A merge is compared with all its parents. A
    # table that cannot be read says nothing: the rows before it stay known.
    log = repo.git("rev-list", "--reverse", "--topo-order", "--parents", "%s..HEAD" % repo.base).decode()
    commits = [line.split() for line in log.splitlines()]
    head = repo.git("rev-parse", "HEAD").decode().strip()
    known = set(line[0] for line in commits)
    starts = sorted((set(c for line in commits for c in line[1:]) | set([repo.base, head])) - known)
    names = starts + [line[0] for line in commits]
    ask = "".join("%s:%s\n" % (c, CORE_SIZE_REL) for c in names).encode()
    proc = subprocess.run(["git", "-C", repo.root, "cat-file", "--batch-check"], input=ask,
                          stdout=subprocess.PIPE, check=True)
    blob = dict((c, None if line.endswith(" missing") else line.split()[0])
                for c, line in zip(names, proc.stdout.decode().splitlines()))
    read = {None: None}
    for c in names:
        if blob[c] not in read:
            try:
                read[blob[c]] = core_table((repo.bytes_at(c, CORE_SIZE_REL) or b"").decode("utf-8", "replace"))
            except BadTable:
                read[blob[c]] = None
    if blob[repo.base] and not read[blob[repo.base]]:
        f.loose("l", CORE_SIZE_REL, 0, "core-size.json of the base %s cannot be read" % repo.base[:12])
    said = {"compilers": {}}
    at = dict((c, CoreSizes(read[blob[c]])) for c in starts)
    def listed(sizes):
        sizes.listed = set((key,) + row[:2] for key, row in sizes.rows.items())
        return sizes
    base = listed(at[repo.base])
    for c in starts:
        if c != repo.base:
            at[c].least = {}  # older than the base: the base has judged it
    tables = [at[c].table for c in starts if at[c].table]
    for c, *parents in commits:
        if len(parents) == 1 and blob[parents[0]] == blob[c]:
            at[c] = at[parents[0]]
            continue
        at[c] = core_size_step([at[p] for p in parents], read[blob[c]],
                               lambda rel, c=c: repo.bytes_at(c, rel), today, said)
        if at[c].table:
            tables.append(at[c].table)
            if not base.table:
                base = listed(at[c])  # the first table stands for the base's
    return tables, base, at[head], said


def assembler_comment(rel):
    # The sign that starts a comment in an assembly file; None for C.
    if rel.endswith(".asm"):
        return ";"
    if rel.endswith(".S"):
        return "!" if "sparc" in posixpath.basename(rel) else "#"
    return None


def canonical_code(text, comment=None):
    # The Go twin is internal/coresize Canonical; TestGuardComputesTheSameDigest
    # holds the two together.
    words = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_$.\"'"
    operators = "+-*/%<>=!&|^#:?@"
    asm = comment is not None
    text = text.replace("\r\n", "\n").replace("\\\n", "")
    out, last = [], "\n"
    space = newline = directive = False
    line_start, i, n = True, 0, len(text)
    while i < n:
        c = text[i]
        if text.startswith("/*", i):
            end = text.find("*/", i + 2)
            i, space = (n if end < 0 else end + 2), True
            continue
        if text.startswith("//", i) or (c == comment and not directive and not (c == "#" and line_start)):
            end = text.find("\n", i)
            i, space = (n if end < 0 else end), True
            continue
        if c == "\n":
            newline = newline or directive or asm
            space, line_start, directive = True, True, False
            i += 1
            continue
        if c in " \t\r\v\f":
            space = True
            i += 1
            continue
        starts_directive = c == "#" and line_start
        j = i + 1
        if c in "\"'":
            while j < n and text[j] != c and text[j] != "\n":
                j += 2 if text[j] == "\\" and j + 1 < n and text[j + 1] != "\n" else 1
            if j < n and text[j] == c:
                j += 1
        if (newline or starts_directive) and last != "\n":
            out.append("\n")
        elif space and last != "\n" and (directive or asm or (last in words and c in words)
                                         or (last in operators and c in operators)):
            out.append(" ")
        out.append(text[i:j])
        last, i = text[j - 1], j
        space = newline = line_start = False
        directive = directive or starts_directive
    return "".join(out)


def core_code(read, name):
    # The digest of a core's own code (internal/coresize Digest); read gives the
    # bytes of a file of the tree, or None.
    top = "core/%s/" % name
    raw = read(top + "tartarus.json")
    m = load_json(None if raw is None else raw.decode("utf-8", "replace"))
    if not isinstance(m, dict):
        return None
    clean = posixpath.normpath
    try:
        json.dumps(m, ensure_ascii=False).encode()  # half a character is no name
        sources = [clean(s) for s in m.get("sources") or []]
        for g in m.get("generated") or []:
            sources += [clean(o) for o in g.get("outputs") or [] if not o.endswith((".h", ".hpp", ".hh", ".hxx"))]
        when = dict((clean(k), dict(v)) for k, v in (m.get("source_when") or {}).items())
        files, queue = {}, [clean(m.get("header") or ".")] + sources
    except (AttributeError, TypeError, ValueError):
        return None  # no manifest
    while queue:
        rel = queue.pop(0)
        if rel in files or rel == ".":
            continue
        raw = read(top + rel)
        if raw is None:
            return None
        text = canonical_code(raw.decode("latin-1"), assembler_comment(rel))
        files[rel] = text
        for inc in re.findall(r'(?m)^# ?include ?[<"]([^">\n]+)[">]', text):
            inc = inc.encode("latin-1").decode("utf-8", "surrogateescape")
            for at in (clean("./%s/%s" % (posixpath.dirname(rel), inc)), clean(inc)):
                if not at.startswith("../") and read(top + at) is not None:
                    queue.append(at)
                    break
    raw = lambda s: str(s).encode("utf-8", "surrogateescape")
    h = hashlib.sha256()
    for rel in sorted(files, key=raw):
        body = files[rel].encode("latin-1")
        h.update(b"%s\0%d\0" % (raw(rel), len(body)))
        h.update(body)
    for rel in sorted(set(sources) & set(when), key=raw):
        for key in sorted(when[rel], key=raw):
            h.update(b"%s\0%s\0%s\0" % (raw(rel), raw(key), raw(when[rel][key])))
    return h.hexdigest()


def much_larger(was, now):
    return any(n > w and 100 * (n - w) > CORE_CAUSE_PERCENT * w for w, n in zip(was, now))


def check_core_size(repo, f):
    rel = CORE_SIZE_REL
    ctext, cur = repo.cur_text(rel), None
    if ctext is not None:
        try:
            cur = core_table(ctext)
        except BadTable as exc:
            f.problem("BAD TABLE %s: %s" % (rel, exc))
            return
        if os.path.realpath(os.path.join(repo.root, rel)) != os.path.join(os.path.realpath(repo.root), rel):
            f.problem("BAD TABLE %s: a symbolic link; git keeps the link, not the table" % rel)
            return
        if repo.git("check-ignore", rel, check=False):
            f.problem("BAD TABLE %s: git ignores it" % rel)
            return
    cores = sorted(os.path.basename(os.path.dirname(p))
                   for p in glob.glob(os.path.join(glob.escape(repo.root), "core", "*", "tartarus.json")))
    today = dict((name, core_code(repo.cur_bytes, name)) for name in cores) if cur else {}
    before, base, head, said = core_size_history(repo, f, today)
    if cur is None:
        if before:
            f.loose("l", rel, 0, "core-size.json removed")
        return
    now = core_size_step([head], cur, repo.cur_bytes, today, said)
    rows = dict((key, now.rows[key]) for key in CoreSizes(cur).rows)
    show = lambda sizes: "/".join(map(str, sizes))
    line = lambda name: line_of(ctext, '"%s": {' % name)

    # The table must be true of the tree.
    for name in cores:
        core = cur["cores"].get(name, {"lanes": {}})
        for _, lane in sorted(key for key in now.rows if key[0] == name and key[1] not in core["lanes"]):
            # A core has one DOS row, dos16 or dos32: code that never had a row
            # on the one may have it on the other.
            if not (lane in DOS_LANES and any(x in core["lanes"] for x in DOS_LANES)
                    and not any(k[:2] == (name, lane) and k[3] == now.codes[name] for k in now.least)):
                f.loose("l", rel, 0, "core size %s %s removed" % (name, lane))
        if name not in cur["cores"]:
            f.problem("BAD TABLE %s: %s: no entry for the core" % (rel, name))
            continue
        if core["code"] != today[name]:
            f.problem("BAD TABLE %s: %s: code %s is recorded, its files give %s" % (rel, name, core["code"], today[name]))
        if not any(c.isalnum() for c in core["reason"]):
            f.problem("BAD TABLE %s: %s: no reason" % (rel, name))

    # What came by a line of history that did not know the base's rows: another
    # compiler, and what it made of the base's own code.
    for lane, version in cur["compilers"].items():
        was = base.table["compilers"].get(lane, version) if base.table else version
        if was == version:
            continue
        moved = set((key, base.rows[key][2], row[2]) for key, row in rows.items() if key[1] == lane
                    and key in base.rows and base.rows[key][1] == row[1] and base.rows[key][2] != row[2]
                    and (key,) + row[:2] not in now.listed)
        if moved or not any(k[0] == lane and k[2] == version for k in said["compilers"]):
            said["compilers"].setdefault((lane, was, version), set()).update(moved)

    # What this table and every one since the base owe a signature for. A row
    # that is again what it was at the base, and a lane with the base's compiler,
    # owe nothing.
    for detail, key, much in sorted(set((x.detail, x.row[:2], x.much) for x in now.owed)):
        if key in base.rows and rows.get(key) == base.rows[key]:
            continue
        # Growth in a commit after the new compiler's needs its cause as well.
        other = key in rows and key in base.rows and rows[key][0] != base.rows[key][0]
        f.loose("l", rel, line(key[0]), detail, **({"group": detail, "cause": "%s %s" % key} if other and much else {}))
    for (lane, was, version), moved in sorted(said["compilers"].items()):
        if base.table and base.table["compilers"].get(lane) == cur["compilers"].get(lane):
            continue
        group = "%s %s -> %s" % (lane, was, version)
        f.loose("l", rel, line_of(ctext, '"%s":' % lane), "core size compiler " + group, group=group)
        for key, old, new in sorted(moved):
            if old != new:
                f.loose("l", rel, line(key[0]), "core size %s %s %s -> %s" % (key + (show(old), show(new))),
                        group=group, cause="%s %s" % key if much_larger(old, new) else None)

    # New code that grew says why, in words no code before it used.
    for name, core in sorted(cur["cores"].items()):
        mine = dict((key, row) for key, row in rows.items() if key[0] == name)
        if all(base.rows.get(key) == row for key, row in mine.items()):
            continue
        for t in before:
            old = t["cores"].get(name)
            if not old or old["code"] == core["code"] or old["reason"] != core["reason"]:
                continue
            was = CoreSizes(t).rows
            if any(key in was and was[key][0] == row[0] and any(n > w for w, n in zip(was[key][2], row[2]))
                   for key, row in mine.items()):
                f.problem("BAD TABLE %s: %s: grew with new code and gives no reason of its own" % (rel, name))
                break

    if not before:
        f.tight("l", rel, 0, "core-size.json new, %d cores, %d rows" % (len(cur["cores"]), len(rows)))
        return
    first = CoreSizes(before[0]).rows
    for key in sorted(rows):
        if key not in first:
            f.tight("l", rel, line(key[0]), "core size %s %s new row %s" % (key + (show(rows[key][2]),)))
        elif rows[key][0] == first[key][0] and rows[key][2] != first[key][2] \
                and all(n <= w for w, n in zip(first[key][2], rows[key][2])):
            f.tight("l", rel, line(key[0]), "core size %s %s %s -> %s"
                    % (key + (show(first[key][2]), show(rows[key][2]))))


def check_asm_budget(repo, f):
    rel = ASM_BUDGET_REL
    got = plan_doc(repo, f, rel)
    if got is None:
        return
    base, cur, ctext = got
    for part, field in ASM_BUDGET_COUNTS:
        bv = (base.get(part) or {}).get(field) if isinstance(base.get(part), dict) else None
        cv = (cur.get(part) or {}).get(field) if isinstance(cur.get(part), dict) else None
        name = "%s.%s" % (part, field)
        ok_b = isinstance(bv, int) and not isinstance(bv, bool)
        ok_c = isinstance(cv, int) and not isinstance(cv, bool)
        if not ok_c:
            f.loose("l", rel, 0, "%s missing or not a whole number" % name)
        elif not ok_b:
            # A new budget only narrows: asm-inventory.sh holds it to the
            # measured count exactly.
            f.tight("l", rel, 0, "%s new budget %d" % (name, cv))
        elif cv > bv:
            f.loose("l", rel, 0, "%s %d -> %d" % (name, bv, cv))
        elif cv < bv:
            f.tight("l", rel, 0, "%s %d -> %d" % (name, bv, cv))


# Ledger
ITEM_RE = re.compile(r"^(\S+?):(\d+) (.+)$")


def canonical(entry):
    body = dict((k, v) for k, v in entry.items() if k != "signature")
    return (json.dumps(body, sort_keys=True, separators=(",", ":"), ensure_ascii=True) + "\n").encode("ascii")


def key_fingerprints(text):
    fps = []
    for line in (text or "").splitlines():
        parts = line.split()
        if len(parts) >= 3 and not line.lstrip().startswith("#"):
            for i, p in enumerate(parts[1:], 1):
                if p.startswith("ssh-") or p.startswith("ecdsa-") or p.startswith("sk-"):
                    if i + 1 < len(parts):
                        try:
                            blob = base64.b64decode(parts[i + 1], validate=True)
                        except ValueError:
                            continue
                        fp = base64.b64encode(hashlib.sha256(blob).digest()).decode().rstrip("=")
                        fps.append("SHA256:" + fp)
                    break
    return fps


def verify_signature(signers_path, entry, tmpdir):
    data = os.path.join(tmpdir, "data")
    sig = os.path.join(tmpdir, "sig")
    try:
        armored = (entry["signature"].rstrip("\n") + "\n").encode("ascii")
        body = canonical(entry)
    except (UnicodeEncodeError, TypeError, ValueError):
        return False
    with open(data, "wb") as fh:
        fh.write(body)
    with open(sig, "wb") as fh:
        fh.write(armored)
    with open(data, "rb") as stdin:
        proc = subprocess.run(["ssh-keygen", "-Y", "verify", "-f", signers_path, "-I", PRINCIPAL,
                               "-n", NAMESPACE, "-s", sig], stdin=stdin,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    return proc.returncode == 0


def cover_group(items, pool, causes, problems):
    # One entry must hold the whole group (CP 9.13g): Andrew signs a new
    # compiler once, with every changed row in front of him.
    want = collections.Counter((x["kind"], x["path"], x["detail"]) for x in items)
    refused = []
    for eid in sorted(set(k[3] for k in pool if pool[k] > 0 and k[:3] in want)):
        out = sorted(k[2] for k in want if pool[k + (eid,)] < want[k])
        blind = sorted(x["cause"] for x in items if x["cause"] and x["cause"] not in causes[eid])
        if out:
            refused.append("REFUSED %s: leaves out %s" % (eid, "; ".join(out)))
        elif blind:
            refused.append("REFUSED %s: no cause for %s, which grew by more than %d%%"
                           % (eid, ", ".join(blind), CORE_CAUSE_PERCENT))
        else:
            for x in items:
                pool[(x["kind"], x["path"], x["detail"], eid)] -= 1
                x["covered_by"] = eid
            return
    problems.extend(refused)


def check_ledger(repo, ledger_path, signers_text, signers_source, problems, today, done, causes):
    pool = collections.Counter()
    valid = []
    entries = []
    if not os.path.exists(ledger_path):
        return pool, valid, entries
    try:
        with open(ledger_path, encoding="utf-8") as fh:
            doc = json.load(fh)
    except (OSError, ValueError) as exc:
        problems.append("BAD LEDGER %s: %s" % (ledger_path, exc))
        return pool, valid, entries
    if not isinstance(doc, dict) or doc.get("schema") != 1 or doc.get("namespace") != NAMESPACE \
            or not isinstance(doc.get("entries"), list):
        problems.append("BAD LEDGER header: need schema 1, namespace %s and an entries list" % NAMESPACE)
        return pool, valid, entries
    seen = set()
    with tempfile.TemporaryDirectory(prefix="strictness-") as tmpdir:
        signers_path = os.path.join(tmpdir, "allowed_signers")
        with open(signers_path, "w", encoding="utf-8") as fh:
            fh.write(signers_text or "")
        for n, e in enumerate(doc["entries"]):
            if not isinstance(e, dict):
                problems.append("BAD LEDGER entry #%d is not an object" % n)
                continue
            eid = e.get("id")
            entries.append(eid)
            bad = []
            if not isinstance(eid, str) or not re.fullmatch(r"L-[0-9]{3}", eid):
                bad.append("id")
            if eid in seen:
                bad.append("duplicate id")
            seen.add(eid)
            if set(e) - ENTRY_FIELDS:
                bad.append("unknown fields %s" % ",".join(sorted(set(e) - ENTRY_FIELDS)))
            for field in ("date", "checkpoint", "what", "reason"):
                if not isinstance(e.get(field), str) or not e.get(field).strip():
                    bad.append(field)
            if isinstance(e.get("date"), str) and not re.fullmatch(r"\d{4}-\d{2}-\d{2}", e["date"]):
                bad.append("date format")
            if e.get("kind") not in list(KINDS):
                bad.append("kind")
            paths = e.get("paths")
            items = []
            if not isinstance(paths, list) or not paths:
                bad.append("paths")
            else:
                for p in paths:
                    m = ITEM_RE.match(p) if isinstance(p, str) else None
                    if not m:
                        bad.append("paths item %r" % (p,))
                    else:
                        items.append((m.group(1), norm(m.group(3))))
            if "expires_after" in e:
                if not isinstance(e.get("expires_after"), str) or not isinstance(e.get("expires_date"), str) \
                        or not re.fullmatch(r"\d{4}-\d{2}-\d{2}", e.get("expires_date", "")):
                    bad.append("expires_after needs expires_date YYYY-MM-DD")
            elif "expires_date" in e and not re.fullmatch(r"\d{4}-\d{2}-\d{2}", str(e["expires_date"])):
                bad.append("expires_date format")
            if "causes" in e and (e.get("kind") != "l" or not isinstance(e["causes"], dict) or not all(
                    isinstance(v, str) and v.strip() for v in e["causes"].values())):
                bad.append("causes")
            if bad:
                problems.append("BAD LEDGER %s: %s" % (eid, "; ".join(bad)))
                continue
            sig = e.get("signature")
            if not isinstance(sig, str) or not sig.strip():
                problems.append("UNSIGNED %s" % eid)
                continue
            if not signers_text or not verify_signature(signers_path, e, tmpdir):
                problems.append("BAD SIGNATURE %s" % eid)
                continue
            expired = False
            if e.get("expires_after") and e["expires_after"] in done:
                expired = True
            if e.get("expires_date") and e["expires_date"] < today:
                expired = True
            if expired:
                problems.append("EXPIRED %s" % eid)
                continue
            valid.append(eid)
            causes[eid] = set(e.get("causes") or {})
            for path, snippet in items:
                pool[(e["kind"], path, snippet, eid)] += 1
    return pool, valid, entries


def base_ledger_ids(repo):
    doc = load_json(repo.base_text(LEDGER_REL))
    if isinstance(doc, dict) and isinstance(doc.get("entries"), list):
        return set(e.get("id") for e in doc["entries"] if isinstance(e, dict))
    return set()


def run_checks(repo):
    f = Findings()
    for check in (check_coverage, check_grp, check_flags, check_registry, check_manifests,
                  check_manifest_lists, check_tests_kept, check_allowed_skips, check_verify_blocks, check_name_keyed, check_own_findings, check_constants,
                  check_guard, check_bug_classes, check_asm_budget, check_runtime_sources, check_runtime_budget,
                  check_assert_baseline, check_obj_const_baseline, check_spent_amendments,
                  check_core_size):
        check(repo, f)
    return f


# What a check cannot do without (CP 9.13i): each pattern is met by at least one
# file that a check has read, else the list it goes over is empty, and it would
# find nothing for ever. The files a check knows by name are here one by one.
INPUTS = (
    ("docs/misra/coverage.json", None), ("docs/misra/grp.json", None), ("docs/misra/own-findings.json", None),
    ("docs/bug-classes.json", None), ("docs/asm-budget.json", None), ("docs/runtime-size-budget.json", None),
    ("docs/bench/assert-baseline.json", None), ("docs/bench/obj-constants-baseline.json", None),
    ("docs/allowed_signers", None), (RUNTIME_SOURCES_REL, None), ("gate sources", r"internal/gates/[^/]+\.go"),
    ("contract sources", r"internal/contract/[^/]+\.go"), ("lint sources", r"tools/tartarus-lint/src/.+"),
    ("manifests", r"(?:core|examples)/.+/tartarus\.json"), ("locks", r".+\.tartarus-lock\.json"),
    ("card files", r"docs/v[^/]+/checkpoints/(?!index).+\.md"),
)


def check_inputs(repo, f):
    # The account of this script: how many files of each input were read.
    named, counted = 0, []
    for what, pattern in INPUTS:
        n = sum(1 for rel in repo.read if (re.fullmatch(pattern, rel) if pattern else rel == what))
        if n == 0:
            f.problem("NOTHING READ %s" % what)
        if pattern:
            counted.append("%s %d" % (what, n))
        else:
            named += n
    return "%d tables, %s" % (named, ", ".join(counted))


def earlier_base(root):
    # On main: the newest commit of a release or a milestone before HEAD, or None
    # when HEAD is the first commit. A name alone is no release, since any clone
    # can hold any tag (CP 9.13i). What counts is an annotated tag at the head of
    # a branch that main merged, "v<X.Y.Z>-m<N>", or at the commit with which main
    # got its VERSION, "v<X.Y.Z>": both were judged by CI against the main of then.
    def git(*args):
        got = subprocess.run(["git", "-C", root] + list(args), stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        return got.stdout.decode("utf-8", "replace").strip() if got.returncode == 0 else ""

    def version(commit):
        return git("show", commit + ":VERSION")
    tags = collections.defaultdict(list)
    for line in git("for-each-ref", "--format=%(objecttype) %(*objectname) %(refname:short)", "refs/tags").splitlines():
        kind, commit, name = line.split(" ", 2)
        if kind == "tag":
            tags[commit].append(name)
    line = [x.split() for x in git("rev-list", "--first-parent", "--parents", "HEAD^").splitlines()]
    for commit, *parents in line:
        for at in [commit] + parents[1:]:
            for name in tags[at]:
                if at != commit and re.fullmatch(r"v\d+\.\d+\.\d+-m\d+", name):
                    return at
                if name == "v" + version(at) and not (parents and version(parents[0]) == version(at)):
                    return at
    if line or git("rev-parse", "--is-shallow-repository") == "true":
        raise Usage("this clone of main has no tag of a release or milestone before HEAD "
                    "to compare with (git fetch --tags --unshallow); pass --base")
    return None


def main():
    default_root = sys.argv[1]
    parser = argparse.ArgumentParser(prog="strictness-check.sh")
    parser.add_argument("--root", default=default_root)
    parser.add_argument("--base")
    parser.add_argument("--ledger")
    parser.add_argument("--allowed-signers", dest="signers")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(sys.argv[2:])

    root = os.path.realpath(args.root)
    if not os.path.isdir(root):
        raise Usage("--root %s is not a directory" % args.root)
    top = subprocess.run(["git", "-C", root, "rev-parse", "--show-toplevel"],
                         stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if top.returncode != 0:
        raise Usage("--root %s is not a git work tree" % args.root)
    root = os.path.realpath(top.stdout.decode().strip())
    base_ref, pin = args.base, None
    if not base_ref:
        mb = subprocess.run(["git", "-C", root, "merge-base", "HEAD", "main"],
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        if mb.returncode != 0:
            raise Usage("no merge-base of HEAD and main; pass --base")
        base_ref = mb.stdout.decode().strip()
        head = subprocess.run(["git", "-C", root, "rev-parse", "HEAD"], stdout=subprocess.PIPE)
        if base_ref == head.stdout.decode().strip():
            pin = base_ref
            base_ref = earlier_base(root) or base_ref
    rp = subprocess.run(["git", "-C", root, "rev-parse", "--verify", "--quiet", base_ref + "^{commit}"],
                        stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if rp.returncode != 0:
        raise Usage("--base %s is not a commit" % base_ref)
    base = rp.stdout.decode().strip()
    repo = pinned = Repo(root, base)
    f = run_checks(repo)
    if pin and pin != base:
        # HEAD counts beside the older base: what main has gained since the
        # tag cannot be taken back unseen, and the signer's key is HEAD's.
        pinned = Repo(root, pin)
        also = run_checks(pinned)
        known = set((x["kind"], x["path"], x["detail"]) for x in f.items if x["status"] == "loosening")
        f.items.extend(x for x in also.items if x["status"] == "loosening"
                       and (x["kind"], x["path"], x["detail"]) not in known)
        f.problems.extend(x for x in also.problems if x not in f.problems)
    repins = []
    check_repins(repo, f, repins)
    read = check_inputs(repo, f)

    ledger_path = args.ledger or os.path.join(root, LEDGER_REL)
    if args.signers:
        try:
            with open(args.signers, encoding="utf-8") as fh:
                signers_text, signers_source = fh.read(), args.signers
        except OSError as exc:
            raise Usage("--allowed-signers: %s" % exc)
    elif pinned.base_text(SIGNERS_REL) is not None:
        signers_text, signers_source = pinned.base_text(SIGNERS_REL), "base"
    else:
        signers_text, signers_source = repo.cur_text(SIGNERS_REL), "tree"
    problems, causes = f.problems, {}
    today = datetime.date.today().isoformat()
    done = all_done_ids(repo) | all_done_ids(pinned)
    pool, valid, entries = check_ledger(repo, ledger_path, signers_text, signers_source,
                                        problems, today, done, causes)

    covered_by = collections.Counter()
    groups = {}
    for item in f.items:
        item["covered_by"] = None
        if "group" in item:
            groups.setdefault(item["group"], []).append(item)
    for _, items in sorted(groups.items()):
        cover_group(items, pool, causes, problems)
    for item in f.items:
        if item["status"] != "loosening" or "group" in item:
            continue
        for key in sorted(k for k in pool if k[:3] == (item["kind"], item["path"], item["detail"])):
            if pool[key] > 0:
                pool[key] -= 1
                item["covered_by"] = key[3]
                covered_by[key[3]] += 1
                break
    uncovered = [x for x in f.items if x["status"] == "loosening" and not x["covered_by"]]
    covered = [x for x in f.items if x["covered_by"]]
    tightened = [x for x in f.items if x["status"] == "tightened"]
    base_ids = base_ledger_ids(repo)
    added = [e for e in entries if isinstance(e, str) and e not in base_ids]
    fps = key_fingerprints(signers_text)
    ok = not uncovered and not problems

    order = lambda x: (x["kind"], x["path"], x["line"], x["detail"])
    if args.json:
        json.dump({
            "root": root, "base": base, "ok": ok,
            "loosening": sorted(uncovered, key=order),
            "covered": sorted(covered, key=order),
            "tightened": sorted(tightened, key=order),
            "problems": problems,
            "read": read,
            "valid_entries": valid,
            "added_ids": added,
            "repins": repins,
            "signers": {"source": signers_source, "fingerprints": fps},
        }, sys.stdout, indent=1, sort_keys=True)
        sys.stdout.write("\n")
    else:
        for x in sorted(uncovered, key=order):
            print("LOOSENING %s %s:%d %s" % (x["kind"], x["path"], x["line"], x["detail"]))
        for x in sorted(tightened, key=order):
            print("TIGHTENED %s %s:%d %s" % (x["kind"], x["path"], x["line"], x["detail"]))
        for p in problems:
            print(p)
        for r in repins:
            print("REPIN %s %s (moved: %s)%s" % (r["slice"], r["path"], ", ".join(r["moved"]),
                                                 "; " + r["note"] if r.get("note") else ""))
        print("READ %s; %d files of the base" % (read, len(repo.base_files)))
        key = "base %s, signer %s from %s" % (base[:10], ",".join(fps) or "none", signers_source)
        if ok and not covered:
            print("OK: no loosening (%s)" % key)
        elif ok:
            print("OK: no unsigned loosening (%d covered by %d signed entries; %s)"
                  % (len(covered), len(set(x["covered_by"] for x in covered)), key))
        else:
            print("FAIL: %d unsigned loosening(s), %d ledger problem(s) (%s)"
                  % (len(uncovered), len(problems), key))
    return 0 if ok else 1


try:
    sys.exit(main())
except Usage as exc:
    sys.stderr.write("strictness-check: %s\n" % exc)
    sys.exit(2)
PY
