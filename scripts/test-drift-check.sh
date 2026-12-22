#!/bin/sh
# scripts/test-drift-check.sh (CP 7.19j, Rev 8.3 Q16 & Q17): fixture tests for
# scripts/drift-check.sh, including regression fixtures for the four drifts
# Rev 8.3 fixed and section-aware / no-first-match proofs.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)
DRIFT_SH="$SCRIPT_DIR/drift-check.sh"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/test-drift-check.XXXXXX")
cleanup() {
    chmod -R u+w "$WORK" 2>/dev/null || true
    rm -rf "$WORK"
}
trap cleanup EXIT HUP INT TERM

# CP 8.21j: the trailing-verify edge runs the real scripts/trailing-verify.sh
# next to drift-check.sh with --root <fixture>; it reads the stamp dir named
# by TARTARUS_STAMP_DIR. Keep every run away from the user's real stamps.
export TARTARUS_STAMP_DIR="$WORK/stamps"
mkdir -p "$TARTARUS_STAMP_DIR"

fresh_stamps() {
    _s="$WORK/stamps-$1"
    rm -rf "$_s"
    mkdir -p "$_s"
    printf '%s' "$_s"
}

fail() {
    printf 'test-drift-check: FAIL: %s\n' "$1" >&2
    exit 1
}

# Syntax check (and shellcheck if installed on host).
sh -n "$DRIFT_SH" "$SCRIPT_DIR/test-drift-check.sh" || fail "sh -n failed"
if command -v shellcheck >/dev/null 2>&1; then
    shellcheck -s sh "$DRIFT_SH" "$SCRIPT_DIR/test-drift-check.sh" || fail "shellcheck failed"
fi

# Fake docker binary driven by FAKE_DOCKER_SIZE / FAKE_DOCKER_FAIL.
FAKEBIN="$WORK/fakebin"
mkdir -p "$FAKEBIN"
cat >"$FAKEBIN/docker" <<'EOF'
#!/bin/sh
set -eu
if [ "${FAKE_DOCKER_FAIL:-0}" = "1" ]; then
    echo "Error: No such image" >&2
    exit 1
fi
if [ "${1:-}" = "image" ] && [ "${2:-}" = "inspect" ]; then
    printf '%s\n' "${FAKE_DOCKER_SIZE:-3300}"
    exit 0
fi
echo "unexpected docker args: $*" >&2
exit 2
EOF
chmod +x "$FAKEBIN/docker"

# Every fixture root is a git work tree with a `main` branch: the strictness
# edge's default base is `git merge-base HEAD main`.
git_base() {
    git -C "$1" init -q -b main || fail "git_base: git init in $1"
    git -C "$1" add -A || fail "git_base: git add in $1"
    git -C "$1" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm base \
        || fail "git_base: cannot create base commit in $1"
}

make_fixture() {
    dir="$1"
    mdir="$2"
    mkdir -p \
        "$dir/docs/v0.4.0/checkpoints" \
        "$dir/docs/v0.4.1" \
        "$dir/docs/v0.6.0" \
        "$dir/internal/timing" \
        "$dir/internal/contract" \
        "$dir/docker" \
        "$dir/core/t_json" \
        "$dir/core/t_sha256" \
        "$mdir/tartarus-json" \
        "$mdir/tartarus-sha256"

    cat >"$dir/docs/v0.4.0/checkpoints/index.md" <<'EOF'
# v0.4.0 checkpoint index (fixture)

Retracted history note: earlier draft had 999 checkpoint rows (888 active).

**Totals:** **5 checkpoint rows (5 active, 0 superseded, 0 moved)** in 3 milestones: M7 2 · M9 2 · M13 1.

**Placement decisions taken in this index.**
- `t_threads` (Q25 + note) lands in **M9 as 9.12**, after the cross-thread paging protocol (9.9).

## M7: Memory and scripts (2)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 7.1 | Add `a|b` pipe-in-backticks check | none | Q1 | new | done |
| 7.2 | Second M7 task | 7.1 | Q2 | new | todo |

## M9: Concurrency (2)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 9.9 | Cross-thread paging protocol | 7.1 | Q25 | new | done |
| 9.12 | Build `t_threads` pool | 9.9 | Q25 | new | todo |

## M13: Self-audit (1)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 13.8 | Wire `core/t_json` into bench (>= 1.00x reference) | 7.1 | Q16 | new | todo |
EOF

    cat >"$dir/docs/v0.4.0/checkpoints/milestones.md" <<'EOF'
# Milestones (fixture)

## M7: Memory and scripts
**Checkpoints.** 7.1 … 7.2 (2)

## M9: Concurrency
**Checkpoints.** 9.9, 9.12 (2)

## M13: Self-audit
**Checkpoints.** 13.8 (1)
EOF

    cat >"$dir/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7 (fixture)

### CP 7.1: Add `a|b` pipe-in-backticks check

| Field | Value |
| :- | :- |
| Depends on | none |

**Goal.** Done card.

**Verify.**
```bash
for s in core/*/; do ./bin/tartarus check "$s"; done   # every core/* slice
ls core/*.c >/dev/null || true
```

### CP 7.2: Second M7 task

| Field | Value |
| :- | :- |
| Depends on | 7.1 |

**Context for a cold start.** Historical note mentioning bare "≥ 1.00×" wording.

**Goal.** Pending card.
EOF

    cat >"$dir/docs/v0.4.0/checkpoints/M9.md" <<'EOF'
# M9 (fixture)

### CP 9.9: Cross-thread paging protocol

| Field | Value |
| :- | :- |
| Depends on | 7.1 |

**Goal.** Done card.

### CP 9.12: Build `t_threads` pool

| Field | Value |
| :- | :- |
| Depends on | 9.9 |

**Goal.** Pending card.
EOF

    cat >"$dir/docs/v0.4.0/checkpoints/M13.md" <<'EOF'
# M13 (fixture)

### CP 13.8: Wire `core/t_json` into bench (>= 1.00x reference)

| Field | Value |
| :- | :- |
| Depends on | 7.1 |

**Goal.** Frozen card with bare >= 1.00x, overridden in STATE.md carry-forward.
EOF

    cat >"$dir/docs/v0.4.0/STATE.md" <<'EOF'
# v0.4.0 progress state (fixture)

| Field | Value |
| :- | :- |
| Plan revision | Rev 8.2 (999 rows / 888 active); 123 done, 456 to do earlier; Rev 8.3: now **5 rows / 5 active**; 2 done, 3 to do (5 rows / 5 active; 0 superseded, 0 moved) after CP 9.9 |
| **Current** | **CP 9.9 done (2026-12-13).** Completed cross-thread paging protocol. |
| **Next** | **CP 7.2: Second M7 task** |

## Done log

| Date | CP | Result |
| :- | :- | :- |
| 2026-12-12 | 7.1 | Done. |
| 2026-12-13 | 9.9 | Done. |

## Notes for later

### Carry-forward index: notes that bind a checkpoint not yet done

| Checkpoint | Read first | What it changes |
| :- | :- | :- |
| 13.8 | Rev 8.3 Q17 | "≥ 1.00×" means the paired rule of `internal/timing/timing.go`: spread at most 5%. |

### Found during CP 7.1 (prose with distracting numbers)

- Earlier notes said 999 checkpoint rows and 123 done, 456 to do.
EOF

    cat >"$dir/docs/v0.4.0/plan.md" <<'EOF'
# Plan (fixture)

| ID | Criterion | Proof |
| :- | :- | :- |
| E5 | Both forks beat or match upstream (≥ 1.00× under the paired rule of `internal/timing/timing.go`: old/new ≥ 1 − the larger A/A spread, spread at most 5%) | bench |
EOF

    cat >"$dir/docs/roadmap.md" <<'EOF'
# Roadmap (fixture)

## v0.5.0 — Horkos

- Measured against `docs/bench/l5-baseline.json` (frozen in v0.4.1 m4).
- Cppcheck replace target is v0.6.0 in the ledger.

## v0.5.1 — Prep

- The L5 baseline is frozen in v0.4.1 at m4, after the per-harness unwind (A3 reordered; the earlier "at m2" predates that reorder).

## v0.6.0 — Ascension

### Performance ceiling of maximum assembly
1. **Zero penalty against the twin.** Reaches ≥ 1.00× under the paired rule of `internal/timing/timing.go` (spread at most 5%).

### Reference and target twins, automatic
3. a target ships only at ≥ 1.00× against its reference on that lane, under the same paired A/A rule; otherwise the lane links the reference.
EOF

    cat >"$dir/docs/v0.4.1/grill_me_questions_decisions.md" <<'EOF'
# v0.4.1 decisions (fixture)

| Q | Decision | Notes |
| :- | :- | :- |
| A3 | Seven milestones: (m0) gate truth; (m1) runtime split; (m2) measurement and baselines (L5 baseline). | superseded |
| A3 (reordered) | Nine milestones: (m0) gate truth; (m1) runtime split; (m2) freeze-safety; (m3) C3x; (m4) measurement and baselines (frozen L5 baseline). | authoritative |
EOF

    cat >"$dir/docs/v0.6.0/draft.md" <<'EOF'
# v0.6.0 draft (fixture)

- **Zero penalty applied to Tartarus itself.** The C89 host must be at least as fast as the Go host (≥ 1.00× under the paired rule of `internal/timing/timing.go`, spread at most 5%).
EOF

    cat >"$dir/docs/foreign-deps.json" <<'EOF'
{
  "dependencies": [
    {"id": "cppcheck", "replace_target": "v0.6.0"}
  ]
}
EOF

    cat >"$dir/internal/timing/timing.go" <<'EOF'
package timing

const AASpreadCeiling = 0.05

func Judge(r struct{ Ratio, Noise float64 }) bool {
    if r.Ratio < 1.0-r.Noise {
        return false
    }
    return true
}
EOF

    cat >"$dir/docker/image-budget.json" <<'EOF'
{
  "cap_bytes": 5000,
  "release_bytes": 3000,
  "additions": [
    {"checkpoint": "7.1", "bytes": 400, "reason": "add"},
    {"checkpoint": "7.2", "bytes": -100, "reason": "shrink"}
  ],
  "wine_allowance_bytes": 500
}
EOF

    cat >"$dir/internal/contract/manifest.go" <<'EOF'
package contract

const (
	CompliancePortable    = "portable"
	ComplianceCxx17Strict = "cxx17_strict"
)

var ComplianceNames = []string{
	CompliancePortable,
	ComplianceCxx17Strict,
}

const (
	ModeGreenfield = "greenfield"
	ModeBrownfield = "brownfield"
	ModeAdopted    = "adopted"
)

type Manifest struct {
	SchemaVersion int    `json:"schema_version"`
	Name          string `json:"name"`
	Mode          string `json:"mode"`
	Compliance    string `json:"compliance,omitempty"`
	Generated     string `json:"generated,omitempty"`
	Dir           string `json:"-"`
}
EOF

    cat >"$dir/docs/manifest.md" <<'EOF'
# tartarus.json manifest reference (fixture)

## Common to v1 and v2

| Field | Meaning |
| :- | :- |
| `schema_version` | `1` or `2`. |
| `name` | Slice identifier. |
| `mode` | `greenfield`, `brownfield`, or `adopted`. |

## v2 only

| Field | Meaning |
| :- | :- |
| `compliance` | `portable` or `cxx17_strict`. |
| `generated` | Generated files. |
EOF

    printf '/* json impl */\n' >"$dir/core/t_json/t_json.c"
    printf '{"attempts":1}\n' >"$dir/core/t_json/.tartarus-state.json"
    printf '/* sha256 impl */\n' >"$dir/core/t_sha256/t_sha256.c"
    printf '{"attempts":1}\n' >"$dir/core/t_sha256/.tartarus-state.json"

    cp "$dir/core/t_json/t_json.c" "$mdir/tartarus-json/t_json.c"
    printf '{"attempts":99}\n' >"$mdir/tartarus-json/.tartarus-state.json"
    printf '# tartarus-json\n' >"$mdir/tartarus-json/README.md"

    cp "$dir/core/t_sha256/t_sha256.c" "$mdir/tartarus-sha256/t_sha256.c"
    printf '{"attempts":99}\n' >"$mdir/tartarus-sha256/.tartarus-state.json"
    printf '# tartarus-sha256\n' >"$mdir/tartarus-sha256/README.md"

    # CP 8.21g follow-up: the plan-coherence edge reads a clean bug-class
    # table written by the script's own fixture mode.
    /bin/bash "$SCRIPT_DIR/plan-coherence.sh" --fixture "$dir" >/dev/null ||
        fail "make_fixture: plan-coherence.sh --fixture failed in $dir"

    git_base "$dir"
}

OUT=""
RC=0
run_drift() {
    root_dir="$1"
    shift
    RC=0
    OUT=$(PATH="$FAKEBIN:$PATH" "$DRIFT_SH" --root "$root_dir" "$@" 2>"$WORK/err") || RC=$?
}

expect_rc() {
    want="$1"
    label="$2"
    if [ "$RC" -ne "$want" ]; then
        printf -- '--- stdout (%s) ---\n%s\n--- stderr ---\n' "$label" "$OUT" >&2
        cat "$WORK/err" >&2
        fail "$label: expected exit $want, got $RC"
    fi
}

expect_line() {
    st="$1"
    edge="$2"
    label="$3"
    if ! printf '%s\n' "$OUT" | awk -v prefix="${st} ${edge}: " 'index($0, prefix) == 1 { found = 1 } END { exit !found }'; then
        printf -- '--- stdout (%s) ---\n%s\n' "$label" "$OUT" >&2
        fail "$label: expected line starting '${st} ${edge}: '"
    fi
}

expect_prefix() {
    prefix="$1"
    label="$2"
    if ! printf '%s\n' "$OUT" | awk -v prefix="$prefix" 'index($0, prefix) == 1 { found = 1 } END { exit !found }'; then
        printf -- '--- stdout (%s) ---\n%s\n' "$label" "$OUT" >&2
        fail "$label: expected line starting '$prefix'"
    fi
}

expect_line_count() {
    want="$1"
    label="$2"
    got=$(printf '%s\n' "$OUT" | wc -l | tr -d ' ')
    if [ "$got" -ne "$want" ]; then
        printf -- '--- stdout (%s) ---\n%s\n' "$label" "$OUT" >&2
        fail "$label: expected $want output lines, got $got"
    fi
}

mutate_file() {
    python3 - "$1" "$2" "$3" <<'PY'
import sys
from pathlib import Path
p = Path(sys.argv[1])
old, new = sys.argv[2], sys.argv[3]
text = p.read_text(encoding="utf-8")
if old not in text:
    raise SystemExit(f"mutate_file: target not found in {p}: {old!r}")
p.write_text(text.replace(old, new, 1), encoding="utf-8")
PY
}

# ===== Test 1 & 2: Clean synthetic fixture + section-aware / read-only proof =====
T1="$WORK/t1"
M1="$WORK/m1"
make_fixture "$T1" "$M1"
cp -R "$T1" "$WORK/t1_snap"
FAKE_DOCKER_SIZE=3300 run_drift "$T1" --mirrors-dir "$M1"
expect_rc 0 "T1 clean"
expect_line_count 12 "T1 clean"
for e in index-cards-state index-headings index-narrative-deps roadmap-decisions timing-wording image-budget manifest-fields standalone-mirrors verify-globs strictness plan-coherence trailing-verify; do
    expect_line OK "$e" "T1 clean"
done
diff -ru --exclude=.git "$WORK/t1_snap" "$T1" || fail "T1: drift-check modified files (must be read-only)"

# ===== Test 3: Rev 8.3 Regression #1 (index heading != row count) =====
T3="$WORK/t3"
M3="$WORK/m3"
make_fixture "$T3" "$M3"
mutate_file "$T3/docs/v0.4.0/checkpoints/index.md" "## M7: Memory and scripts (2)" "## M7: Memory and scripts (29)"
FAKE_DOCKER_SIZE=3300 run_drift "$T3" --mirrors-dir "$M3"
expect_rc 1 "T3 heading drift"
expect_line DRIFT index-headings "T3 heading drift"

# ===== Test 4: Rev 8.3 Regression #2 (index narrative <-> dependency cell 9.9/9.12) =====
T4="$WORK/t4"
M4="$WORK/m4"
make_fixture "$T4" "$M4"
mutate_file "$T4/docs/v0.4.0/checkpoints/index.md" "| 9.12 | Build \`t_threads\` pool | 9.9 | Q25 | new | todo |" "| 9.12 | Build \`t_threads\` pool | none | Q25 | new | todo |"
mutate_file "$T4/docs/v0.4.0/checkpoints/M9.md" "| Depends on | 9.9 |" "| Depends on | none |"
FAKE_DOCKER_SIZE=3300 run_drift "$T4" --mirrors-dir "$M4"
expect_rc 1 "T4 narrative dep drift"
expect_line DRIFT index-narrative-deps "T4 narrative dep drift"

# ===== Test 5: Rev 8.3 Regression #3 (roadmap.md L5 baseline at m2 vs A3 m4) =====
T5="$WORK/t5"
M5="$WORK/m5"
make_fixture "$T5" "$M5"
mutate_file "$T5/docs/roadmap.md" "frozen in v0.4.1 m4" "frozen in v0.4.1 m2"
FAKE_DOCKER_SIZE=3300 run_drift "$T5" --mirrors-dir "$M5"
expect_rc 1 "T5 roadmap m2 drift"
expect_line DRIFT roadmap-decisions "T5 roadmap m2 drift"

# ===== Test 6: Rev 8.3 Regression #4 (timing wording >= 1.00x vs A/A band) =====
T6A="$WORK/t6a"
M6A="$WORK/m6a"
make_fixture "$T6A" "$M6A"
mutate_file "$T6A/docs/v0.4.0/plan.md" "(≥ 1.00× under the paired rule of \`internal/timing/timing.go\`: old/new ≥ 1 − the larger A/A spread, spread at most 5%)" "(≥ 1.00×)"
FAKE_DOCKER_SIZE=3300 run_drift "$T6A" --mirrors-dir "$M6A"
expect_rc 1 "T6a plan E5 bare 1.00x"
expect_line DRIFT timing-wording "T6a plan E5 bare 1.00x"

T6B="$WORK/t6b"
M6B="$WORK/m6b"
make_fixture "$T6B" "$M6B"
mutate_file "$T6B/docs/v0.4.0/checkpoints/M7.md" "**Goal.** Pending card." "**Goal.** Must reach >= 1.00x."
FAKE_DOCKER_SIZE=3300 run_drift "$T6B" --mirrors-dir "$M6B"
expect_rc 1 "T6b unoverridden todo card"
expect_line DRIFT timing-wording "T6b unoverridden todo card"

T6C="$WORK/t6c"
M6C="$WORK/m6c"
make_fixture "$T6C" "$M6C"
mutate_file "$T6C/docs/v0.4.0/STATE.md" "| 13.8 | Rev 8.3 Q17 |" "| 14.4 | Rev 8.3 Q17 |"
FAKE_DOCKER_SIZE=3300 run_drift "$T6C" --mirrors-dir "$M6C"
expect_rc 1 "T6c dropped carry-forward override"
expect_line DRIFT timing-wording "T6c dropped carry-forward override"

# ===== Test 7: index-cards-state (stale Plan revision, Next->done, missing card) =====
T7A="$WORK/t7a"
M7A="$WORK/m7a"
make_fixture "$T7A" "$M7A"
mutate_file "$T7A/docs/v0.4.0/STATE.md" "2 done, 3 to do" "1 done, 4 to do"
FAKE_DOCKER_SIZE=3300 run_drift "$T7A" --mirrors-dir "$M7A"
expect_rc 1 "T7a stale count"
expect_line DRIFT index-cards-state "T7a stale count"

T7B="$WORK/t7b"
M7B="$WORK/m7b"
make_fixture "$T7B" "$M7B"
mutate_file "$T7B/docs/v0.4.0/STATE.md" "**CP 7.2: Second M7 task**" "**CP 7.1: already done**"
FAKE_DOCKER_SIZE=3300 run_drift "$T7B" --mirrors-dir "$M7B"
expect_rc 1 "T7b Next points to done"
expect_line DRIFT index-cards-state "T7b Next points to done"

T7C="$WORK/t7c"
M7C="$WORK/m7c"
make_fixture "$T7C" "$M7C"
mutate_file "$T7C/docs/v0.4.0/checkpoints/M7.md" "### CP 7.2: Second M7 task" "### Removed card"
FAKE_DOCKER_SIZE=3300 run_drift "$T7C" --mirrors-dir "$M7C"
expect_rc 1 "T7c missing card"
expect_line DRIFT index-cards-state "T7c missing card"

# 7d-7g (CP 8.24): the state checkpoint-close.sh --reopen writes is clean; a
# half-done one (Done log row, index status or Next missing) drifts.
reopen_fixture() {
    make_fixture "$1" "$2"
    mutate_file "$1/docs/v0.4.0/STATE.md" "**CP 9.9 done (2026-12-13).**" "**CP 9.9 reopened (2026-12-14).**"
    [ "$3" = next ] || mutate_file "$1/docs/v0.4.0/STATE.md" "**CP 7.2: Second M7 task**" "**CP 9.9: Reopened task** (reopened 2026-12-14)"
    [ "$3" = log ] || mutate_file "$1/docs/v0.4.0/STATE.md" "| 2026-12-13 | 9.9 | Done. |" \
        "| 2026-12-13 | 9.9 | Done. |
| 2026-12-14 | 9.9 (reopened) | Its trailing run failed. |"
    [ "$3" = index ] || {
        mutate_file "$1/docs/v0.4.0/checkpoints/index.md" \
            "| 9.9 | Cross-thread paging protocol | 7.1 | Q25 | new | done |" \
            "| 9.9 | Cross-thread paging protocol | 7.1 | Q25 | new | todo |"
        mutate_file "$1/docs/v0.4.0/STATE.md" "2 done, 3 to do" "1 done, 4 to do"
    }
}
for miss in none log index next; do
    reopen_fixture "$WORK/t7r-$miss" "$WORK/m7r-$miss" "$miss"
    FAKE_DOCKER_SIZE=3300 run_drift "$WORK/t7r-$miss" --mirrors-dir "$WORK/m7r-$miss"
    if [ "$miss" = none ]; then
        expect_line OK index-cards-state "T7d reopened card"
    else
        expect_rc 1 "T7e reopened card without its $miss edit"
        expect_line DRIFT index-cards-state "T7e reopened card without its $miss edit"
    fi
done

# ===== Test 8: image-budget (mismatch, --no-docker, docker fail, duplicate cp) =====
T8="$WORK/t8"
M8="$WORK/m8"
make_fixture "$T8" "$M8"
FAKE_DOCKER_SIZE=3301 run_drift "$T8" --mirrors-dir "$M8"
expect_rc 1 "T8a image size mismatch"
expect_line DRIFT image-budget "T8a image size mismatch"

run_drift "$T8" --mirrors-dir "$M8" --no-docker
expect_rc 0 "T8b --no-docker"
expect_line UNCHECKED image-budget "T8b --no-docker"

FAKE_DOCKER_FAIL=1 run_drift "$T8" --mirrors-dir "$M8"
expect_rc 0 "T8c docker inspect fail"
expect_line UNCHECKED image-budget "T8c docker inspect fail"

T8D="$WORK/t8d"
M8D="$WORK/m8d"
make_fixture "$T8D" "$M8D"
mutate_file "$T8D/docker/image-budget.json" '"checkpoint": "7.2"' '"checkpoint": "7.1"'
run_drift "$T8D" --mirrors-dir "$M8D" --no-docker
expect_rc 1 "T8d duplicate budget checkpoint"
expect_line DRIFT image-budget "T8d duplicate budget checkpoint"

# ===== Test 9: manifest-fields (missing field, extra field, missing mode/compliance) =====
T9A="$WORK/t9a"
M9A="$WORK/m9a"
make_fixture "$T9A" "$M9A"
mutate_file "$T9A/docs/manifest.md" "| \`generated\` | Generated files. |" ""
FAKE_DOCKER_SIZE=3300 run_drift "$T9A" --mirrors-dir "$M9A"
expect_rc 1 "T9a missing manifest field"
expect_line DRIFT manifest-fields "T9a missing manifest field"

T9B="$WORK/t9b"
M9B="$WORK/m9b"
make_fixture "$T9B" "$M9B"
printf '| `phantom_field` | Not in Go struct. |\n' >>"$T9B/docs/manifest.md"
FAKE_DOCKER_SIZE=3300 run_drift "$T9B" --mirrors-dir "$M9B"
expect_rc 1 "T9b extra manifest field"
expect_line DRIFT manifest-fields "T9b extra manifest field"

T9C="$WORK/t9c"
M9C="$WORK/m9c"
make_fixture "$T9C" "$M9C"
mutate_file "$T9C/docs/manifest.md" "\`greenfield\`, \`brownfield\`, or \`adopted\`." "\`greenfield\` or \`brownfield\`."
FAKE_DOCKER_SIZE=3300 run_drift "$T9C" --mirrors-dir "$M9C"
expect_rc 1 "T9c missing mode enum"
expect_line DRIFT manifest-fields "T9c missing mode enum"

# ===== Test 10: standalone-mirrors (absent, hash mismatch, ignored files) =====
T10="$WORK/t10"
M10="$WORK/m10"
make_fixture "$T10" "$M10"
EMPTY_M="$WORK/empty_mirrors"
mkdir -p "$EMPTY_M"
FAKE_DOCKER_SIZE=3300 run_drift "$T10" --mirrors-dir "$EMPTY_M"
expect_rc 0 "T10a absent mirrors"
expect_line UNCHECKED standalone-mirrors "T10a absent mirrors"

printf '/* drifted */\n' >>"$M10/tartarus-sha256/t_sha256.c"
FAKE_DOCKER_SIZE=3300 run_drift "$T10" --mirrors-dir "$M10"
expect_rc 1 "T10b mirror hash drift"
expect_line DRIFT standalone-mirrors "T10b mirror hash drift"

cp "$T10/core/t_sha256/t_sha256.c" "$M10/tartarus-sha256/t_sha256.c"
printf '{"attempts":1234}\n' >"$M10/tartarus-sha256/.tartarus-state.json"
printf '# changed readme\n' >"$M10/tartarus-sha256/README.md"
FAKE_DOCKER_SIZE=3300 run_drift "$T10" --mirrors-dir "$M10"
expect_rc 0 "T10c ignored runtime/packaging files"
expect_line OK standalone-mirrors "T10c ignored runtime/packaging files"

# ===== Test 11: Bad CLI option exits 2 =====
run_drift "$T1" --bogus-flag
expect_rc 2 "T11 bad CLI option"

# ===== Test 12: Live repo sanity run (offline, no mirrors, no docker) =====
# The live repo's newest card close (if any) gets a pass stamp in a private
# stamp dir: the user's real stamps are never read, and the check does not
# depend on whether that close's trailing run has finished here.
TARTARUS_STAMP_DIR=$(fresh_stamps t12)
export TARTARUS_STAMP_DIR
# TestCloseScripts runs this suite on a copy of scripts/ alone: there is no
# live repo there, and every close runs drift-check.sh on the real one.
if git -C "$REPO_ROOT" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    LC12=$(/bin/bash "$SCRIPT_DIR/trailing-verify.sh" last-close --root "$REPO_ROOT" 2>/dev/null) || LC12=
    if [ -n "$LC12" ]; then
        printf '%s pass %s\n' "${LC12%% *}" "$WORK/t12.log" >"$TARTARUS_STAMP_DIR/${LC12%% *}"
    fi
    run_drift "$REPO_ROOT" --mirrors-dir "$EMPTY_M" --no-docker
    expect_rc 0 "T12 live repo offline"
    expect_line_count 12 "T12 live repo offline"
    for e in index-cards-state index-headings index-narrative-deps roadmap-decisions timing-wording manifest-fields plan-coherence trailing-verify; do
        expect_line OK "$e" "T12 live repo offline"
    done
    expect_line UNCHECKED image-budget "T12 live repo offline"
    expect_line UNCHECKED standalone-mirrors "T12 live repo offline"
else
    echo "test-drift-check: T12 needs the live repo; $REPO_ROOT is not a git checkout"
fi

# ===== Test 13: strictness edge OK on a clean git fixture =====
T13="$WORK/t13"
M13="$WORK/m13"
make_fixture "$T13" "$M13"
FAKE_DOCKER_SIZE=3300 run_drift "$T13" --mirrors-dir "$M13"
expect_rc 0 "T13 strictness OK"
expect_line OK strictness "T13 strictness OK"

# ===== Test 14: strictness edge flags a loosened slice manifest =====
T14="$WORK/t14"
M14="$WORK/m14"
make_fixture "$T14" "$M14"
mkdir -p "$T14/core/t_x"
printf '{"name": "t_x", "max_amendments": 9}\n' >"$T14/core/t_x/tartarus.json"
FAKE_DOCKER_SIZE=3300 run_drift "$T14" --mirrors-dir "$M14"
expect_rc 1 "T14 strictness loosening"
expect_prefix "DRIFT strictness: LOOSENING e core/t_x/tartarus.json" "T14 strictness loosening"

# ===== Test 15: verify-globs (CP 8.12): a bare core/* or examples/* loop =====
T15="$WORK/t15"
M15="$WORK/m15"
make_fixture "$T15" "$M15"
mutate_file "$T15/docs/v0.4.0/checkpoints/M7.md" 'for s in core/*/; do' 'for s in core/*; do'
FAKE_DOCKER_SIZE=3300 run_drift "$T15" --mirrors-dir "$M15"
expect_rc 1 "T15a bare core/* loop"
expect_prefix "DRIFT verify-globs: 1 Verify line(s) list core/* or examples/* without a trailing slash: CP 7.1 (M7.md:" "T15a bare core/* loop"
T15B="$WORK/t15b"
M15B="$WORK/m15b"
make_fixture "$T15B" "$M15B"
mutate_file "$T15B/docs/v0.4.0/checkpoints/M7.md" 'for s in core/*/; do' 'for s in core/*/ examples/*; do'
FAKE_DOCKER_SIZE=3300 run_drift "$T15B" --mirrors-dir "$M15B"
expect_rc 1 "T15b bare examples/* loop"
expect_line DRIFT verify-globs "T15b bare examples/* loop"

# T15c: review cases. A quoted '#' hides nothing; a card's second Verify
# block and a ~~~ fence are read; a glob before a pipe is still bare.
T15C="$WORK/t15c"
M15C="$WORK/m15c"
make_fixture "$T15C" "$M15C"
mutate_file "$T15C/docs/v0.4.0/checkpoints/M7.md" 'ls core/*.c >/dev/null || true' 'echo "a #"; for s in core/*; do :; done'
FAKE_DOCKER_SIZE=3300 run_drift "$T15C" --mirrors-dir "$M15C"
expect_rc 1 "T15c quoted hash"
expect_line DRIFT verify-globs "T15c quoted hash"
T15D="$WORK/t15d"
M15D="$WORK/m15d"
make_fixture "$T15D" "$M15D"
cat >>"$T15D/docs/v0.4.0/checkpoints/M7.md" <<'EOF2'

**Verify.** (second block)
~~~sh
ls core/* | wc -l
~~~
EOF2
FAKE_DOCKER_SIZE=3300 run_drift "$T15D" --mirrors-dir "$M15D"
expect_rc 1 "T15d second ~~~ Verify block"
expect_line DRIFT verify-globs "T15d second ~~~ Verify block"

# ===== Test 16: trailing-verify edge (CP 8.21j) =====
# drift-check runs the real sibling scripts/trailing-verify.sh drift --root
# <fixture>, which walks the fixture's git history for the newest card close
# and reads the stamp dir named by TARTARUS_STAMP_DIR.
T16="$WORK/t16"
M16="$WORK/m16"
make_fixture "$T16" "$M16"

# 16a: no close commit on the fixture's line of history.
TARTARUS_STAMP_DIR=$(fresh_stamps t16a)
export TARTARUS_STAMP_DIR
FAKE_DOCKER_SIZE=3300 run_drift "$T16" --mirrors-dir "$M16"
expect_rc 0 "T16a no close"
expect_prefix "OK trailing-verify: no card close on this line of history" "T16a no close"

# 16b: a close commit (9.12 todo -> done, STATE.md count in step) with no stamp.
mutate_file "$T16/docs/v0.4.0/checkpoints/index.md" \
    "| 9.12 | Build \`t_threads\` pool | 9.9 | Q25 | new | todo |" \
    "| 9.12 | Build \`t_threads\` pool | 9.9 | Q25 | new | done |"
mutate_file "$T16/docs/v0.4.0/STATE.md" "2 done, 3 to do" "3 done, 2 to do"
git -C "$T16" add -A
git -C "$T16" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false \
    commit -qm "close 9.12" || fail "T16b: cannot commit the close in $T16"
CLOSE16=$(git -C "$T16" rev-parse HEAD)
CLOSE16_12=$(printf '%s' "$CLOSE16" | cut -c1-12)
TARTARUS_STAMP_DIR=$(fresh_stamps t16b)
export TARTARUS_STAMP_DIR
FAKE_DOCKER_SIZE=3300 run_drift "$T16" --mirrors-dir "$M16"
expect_rc 1 "T16b close without stamp"
expect_prefix "DRIFT trailing-verify: CP 9.12 close commit $CLOSE16_12 has no trailing verify-run stamp" "T16b close without stamp"

# 16c: a fail stamp -> DRIFT naming the failed run.
printf '%s fail /x.log\n' "$CLOSE16" >"$TARTARUS_STAMP_DIR/$CLOSE16"
FAKE_DOCKER_SIZE=3300 run_drift "$T16" --mirrors-dir "$M16"
expect_rc 1 "T16c fail stamp"
expect_prefix "DRIFT trailing-verify: CP 9.12 close commit $CLOSE16_12: trailing verify-run FAILED (log /x.log)" "T16c fail stamp"

# 16d: a pass stamp -> OK, and the rest of the fixture is clean.
printf '%s pass /x.log\n' "$CLOSE16" >"$TARTARUS_STAMP_DIR/$CLOSE16"
FAKE_DOCKER_SIZE=3300 run_drift "$T16" --mirrors-dir "$M16"
expect_rc 0 "T16d pass stamp"
expect_prefix "OK trailing-verify: CP 9.12 close commit $CLOSE16_12 has a pass stamp" "T16d pass stamp"

# 16e: a .running record whose pid is a live sleep -> OK "running".
TARTARUS_STAMP_DIR=$(fresh_stamps t16e)
export TARTARUS_STAMP_DIR
sleep 60 &
RUN_PID=$!
RUN_ST=$(awk '{print $22}' "/proc/$RUN_PID/stat")
printf '%s running %s %s /x.log\n' "$CLOSE16" "$RUN_PID" "$RUN_ST" >"$TARTARUS_STAMP_DIR/$CLOSE16.running"
FAKE_DOCKER_SIZE=3300 run_drift "$T16" --mirrors-dir "$M16"
expect_rc 0 "T16e running"
expect_prefix "OK trailing-verify: CP 9.12 close commit $CLOSE16_12: trailing verify-run running (log /x.log)" "T16e running"
kill "$RUN_PID" 2>/dev/null || true
wait "$RUN_PID" 2>/dev/null || true

# 16f: the same record once the process is dead -> DRIFT "stopped".
FAKE_DOCKER_SIZE=3300 run_drift "$T16" --mirrors-dir "$M16"
expect_rc 1 "T16f stopped run"
expect_prefix "DRIFT trailing-verify: CP 9.12 close commit $CLOSE16_12: trailing verify-run stopped before it finished (log /x.log)" "T16f stopped run"

# 16g: a later commit reopening that row (done -> todo) hides the close.
mutate_file "$T16/docs/v0.4.0/checkpoints/index.md" \
    "| 9.12 | Build \`t_threads\` pool | 9.9 | Q25 | new | done |" \
    "| 9.12 | Build \`t_threads\` pool | 9.9 | Q25 | new | todo |"
mutate_file "$T16/docs/v0.4.0/STATE.md" "3 done, 2 to do" "2 done, 3 to do"
git -C "$T16" add -A
git -C "$T16" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false \
    commit -qm "reopen 9.12" || fail "T16g: cannot commit the reopen in $T16"
TARTARUS_STAMP_DIR=$(fresh_stamps t16g)
export TARTARUS_STAMP_DIR
FAKE_DOCKER_SIZE=3300 run_drift "$T16" --mirrors-dir "$M16"
expect_rc 0 "T16g reopened close"
expect_prefix "OK trailing-verify: no card close on this line of history" "T16g reopened close"

# ===== Test 17: plan-coherence edge (CP 8.21g follow-up, Andrew 2026-12-17) =====
# 17a: a class loses its ruled exception and has no catcher.
T17="$WORK/t17"
M17="$WORK/m17"
make_fixture "$T17" "$M17"
jq '.classes[1].exception = null' "$T17/docs/bug-classes.json" >"$WORK/t17.json" ||
    fail "T17a: cannot edit the bug-class table"
mv "$WORK/t17.json" "$T17/docs/bug-classes.json"
FAKE_DOCKER_SIZE=3300 run_drift "$T17" --mirrors-dir "$M17"
expect_rc 1 "T17a class without a catcher"
expect_prefix "DRIFT plan-coherence: no-catcher: C2 has no catcher in or before v9.1.0 and no ruled exception (+1 more)" "T17a class without a catcher"
# 17b: a plan file places an item in a second release with no marker.
T17B="$WORK/t17b"
M17B="$WORK/m17b"
make_fixture "$T17B" "$M17B"
printf 'The `lane-a` lane also lands in v9.2.0.\n' >>"$T17B/docs/rel2/draft.md"
FAKE_DOCKER_SIZE=3300 run_drift "$T17B" --mirrors-dir "$M17B"
expect_rc 1 "T17b double home"
expect_prefix "DRIFT plan-coherence: double-home: lane-a (home v9.1.0) placed in v9.2.0 at docs/rel2/draft.md:2 with no marker" "T17b double home"
# 17c: no bug-class table at all is drift, never a skip.
T17C="$WORK/t17c"
M17C="$WORK/m17c"
make_fixture "$T17C" "$M17C"
rm "$T17C/docs/bug-classes.json"
FAKE_DOCKER_SIZE=3300 run_drift "$T17C" --mirrors-dir "$M17C"
expect_rc 1 "T17c missing table"
expect_prefix "DRIFT plan-coherence: schema: $T17C/docs/bug-classes.json not found" "T17c missing table"

printf '%s\n' 'drift-check: all tests passed'
