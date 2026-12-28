"""scripts/closelib.py (CP 9.19a): what the scripts that close a card share.

1. The reader of the plan. A plan is docs/v<X.Y.Z>/ with a STATE.md or a
   checkpoints/ folder. Its index is checkpoints/index.md: tables with the
   columns ID and Status, wherever those stand; every other column is free. An
   index in another form is refused, never read as "no card". Every script that
   looks for a card asks here, so v0.4.1 teaches one place its form.
2. PAPERWORK: the files that may differ between the tree that card-verify.sh ran
   on and the tree that closes the card. This is the only list of them.
3. The stamp of a verified card, <stamps>/cards/<plan>-<cp>.json:
   scripts/card-verify.sh writes it when a card passed, scripts/checkpoint-close.sh
   refuses a close without one that fits, and scripts/trailing-verify.sh refuses
   to start on a commit that closes a card with another tree. It holds the digest
   of the Verify block, git's id of the tree and the id of the image. A stamp is
   a file of this computer, as the trailing run's are: it stops mistakes and
   short cuts, not somebody who writes one by hand.

The scripts load it with "sys.path.insert(0, <scripts>); import closelib". As a
command (python3 -I scripts/closelib.py <command> [--root <dir>]):
  last-close        "<sha> <cp>": the newest commit on HEAD's first-parent line
                    that closed a card and was not reopened, or nothing. Exit 1
                    and one line on stderr when the plan cannot be read, or when
                    what it finds cannot be the last close (last_close below).
  stamp <cp>        does the stamp of <cp> fit the tree, the block and the image
  commit <sha>      does each card that <sha> closes have a stamp that fits it
  tree, image <name>  the id of the working tree, or of a docker image
Exit 0 yes, 1 no (each reason on stderr), 2 usage. Tests: scripts/test-card-verify.sh,
scripts/test-checkpoint-close.sh and scripts/test-trailing-verify.sh.
"""
import fnmatch
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import time

STATUSES = ("done", "todo", "superseded", "moved")
CP_RE = re.compile(r"[0-9]{1,6}\.[0-9]{1,4}[a-z]?")
PLAN_RE = re.compile(r"docs/(v[0-9]+\.[0-9]+\.[0-9]+)/(?:STATE\.md|checkpoints/.+)")
SELF = "scripts/closelib.py"


class PlanError(Exception):
    """The plan or a stamp cannot be read, or does not say what it must."""


# --- 1. The reader of the plan ---

def split_lf_lines(text):
    if not text:
        return []
    return (text[:-1] if text.endswith("\n") else text).split("\n")


def md_cells(line):
    """(text, start, end) of each cell of a Markdown table row, stripped, with its
    place in the line; "\\|" and a pipe in backticks do not end a cell."""
    at = len(line) - len(line.lstrip())
    end = len(line.rstrip())
    if line[at:at + 1] != "|":
        return []
    if end > at + 1 and line[end - 1] == "|" and line[end - 2] != "\\":
        end -= 1
    cells, start, in_code, i = [], at + 1, False, at + 1
    while i <= end:
        if i == end or (line[i] == "|" and not in_code):
            text = line[start:i]
            lead = len(text) - len(text.lstrip())
            cells.append((text.strip(), start + lead, start + lead + len(text.strip())))
            start = i + 1
        elif line[i] == "`":
            in_code = not in_code
        elif line[i] == "\\" and i + 1 < end:
            i += 1
        i += 1
    return cells


def split_md_row(line):
    return [text for text, _, _ in md_cells(line)]


def plain(cell):
    """A cell without its link, emphasis or code marks."""
    return re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", cell).strip(" *_`")


class Row:
    def __init__(self, line, section, cells):
        self.line, self.section, self.cells = line, section, cells
        self.cp, self.status = plain(self["ID"]), plain(self["Status"])

    def __getitem__(self, column):
        return self.cells.get(column.lower(), ("", 0, 0))[0]

    def with_status(self, text, status):
        """The row's line of text with another status."""
        _, start, end = self.cells["status"]
        return text[:start] + status + text[end:]


def index_rows(text, where, strict=True):
    """The card rows of an index, in order. strict refuses what it cannot read;
    without it (old commits, which nobody can repair) such a row is left out."""
    def bad(n, why):
        if strict:
            raise PlanError("%s:%d: %s" % (where, n, why))

    rows, seen, columns, section = [], {}, None, ""
    lines = split_lf_lines(text)
    for n, line in enumerate(lines, 1):
        if line.startswith("## "):
            columns, section = None, line[3:].strip()
            continue
        if not line.lstrip().startswith("|"):
            columns = None
            continue
        cells = md_cells(line)
        if cells and all(re.fullmatch(r":?-+:?", c[0]) for c in cells):
            continue
        if n < len(lines) and re.fullmatch(r"\s*\|(\s*:?-+:?\s*\|)+\s*", lines[n]):
            columns = [plain(c[0]).lower() for c in cells]
            if "id" not in columns or "status" not in columns:
                columns = []
            continue
        if not columns:
            first = plain(cells[0][0]) if cells else ""
            if CP_RE.fullmatch(first):
                bad(n, "a row of card %s outside a table with the columns ID and Status" % first)
            continue
        if len(cells) == len(columns) + 1 and not cells[-2][0]:
            del cells[-2]  # "| new | | done |", CP 5.12a's row
        if len(cells) != len(columns):
            bad(n, "%d cells under %d columns" % (len(cells), len(columns)))
            continue
        row = Row(n, section, dict(zip(columns, cells)))
        if not CP_RE.fullmatch(row.cp):
            bad(n, "no card id: %r" % row["ID"])
        elif row.status not in STATUSES:
            bad(n, "CP %s has the unknown status %r (known: %s)" % (row.cp, row["Status"], ", ".join(STATUSES)))
        elif row.cp in seen:
            bad(n, "CP %s stands in line %d too" % (row.cp, seen[row.cp]))
        else:
            seen[row.cp] = n
            rows.append(row)
    if strict and not rows:
        raise PlanError("%s: no table with the columns ID and Status (another form of the index: "
                        "teach it to index_rows in %s)" % (where, SELF))
    return rows


def index_rel(plan):
    return "docs/%s/checkpoints/index.md" % plan


def state_rel(plan):
    return "docs/%s/STATE.md" % plan


def cards_rel(plan, cp):
    return "docs/%s/checkpoints/M%s.md" % (plan, cp.split(".")[0])


def version_key(plan):
    return tuple(int(x) for x in plan[1:].split("."))


def plans(root):
    """The plans of a working tree, oldest first."""
    found = set()
    docs = os.path.join(root, "docs")
    for name in os.listdir(docs) if os.path.isdir(docs) else ():
        if re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", name) and (
                os.path.lexists(os.path.join(docs, name, "STATE.md"))
                or os.path.lexists(os.path.join(docs, name, "checkpoints"))):
            found.add(name)
    return sorted(found, key=version_key)


def read(root, rel):
    path = os.path.join(os.path.realpath(root), rel)
    if os.path.realpath(path) != path:
        raise PlanError("%s is a symbolic link, or lies behind one" % rel)
    try:
        with open(os.path.join(root, rel), encoding="utf-8", newline="") as fh:
            return fh.read()
    except (OSError, UnicodeDecodeError) as exc:
        raise PlanError("cannot read %s: %s" % (rel, getattr(exc, "strerror", None) or exc))


def current_plan(root):
    """The plan that is worked on: the oldest with a card to do, else the newest."""
    all_plans = plans(root)
    if not all_plans:
        raise PlanError("no plan: no docs/v<X.Y.Z>/ with a STATE.md or checkpoints/")
    for plan in all_plans:
        if any(r.status == "todo" for r in index_rows(read(root, index_rel(plan)), index_rel(plan))):
            return plan
    return all_plans[-1]


def plan_of(root, cp):
    """The plan that has the card. Of two plans that have the id, the one that has it
    to do; when both closed it, the newer one (it is verified again, or reopened)."""
    have = {}
    for plan in plans(root):
        for r in index_rows(read(root, index_rel(plan)), index_rel(plan)):
            if r.cp == cp:
                have[plan] = r.status
    if not have:
        raise PlanError("no index of a plan has the card %s" % cp)
    open_plans = [p for p, status in have.items() if status == "todo"]
    if len(open_plans) > 1:
        raise PlanError("CP %s stands in %s, and %d of them have it to do" % (cp, " and ".join(have), len(open_plans)))
    return open_plans[0] if open_plans else max(have, key=version_key)


def card_plan(root, cp):
    """plan_of, but a repository with one plan needs no index to choose it."""
    all_plans = plans(root)
    if not all_plans:
        raise PlanError("no plan: no docs/v<X.Y.Z>/ with a STATE.md or checkpoints/")
    return all_plans[0] if len(all_plans) == 1 else plan_of(root, cp)


FENCE_OPEN_RE = re.compile(r"^(`{3,}|~{3,})(.*)$")
CARD_HEADING_RE = re.compile(r"^### CP ([0-9]{1,6}\.[0-9]{1,4}[a-z]?):(?:\s|$)")


def outside_fences(lines, start, end):
    """(index, line, fence) for each line outside a fenced block; fence is
    (language, first index, lines) at the line that ends a block, else None."""
    mark, lang, first = "", "", 0
    for idx in range(start, end):
        line = lines[idx]
        if mark:
            stripped = line.rstrip(" \t")
            if len(stripped) >= len(mark) and set(stripped) == {mark[0]}:
                yield idx, line, (lang, first, lines[first:idx])
                mark = ""
            continue
        m = FENCE_OPEN_RE.match(line)
        if m:
            mark, lang, first = m.group(1), m.group(2).strip(), idx + 1
            continue
        yield idx, line, None
    if mark:
        yield end, None, None


def verify_block(text, cp, where):
    """(number of its first line, lines) of the one bash block after a card's
    "**Verify.**"; anything else than exactly one is refused."""
    lines = split_lf_lines(text)
    starts, end = [], len(lines)
    for idx, line, fence in outside_fences(lines, 0, len(lines)):
        if line is None or fence:
            continue
        m = CARD_HEADING_RE.match(line)
        if starts and end == len(lines) and (m or line.startswith(("## ", "# "))):
            end = idx
        if m and m.group(1) == cp:
            starts.append(idx)
    if not starts:
        raise PlanError("no card '### CP %s:' in %s" % (cp, where))
    if len(starts) > 1:
        raise PlanError("duplicate card heading '### CP %s:' (%d matches) in %s" % (cp, len(starts), where))
    heads = [idx for idx, line, fence in outside_fences(lines, starts[0] + 1, end)
             if line is not None and not fence and line.rstrip(" \t") == "**Verify.**"]
    if not heads:
        raise PlanError("missing **Verify.** section (expected a line that is exactly '**Verify.**') in %s" % where)
    if len(heads) > 1:
        raise PlanError("duplicate **Verify.** sections (%d) in %s" % (len(heads), where))
    blocks = []
    for idx, line, fence in outside_fences(lines, heads[0] + 1, end):
        if line is None:
            raise PlanError("unterminated fenced block in **Verify.** in %s" % where)
        if fence:
            blocks.append(fence)
        elif re.match(r"\*\*[A-Z]", line) or line.rstrip(" \t") == "---":
            break
    if len(blocks) != 1:
        raise PlanError("expected 1 fenced bash block after **Verify.**, found %d in %s" % (len(blocks), where))
    lang, first, block = blocks[0]
    if lang != "bash":
        raise PlanError("expected fenced bash block after **Verify.**, found '%s' in %s" % (lang, where))
    return first + 1, block


class Git:
    """Reads commits of one repository; one git process answers all files. With
    scratch (a folder), what it writes goes there and the repository stays as it is."""

    def __init__(self, root, scratch=None):
        self.root = root
        self._batch = None
        self.env = dict(os.environ)
        if scratch:
            objects = os.path.join(scratch, "objects")
            os.mkdir(objects)
            self.env["GIT_ALTERNATE_OBJECT_DIRECTORIES"] = os.path.join(
                os.path.abspath(root), self.run("rev-parse", "--git-path", "objects").rstrip("\n"))
            self.env["GIT_OBJECT_DIRECTORY"] = objects

    def run(self, *args, check=True, env=None, stdin=None):
        p = subprocess.run(["git", "-C", self.root, "-c", "core.quotepath=off"] + list(args), input=stdin,
                           stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=dict(self.env, **env) if env else self.env)
        if p.returncode != 0:
            if not check:
                return None
            raise PlanError("git %s: %s" % (args[0], p.stderr.decode("utf-8", "replace").strip() or "failed"))
        return p.stdout.decode("utf-8", "surrogateescape")

    def text(self, commit, rel):
        if self._batch is None:
            self._batch = subprocess.Popen(["git", "-C", self.root, "cat-file", "--batch"],
                                           stdin=subprocess.PIPE, stdout=subprocess.PIPE, env=self.env)
        self._batch.stdin.write(("%s:%s\n" % (commit, rel)).encode())
        self._batch.stdin.flush()
        head = self._batch.stdout.readline().split()
        if len(head) != 3 or not head[2].isdigit():
            return None
        data = self._batch.stdout.read(int(head[2]) + 1)[:-1]
        return data.decode("utf-8", "replace") if head[1] == b"blob" else None

    def plans(self, commit):
        names = self.run("ls-tree", "-r", "-z", "--name-only", commit, "--", "docs").split("\0")
        found = set(m.group(1) for m in map(PLAN_RE.fullmatch, names) if m)
        return sorted(found, key=version_key)

    def statuses(self, commit, strict=False):
        """{(plan, card): status}, and the plans that have an index."""
        out, have = {}, set()
        for plan in self.plans(commit):
            text = self.text(commit, index_rel(plan))
            if text is None:
                if strict:
                    raise PlanError("docs/%s has a plan and no checkpoints/index.md (another form of the index: "
                                    "teach it to index_rows in %s)" % (plan, SELF))
                continue
            rows = index_rows(text, index_rel(plan), strict)
            if rows:
                have.add(plan)
            for r in rows:
                out[plan, r.cp] = r.status
        return out, have


def closed_between(old, new):
    """The cards closed from one (statuses, plans) to a later one. The rows of
    an index that is itself new are an imported plan, not closes; a card that is
    added and closed in one commit is a close (CP 9.13d)."""
    (before, had), (after, _) = old, new
    return [k for k, st in after.items() if st == "done" and before.get(k) != "done" and k[0] in had]


def last_close(root):
    """(sha, [cards]) of the newest close on HEAD's first-parent line that was
    not reopened, or None when no card was ever closed on it. Refuses an answer
    that cannot be the last close (CP 9.19a): an index of HEAD that it cannot
    read, a STATE.md that names a later close, and no close newer than the last
    tag although a commit since then has the name of a card ("CP <id>: ...") that
    is not one still to do, or no STATE.md says which close was the last."""
    git = Git(root)
    now, _ = git.statuses("HEAD", strict=True)
    commits = git.run("log", "--first-parent", "-s", "--format=%H", "HEAD", "--",
                      ":(glob)docs/*/checkpoints/index.md").split()
    found = None
    newer = git.statuses(commits[0]) if commits else None
    for at, sha in enumerate(commits):
        older = git.statuses(commits[at + 1]) if at + 1 < len(commits) else ({}, set())
        # a card that HEAD has as todo was reopened after this close
        live = [k for k in closed_between(older, newer) if now.get(k, "done") == "done"]
        if live:
            found = sha, live
            break
        newer = older

    named = None
    for plan in reversed(git.plans("HEAD")):
        m = re.search(r"^\|\s*\*\*Current\*\*\s*\|\s*\*\*CP (%s) done\b" % CP_RE.pattern,
                      git.text("HEAD", state_rel(plan)) or "", re.M)
        if m:
            named = plan, m.group(1)
            break
    what = "the last close it finds is CP %s (%s)" % (found[1][0][1], found[0][:12]) if found else "it finds no close"
    # A new plan's STATE.md may name the last card of the plan before.
    if named and (not found or named[1] not in [cp for _, cp in found[1]]):
        raise PlanError("%s says CP %s is done, and in the history of the index %s" % (state_rel(named[0]), named[1], what))
    tag = git.run("describe", "--tags", "--abbrev=0", "--match", "v[0-9]*", "HEAD", check=False)
    if tag and now:
        at = git.run("rev-parse", tag.strip() + "^{commit}").strip()
        if not found or found[0] == at or git.run("merge-base", "--is-ancestor", at, found[0], check=False) is None:
            # A card that HEAD has to do was not missed: it is in work, or reopened.
            to_do = set(cp for (_, cp), status in now.items() if status == "todo")
            cards = [c for c in re.findall(r"^CP %s\b" % CP_RE.pattern, git.run(
                "log", "--first-parent", "-s", "--format=%s", at + "..HEAD"), re.M) if c[3:] not in to_do]
            for plan in git.plans("HEAD"):
                m = re.search(r"^\|\s*\*\*Current\*\*\s*\|\s*\*\*CP (%s) reopened\b" % CP_RE.pattern,
                              git.text("HEAD", state_rel(plan)) or "", re.M)
                named = named or (m and m.group(1) in to_do)
            if cards or not named:
                raise PlanError("no close is newer than the last tag %s, %s: %s" % (tag.strip(), (
                    "and a commit since then is called " + cards[0]) if cards else "and no STATE.md says which was the last", what))
    return found


# --- 2. The paperwork ---

def _own_item(old, new, cp):
    # cp-paperwork.py planitem sets the status of the card's own plan item.
    docs = json.loads(old), json.loads(new)
    for doc in docs:
        for item in doc["items"]:
            if item.get("id") == "card:" + cp:
                item["status"] = ""
    return docs[0] == docs[1]


def _own_addition(old, new, cp):
    # checkpoint-close.sh --image-budget adds what the card added to the image;
    # drift-check.sh holds the sum to the size of the image, byte for byte.
    docs = json.loads(old), json.loads(new)
    for doc in docs:
        doc["additions"] = [a for a in doc.get("additions", []) if a.get("checkpoint") != cp]
    return docs[0] == docs[1]


def _other_blocks(old, new, cp):
    # The card's own text is free (the stamp has the digest of its Verify block),
    # and so is prose; the commands of the other cards in the file stay.
    def blocks(text):
        out, at, lines = {}, "", split_lf_lines(text)
        for _, line, fence in outside_fences(lines, 0, len(lines)):
            m = None if fence or line is None else CARD_HEADING_RE.match(line)
            at = m.group(1) if m else at
            if fence and at != cp:
                out.setdefault(at, []).append(fence[2])
        return out
    now = blocks(new)
    return all(now.get(card) == own for card, own in blocks(old).items())


def paperwork(plan, cp):
    """{path: None, or whether only what the paperwork writes has changed in it}."""
    return {
        state_rel(plan): None,
        index_rel(plan): None,
        cards_rel(plan, cp): _other_blocks,
        "docs/path.md": None,          # generated (scripts/plan-coherence.sh --write-md)
        "docs/bug-classes.md": None,   # generated, the same
        "docs/bug-classes.json": _own_item,
        "docs/loosening-ledger.json": None,
        "docker/image-budget.json": _own_addition,
    }


# --- 3. The stamp of a verified card ---

def stamp_dir():
    base = os.environ.get("TARTARUS_STAMP_DIR") or os.path.join(
        os.path.expanduser("~"), ".cache", "tartarus", "verify-stamps")
    return os.path.join(os.path.abspath(base), "cards")


def stamp_path(plan, cp):
    return os.path.join(stamp_dir(), "%s-%s.json" % (plan, cp))


def tree_id(root, git=None):
    """Git's id of the working tree as a commit of everything would have it:
    tracked and new files, without the ignored ones. It starts from an empty
    index of its own, so nothing that the repository's index says about a file
    ("unchanged", "skip") is believed, and that index stays as it is."""
    git = git or Git(root)
    if git.run("rev-parse", "--show-toplevel").rstrip("\n") != os.path.realpath(root):
        raise PlanError("%s is not the top of a git work tree" % root)
    names = git.run("ls-files", "-z", "--cached", "--others", "--exclude-standard").split("\0")
    here = sorted(set(n for n in names if n and os.path.lexists(os.path.join(root, n))))
    top = os.path.realpath(root) + os.sep
    for name in here:
        # git keeps a pointer only, so a change behind it would go unseen
        path = os.path.join(root, name)
        if name.endswith("/") or (os.path.isdir(path) and not os.path.islink(path)):
            raise PlanError("%s is a git repository of its own" % name)
        if os.path.islink(path) and not os.path.realpath(path).startswith(top):
            raise PlanError("refusing symlink that leaves the repository: %s" % name)
    with tempfile.TemporaryDirectory(prefix="tartarus-tree.") as tmp:
        env = {"GIT_INDEX_FILE": os.path.join(tmp, "index")}
        git.run("update-index", "--add", "-z", "--stdin", env=env,
                stdin="\0".join(here).encode("utf-8", "surrogateescape") + b"\0")
        return git.run("write-tree", env=env).strip()


# What git ignores and a commit may lack: what builds and checks write, and the
# notes that .gitignore keeps out by name. Anything else that git ignores is
# missing from the commit, and a check may need it.
BUILT = ("bin", "build", ".tartarus", "tools/tartarus-lint/build")
MAY_BE_IGNORED = ("assert_sites.json", ".tartarus-state.json", ".tartarus-ratchet.json", "misra-texts*",
                  "*.misra-notes.json")


def left_out(root):
    """The files that git ignores and that no list here allows: no tree id shows them."""
    names = Git(root).run("ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--", ".",
                          *(":(exclude,top)" + d for d in BUILT))
    return [n for n in names.split("\0") if n and
            not any(fnmatch.fnmatchcase(part, pat) for part in n.split("/") for pat in MAY_BE_IGNORED)]


def changed_files(git, old, new, plan, cp):
    """The files that differ between two trees and are no paperwork of the card."""
    out, allowed = [], paperwork(plan, cp)
    raw = git.run("diff-tree", "-r", "-z", "--no-renames", old, new).split("\0")
    for meta, name in zip(raw[::2], raw[1::2]):
        # ":<old mode> <new mode> ...": paperwork stays a plain file
        if name in allowed and meta.split()[1] == "100644":
            try:
                if allowed[name] is None or allowed[name](git.text(old, name), git.text(new, name), cp):
                    continue
            except (TypeError, ValueError, AttributeError, KeyError):
                pass
        out.append(name)
    return out


def some(names):
    return ", ".join(names[:5]) + (" (+%d more)" % (len(names) - 5) if len(names) > 5 else "")


def block_digest(lines):
    return hashlib.sha256("\n".join(lines).encode("utf-8")).hexdigest()


def image_id(name):
    try:
        p = subprocess.run(["docker", "image", "inspect", "--format", "{{.Id}}", name], stdin=subprocess.DEVNULL,
                           stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=60)
    except (OSError, subprocess.TimeoutExpired) as exc:
        raise PlanError("the id of the image %s cannot be read (%s)" % (name, exc))
    if p.returncode != 0 or not p.stdout.strip():
        raise PlanError("the id of the image %s cannot be read (%s)" % (name, p.stderr.strip() or "no answer"))
    return p.stdout.strip()


def drop_stamp(plan, cp):
    try:
        os.unlink(stamp_path(plan, cp))
    except FileNotFoundError:
        pass


def write_stamp(plan, cp, block, tree, image, image_digest, spine):
    path = stamp_path(plan, cp)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = "%s.%d.tmp" % (path, os.getpid())
    with open(tmp, "w", encoding="utf-8") as fh:
        json.dump({"schema": 1, "plan": plan, "cp": cp, "block": block_digest(block), "tree": tree, "image": image,
                   "image_id": image_digest, "spine": spine, "verified": time.strftime("%Y-%m-%dT%H:%M:%S%z")},
                  fh, indent=1)
        fh.write("\n")
        fh.flush()
        os.fsync(fh.fileno())
    os.replace(tmp, path)
    return path


def judge_stamp(git, plan, cp, card_text, tree, with_image):
    """Why the card's stamp does not fit this card text and tree; [] if it does."""
    path, again = stamp_path(plan, cp), "run scripts/card-verify.sh %s" % cp
    try:
        with open(path, encoding="utf-8") as fh:
            stamp = json.load(fh)
        if (stamp["schema"], stamp["plan"], stamp["cp"]) != (1, plan, cp):
            raise ValueError("it is of another card or form")
        block, seen, image, digest = (str(stamp[k]) for k in ("block", "tree", "image", "image_id"))
        if not re.fullmatch(r"[0-9a-f]{40,64}", seen):
            raise ValueError("it names no tree")
    except FileNotFoundError:
        return ["CP %s has no stamp of scripts/card-verify.sh: its Verify block did not pass on this computer; %s" % (cp, again)]
    except (OSError, ValueError, KeyError, TypeError) as exc:
        return ["the stamp %s cannot be read (%s); %s" % (path, exc, again)]
    why = []
    _, lines = verify_block(card_text, cp, cards_rel(plan, cp))
    if block_digest(lines) != block:
        why.append("the Verify block of CP %s is not the one that ran; %s" % (cp, again))
    if git.run("cat-file", "-e", seen + "^{tree}", check=False) is None:
        why.append("the tree that CP %s was verified on is gone from the repository; %s" % (cp, again))
    else:
        files = changed_files(git, seen, tree, plan, cp)
        if files:
            why.append("%d file(s) are not as scripts/card-verify.sh %s saw them: %s; %s" % (len(files), cp, some(files), again))
    if with_image:
        now = image_id(image)
        if now != digest:
            why.append("the image %s is not the one that CP %s was verified with (%s, then %s); %s" % (
                image, cp, now[:19], digest[:19], again))
    return why


def judge_close(root, plan, cp):
    """Why the working tree may not close the card as verified; [] if it may. A card
    that it has closed already and no commit has yet must fit too."""
    with tempfile.TemporaryDirectory(prefix="tartarus-tree.") as tmp:
        git = Git(root, tmp)
        tree, why = tree_id(root, git), []
        head = git.run("rev-parse", "--verify", "-q", "HEAD", check=False)
        also = closed_between(git.statuses("HEAD"), git.statuses(tree)) if head else []
        for p, c in [(plan, cp)] + [k for k in also if k != (plan, cp)]:
            why += judge_stamp(git, p, c, read(root, cards_rel(p, c)), tree, (p, c) == (plan, cp))
        return why


def judge_commit(root, sha):
    """Why a commit that closes cards is not what was verified; [] if it is, if
    it closes none, or if it is from before CP 9.19a. A merge does not close what
    the other line had closed since the two parted."""
    git = Git(root)
    parents = git.run("rev-list", "--parents", "-n", "1", sha).split()[1:]
    if git.run("cat-file", "-e", "%s:%s" % (sha, SELF), check=False) is None:
        if any(git.run("cat-file", "-e", "%s:%s" % (p, SELF), check=False) is not None for p in parents):
            return ["%s takes %s away, so nothing says whether its cards were verified" % (sha[:12], SELF)]
        return []
    if not parents:
        return []
    why, brought = [], set()
    for other in parents[1:]:
        fork = git.run("merge-base", parents[0], other, check=False)
        if fork:
            brought.update(closed_between(git.statuses(fork.strip()), git.statuses(other)))
    for plan, cp in closed_between(git.statuses(parents[0]), git.statuses(sha, strict=True)):
        if (plan, cp) in brought:
            continue
        text = git.text(sha, cards_rel(plan, cp))
        if text is None:
            why.append("%s closes CP %s and has no %s" % (sha[:12], cp, cards_rel(plan, cp)))
        else:
            why += judge_stamp(git, plan, cp, text, sha + "^{tree}", False)
    return why


def main(argv):
    root = os.path.dirname(os.path.dirname(os.path.realpath(__file__)))
    if "--root" in argv[:-1]:
        at = argv.index("--root")
        root = argv[at + 1]
        argv = argv[:at] + argv[at + 2:]
    root = os.path.realpath(root)
    try:
        if argv == ["last-close"]:
            found = last_close(root)
            if found:
                print(found[0], found[1][0][1])
            return 0
        if argv == ["tree"] or (len(argv) == 2 and argv[0] == "image"):
            print(tree_id(root) if argv == ["tree"] else image_id(argv[1]))
            return 0
        if len(argv) == 2 and argv[0] == "stamp" and CP_RE.fullmatch(argv[1]):
            why = judge_close(root, plan_of(root, argv[1]), argv[1])
        elif len(argv) == 2 and argv[0] == "commit" and re.fullmatch(r"[0-9a-f]{40,64}", argv[1]):
            why = judge_commit(root, argv[1])
        else:
            sys.stderr.write("usage: closelib.py last-close | stamp <cp> | commit <sha> | tree | image <name>  [--root <dir>]\n")
            return 2
    except PlanError as exc:
        why = [str(exc)]
    for line in why:
        sys.stderr.write("closelib: %s\n" % line)
    return 1 if why else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
