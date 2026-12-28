#!/bin/sh
# scripts/test-checkpoint-close.sh (CP 7.19h, Rev 8.3 Q16): hermetic offline
# test suite for scripts/checkpoint-close.sh over fixture copies of the docs.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)
CLOSE_SH="$SCRIPT_DIR/checkpoint-close.sh"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/checkpoint-close-test.XXXXXX")
# CP 8.21j: live `sleep` stand-ins for a going trailing verify-run; cleanup kills them.
SLEEPERS=""
cleanup() {
    # Restore permissions in case an error occurred during the read-only test.
    chmod -R u+w "$WORK" 2>/dev/null || true
    if [ -n "$SLEEPERS" ]; then
        for p in $SLEEPERS; do kill "$p" 2>/dev/null || true; done
    fi
    rm -rf "$WORK"
}
trap cleanup EXIT HUP INT TERM

fail() {
    printf 'test-checkpoint-close: FAIL: %s\n' "$1" >&2
    exit 1
}

# --- 0. Shell syntax check and shellcheck ---
sh -n "$CLOSE_SH" "$SCRIPT_DIR/test-checkpoint-close.sh" \
    || fail "sh -n syntax check failed"
rc=0
"$SCRIPT_DIR/shellcheck.sh" "$CLOSE_SH" "$SCRIPT_DIR/test-checkpoint-close.sh" || rc=$?
[ "$rc" -eq 0 ] || [ "$rc" -eq 3 ] || fail "shellcheck.sh ended with $rc" # 3: it did not run, and said so

# --- CP 8.21j: the trailing-verify gate runs the REAL scripts/trailing-verify.sh
# against each fixture, so its stamp dir and poll interval are per-suite, under
# $WORK: never the user's real cache, and never a 30s poll.
TARTARUS_STAMP_DIR="$WORK/verify-stamps"
TARTARUS_TRAILING_POLL=1
export TARTARUS_STAMP_DIR TARTARUS_TRAILING_POLL
mkdir -p "$TARTARUS_STAMP_DIR"
# Run under host-bounded.sh or make, the gate would refuse to wait for its own
# caller (Test 18).
unset TARTARUS_HOST_WORK_FD TARTARUS_IMAGE

# verified <dir> <cp> [plan]: the stamp that scripts/card-verify.sh leaves when the
# card passed on the tree as it is now (CP 9.19a); its own test is test-card-verify.sh.
verified() {
    python3 -I - "$SCRIPT_DIR" "$1" "$2" "${3:-v0.4.0}" <<'PY' || fail "verified $1 $2"
import sys
sys.dont_write_bytecode = True
scripts, root, cp, plan = sys.argv[1:]
sys.path.insert(0, scripts)
import closelib as c
_, block = c.verify_block(c.read(root, c.cards_rel(plan, cp)), cp, "fixture")
c.write_stamp(plan, cp, block, c.tree_id(root), "tartarus:dev", c.image_id("tartarus:dev"), "fast")
PY
}

# --- Fake docker binary (size + id controlled via env vars) ---
FAKEBIN="$WORK/fakebin"
mkdir -p "$FAKEBIN"
cat >"$FAKEBIN/docker" <<'FAKE'
#!/bin/sh
set -eu
if [ "${FAKE_DOCKER_FAIL:-0}" = "1" ]; then
    printf 'simulated docker inspect failure\n' >&2
    exit 1
fi
if [ "${1:-}" = "image" ] && [ "${2:-}" = "inspect" ]; then
    if [ "${4:-}" = "{{.Id}}" ]; then # the stamp of a verified card (CP 9.19a)
        printf 'sha256:%s\n' "${FAKE_DOCKER_ID:-abcdef0123456789}"
        exit 0
    fi
    printf '%s sha256:%s\n' "${FAKE_DOCKER_SIZE:-3680000000}" "${FAKE_DOCKER_ID:-abcdef0123456789}"
    exit 0
fi
printf 'unexpected fake docker invocation: %s\n' "$*" >&2
exit 2
FAKE
chmod +x "$FAKEBIN/docker"
PATH="$FAKEBIN:$PATH"
export PATH

# --- CP 8.21j gate helpers ---
# commit_all <dir> <message>: commit the fixture's current tree, print the sha.
# The fixture's path goes into the message: fixtures are byte-identical, so
# two built in the same second would otherwise share commit ids (and stamps).
# A card closes on its milestone's branch, so the first commit leaves main.
commit_all() {
    [ "$(git -C "$1" symbolic-ref --short HEAD)" != main ] || git -C "$1" checkout -q -b work \
        || fail "commit_all: git checkout in $1"
    git -C "$1" add -A || fail "commit_all: git add in $1"
    git -C "$1" -c user.name=t -c user.email=t@example.invalid \
        -c commit.gpgsign=false commit -qm "$2 ($1)" || fail "commit_all: git commit in $1"
    git -C "$1" rev-parse HEAD
}

# stamp_pass <sha>: a pass stamp for that commit (the gate then lets a close through).
stamp_pass() {
    printf '%s pass /logs/%s.log\n' "$1" "$1" >"$TARTARUS_STAMP_DIR/$1"
}

# sleep_pid <var_pid> <var_starttime>: a live process whose pid and field 22 of
# /proc/<pid>/stat stand in for a going trailing verify-run.
sleep_pid() {
    sleep 60 &
    sleep_pid=$(printf '%s' "$!")
    sleep_start=$(python3 - "$sleep_pid" <<'PY'
import sys
print(open(f"/proc/{sys.argv[1]}/stat", encoding="utf-8").read().rsplit(") ", 1)[1].split()[19])
PY
)
    SLEEPERS="$SLEEPERS $sleep_pid"
}

# --- Helper: commit a fixture as a branch from main (CP 8.11a: checkpoint-close runs
# scripts/strictness-check.sh, which compares the tree with merge-base HEAD main)
git_base() {
    "$SCRIPT_DIR/strictness-inputs.sh" "$1" || fail "git_base inputs $1"
    git -C "$1" init -q -b main || fail "git_base init $1"
    # The card that STATE.md calls done is closed in a commit of its own, with a
    # pass stamp: a close that the history does not have is refused (CP 9.19a).
    _index="$1/docs/v0.4.0/checkpoints/index.md"
    _last=$(sed -n 's/^| \*\*Current\*\* | \*\*CP \([0-9A-Za-z.]*\) done.*/\1/p' "$1/docs/v0.4.0/STATE.md") \
        || fail "git_base Current $1"
    [ -z "$_last" ] || sed -i "/^| $_last |/s/| done |\$/| todo |/" "$_index" || fail "git_base $_last open $1"
    git -C "$1" add -A || fail "git_base add $1"
    git -C "$1" -c user.name=t -c user.email=t@example.invalid \
        -c commit.gpgsign=false commit -qm base || fail "git_base commit $1"
    git -C "$1" checkout -q -b work || fail "git_base branch $1"
    [ -n "$_last" ] || return 0
    sed -i "/^| $_last |/s/| todo |\$/| done |/" "$_index" || fail "git_base $_last done $1"
    _sha=$(commit_all "$1" "CP $_last: close") || fail "git_base close $_last in $1"
    stamp_pass "$_sha"
}

# --- Helper: append a card that may close (CP 9.13c) to its milestone file ---
make_card() {
    cat >>"$1/docs/v0.4.0/checkpoints/M${2%%.*}.md" <<EOF
### CP $2: Fixture card

**Done when.**
- [x] The first criterion holds.
- [x] The second one too.

**Verify.**
\`\`\`bash
# - [ ] a box in a code block is no criterion
test -d docs
\`\`\`

**Evidence.** Proven by a test.

EOF
}

# --- Helper: build a compact, realistic v0.4.0 fixture copy ---
make_fixture() {
    dst=$1
    rm -rf "$dst"
    mkdir -p "$dst/docs/v0.4.0/checkpoints" "$dst/docker"

    # Deliberately drifted heading count on M7 (99 instead of 3) and drifted Totals
    # so Test 1 proves counts are derived from rows, never incremented.
    cat >"$dst/docs/v0.4.0/checkpoints/index.md" <<'EOF'
# v0.4.0 checkpoint index (Fixture)

**Totals:** **999 checkpoint rows (999 active, 0 superseded, 0 moved)** in 4 milestones: M5 1 · M7 99 · M8 2 · M13 2. Rev 8.3 trailing prose must stay untouched.

## M5: Preprocessor-free Tier 0 (2)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 5.11 | Export wrappers | 5.10 | Q44 | new | done |
| 5.12 | Preprocessor allowlist with `a|b` pipe | 5.11 | Q44 | new | | done |

## M7: Standard library (99)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 7.1 | Add `scripts/checkpoint-close.sh` | 5.12 | Rev 8.3 Q16 | none | todo |
| 7.2 | Generate rule docs | 7.1 | Rev 8.3 Q17 | none | todo |
| 7.3 | Add drift check | 7.2 | — | none | todo |

## M8: Native MISRA engine (2)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 8.1 | Rule check | 7.3 | Q7 | 8.1 | todo |
| 8.2 | Moved rule | 8.1 | Q6 | 8.2 | moved |

## M13: Self-audit (2)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 13.1 | Old superseded item | 8.1 | — | 13.1 | superseded |
| 13.2 | Keep audit | 8.1 | Q2 | 13.2 | todo |
EOF

    cat >"$dst/docs/v0.4.0/STATE.md" <<'EOF'
# v0.4.0 progress state

| Field | Value |
| :- | :- |
| Plan revision | Rev 8.3: now **9 rows / 7 active** (2 done, 5 to do; 1 superseded, 1 moved) |
| Milestone | M7 in progress on branch `0.4.0-m7` |
| **Current** | **CP 5.12 done (2026-12-10).** Preprocessor allowlist landed. Before that: CP 5.11 (done log). |
| **Next** | **CP 7.1: Add `scripts/checkpoint-close.sh`** (Rev 8.3 Q16; card in `checkpoints/M7.md`). |
| Branch | `0.4.0-m7` |

## Done log

| Date | CP | Result |
| :- | :- | :- |
| 2026-12-09 | 5.11 | Export wrappers landed. |

### Historical note inside Done log

- Prose bullet inside Done log with numbers 999 done, 111 to do that must not change.
| 2026-12-10 | 5.12 | Preprocessor allowlist landed. |

## Deferred to the milestone CI gate

| CP | Check | Status |
| :- | :- | :- |
| 0.4 | Nightly run | done |

## Notes for later

### Found during CP 5.12

- Untouched prose section with fake counts: 123 done, 456 to do.
EOF

    for c in 5.11 5.12 7.1 7.2 7.3 8.1 8.2 13.1 13.2; do
        make_card "$dst" "$c"
    done

    cat >"$dst/docker/image-budget.json" <<'EOF'
{
  "_note": "Fixture image size budget.",
  "cap_bytes": 4500000000,
  "release_bytes": 3500000000,
  "additions": [
    {
      "checkpoint": "5.12",
      "bytes": 100000000,
      "reason": "Measured growth."
    },
    {
      "checkpoint": "7.0",
      "bytes": -5000000,
      "reason": "Measured saving; negative ignored in ratchet ceiling."
    }
  ],
  "wine_allowance_bytes": 100000
}
EOF
    git_base "$dst"
    # The trailing-verify gate refuses the next close while the most recent close
    # commit on this line of history has no pass stamp, so every fixture whose
    # history holds a close starts with a pass stamp for it. A fixture with no
    # close commit yet (the maker before any close) passes the gate untouched.
    sha=$(git -C "$dst" rev-list --first-parent HEAD)
    [ -z "$sha" ] || pre_stamp_pass "$dst" "$sha"
    verified "$dst" 7.1
    verified "$dst" 7.2
}

# pre_stamp_pass <dir> <sha>: stamp every commit of the fixture's first-parent
# line as pass, so no existing test hits the gate's stamp wait.
pre_stamp_pass() {
    for c in $(git -C "$1" rev-list --first-parent HEAD); do
        printf '%s pass /logs/%s.log\n' "$c" "$c" >"$TARTARUS_STAMP_DIR/$c"
    done
}

snapshot_dir() {
    src=$1
    snap=$2
    rm -rf "$snap"
    cp -R "$src" "$snap"
}

assert_unchanged() {
    dir=$1
    snap=$2
    label=$3
    diff -ru "$snap" "$dir" >/dev/null 2>&1 \
        || fail "$label: fixture was modified on refusal"
    leftover=$(find "$dir" -name '.checkpoint-close.*.tmp' | wc -l | tr -d ' ')
    [ "$leftover" = "0" ] || fail "$label: leftover temp files ($leftover)"
}

assert_recount_matches() {
    dir=$1
    cp_closed=$2
    python3 - "$dir" "$cp_closed" <<'PY' || fail "recount check failed for $dir"
import re
import sys
from pathlib import Path

root = Path(sys.argv[1])
cp_closed = sys.argv[2]
index_text = (root / "docs/v0.4.0/checkpoints/index.md").read_text(encoding="utf-8")
state_text = (root / "docs/v0.4.0/STATE.md").read_text(encoding="utf-8")

ms_re = re.compile(r"^## (M\d+): .+ \((\d+)\)$")
counts = {"done": 0, "todo": 0, "superseded": 0, "moved": 0}
ms_totals = {}
ms_headings = {}
cur = None
in_tbl = False

for line in index_text.splitlines():
    m = ms_re.match(line)
    if m:
        cur = m.group(1)
        ms_headings[cur] = int(m.group(2))
        ms_totals[cur] = {"done": 0, "todo": 0, "superseded": 0, "moved": 0}
        in_tbl = False
        continue
    if cur and line.startswith("## "):
        cur = None
        in_tbl = False
        continue
    if cur and line.startswith("| ID |"):
        in_tbl = True
        continue
    if cur and in_tbl:
        if line.startswith("| :-"):
            continue
        if not line.startswith("|"):
            in_tbl = False
            continue
        # Independent parser: last non-empty cell before final '|'
        parts = [p.strip() for p in line.strip().strip("|").split("|")]
        status = next((p for p in reversed(parts) if p), "")
        assert status in counts, f"bad status {status!r} in line {line!r}"
        counts[status] += 1
        ms_totals[cur][status] += 1

for ms, hcount in ms_headings.items():
    actual = sum(ms_totals[ms].values())
    assert hcount == actual, f"{ms}: heading says {hcount}, recounted {actual}"

total = sum(counts.values())
active = counts["done"] + counts["todo"]
want_head = (
    f"**Totals:** **{total} checkpoint rows "
    f"({active} active, {counts['superseded']} superseded, {counts['moved']} moved)** "
    f"in {len(ms_headings)} milestones:"
)
totals_lines = [l for l in index_text.splitlines() if l.startswith("**Totals:**")]
assert len(totals_lines) == 1, f"expected 1 Totals line, got {len(totals_lines)}"
assert totals_lines[0].startswith(want_head), (
    f"Totals mismatch:\n  got:  {totals_lines[0]}\n  want: {want_head} ..."
)

plan_lines = [l for l in state_text.splitlines() if l.startswith("| Plan revision |")]
assert len(plan_lines) == 1
want_tail = (
    f"; {counts['done']} done, {counts['todo']} to do "
    f"({total} rows / {active} active; {counts['superseded']} superseded, {counts['moved']} moved) "
    f"after CP {cp_closed} |"
)
assert plan_lines[0].endswith(want_tail), (
    f"Plan revision mismatch:\n  got tail:  {plan_lines[0][-140:]}\n  want tail: {want_tail}"
)
PY
}

# =============================================================================
# Test 1: Happy-path close (skeleton mode), heading repair, recount match,
#         and untouched prose preservation.
# =============================================================================
F1="$WORK/f1"
make_fixture "$F1"
sed -n '/^## Deferred/,$p' "$F1/docs/v0.4.0/STATE.md" >"$WORK/f1_tail_before"

out=$("$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-12 --root "$F1") \
    || fail "Test 1: close 7.1 failed"
printf '%s\n' "$out" | grep -q "closed CP 7.1 -> next CP 7.2 (3 done, 4 to do, 1 superseded, 1 moved; 9 rows / 7 active)" \
    || fail "Test 1: unexpected stdout: $out"

assert_recount_matches "$F1" "7.1"

# shellcheck disable=SC2016
grep -qxF '| 7.1 | Add `scripts/checkpoint-close.sh` | 5.12 | Rev 8.3 Q16 | none | done |' \
    "$F1/docs/v0.4.0/checkpoints/index.md" || fail "Test 1: index row 7.1 not flipped"
grep -q 'Rev 8\.3 trailing prose must stay untouched\.$' \
    "$F1/docs/v0.4.0/checkpoints/index.md" || fail "Test 1: Totals trailing prose altered"
# shellcheck disable=SC2016
grep -qxF '| **Current** | **CP 7.1 done (2026-12-12).** Add `scripts/checkpoint-close.sh`. Before that: CP 5.12 (done log). |' \
    "$F1/docs/v0.4.0/STATE.md" || fail "Test 1: Current row wrong"
# shellcheck disable=SC2016
grep -qxF '| **Next** | **CP 7.2: Generate rule docs** (Rev 8.3 Q17; card in `checkpoints/M7.md`). |' \
    "$F1/docs/v0.4.0/STATE.md" || fail "Test 1: Next row wrong"
# shellcheck disable=SC2016
grep -qxF '| 2026-12-12 | 7.1 | TODO: summarize CP 7.1 (Add `scripts/checkpoint-close.sh`). |' \
    "$F1/docs/v0.4.0/STATE.md" || fail "Test 1: Done log skeleton row wrong"

sed -n '/^## Deferred/,$p' "$F1/docs/v0.4.0/STATE.md" >"$WORK/f1_tail_after"
cmp -s "$WORK/f1_tail_before" "$WORK/f1_tail_after" \
    || fail "Test 1: prose sections after Done log were modified"

leftover=$(find "$F1" -name '.checkpoint-close.*.tmp' | wc -l | tr -d ' ')
[ "$leftover" = "0" ] || fail "Test 1: leftover temp files ($leftover)"

# =============================================================================
# Test 2: Close with --summary, --current, --next="M7 close", and --image-budget
# =============================================================================
# Recorded size in fixture is 3500000000 + 100000000 - 5000000 = 3595000000
# (release + every addition, savings included: CP 8.12).
plan_prefix_before=$(grep '^| Plan revision |' "$F1/docs/v0.4.0/STATE.md" | sed 's/ |$//')
FAKE_DOCKER_ID=1234567890abcdef verified "$F1" 7.2
FAKE_DOCKER_SIZE=3601234567 FAKE_DOCKER_ID=1234567890abcdef \
    "$CLOSE_SH" 7.2 --next="M7 close" --date 2026-12-12 \
    --current "Short Current summary for 7.2." \
    --summary "Detailed Done-log summary for 7.2." \
    --image-budget --image-reason "Runner growth only." \
    --root "$F1" >/dev/null || fail "Test 2: close 7.2 with image-budget failed"

assert_recount_matches "$F1" "7.2"
plan_after=$(grep '^| Plan revision |' "$F1/docs/v0.4.0/STATE.md")
case $plan_after in
"$plan_prefix_before"*) ;;
*) fail "Test 2: Plan revision prefix was altered" ;;
esac
grep -q '^| \*\*Current\*\* | \*\*CP 7\.2 done (2026-12-12)\.\*\* Short Current summary for 7\.2\. Before that: CP 7\.1 (done log)\. |$' \
    "$F1/docs/v0.4.0/STATE.md" || fail "Test 2: --current override wrong"
# shellcheck disable=SC2016
grep -qxF '| **Next** | **M7 close** (see `checkpoints/M7.md`). |' \
    "$F1/docs/v0.4.0/STATE.md" || fail "Test 2: milestone-close Next row wrong"
grep -q '^| 2026-12-12 | 7\.2 | Detailed Done-log summary for 7\.2\. |$' \
    "$F1/docs/v0.4.0/STATE.md" || fail "Test 2: Done log --summary row wrong"

python3 - "$F1/docker/image-budget.json" <<'PY' || fail "Test 2: image-budget entry wrong"
import json, sys
data = json.load(open(sys.argv[1], encoding="utf-8"))
last = data["additions"][-1]
assert last["checkpoint"] == "7.2", last
assert last["bytes"] == 6234567, last
assert "1234567890ab" in last["reason"], last
assert "3601234567 bytes, up from 3595000000" in last["reason"], last
assert "Runner growth only." in last["reason"], last
PY

# =============================================================================
# Test 3: Image-budget negative delta (saving) + exact at-cap boundary
# =============================================================================
F3="$WORK/f3"
make_fixture "$F3"
# Saving: 3590000000 - 3595000000 = -5000000
FAKE_DOCKER_ID=feedface00112233 verified "$F3" 7.1
FAKE_DOCKER_SIZE=3590000000 FAKE_DOCKER_ID=feedface00112233 \
    "$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-12 \
    --image-budget --image-reason "Removed runner from image." \
    --root "$F3" >/dev/null || fail "Test 3a: saving image-budget failed"

python3 - "$F3/docker/image-budget.json" <<'PY' || fail "Test 3a: saving delta wrong"
import json, sys
data = json.load(open(sys.argv[1], encoding="utf-8"))
last = data["additions"][-1]
assert last["checkpoint"] == "7.1" and last["bytes"] == -5000000, last
PY

# Exact cap boundary: cap_bytes (4500000000) + wine_allowance_bytes (100000) = 4500100000
FAKE_DOCKER_ID=cafebabe99887766 verified "$F3" 7.2
FAKE_DOCKER_SIZE=4500100000 FAKE_DOCKER_ID=cafebabe99887766 \
    "$CLOSE_SH" 7.2 --next 7.3 --date 2026-12-12 \
    --image-budget --image-name "extra-tool" --image-reason "At exact cap." \
    --root "$F3" >/dev/null || fail "Test 3b: exact at-cap boundary should succeed"

python3 - "$F3/docker/image-budget.json" <<'PY' || fail "Test 3b: at-cap entry wrong"
import json, sys
data = json.load(open(sys.argv[1], encoding="utf-8"))
last = data["additions"][-1]
assert last["name"] == "extra-tool" and last["checkpoint"] == "7.2", last
assert last["bytes"] == 910100000, last
PY

# =============================================================================
# Test 4: Missing --next refusal (never infer Next)
# =============================================================================
F4="$WORK/f4"
S4="$WORK/s4"
make_fixture "$F4"
snapshot_dir "$F4" "$S4"

rc=0
err=$("$CLOSE_SH" 7.1 --root "$F4" 2>&1 >/dev/null) || rc=$?
[ "$rc" -ne 0 ] || fail "Test 4: missing --next should fail"
printf '%s\n' "$err" | grep -q -- '--next is required' \
    || fail "Test 4: expected '--next is required' on stderr, got: $err"
assert_unchanged "$F4" "$S4" "Test 4"

# =============================================================================
# Test 5: Invalid --next refusals (self, unknown, done, moved, superseded, bad M)
# =============================================================================
for bad_next in "7.1" "7.99" "5.12" "8.2" "13.1" "m7 close" "M07 close" "M99 close"; do
    rc=0
    "$CLOSE_SH" 7.1 --next "$bad_next" --root "$F4" >/dev/null 2>&1 || rc=$?
    [ "$rc" -ne 0 ] || fail "Test 5: --next '$bad_next' should fail"
done
assert_unchanged "$F4" "$S4" "Test 5"

# =============================================================================
# Test 6: Already-done / non-todo <cp> refusal
# =============================================================================
for bad_cp in "5.12" "8.2" "13.1" "9.99"; do
    rc=0
    "$CLOSE_SH" "$bad_cp" --next 7.2 --root "$F4" >/dev/null 2>&1 || rc=$?
    [ "$rc" -ne 0 ] || fail "Test 6: closing non-todo '$bad_cp' should fail"
done
assert_unchanged "$F4" "$S4" "Test 6"

# =============================================================================
# Test 7: Duplicate image-budget entry refusal (all-or-nothing)
# =============================================================================
F7="$WORK/f7"
S7="$WORK/s7"
make_fixture "$F7"
# Seed a duplicate entry for checkpoint 7.1 in docker/image-budget.json
python3 - "$F7/docker/image-budget.json" <<'PY'
import json, sys
p = sys.argv[1]
d = json.load(open(p, encoding="utf-8"))
d["additions"].append({"checkpoint": "7.1", "bytes": 100, "reason": "Pre-existing."})
with open(p, "w", encoding="utf-8") as fh:
    json.dump(d, fh, indent=2)
    fh.write("\n")
PY
snapshot_dir "$F7" "$S7"

rc=0
err=$(FAKE_DOCKER_SIZE=3600001000 "$CLOSE_SH" 7.1 --next 7.2 \
    --image-budget --image-reason "Duplicate test." --root "$F7" 2>&1 >/dev/null) || rc=$?
[ "$rc" -ne 0 ] || fail "Test 7: duplicate image-budget entry should fail"
printf '%s\n' "$err" | grep -q "duplicate image-budget entry for checkpoint 7.1" \
    || fail "Test 7: unexpected stderr: $err"
assert_unchanged "$F7" "$S7" "Test 7"

# =============================================================================
# Test 8: Over-cap, zero-delta, and failing docker inspect refusals
# =============================================================================
verified "$F4" 7.1
rc=0
err=$(FAKE_DOCKER_SIZE=4500100001 "$CLOSE_SH" 7.1 --next 7.2 \
    --image-budget --image-reason "Over cap." --root "$F4" 2>&1 >/dev/null) || rc=$?
[ "$rc" -ne 0 ] || fail "Test 8a: over-cap image should fail"
printf '%s\n' "$err" | grep -q "exceeds cap ceiling" \
    || fail "Test 8a: unexpected stderr: $err"

rc=0
err=$(FAKE_DOCKER_SIZE=3595000000 "$CLOSE_SH" 7.1 --next 7.2 \
    --image-budget --image-reason "Unchanged." --root "$F4" 2>&1 >/dev/null) || rc=$?
[ "$rc" -ne 0 ] || fail "Test 8b: zero-delta image should fail"
printf '%s\n' "$err" | grep -q "matches the recorded size" \
    || fail "Test 8b: unexpected stderr: $err"

rc=0
err=$(FAKE_DOCKER_FAIL=1 "$CLOSE_SH" 7.1 --next 7.2 \
    --image-budget --image-reason "Docker fail." --root "$F4" 2>&1 >/dev/null) || rc=$?
[ "$rc" -ne 0 ] || fail "Test 8c: failing docker inspect should fail"
printf '%s\n' "$err" | grep -q "simulated docker inspect failure" \
    || fail "Test 8c: unexpected stderr: $err"
assert_unchanged "$F4" "$S4" "Test 8"

# =============================================================================
# Test 9: No early-budget bypass flags & missing --image-reason refusal
# =============================================================================
for bad_flag in "--bytes=123" "--force" "--skip-budget" "--allow-over-budget" "--early-budget" "--budget-only"; do
    rc=0
    "$CLOSE_SH" 7.1 --next 7.2 "$bad_flag" --root "$F4" >/dev/null 2>&1 || rc=$?
    [ "$rc" -ne 0 ] || fail "Test 9: forbidden flag '$bad_flag' should fail"
done
rc=0
"$CLOSE_SH" 7.1 --next 7.2 --image-budget --root "$F4" >/dev/null 2>&1 || rc=$?
[ "$rc" -ne 0 ] || fail "Test 9: --image-budget without --image-reason should fail"
rc=0
"$CLOSE_SH" 7.1 --next 7.2 --image-reason "stray" --root "$F4" >/dev/null 2>&1 || rc=$?
[ "$rc" -ne 0 ] || fail "Test 9: --image-reason without --image-budget should fail"
assert_unchanged "$F4" "$S4" "Test 9"

# =============================================================================
# Test 10: Symlink refusal & pipe/newline injection refusal
# =============================================================================
F10="$WORK/f10"
make_fixture "$F10"
OUTSIDE="$WORK/outside.md"
cp "$F10/docs/v0.4.0/STATE.md" "$OUTSIDE"
rm "$F10/docs/v0.4.0/STATE.md"
ln -s "$OUTSIDE" "$F10/docs/v0.4.0/STATE.md"

rc=0
err=$("$CLOSE_SH" 7.1 --next 7.2 --root "$F10" 2>&1 >/dev/null) || rc=$?
[ "$rc" -ne 0 ] || fail "Test 10a: symlink target should be refused"
printf '%s\n' "$err" | grep -q "refusing symlink" \
    || fail "Test 10a: expected symlink refusal, got: $err"
cmp -s "$S4/docs/v0.4.0/STATE.md" "$OUTSIDE" \
    || fail "Test 10a: symlink target outside fixture was modified"

rc=0
"$CLOSE_SH" 7.1 --next 7.2 --summary "bad | pipe" --root "$F4" >/dev/null 2>&1 || rc=$?
[ "$rc" -ne 0 ] || fail "Test 10b: unescaped pipe in --summary should fail"
rc=0
"$CLOSE_SH" 7.1 --next 7.2 --summary "line1
line2" --root "$F4" >/dev/null 2>&1 || rc=$?
[ "$rc" -ne 0 ] || fail "Test 10c: newline in --summary should fail"
assert_unchanged "$F4" "$S4" "Test 10"

# =============================================================================
# Test 11: Atomic write safety (staging failure leaves zero partial writes/temps)
#          + malformed milestone heading refusal
# =============================================================================
F11="$WORK/f11"
S11="$WORK/s11"
make_fixture "$F11"
snapshot_dir "$F11" "$S11"
# Make docs/v0.4.0 read-only so staging STATE.md temp file fails AFTER index.md temp
# was created; index.md must NOT be renamed and its temp file must be cleaned up.
if [ "$(id -u)" -ne 0 ]; then
    chmod 555 "$F11/docs/v0.4.0"
    rc=0
    "$CLOSE_SH" 7.1 --next 7.2 --root "$F11" >/dev/null 2>&1 || rc=$?
    chmod 755 "$F11/docs/v0.4.0"
    [ "$rc" -ne 0 ] || fail "Test 11a: staging into read-only dir should fail"
    assert_unchanged "$F11" "$S11" "Test 11a"
fi

# Malformed milestone heading without trailing (<count>) must fail loudly.
F11B="$WORK/f11b"
make_fixture "$F11B"
python3 - "$F11B/docs/v0.4.0/checkpoints/index.md" <<'PY'
import sys
p = sys.argv[1]
txt = open(p, encoding="utf-8").read().replace("## M8: Native MISRA engine (2)", "## M8: Native MISRA engine")
open(p, "w", encoding="utf-8").write(txt)
PY
rc=0
err=$("$CLOSE_SH" 7.1 --next 7.2 --root "$F11B" 2>&1 >/dev/null) || rc=$?
[ "$rc" -ne 0 ] || fail "Test 11b: malformed milestone heading should fail"
printf '%s\n' "$err" | grep -q "malformed milestone heading" \
    || fail "Test 11b: unexpected stderr: $err"

# =============================================================================
# Test 12: Live copy of the real repo's v0.4.0 docs (recount + prose invariance)
# =============================================================================
F12="$WORK/f12"
mkdir -p "$F12/docker"
cp -R "$REPO_ROOT/docs" "$F12/docs" # all of it: the open-card table reads many files
cp "$REPO_ROOT/docker/image-budget.json" "$F12/docker/image-budget.json"
git_base "$F12"

# Pick todo checkpoint(s) from the live copy dynamically so this test stays
# green and non-vacuous across every future checkpoint commit.
todo_pair=$(python3 - "$F12/docs/v0.4.0/checkpoints/index.md" <<'PY'
import re, sys
todos = []
in_tbl = False
for line in open(sys.argv[1], encoding="utf-8"):
    if re.match(r"^## M\d+: ", line):
        in_tbl = False
    elif line.startswith("| ID |"):
        in_tbl = True
    elif in_tbl:
        if line.startswith("| :-"):
            continue
        if not line.startswith("|"):
            in_tbl = False
            continue
        parts = [p.strip() for p in line.strip().strip("|").split("|")]
        status = next((p for p in reversed(parts) if p), "")
        if status == "todo":
            todos.append(parts[0])
            if len(todos) == 2:
                break
if len(todos) == 2:
    print(f"{todos[0]}|{todos[1]}")
elif len(todos) == 1:
    print(f"{todos[0]}|M14 close")
PY
)

if [ -n "$todo_pair" ]; then
    live_cp=${todo_pair%%|*}
    live_next=${todo_pair#*|}
    # CP 9.13c: the live card still has open boxes, so its close is refused;
    # then its boxes are ticked and it gets an Evidence paragraph.
    # a reopened card keeps its ticked boxes, so there is nothing to refuse.
    if awk -v c="### CP $live_cp:" 'index($0, c) == 1 { p = 1; next } /^#{1,3} / { p = 0 } p && /^ *- \[ \]/ { f = 1 } END { exit !f }' \
        "$F12/docs/v0.4.0/checkpoints/M${live_cp%%.*}.md"; then
        rc=0
        err=$("$CLOSE_SH" "$live_cp" --next "$live_next" --root "$F12" 2>&1 >/dev/null) || rc=$?
        { [ "$rc" -eq 1 ] && printf '%s\n' "$err" | grep -q "open box"; } \
            || fail "Test 12: the live card $live_cp closed with open boxes (exit $rc): $err"
    fi
    python3 - "$F12/docs/v0.4.0/checkpoints/M${live_cp%%.*}.md" "$live_cp" <<'PY'
import re, sys
path, cp = sys.argv[1:]
out = []
inside = False
for line in open(path, encoding="utf-8"):
    if re.match(r"#{1,3} ", line):
        inside = line.startswith(f"### CP {cp}:")
        out.append(line)
        if inside:
            out.append("\n**Evidence.** Test 12.\n")
        continue
    out.append(re.sub(r"^(\s*- )\[ \]", r"\1[x]", line) if inside else line)
open(path, "w", encoding="utf-8").write("".join(out))
PY
    git -C "$F12" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qam "tick $live_cp" \
        || fail "Test 12: commit of the ticked card"
    verified "$F12" "$live_cp"
    sed -n '/^## Deferred/,$p' "$F12/docs/v0.4.0/STATE.md" >"$WORK/f12_tail_before"
    "$CLOSE_SH" "$live_cp" --next "$live_next" --date 2026-12-12 \
        --summary "Fixture close of CP $live_cp." --root "$F12" >/dev/null \
        || fail "Test 12: live copy close ($live_cp -> $live_next) failed"
    assert_recount_matches "$F12" "$live_cp"
    sed -n '/^## Deferred/,$p' "$F12/docs/v0.4.0/STATE.md" >"$WORK/f12_tail_after"
    cmp -s "$WORK/f12_tail_before" "$WORK/f12_tail_after" \
        || fail "Test 12: live copy prose sections after Done log were modified"
    # CP 9.13d: path.md lists the open cards; a close takes the card out of it
    # and a reopen puts it back.
    grep -q "^| $live_cp |" "$F12/docs/path.md" \
        && fail "Test 12: docs/path.md still lists the closed card $live_cp as open"
    "$CLOSE_SH" "$live_cp" --reopen --reason "Test 12." --root "$F12" >/dev/null 2>"$WORK/f12_err" \
        || fail "Test 12: reopen of the live copy failed: $(cat "$WORK/f12_err")"
    grep -q "^| $live_cp |" "$F12/docs/path.md" \
        || fail "Test 12: docs/path.md does not list the reopened card $live_cp"
else
    # All checkpoints done: still verify missing --next refusal on live copy.
    rc=0
    "$CLOSE_SH" 0.0 --root "$F12" >/dev/null 2>&1 || rc=$?
    [ "$rc" -ne 0 ] || fail "Test 12: expected refusal on live copy"
fi

# =============================================================================
# Test 13 (CP 8.11a): an unsigned loosening makes the close refuse, untouched
# =============================================================================
F13="$WORK/f13"
make_fixture "$F13"
mkdir -p "$F13/core/t_x"
printf '{"name": "t_x", "max_amendments": 9}\n' >"$F13/core/t_x/tartarus.json"
verified "$F13" 7.1
snapshot_dir "$F13" "$WORK/f13_snap"
rc=0
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-14 --root "$F13" >"$WORK/f13_out" 2>"$WORK/f13_err" || rc=$?
[ "$rc" -eq 1 ] || fail "Test 13: close with an unsigned loosening exited $rc, want 1"
grep -q 'strictness-check failed (exit 1); refusing to close' "$WORK/f13_err" \
    || fail "Test 13: refusal message missing"
grep -q 'LOOSENING e core/t_x/tartarus.json' "$WORK/f13_err" \
    || fail "Test 13: loosening line not shown"
assert_unchanged "$F13" "$WORK/f13_snap" "Test 13"

# =============================================================================
# Test 13b (CP 9.13h): a close that cannot refresh docs/path.md closes nothing
# =============================================================================
mkdir -p "$WORK/s"
cp -R "$(dirname "$CLOSE_SH")" "$WORK/s/scripts"
printf '#!/bin/sh\necho "no table" >&2\nexit 1\n' >"$WORK/s/scripts/plan-coherence.sh"
F13B="$WORK/f13b"
make_fixture "$F13B"
printf '{}\n' >"$F13B/docs/path.json"
verified "$F13B" 7.1
snapshot_dir "$F13B" "$WORK/f13b_snap"
rc=0
"$WORK/s/scripts/checkpoint-close.sh" 7.1 --next 7.2 --date 2026-12-14 --root "$F13B" >"$WORK/f13b_out" 2>"$WORK/f13b_err" || rc=$?
[ "$rc" -eq 1 ] || fail "Test 13b: a close without its path table exited $rc, want 1"
grep -q 'docs/path.md could not be refreshed (no table); nothing is closed' "$WORK/f13b_err" \
    || fail "Test 13b: the reason is missing"
assert_unchanged "$F13B" "$WORK/f13b_snap" "Test 13b"

# =============================================================================
# Test 14 (CP 8.12): a close after a saving records the net change, and the
# real drift-check image-budget edge agrees with the result
# =============================================================================
# The fixture already holds a saving (7.0: -5000000). The old code measured
# against release + positive additions (3600000000) and wrote -4999501 here.
F14="$WORK/f14"
make_fixture "$F14"
FAKE_DOCKER_ID=0123456789abcdef verified "$F14" 7.1
FAKE_DOCKER_SIZE=3595000499 FAKE_DOCKER_ID=0123456789abcdef \
    "$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-14 \
    --image-budget --image-reason "Small growth after a saving." \
    --root "$F14" >/dev/null || fail "Test 14: close after a saving failed"
python3 - "$F14/docker/image-budget.json" <<'PY' || fail "Test 14: entry after a saving wrong"
import json, sys
data = json.load(open(sys.argv[1], encoding="utf-8"))
last = data["additions"][-1]
assert last["checkpoint"] == "7.1" and last["bytes"] == 499, last
assert "3595000499 bytes, up from 3595000000" in last["reason"], last
assert data["release_bytes"] + sum(e["bytes"] for e in data["additions"]) == 3595000499
PY
drift_out=$(DRIFT_IMAGE_BYTES=3595000499 "$REPO_ROOT/scripts/drift-check.sh" --root "$F14" \
    --no-docker 2>&1) || true
printf '%s\n' "$drift_out" | grep -q '^OK image-budget: ' \
    || fail "Test 14: drift-check image-budget not OK after the close: $(printf '%s\n' "$drift_out" | grep image-budget)"

# =============================================================================
# Test 15 (CP 8.21j): gate missing -- a close that has no trailing pass stamp
# refuses the next close, untouched, and names the command that starts the run
# =============================================================================
F15="$WORK/f15"
make_fixture "$F15"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F15" >/dev/null 2>&1 \
    || fail "Test 15: setup close of 7.1 failed"
CLOSE71=$(commit_all "$F15" "close 7.1")
S15="$WORK/s15"
snapshot_dir "$F15" "$S15"
rc=0
err=$("$CLOSE_SH" 7.2 --next 7.3 --date 2026-12-16 --root "$F15" 2>&1 >/dev/null) || rc=$?
[ "$rc" -eq 1 ] || fail "Test 15: close with no trailing stamp exited $rc, want 1"
printf '%s\n' "$err" | grep -q "the previous card's trailing verify-run has no pass stamp; refusing to close" \
    || fail "Test 15: gate refusal message missing: $err"
printf '%s\n' "$err" | grep -qF "scripts/trailing-verify.sh start $CLOSE71" \
    || fail "Test 15: gate refusal does not name the start command: $err"
assert_unchanged "$F15" "$S15" "Test 15"

# =============================================================================
# Test 16 (CP 8.21j): gate fail -- a fail stamp refuses and names FAILED + the log
# =============================================================================
F16="$WORK/f16"
make_fixture "$F16"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F16" >/dev/null 2>&1 \
    || fail "Test 16: setup close of 7.1 failed"
CLOSE71B=$(commit_all "$F16" "close 7.1")
printf '%s fail /logs/x.log\n' "$CLOSE71B" >"$TARTARUS_STAMP_DIR/$CLOSE71B"
S16="$WORK/s16"
snapshot_dir "$F16" "$S16"
rc=0
err=$("$CLOSE_SH" 7.2 --next 7.3 --date 2026-12-16 --root "$F16" 2>&1 >/dev/null) || rc=$?
[ "$rc" -eq 1 ] || fail "Test 16: close with a fail stamp exited $rc, want 1"
printf '%s\n' "$err" | grep -q 'FAILED' || fail "Test 16: gate refusal must say FAILED: $err"
printf '%s\n' "$err" | grep -q '/logs/x.log' || fail "Test 16: gate refusal must name the log: $err"
assert_unchanged "$F16" "$S16" "Test 16"

# =============================================================================
# Test 17 (CP 8.21j): gate running with TARTARUS_TRAILING_WAIT=0 -- refuses at
# once, naming 'still running'
# =============================================================================
F17="$WORK/f17"
make_fixture "$F17"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F17" >/dev/null 2>&1 \
    || fail "Test 17: setup close of 7.1 failed"
CLOSE71C=$(commit_all "$F17" "close 7.1")
sleep_pid
printf '%s running %s %s /logs/running.log\n' "$CLOSE71C" "$sleep_pid" "$sleep_start" \
    >"$TARTARUS_STAMP_DIR/$CLOSE71C.running"
S17="$WORK/s17"
snapshot_dir "$F17" "$S17"
rc=0
err=$(TARTARUS_TRAILING_WAIT=0 "$CLOSE_SH" 7.2 --next 7.3 --date 2026-12-16 --root "$F17" 2>&1 >/dev/null) || rc=$?
[ "$rc" -eq 1 ] || fail "Test 17: close while the previous run is going exited $rc, want 1"
printf '%s\n' "$err" | grep -q 'still running' \
    || fail "Test 17: gate refusal must say 'still running': $err"
assert_unchanged "$F17" "$S17" "Test 17"
kill "$sleep_pid" 2>/dev/null || true
rm -f "$TARTARUS_STAMP_DIR/$CLOSE71C.running"

# =============================================================================
# Test 18 (CP 8.21j): gate waits while the run is going, then passes
# =============================================================================
F18="$WORK/f18"
make_fixture "$F18"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F18" >/dev/null 2>&1 \
    || fail "Test 18: setup close of 7.1 failed"
CLOSE71D=$(commit_all "$F18" "close 7.1")
sleep_pid
printf '%s running %s %s /logs/wait.log\n' "$CLOSE71D" "$sleep_pid" "$sleep_start" \
    >"$TARTARUS_STAMP_DIR/$CLOSE71D.running"
(
    sleep 2
    printf '%s pass /logs/wait.log\n' "$CLOSE71D" >"$TARTARUS_STAMP_DIR/$CLOSE71D.tmp"
    mv -f "$TARTARUS_STAMP_DIR/$CLOSE71D.tmp" "$TARTARUS_STAMP_DIR/$CLOSE71D"
) &
WRITER18=$!
rc=0
err=$(TARTARUS_TRAILING_WAIT=20 "$CLOSE_SH" 7.2 --next 7.3 --date 2026-12-16 --root "$F18" 2>&1 >/dev/null) || rc=$?
wait "$WRITER18" 2>/dev/null || true
kill "$sleep_pid" 2>/dev/null || true
[ "$rc" -eq 0 ] || fail "Test 18: close after the gate waited for a pass exited $rc, want 0: $err"
grep -qxF '| 7.2 | Generate rule docs | 7.1 | Rev 8.3 Q17 | none | done |' \
    "$F18/docs/v0.4.0/checkpoints/index.md" || fail "Test 18: row 7.2 not flipped to done"

# =============================================================================
# Test 19 (CP 8.21j): gate crashed -- a .running record of a dead pid refuses
# =============================================================================
F19="$WORK/f19"
make_fixture "$F19"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F19" >/dev/null 2>&1 \
    || fail "Test 19: setup close of 7.1 failed"
CLOSE71E=$(commit_all "$F19" "close 7.1")
sh -c 'exit 0' &
dead_pid=$!
wait "$dead_pid" || true
printf '%s running %s 0 /logs/crashed.log\n' "$CLOSE71E" "$dead_pid" \
    >"$TARTARUS_STAMP_DIR/$CLOSE71E.running"
S19="$WORK/s19"
snapshot_dir "$F19" "$S19"
rc=0
err=$("$CLOSE_SH" 7.2 --next 7.3 --date 2026-12-16 --root "$F19" 2>&1 >/dev/null) || rc=$?
[ "$rc" -eq 1 ] || fail "Test 19: close with a crashed record exited $rc, want 1"
printf '%s\n' "$err" | grep -q 'stopped before it finished' \
    || fail "Test 19: gate refusal must say the run stopped before it finished: $err"
assert_unchanged "$F19" "$S19" "Test 19"
rm -f "$TARTARUS_STAMP_DIR/$CLOSE71E.running"

# =============================================================================
# Test 20 (CP 8.21j): gate pass -- the close succeeds and stderr carries the
# start-HEAD reminder
# =============================================================================
F20="$WORK/f20"
make_fixture "$F20"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F20" >/dev/null 2>&1 \
    || fail "Test 20: setup close of 7.1 failed"
CLOSE71F=$(commit_all "$F20" "close 7.1")
stamp_pass "$CLOSE71F"
rc=0
TARTARUS_TRAILING_WAIT=0 "$CLOSE_SH" 7.2 --next 7.3 --date 2026-12-16 --root "$F20" \
    >/dev/null 2>"$WORK/f20_err" || rc=$?
[ "$rc" -eq 0 ] || fail "Test 20: close after a pass stamp exited $rc, want 0: $(cat "$WORK/f20_err")"
grep -qF 'after committing the close, start its trailing run: scripts/trailing-verify.sh start HEAD' \
    "$WORK/f20_err" || fail "Test 20: the start-HEAD reminder is missing from stderr"
grep -qxF '| 7.2 | Generate rule docs | 7.1 | Rev 8.3 Q17 | none | done |' \
    "$F20/docs/v0.4.0/checkpoints/index.md" || fail "Test 20: row 7.2 not flipped to done"

# =============================================================================
# Test 21 (CP 8.21j): --reopen flips the row back to todo, recounts Totals and
# writes Current / Next / Done-log as specified
# =============================================================================
F21="$WORK/f21"
make_fixture "$F21"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F21" >/dev/null \
    || fail "Test 21: setup close of 7.1 failed"
out=$("$CLOSE_SH" 7.1 --reopen --date 2026-12-17 \
    --reason "Trailing verify-run failed (log /logs/x.log)" --root "$F21") \
    || fail "Test 21: reopen of CP 7.1 failed"
printf '%s\n' "$out" \
    | grep -q 'reopened CP 7.1; Next is CP 7.1 (2 done, 5 to do, 1 superseded, 1 moved; 9 rows / 7 active)' \
    || fail "Test 21: unexpected reopen stdout: $out"
# shellcheck disable=SC2016
grep -qxF '| 7.1 | Add `scripts/checkpoint-close.sh` | 5.12 | Rev 8.3 Q16 | none | todo |' \
    "$F21/docs/v0.4.0/checkpoints/index.md" || fail "Test 21: index row 7.1 not flipped back to todo"
grep -q 'after reopening CP 7\.1 |$' "$F21/docs/v0.4.0/STATE.md" \
    || fail "Test 21: Plan revision clause missing"
# shellcheck disable=SC2016
grep -qxF '| **Current** | **CP 7.1 reopened (2026-12-17).** Trailing verify-run failed (log /logs/x.log). |' \
    "$F21/docs/v0.4.0/STATE.md" || fail "Test 21: Current row wrong after reopen"
# shellcheck disable=SC2016
grep -qxF '| **Next** | **CP 7.1: Add `scripts/checkpoint-close.sh`** (reopened 2026-12-17: fix what its trailing verify-run found, then close it again; card in `checkpoints/M7.md`). |' \
    "$F21/docs/v0.4.0/STATE.md" || fail "Test 21: Next row wrong after reopen"
grep -q '^| 2026-12-17 | 7\.1 (reopened) | Trailing verify-run failed (log /logs/x\.log)\. |$' \
    "$F21/docs/v0.4.0/STATE.md" || fail "Test 21: Done log reopen row wrong"

# =============================================================================
# Test 22 (CP 8.21j): --reopen refusals -- not done, --next given, no --reason
# =============================================================================
F22="$WORK/f22"
make_fixture "$F22"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F22" >/dev/null \
    || fail "Test 22: setup close of 7.1 failed"
S22="$WORK/s22"
snapshot_dir "$F22" "$S22"
rc=0
"$CLOSE_SH" 7.2 --reopen --reason "Not done yet" --root "$F22" >/dev/null 2>&1 || rc=$?
[ "$rc" -eq 1 ] || fail "Test 22a: reopening a todo card exited $rc, want 1"
rc=0
"$CLOSE_SH" 7.1 --reopen --next 7.2 --reason "With next" --root "$F22" >/dev/null 2>&1 || rc=$?
[ "$rc" -eq 2 ] || fail "Test 22b: --reopen with --next exited $rc, want 2"
rc=0
"$CLOSE_SH" 7.1 --reopen --root "$F22" >/dev/null 2>&1 || rc=$?
[ "$rc" -eq 2 ] || fail "Test 22c: --reopen without --reason exited $rc, want 2"
assert_unchanged "$F22" "$S22" "Test 22"

# =============================================================================
# Test 23 (CP 8.21j): a card closes again after a reopen (its gate checks the
# earlier close, not the reopened one), and a second close without a reopen is
# refused
# =============================================================================
F23="$WORK/f23"
make_fixture "$F23"
"$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-16 --root "$F23" >/dev/null \
    || fail "Test 23: setup close of 7.1 failed"
CLOSE71G=$(commit_all "$F23" "close 7.1")
TARTARUS_TRAILING_WAIT=0 "$CLOSE_SH" 7.1 --reopen --date 2026-12-17 \
    --reason "Trailing verify-run failed (log /logs/x.log)" --root "$F23" >/dev/null \
    || fail "Test 23: reopen of CP 7.1 failed"
commit_all "$F23" "reopen 7.1" >/dev/null
# No stamp for the reopen commit: the gate must look past it, at the earlier close.
stamp_pass "$CLOSE71G"
# A reopened card was not right, so its stamp went with the reopen (CP 9.19a).
rc=0
err=$(TARTARUS_TRAILING_WAIT=0 "$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-18 --root "$F23" 2>&1 >/dev/null) || rc=$?
{ [ "$rc" -eq 1 ] && printf '%s\n' "$err" | grep -q "CP 7.1 has no stamp"; } \
    || fail "Test 23: a reopened card closed on its old stamp (exit $rc): $err"
verified "$F23" 7.1
rc=0
out=$(TARTARUS_TRAILING_WAIT=0 "$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-18 --root "$F23" 2>"$WORK/f23_err") || rc=$?
[ "$rc" -eq 0 ] || fail "Test 23: closing again after a reopen exited $rc, want 0: $(cat "$WORK/f23_err")"
printf '%s\n' "$out" | grep -q 'closed CP 7.1' || fail "Test 23: unexpected close stdout: $out"
# shellcheck disable=SC2016
grep -qxF '| 7.1 | Add `scripts/checkpoint-close.sh` | 5.12 | Rev 8.3 Q16 | none | done |' \
    "$F23/docs/v0.4.0/checkpoints/index.md" || fail "Test 23: row 7.1 not done again"
S23="$WORK/s23"
snapshot_dir "$F23" "$S23"
rc=0
err=$(TARTARUS_TRAILING_WAIT=0 "$CLOSE_SH" 7.1 --next 7.2 --date 2026-12-18 --root "$F23" 2>&1 >/dev/null) || rc=$?
[ "$rc" -eq 1 ] || fail "Test 23: a second close without a reopen exited $rc, want 1"
printf '%s\n' "$err" | grep -q "checkpoint 7.1 has status 'done' in index.md, expected 'todo'" \
    || fail "Test 23: unexpected duplicate-close refusal: $err"
assert_unchanged "$F23" "$S23" "Test 23"

# =============================================================================
# Test 24 (CP 9.13c): a card with an open box, without a box, without its
# Evidence paragraph or without a section is not closed, and nothing is written
# =============================================================================
card_refused() { # <name> <python edit of the text t> <message>
    F24="$WORK/f24-$1"
    make_fixture "$F24"
    python3 - "$F24/docs/v0.4.0/checkpoints/M7.md" "$2" <<'PY' || fail "Test 24 $1: edit"
import sys
path, edit = sys.argv[1:]
t = open(path, encoding="utf-8").read()
scope = {"t": t}
exec(edit, scope)
assert scope["t"] != t, "the edit changed nothing"
open(path, "w", encoding="utf-8").write(scope["t"])
PY
    S24="$WORK/s24-$1"
    snapshot_dir "$F24" "$S24"
    rc=0
    err=$("$CLOSE_SH" 7.1 --next 7.2 --root "$F24" 2>&1 >/dev/null) || rc=$?
    [ "$rc" -eq 1 ] || fail "Test 24 $1: exited $rc, want 1: $err"
    printf '%s\n' "$err" | grep -qF -- "$3" || fail "Test 24 $1: unexpected refusal: $err"
    assert_unchanged "$F24" "$S24" "Test 24 $1"
}
card_refused open-box 't = t.replace("- [x] The second", "- [ ] The second", 1)' "CP 7.1 has 1 open box(es)"
card_refused open-star 't = t.replace("- [x] The second", "  * [ ] The second", 1)' "CP 7.1 has 1 open box(es)"
card_refused open-numbered 't = t.replace("- [x] The second", "2. [ ] The second", 1)' "CP 7.1 has 1 open box(es)"
card_refused odd-mark 't = t.replace("- [x] The second", "- [~] The second", 1)' "CP 7.1 has 1 open box(es)"
card_refused open-wide 't = t.replace("- [x] The second", "> - [  ] The second", 1)' "CP 7.1 has 1 open box(es)"
card_refused all-open 't = t.replace("- [x]", "- [ ]", 2)' "CP 7.1 has 2 open box(es)"
card_refused no-box 't = t.replace("- [x]", "-", 2)' "CP 7.1 has no ticked box"
card_refused no-evidence 't = t.replace("**Evidence.** Proven by a test.", "Proven by a test.", 1)' 'has no "**Evidence.**" paragraph'
card_refused empty-evidence 't = t.replace("**Evidence.** Proven by a test.", "**Evidence.**", 1)' 'has no "**Evidence.**" paragraph'
# shellcheck disable=SC2016
card_refused fenced-evidence 't = t.replace("**Evidence.** Proven by a test.", "```text\n**Evidence.** Proven by a test.\n```", 1)' 'has no "**Evidence.**" paragraph'
card_refused no-card 't = t.replace("### CP 7.1:", "### CP 7.1b:", 1)' "has no card for CP 7.1"
card_refused two-cards 't = t.replace("### CP 7.2:", "### CP 7.1:", 1)' "a second card for CP 7.1"
card_refused open-fence 't = t.replace("```\n\n**Evidence", "\n**Evidence", 3)' "a code fence that never ends"
# An open box of another card is that card's; a dated Evidence paragraph counts.
F24="$WORK/f24-pass"
make_fixture "$F24"
python3 - "$F24/docs/v0.4.0/checkpoints/M7.md" <<'PY' || fail "Test 24 pass: edit"
import sys
t = open(sys.argv[1], encoding="utf-8").read()
head, tail = t.split("### CP 7.2:")
head = head.replace("**Evidence.**", "- [a link](x.md) is no box.\n\n**Evidence (2026-12-22).**")
open(sys.argv[1], "w", encoding="utf-8").write(head + "### CP 7.2:" + tail.replace("- [x]", "- [ ]"))
PY
"$CLOSE_SH" 7.1 --next 7.2 --root "$F24" >/dev/null 2>"$WORK/f24_err" \
    || fail "Test 24 pass: refused: $(cat "$WORK/f24_err")"

# =============================================================================
# Test 25 (CP 9.19a): no close without a stamp of card-verify.sh that fits the
# tree, the Verify block and the image; nothing is written
# =============================================================================
F25="$WORK/f25"
stamp_refused() { # <label> <message>; $F25 as it is
    snapshot_dir "$F25" "$WORK/s25"
    rc=0
    err=$("$CLOSE_SH" 7.1 --next 7.2 --root "$F25" 2>&1 >/dev/null) || rc=$?
    [ "$rc" -eq 1 ] || fail "Test 25 $1: exited $rc, want 1: $err"
    printf '%s\n' "$err" | grep -qF -- "$2" || fail "Test 25 $1: unexpected refusal: $err"
    assert_unchanged "$F25" "$WORK/s25" "Test 25 $1"
}
make_fixture "$F25"
rm "$TARTARUS_STAMP_DIR/cards/v0.4.0-7.1.json"
stamp_refused never-verified "CP 7.1 has no stamp of scripts/card-verify.sh"
verified "$F25" 7.1
echo 'package x' >"$F25/red_test.go"
stamp_refused new-file "1 file(s) are not as scripts/card-verify.sh 7.1 saw them: red_test.go"
rm "$F25/red_test.go"
sed -i 's/"cap_bytes": 4500000000/"cap_bytes": 4400000000/' "$F25/docker/image-budget.json"
stamp_refused changed-file "saw them: docker/image-budget.json"
sed -i 's/"cap_bytes": 4400000000/"cap_bytes": 4500000000/' "$F25/docker/image-budget.json"
sed -i '/^### CP 7.1:/,/^### CP 7.2:/s/^test -d docs$/true/' "$F25/docs/v0.4.0/checkpoints/M7.md"
stamp_refused changed-block "the Verify block of CP 7.1 is not the one that ran"
sed -i '/^### CP 7.1:/,/^### CP 7.2:/s/^true$/test -d docs/' "$F25/docs/v0.4.0/checkpoints/M7.md"
# The next card gets an empty check, once in place of its own and once in front of it.
cp "$F25/docs/v0.4.0/checkpoints/M7.md" "$WORK/m7_25.md"
sed -i '/^### CP 7.2:/,$s/^test -d docs$/true/' "$F25/docs/v0.4.0/checkpoints/M7.md"
stamp_refused next-block "saw them: docs/v0.4.0/checkpoints/M7.md"
awk '/^### CP / { own = /^### CP 7\.2:/ } own && /^\*\*Verify\.\*\*$/ { print "**Verify.**\n```bash\ntrue\n```\n\n**Before.**"; own = 0; next } { print }' \
    "$WORK/m7_25.md" >"$F25/docs/v0.4.0/checkpoints/M7.md"
stamp_refused next-block-in-front "saw them: docs/v0.4.0/checkpoints/M7.md"
cp "$WORK/m7_25.md" "$F25/docs/v0.4.0/checkpoints/M7.md"
export FAKE_DOCKER_ID=0000111122223333
stamp_refused other-image "the image tartarus:dev is not the one that CP 7.1 was verified with"
unset FAKE_DOCKER_ID
export FAKE_DOCKER_FAIL=1
stamp_refused no-docker "the id of the image tartarus:dev cannot be read"
unset FAKE_DOCKER_FAIL
# The way to the close (boxes, Evidence, STATE.md, the ledger) leaves the stamp good.
sed -i 's/^\*\*Evidence\.\*\*/& Later./' "$F25/docs/v0.4.0/checkpoints/M7.md"
echo '- a note' >>"$F25/docs/v0.4.0/STATE.md"
"$CLOSE_SH" 7.1 --next 7.2 --root "$F25" >/dev/null 2>"$WORK/f25_err" \
    || fail "Test 25: refused after the paperwork: $(cat "$WORK/f25_err")"

# The next card on top of a close that no commit has: that one must still fit too.
echo 'package x' >"$F25/next_test.go"
verified "$F25" 7.2
rc=0
err=$("$CLOSE_SH" 7.2 --next 7.3 --root "$F25" 2>&1 >/dev/null) || rc=$?
{ [ "$rc" -eq 1 ] && printf '%s\n' "$err" | grep -qF "not as scripts/card-verify.sh 7.1 saw them: next_test.go"; } \
    || fail "Test 25: closed 7.2 on top of an uncommitted close (exit $rc): $err"
rm "$F25/next_test.go"

# The gate can wait for an hour: what changes in that time counts too.
CLOSE25=$(commit_all "$F25" "close 7.1")
verified "$F25" 7.2
sleep_pid
printf '%s running %s %s /logs/wait.log\n' "$CLOSE25" "$sleep_pid" "$sleep_start" \
    >"$TARTARUS_STAMP_DIR/$CLOSE25.running"
(
    sleep 2
    echo 'package x' >"$F25/red_test.go"
    printf '%s pass /logs/wait.log\n' "$CLOSE25" >"$TARTARUS_STAMP_DIR/$CLOSE25.tmp"
    mv -f "$TARTARUS_STAMP_DIR/$CLOSE25.tmp" "$TARTARUS_STAMP_DIR/$CLOSE25"
) &
WRITER25=$!
rc=0
err=$(TARTARUS_TRAILING_WAIT=20 "$CLOSE_SH" 7.2 --next 7.3 --root "$F25" 2>&1 >/dev/null) || rc=$?
wait "$WRITER25" 2>/dev/null || true
kill "$sleep_pid" 2>/dev/null || true
{ [ "$rc" -eq 1 ] && printf '%s\n' "$err" | grep -qF "saw them: red_test.go"; } \
    || fail "Test 25: a file that came during the wait went unseen (exit $rc): $err"

# =============================================================================
# Test 26 (CP 9.19a): the next plan, with an index in another form (a link in the
# ID, the Status in front, other columns): read, closed and counted; a form that
# the reader does not know is refused, never read as "no card"
# =============================================================================
F26="$WORK/f26"
make_fixture "$F26"
sed -i 's/| todo |$/| done |/' "$F26/docs/v0.4.0/checkpoints/index.md"
mkdir -p "$F26/docs/v0.4.1/checkpoints"
sed -e 's/CP 5\.12 done (2026-12-10)/Rev 1 signed/' -e 's/^| 2026-12-10 | 5\.12 .*//' \
    "$F26/docs/v0.4.0/STATE.md" >"$F26/docs/v0.4.1/STATE.md"
sed -i 's/CP 5\.12 done (2026-12-10)/CP 7.3 done (2026-12-11)/' "$F26/docs/v0.4.0/STATE.md"
cat >"$F26/docs/v0.4.1/checkpoints/index.md" <<'EOF'
# v0.4.1 checkpoint index (Fixture)

**Totals:** **2 checkpoint rows (2 active, 0 superseded, 0 moved)** in 1 milestones: M1 2.

## M1: Every bug class (2)

| Status | ID | Title | Serves |
| :-: | :- | :- | :- |
| todo | [1.1](M1.md#cp-11) | First card | E1 |
| **todo** | [1.2](M1.md#cp-12) | Second card | E1 |
EOF
sed -n '/^### CP 7.1:/,/^\*\*Evidence/p' "$F26/docs/v0.4.0/checkpoints/M7.md" \
    | sed 's/^### CP 7.1:/### CP 1.1:/' >"$F26/docs/v0.4.1/checkpoints/M1.md"
sha=$(commit_all "$F26" "import the plan of v0.4.1")
stamp_pass "$sha" # the fixture closes every card of v0.4.0 in that commit
verified "$F26" 1.1 v0.4.1
out=$("$CLOSE_SH" 1.1 --next 1.2 --root "$F26" 2>"$WORK/f26_err") \
    || fail "Test 26: a card of v0.4.1 did not close: $(cat "$WORK/f26_err")"
printf '%s\n' "$out" | grep -qF "closed CP 1.1 -> next CP 1.2 (1 done, 1 to do" || fail "Test 26: stdout: $out"
grep -qxF '| done | [1.1](M1.md#cp-11) | First card | E1 |' "$F26/docs/v0.4.1/checkpoints/index.md" \
    || fail "Test 26: row 1.1 not flipped"
grep -qF '| **Next** | **CP 1.2: Second card**' "$F26/docs/v0.4.1/STATE.md" || fail "Test 26: Next is wrong"
sha=$(commit_all "$F26" "close 1.1")
sed -i 's/^| Status | ID /| State | Card /' "$F26/docs/v0.4.1/checkpoints/index.md"
snapshot_dir "$F26" "$WORK/s26"
rc=0
err=$("$CLOSE_SH" 1.2 --next "M1 close" --root "$F26" 2>&1 >/dev/null) || rc=$?
{ [ "$rc" -eq 1 ] && printf '%s\n' "$err" | grep -qF "no table with the columns ID and Status"; } \
    || fail "Test 26: an index in an unknown form (exit $rc): $err"
assert_unchanged "$F26" "$WORK/s26" "Test 26"

printf '%s\n' 'checkpoint-close: all tests passed'
