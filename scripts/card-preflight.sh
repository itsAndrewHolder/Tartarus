#!/usr/bin/env bash
# scripts/card-preflight.sh (CP 8.21d): the five-minute check a card's long
# Verify run starts behind. It stops at the first failure, so a fault it can
# find never surfaces 40 minutes into the long run. It never replaces the
# long run: scripts/card-verify.sh runs it first, then the full spine and the
# card's own lines.
#
# Usage: scripts/card-preflight.sh <cp> [--root <dir>] [--base <commit>] [--plan]
#        --plan prints what the diff touches (and why) and runs nothing.
#
# Steps, in order (each prints `card-preflight <cp>: [n/5] <step> ok (<s> s)`):
#   1 build      generated files fresh without regenerating them (the gate
#                code table, closuregen -check; the osgen outputs), then
#                `make build` so bin/tartarus and its runner are current,
#                then `go vet ./...`.
#   2 gates      scripts/drift-check.sh, scripts/strictness-check.sh,
#                scripts/asm-inventory.sh with the card's caps (the flags its
#                Verify block gives it), make lint-go, make lint-docs,
#                scripts/shellcheck.sh.
#   3 go test    the Go packages the diff touches and every package that
#                imports one (Go's test cache replays unchanged ones).
#   4 slices     Layer 1 (`check --fast`, through the gate cache) for every
#                slice whose gate-cache inputs the diff touches; then the L3
#                lanes (`check --only L3-*`) for every slice the uncommitted
#                change touches, several slices side by side (CP 8.27a,
#                scripts/preflight-slices.sh). A diff touching the image's
#                inputs rebuilds the image first (`make image`), so the slices
#                are checked against the tree, not an older image.
#   5 deleted    `git grep` for every path the diff deletes: any mention in a
#                non-Markdown file, and link targets `](path)` in Markdown
#                (Andrew 2026-12-16; prose and plan history may name retired
#                files, a link to one is broken).
#
# The diff: against --base, default the newest commit on HEAD's first-parent
# line with a trailing verify-run pass stamp (scripts/trailing-verify.sh
# last-pass) when it is newer than the milestone base (`git merge-base HEAD
# main`), else the milestone base; working tree and untracked files included.
# Everything up to a pass-stamped commit passed the full fresh-cache
# verify-run (CP 8.21j, Andrew 2026-12-16, ledger L-053). Step 5 alone keeps
# the milestone base: a new mention of a path deleted earlier in the
# milestone is still found. L3 alone uses the
# uncommitted change (against HEAD): it has no cache, and every committed
# checkpoint ran every slice's L3 in its own full Verify run.
# "Touches a slice": a file in the slice or one of its dependencies
# (transitively); any image input (the Dockerfile's COPY sources for the
# built target); or, for Layer 1 and L3, a change to that gate's code digest
# in internal/gates/closure_gen.go.
#
# Exit: 0 pass, 1 a step failed (stderr ends `card-preflight <cp>: FAIL ...`),
# 2 usage. Sets TARTARUS_PREFLIGHT=1 for what it runs (TestCardPreflight
# skips inside a preflight, which would otherwise run itself).
set -euo pipefail

usage() {
	echo "usage: scripts/card-preflight.sh <cp> [--root <dir>] [--base <commit>] [--plan]" >&2
	exit 2
}

[ "$#" -ge 1 ] || usage
CP=$1
shift
case "$CP" in
[0-9]*.[0-9]*) ;;
*) usage ;;
esac
ROOT=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
BASE=""
PLAN_ONLY=0
while [ "$#" -gt 0 ]; do
	case "$1" in
	--plan)
		PLAN_ONLY=1
		shift
		;;
	--root)
		[ "$#" -ge 2 ] || usage
		ROOT=$(CDPATH='' cd -- "$2" && pwd) || usage
		shift 2
		;;
	--base)
		[ "$#" -ge 2 ] || usage
		BASE=$2
		shift 2
		;;
	*) usage ;;
	esac
done
cd "$ROOT"
export TARTARUS_PREFLIGHT=1
: "${TARTARUS_IMAGE:=tartarus:dev}"
export TARTARUS_IMAGE
: "${TARTARUS_FORMAL_TIMEOUT:=210}"
export TARTARUS_FORMAL_TIMEOUT
: "${TARTARUS_L5_BUDGET_SHARE:=28}"
export TARTARUS_L5_BUDGET_SHARE
# CP 8.27a: no git status behind a build (go's version stamp, docker buildx)
# refreshes the index: that changes .git's mtime, which the tests that walk
# the repo key on, so Go would run them again with nothing changed.
export GIT_OPTIONAL_LOCKS=0

git rev-parse --is-inside-work-tree >/dev/null 2>&1 || {
	echo "card-preflight: $ROOT is not a git work tree" >&2
	exit 2
}
BASE_WHY="given"
if [ -z "$BASE" ]; then
	MAIN_REF=main
	if ! git rev-parse --verify --quiet "main^{commit}" >/dev/null &&
		git rev-parse --verify --quiet "origin/main^{commit}" >/dev/null; then
		MAIN_REF=origin/main
	fi
	MBASE=$(git merge-base HEAD "$MAIN_REF") || {
		echo "card-preflight: no merge-base of HEAD and $MAIN_REF; pass --base" >&2
		exit 2
	}
	BASE=$MBASE
	BASE_WHY="the milestone base"
	LAST_PASS=$("$ROOT/scripts/trailing-verify.sh" last-pass --root "$ROOT") || {
		echo "card-preflight: scripts/trailing-verify.sh last-pass FAILED" >&2
		exit 1
	}
	if [ -n "$LAST_PASS" ] && [ "$LAST_PASS" != "$MBASE" ] && git merge-base --is-ancestor "$MBASE" "$LAST_PASS" &&
		git merge-base --is-ancestor "$LAST_PASS" HEAD; then
		BASE=$LAST_PASS
		BASE_WHY="the newest trailing pass stamp"
	fi
else
	MBASE=$BASE
fi
for b in "$BASE" "$MBASE"; do
	git rev-parse --verify --quiet "$b^{commit}" >/dev/null || {
		echo "card-preflight: base $b is not a commit" >&2
		exit 2
	}
done

START=$(date +%s)
WORK=$(mktemp -d "${TMPDIR:-/tmp}/card-preflight.XXXXXX")
# shellcheck source=scripts/preflight-slices.sh
. "$ROOT/scripts/preflight-slices.sh"
trap 'pool_stop; rm -rf "$WORK"' EXIT
STEP_N=0
STEP_NAME=""
STEP_T=0

step() {
	STEP_N=$((STEP_N + 1))
	STEP_NAME=$1
	STEP_T=$(date +%s)
	echo "card-preflight $CP: [$STEP_N/5] $STEP_NAME ..."
}
step_ok() {
	echo "card-preflight $CP: [$STEP_N/5] $STEP_NAME ok ($(($(date +%s) - STEP_T)) s)"
}
fail() {
	echo "card-preflight $CP: FAIL step $STEP_N $STEP_NAME: $*" >&2
	exit 1
}
# run <what> <cmd...>: the command's output passes through; a failure names it.
run() {
	local what=$1
	shift
	"$@" || fail "$what"
}

# ---------------------------------------------------------------------------
# Plan: what the diff touches (python, read-only).
# ---------------------------------------------------------------------------
python3 -I - "$ROOT" "$BASE" "$CP" "$WORK" "$MBASE" <<'PY' || { echo "card-preflight $CP: FAIL plan: could not read the diff" >&2; exit 1; }
import json, os, re, shlex, subprocess, sys

root, base, cp, work, mbase = sys.argv[1:6]
sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(root, "scripts"))
import closelib  # noqa: E402  the reader of the plan


def git(*args: str) -> str:
    return subprocess.run(["git", "-C", root, *args], check=True, capture_output=True, text=True).stdout


def changed(since: str) -> tuple[set[str], set[str]]:
    """Changed and deleted paths since a commit, working tree and untracked included."""
    ch = set(git("diff", "--name-only", "--no-renames", since).split("\n"))
    deleted = set(git("diff", "--name-only", "--no-renames", "--diff-filter=D", since).split("\n"))
    ch |= set(git("ls-files", "--others", "--exclude-standard").split("\n"))
    ch.discard("")
    deleted.discard("")
    return ch, deleted


milestone, _ = changed(base)
_, deleted = changed(mbase)  # step 5: deletions since the milestone base
uncommitted, _ = changed("HEAD")

# Slices and their reverse dependencies.
slices: dict[str, list[str]] = {}
for d in sorted(os.listdir(os.path.join(root, "core"))):
    mf = os.path.join(root, "core", d, "tartarus.json")
    if os.path.isfile(mf):
        try:
            deps = json.load(open(mf)).get("deps") or []
        except ValueError:
            deps = []
        slices[d] = [os.path.basename(os.path.normpath(x)) for x in deps]
rdeps: dict[str, set[str]] = {s: set() for s in slices}
for s, deps in slices.items():
    for dep in deps:
        rdeps.setdefault(dep, set()).add(s)


def with_dependents(names: set[str]) -> set[str]:
    out, todo = set(), list(names)
    while todo:
        s = todo.pop()
        if s in out:
            continue
        out.add(s)
        todo.extend(rdeps.get(s, ()))
    return out


def slices_in(paths: set[str]) -> set[str]:
    hit = set()
    for p in paths:
        parts = p.split("/")
        if len(parts) >= 3 and parts[0] == "core" and parts[1] in slices:
            hit.add(parts[1])
    return with_dependents(hit)


# Image inputs: COPY sources of the stages the default (last) target reaches.
stages: list[dict] = []
for line in open(os.path.join(root, "docker", "Dockerfile")):
    line = line.strip()
    m = re.match(r"(?i)^FROM\s+(\S+)(?:\s+AS\s+(\S+))?", line)
    if m:
        stages.append({"from": m.group(1), "name": (m.group(2) or "").lower(), "copies": [], "uses": set()})
        if stages:
            stages[-1]["uses"].add(m.group(1).lower())
        continue
    if stages and re.match(r"(?i)^COPY\s", line):
        toks = shlex.split(line)[1:]
        frm = [t for t in toks if t.startswith("--from=")]
        toks = [t for t in toks if not t.startswith("--")]
        if frm:
            stages[-1]["uses"].add(frm[0].split("=", 1)[1].lower())
        else:
            stages[-1]["copies"].extend(toks[:-1])
by_name = {s["name"]: s for s in stages if s["name"]}
reach, todo = [], [stages[-1]] if stages else []
while todo:
    s = todo.pop()
    if any(s is r for r in reach):
        continue
    reach.append(s)
    todo.extend(by_name[u] for u in s["uses"] if u in by_name)
image_inputs = sorted({c.rstrip("/") for s in reach for c in s["copies"]} | {"docker"})


def touches_image(paths: set[str]) -> bool:
    return any(p == i or p.startswith(i + "/") for p in paths for i in image_inputs)


# Gate code digests (closure_gen.go) at a commit and in the tree.
DIGEST_RE = re.compile(r'^\s*"([a-z0-9-]+)":\s*"([0-9a-f]{64})",$', re.M)


def digests(text: str) -> dict[str, str]:
    return dict(DIGEST_RE.findall(text))


gen = "internal/gates/closure_gen.go"
now = digests(open(os.path.join(root, gen)).read())


def code_changed(since: str, gates: list[str]) -> bool:
    try:
        old = digests(git("show", f"{since}:{gen}"))
    except subprocess.CalledProcessError:
        return True
    return any(old.get(g) != now.get(g) for g in gates)


all_slices = set(slices)
why: list[str] = []


def image_hits(paths: set[str]) -> list[str]:
    return sorted(p for p in paths for i in image_inputs if p == i or p.startswith(i + "/"))


l1 = slices_in(milestone)
why.append(f"L1: slices with changed files (or dependencies): {' '.join(sorted(l1)) or 'none'}")
if touches_image(milestone):
    l1 = all_slices
    why.append(f"L1: every slice: image inputs changed since the base ({len(image_hits(milestone))}, e.g. {image_hits(milestone)[0]})")
elif code_changed(base, ["layer1", "layer1-tools"]):
    l1 = all_slices
    why.append("L1: every slice: the layer1 code digest changed since the base")
l3 = slices_in(uncommitted)
why.append(f"L3: slices with uncommitted changes (or dependencies): {' '.join(sorted(l3)) or 'none'}")
if touches_image(uncommitted):
    l3 = all_slices
    why.append(f"L3: every slice: uncommitted image inputs ({len(image_hits(uncommitted))}, e.g. {image_hits(uncommitted)[0]})")
elif code_changed("HEAD", ["layer3", "layer3-kernel", "layer3-sparc64"]):
    l3 = all_slices
    why.append("L3: every slice: an L3 code digest changed since HEAD")
first = slices_in(uncommitted)  # the card's own slices fail first


def order(names: set[str]) -> list[str]:
    return sorted(names, key=lambda s: (s not in first, s))


# Go packages: the package directory of each changed path, then importers.
raw = subprocess.run(["go", "list", "-e", "-json=ImportPath,Dir,Deps,TestImports,XTestImports,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,IgnoredGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles", "./..."], cwd=root, check=True,
                     capture_output=True, text=True).stdout
pkgs, dec, i = [], json.JSONDecoder(), 0
while True:
    while i < len(raw) and raw[i].isspace():
        i += 1
    if i >= len(raw):
        break
    obj, i = dec.raw_decode(raw, i)
    pkgs.append(obj)
# A changed path touches a package when it is one of the package's Go files,
# an embedded file, or under the package's own testdata/ folder.
owner: dict[str, str] = {}
pkg_dirs: dict[str, str] = {}
for p in pkgs:
    d = os.path.relpath(p["Dir"], root)
    pkg_dirs[d] = p["ImportPath"]
    for key in ("GoFiles", "CgoFiles", "TestGoFiles", "XTestGoFiles", "IgnoredGoFiles",
                "EmbedFiles", "TestEmbedFiles", "XTestEmbedFiles"):
        for f in p.get(key) or []:
            owner[os.path.normpath(os.path.join(d, f))] = p["ImportPath"]
touched = set()
for path in milestone:
    if path in owner:
        touched.add(owner[path])
        continue
    if path.endswith(".go") and os.path.dirname(path) in pkg_dirs:
        touched.add(pkg_dirs[os.path.dirname(path)])
        continue
    parts = path.split("/")
    for i in range(len(parts) - 1, 0, -1):
        if parts[i] == "testdata" and "/".join(parts[:i]) in pkg_dirs:
            touched.add(pkg_dirs["/".join(parts[:i])])
            break
if "go.mod" in milestone or "go.sum" in milestone:
    touched = {p["ImportPath"] for p in pkgs}
# Deps leaves out what only a package's tests import (CP 9.19a).
deps = {p["ImportPath"]: {p["ImportPath"], *(p.get("Deps") or [])} for p in pkgs}


def reads(p: dict) -> set[str]:
    out = set(deps[p["ImportPath"]])
    for name in (p.get("TestImports") or []) + (p.get("XTestImports") or []):
        out |= deps.get(name, set())
    return out


go_test = sorted(p["ImportPath"] for p in pkgs if touched & reads(p))

# Caps for asm-inventory from the card's Verify block.
caps: list[list[str]] = []
try:
    milestone_file = os.path.join(root, closelib.cards_rel(closelib.card_plan(root, cp), cp))
except closelib.PlanError as exc:
    sys.exit(f"card-preflight: {exc}")
if os.path.isfile(milestone_file):
    card, inside = [], False
    for line in open(milestone_file):
        if line.startswith("### CP "):
            inside = line.startswith(f"### CP {cp}:")
            continue
        if inside and (line.startswith("## ") or line.startswith("# ")):
            break
        if inside:
            card.append(line)
    verify, fence = [], None
    for line in card:
        if fence is None and line.strip() == "**Verify.**":
            fence = False
        elif fence is False and line.startswith("```"):
            fence = True
        elif fence is True and line.startswith("```"):
            break
        elif fence is True:
            verify.append(line)
    for line in verify:
        if "scripts/asm-inventory.sh" in line:
            try:
                toks = shlex.split(line, comments=True)
            except ValueError:
                continue
            if "scripts/asm-inventory.sh" in toks:
                args = toks[toks.index("scripts/asm-inventory.sh") + 1:]
                if all(re.fullmatch(r"--max-(files|lines)|[0-9]+", a) for a in args):
                    caps.append(args)

with open(os.path.join(work, "plan.sh"), "w") as fh:
    def arr(name: str, vals) -> None:
        fh.write(f"{name}=(" + " ".join(shlex.quote(v) for v in vals) + ")\n")
    arr("GO_TEST", go_test)
    arr("L1_SLICES", order(l1))
    arr("L3_SLICES", order(l3))
    arr("DELETED", sorted(deleted))
    fh.write(f"IMAGE_STALE={1 if touches_image(uncommitted) else 0}\n")
    arr("WHY", why + [f"image inputs: {' '.join(image_inputs)}"])
    fh.write(f"CAPS_N={len(caps)}\n")
    for i, c in enumerate(caps):
        arr(f"CAPS_{i}", c)
PY
# shellcheck source=/dev/null
. "$WORK/plan.sh"
echo "card-preflight $CP: base $(git rev-parse --short "$BASE") ($BASE_WHY; deleted paths since $(git rev-parse --short "$MBASE")); ${#GO_TEST[@]} Go package(s), ${#L1_SLICES[@]} slice(s) for L1, ${#L3_SLICES[@]} for L3, ${#DELETED[@]} deleted path(s)"
if [ "$PLAN_ONLY" = 1 ]; then
	printf '  %s\n' "${WHY[@]}"
	printf '  go test: %s\n' "${GO_TEST[*]:-none}"
	printf '  L1: %s\n  L3: %s\n' "${L1_SLICES[*]:-none}" "${L3_SLICES[*]:-none}"
	exit 0
fi

# ---------------------------------------------------------------------------
step build
run "the gate code table is stale (run make build)" go run ./internal/gates/closuregen -check
run "generated assembly is stale (go generate ./internal/osgen ./internal/atomgen ./internal/ctxgen)" \
	scripts/host-bounded.sh go test -count=1 -run '^(TestRegenerationIsClean|TestCPUFiles)$' ./internal/osgen ./internal/atomgen ./internal/ctxgen
run "make build" make --no-print-directory build
run "go vet" scripts/host-bounded.sh go vet ./...
step_ok

# ---------------------------------------------------------------------------
step gates
# DRIFT_IMAGE_BYTES would take the place of the image's size.
run "drift-check" env -u DRIFT_IMAGE_BYTES scripts/drift-check.sh
run "strictness-check" scripts/strictness-check.sh
if [ "$CAPS_N" -eq 0 ]; then
	run "asm-inventory" scripts/asm-inventory.sh >/dev/null
fi
i=0
while [ "$i" -lt "$CAPS_N" ]; do
	eval "caps=(\"\${CAPS_${i}[@]}\")"
	# shellcheck disable=SC2154
	run "asm-inventory ${caps[*]}" scripts/asm-inventory.sh "${caps[@]}"
	i=$((i + 1))
done
run "make lint-go" make --no-print-directory lint-go
run "make lint-docs" make --no-print-directory lint-docs
run "scripts/shellcheck.sh" scripts/shellcheck.sh
step_ok

# ---------------------------------------------------------------------------
step "go test"
if [ "${#GO_TEST[@]}" -gt 0 ]; then
	run "go test of ${#GO_TEST[@]} package(s)" scripts/host-bounded.sh go test "${GO_TEST[@]}"
fi
step_ok

# ---------------------------------------------------------------------------
step slices
for tool in jq docker; do
	command -v "$tool" >/dev/null 2>&1 || fail "$tool is not installed"
done
[ -x ./bin/tartarus ] || fail "bin/tartarus is missing (make build)"
if [ "$IMAGE_STALE" = 1 ] && [ "$((${#L1_SLICES[@]} + ${#L3_SLICES[@]}))" -gt 0 ]; then
	echo "card-preflight $CP: the uncommitted change touches image inputs: make image first"
	run "make image" make --no-print-directory image
fi
preflight_slices
step_ok

# ---------------------------------------------------------------------------
step deleted
if [ "${#DELETED[@]}" -gt 0 ]; then
	printf '%s\n' "${DELETED[@]}" >"$WORK/deleted.txt"
	hits="$WORK/deleted-hits.txt"
	: >"$hits"
	# Any mention outside Markdown. git grep exits 1 for no match; anything
	# above that is an error, not a pass.
	rc=0
	git grep -n -F --untracked -f "$WORK/deleted.txt" -- . ':(exclude)*.md' >>"$hits" || rc=$?
	[ "$rc" -le 1 ] || fail "git grep of deleted paths failed (exit $rc)"
	# In Markdown only link targets (Andrew 2026-12-16, L-046), resolved
	# against the file's folder (or the repo root for "/..."), outside code
	# fences, the #anchor and ?query dropped.
	python3 - "$WORK/deleted.txt" >>"$hits" <<'MDLINKS' || fail "Markdown link check failed"
import os, re, subprocess, sys
deleted = set(l.strip() for l in open(sys.argv[1], encoding="utf-8") if l.strip())
files = subprocess.run(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.md"],
                       check=True, capture_output=True).stdout.decode("utf-8", "replace").split("\0")
link = re.compile(r"\]\(\s*<?([^)\s>]+)>?(?:\s+\"[^\"]*\")?\s*\)")
for f in sorted(set(x for x in files if x)):
    if not os.path.isfile(f):
        continue
    fence = None
    with open(f, encoding="utf-8", errors="replace") as fh:
        for n, line in enumerate(fh, 1):
            m = re.match(r"^\s*(```+|~~~+)", line)
            if m:
                mark = m.group(1)[0] * 3
                if fence is None:
                    fence = mark
                elif mark == fence:
                    fence = None
                continue
            if fence is not None:
                continue
            for t in link.findall(line):
                if re.match(r"^[a-zA-Z][a-zA-Z0-9+.-]*:", t) or t.startswith("#"):
                    continue
                t = re.split(r"[#?]", t, maxsplit=1)[0]
                if not t:
                    continue
                base = "" if t.startswith("/") else os.path.dirname(f)
                r = os.path.normpath(os.path.join(base, t.lstrip("/")))
                if r in deleted or r.rstrip("/") in deleted:
                    print(f"{f}:{n}: link to deleted {r}")
MDLINKS
	if [ -s "$hits" ]; then
		sort -u "$hits" | head -40 >&2
		fail "$(sort -u "$hits" | wc -l) mention(s) of deleted paths (fix the reference, or the file's own list)"
	fi
fi
step_ok

echo "card-preflight $CP: pass ($(($(date +%s) - START)) s)"
