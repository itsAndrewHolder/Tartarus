#!/bin/sh
# scripts/test-checkpoint-close.sh (CP 7.19h, Rev 8.3 Q16): hermetic offline
# test suite for scripts/checkpoint-close.sh over fixture copies of the docs.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)
CLOSE_SH="$SCRIPT_DIR/checkpoint-close.sh"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/checkpoint-close-test.XXXXXX")
cleanup() {
    # Restore permissions in case an error occurred during the read-only test.
    chmod -R u+w "$WORK" 2>/dev/null || true
    rm -rf "$WORK"
}
trap cleanup EXIT HUP INT TERM

fail() {
    printf 'test-checkpoint-close: FAIL: %s\n' "$1" >&2
    exit 1
}

# --- 0. Shell syntax check (+ shellcheck -s sh when available) ---
sh -n "$CLOSE_SH" "$SCRIPT_DIR/test-checkpoint-close.sh" \
    || fail "sh -n syntax check failed"
if command -v shellcheck >/dev/null 2>&1; then
    shellcheck -s sh "$CLOSE_SH" "$SCRIPT_DIR/test-checkpoint-close.sh" \
        || fail "shellcheck -s sh failed"
fi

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
    printf '%s sha256:%s\n' "${FAKE_DOCKER_SIZE:-3680000000}" "${FAKE_DOCKER_ID:-abcdef0123456789}"
    exit 0
fi
printf 'unexpected fake docker invocation: %s\n' "$*" >&2
exit 2
FAKE
chmod +x "$FAKEBIN/docker"
PATH="$FAKEBIN:$PATH"
export PATH

# --- Helper: commit a fixture as branch main (CP 8.11a: checkpoint-close runs
# scripts/strictness-check.sh, which compares the tree with merge-base HEAD main)
git_base() {
    git -C "$1" init -q -b main || fail "git_base init $1"
    git -C "$1" add -A || fail "git_base add $1"
    git -C "$1" -c user.name=t -c user.email=t@example.invalid \
        -c commit.gpgsign=false commit -qm base || fail "git_base commit $1"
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
printf '%s\n' "$err" | grep -q "docker image inspect" \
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
mkdir -p "$F12/docs/v0.4.0/checkpoints" "$F12/docker"
cp "$REPO_ROOT/docs/v0.4.0/checkpoints/index.md" "$F12/docs/v0.4.0/checkpoints/index.md"
cp "$REPO_ROOT/docs/v0.4.0/STATE.md" "$F12/docs/v0.4.0/STATE.md"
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
    sed -n '/^## Deferred/,$p' "$F12/docs/v0.4.0/STATE.md" >"$WORK/f12_tail_before"
    "$CLOSE_SH" "$live_cp" --next "$live_next" --date 2026-12-12 \
        --summary "Fixture close of CP $live_cp." --root "$F12" >/dev/null \
        || fail "Test 12: live copy close ($live_cp -> $live_next) failed"
    assert_recount_matches "$F12" "$live_cp"
    sed -n '/^## Deferred/,$p' "$F12/docs/v0.4.0/STATE.md" >"$WORK/f12_tail_after"
    cmp -s "$WORK/f12_tail_before" "$WORK/f12_tail_after" \
        || fail "Test 12: live copy prose sections after Done log were modified"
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
# Test 14 (CP 8.12): a close after a saving records the net change, and the
# real drift-check image-budget edge agrees with the result
# =============================================================================
# The fixture already holds a saving (7.0: -5000000). The old code measured
# against release + positive additions (3600000000) and wrote -4999501 here.
F14="$WORK/f14"
make_fixture "$F14"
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
    --mirrors-dir "$WORK/no-mirrors" --no-docker 2>&1) || true
printf '%s\n' "$drift_out" | grep -q '^OK image-budget: ' \
    || fail "Test 14: drift-check image-budget not OK after the close: $(printf '%s\n' "$drift_out" | grep image-budget)"

printf '%s\n' 'checkpoint-close: all tests passed'
