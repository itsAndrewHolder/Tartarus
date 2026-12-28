#!/bin/sh
# scripts/test-report-scripts.sh (CP 7.19l, Rev 8.3 Q15): hermetic, offline test
# suite for scripts/report-figures.sh and scripts/goal-block.sh over isolated
# fixture inputs matching real Tartarus producer outputs. No Docker, no network,
# never mutates the real repo: every case runs under one mktemp -d root.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)
RF="$REPO_ROOT/scripts/report-figures.sh"
GB="$REPO_ROOT/scripts/goal-block.sh"
SELF="$REPO_ROOT/scripts/test-report-scripts.sh"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/test-report-scripts.XXXXXX")
cleanup() {
    chmod -R u+w "$WORK" 2>/dev/null || true
    rm -rf "$WORK"
}
trap cleanup EXIT HUP INT TERM

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

command -v python3 >/dev/null 2>&1 || fail "python3 is required for test-report-scripts.sh"
command -v git >/dev/null 2>&1 || fail "git is required for test-report-scripts.sh"

# 0. Syntax checks on both scripts under test and shellcheck.
[ -f "$RF" ] || fail "missing $RF"
[ -f "$GB" ] || fail "missing $GB"
sh -n "$RF" || fail "sh -n failed on $RF"
sh -n "$GB" || fail "sh -n failed on $GB"
sh -n "$SELF" || fail "sh -n failed on $SELF"
rc=0
"$SCRIPT_DIR/shellcheck.sh" "$RF" "$GB" "$SELF" || rc=$?
[ "$rc" -eq 0 ] || [ "$rc" -eq 3 ] || fail "shellcheck.sh ended with $rc" # 3: it did not run, and said so

# --- Helpers ---------------------------------------------------------------
RC=0
OUT_FILE="$WORK/last.out"
ERR_FILE="$WORK/last.err"

run_rf() {
    set +e
    TARTARUS_L5_TIMING_FILE="" "$RF" "$@" >"$OUT_FILE" 2>"$ERR_FILE"
    RC=$?
    set -e
}

run_gb() {
    set +e
    "$GB" "$@" >"$OUT_FILE" 2>"$ERR_FILE"
    RC=$?
    set -e
}

dump() {
    printf -- '--- stdout (%s) ---\n' "$1" >&2
    cat "$OUT_FILE" >&2
    printf -- '--- stderr (%s) ---\n' "$1" >&2
    cat "$ERR_FILE" >&2
}

expect_rc() {
    _want="$1"
    _label="$2"
    if [ "$RC" -ne "$_want" ]; then
        dump "$_label"
        fail "$_label: expected exit $_want, got $RC"
    fi
}

expect_out_has() {
    _needle="$1"
    _label="$2"
    if ! grep -Fq -- "$_needle" "$OUT_FILE"; then
        dump "$_label"
        fail "$_label: stdout missing '$_needle'"
    fi
}

expect_out_lacks() {
    _needle="$1"
    _label="$2"
    if grep -Fq -- "$_needle" "$OUT_FILE"; then
        dump "$_label"
        fail "$_label: stdout must not contain '$_needle'"
    fi
}

expect_loosening() {
    _ere="$1"
    _label="$2"
    if ! grep -Eq -- "$_ere" "$OUT_FILE"; then
        dump "$_label"
        fail "$_label: no stdout line matches /$_ere/"
    fi
}

expect_last_matches() {
    _ere="$1"
    _label="$2"
    if [ ! -s "$OUT_FILE" ]; then
        fail "$_label: stdout was empty"
    fi
    _got=$(tail -n 1 "$OUT_FILE")
    printf '%s\n' "$_got" | grep -Eq -- "$_ere" || {
        dump "$_label"
        fail "$_label: last stdout line '$_got' does not match /$_ere/"
    }
}

expect_refusal() {
    _needle="$1"
    _label="$2"
    expect_rc 1 "$_label"
    if [ ! -s "$ERR_FILE" ]; then
        dump "$_label"
        fail "$_label: refusal printed no stderr"
    fi
    if [ "$_needle" != "-" ] && ! grep -Fqi -- "$_needle" "$ERR_FILE"; then
        dump "$_label"
        fail "$_label: stderr missing '$_needle'"
    fi
    if [ -s "$OUT_FILE" ]; then
        dump "$_label"
        fail "$_label: refusal printed stdout"
    fi
}

expect_figure_block() {
    _label="$1"
    python3 - "$OUT_FILE" <<'PY' || { dump "$_label"; fail "$_label: figures block is not the six fixed lines in order"; }
import sys
want = ["Counts:", "Verify time:", "Image delta:", "Orphans:", "Top L5:", "Loosening:"]
lines = open(sys.argv[1], encoding="utf-8").read().splitlines()
got = [l.split(":", 1)[0] + ":" for l in lines if ":" in l]
assert got == want, got
assert len(lines) == 6, lines
PY
}

# --- Fixtures --------------------------------------------------------------
new_root() {
    _dst="$1"
    rm -rf "$_dst"
    mkdir -p "$_dst/docs/v0.4.0/checkpoints" "$_dst/in"
    printf '%s' "$_dst"
}

make_index_rf() {
    cat >"$1/docs/v0.4.0/checkpoints/index.md" <<'EOF'
# v0.4.0 checkpoint index (Fixture)

**Totals:** **4 checkpoint rows (4 active, 0 superseded, 0 moved)** in 2 milestones: M7 3 · M8 1.

## M7: Static memory, OS adapters and the standard library (3)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 7.19k | Card verify | 7.19h | Rev 8.3 Q16 | none | done |
| 7.19l | Report figures | 7.19k | Rev 8.3 Q15 | none | todo |
| 7.20 | Build `t_host` on `t_os` | 7.9, 7.12 | Q23 | modified | todo |

## M8: Native MISRA engine (1)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 8.1 | Rule check | 7.20 | Q7 | 8.1 | done |
EOF
}

make_rf_root() {
    _dst=$(new_root "$1")
    make_index_rf "$_dst"
    cat >"$_dst/in/verify.log" <<'EOF'
=== Dogfood verifying core/t_vec (29 gates) ===
Tartarus [verify] status=PASS slice=t_vec
  - L1-gcc               pass    (120ms)  ok
  - L5-cbmc              pass    (4210ms)  VERIFICATION SUCCESSFUL
=== Checking /tmp/x/core/t_map ===
Tartarus [verify] status=PASS slice=t_map
  - L1-gcc               pass    (95ms)  ok
  - L4-diff-exec         skipped (0ms)  not applicable
  - L5-cbmc              pass    (8100ms)  VERIFICATION SUCCESSFUL
ok  	github.com/itsAndrewHolder/Tartarus/internal/gates	1.500s
ok  	github.com/itsAndrewHolder/Tartarus/internal/diag	0.750s
ok  	github.com/itsAndrewHolder/Tartarus/internal/docker	(cached)
=== RUN   TestE2E/lane-a
--- PASS: TestE2E/lane-a (196.00s)
    --- PASS: TestE2E/lane-b (11.25s)
--- FAIL: TestE2E/lane-c (5.00s)
--- SKIP: TestE2E/lane-d (0.00s)
EOF
    cat >"$_dst/in/image-report.txt" <<'EOF'
Tartarus [doctor] status=PASS image=tartarus:dev
    SIZE_BYTES         MIB  CREATED_BY
    3690000000      3519.1  /bin/sh -c install
  total_bytes          3690000000 (3519.1 MiB)
  cap_bytes            4500000000
  wine_allowance_bytes 0
  release_bytes        3519517397
  allowed_bytes        4500000000 (4291.5 MiB)
EOF
    cat >"$_dst/in/cleanup.json" <<'EOF'
{
  "report_schema": 2,
  "status": "pass",
  "phase": "cleanup",
  "gates": [
    {
      "name": "docker-cleanup",
      "status": "pass",
      "duration_ms": 12,
      "summary": "removed 0 orphaned ephemeral container(s)"
    },
    {
      "name": "temp-cleanup",
      "status": "pass",
      "duration_ms": 3,
      "summary": "removed 2 stale temp dir(s) (0.0 MB)"
    },
    {
      "name": "cache-cleanup",
      "status": "pass",
      "duration_ms": 4,
      "summary": "evicted 0 gate-cache entries (0.0 MB)"
    }
  ],
  "diagnostics": []
}
EOF
    cat >"$_dst/in/l5.jsonl" <<'EOF'
{"id":1,"event":"start","slice":"t_pool","harness":"formal_fast.c","backend":"default","form":"assert","start_unix_ms":1700000000000}
{"id":1,"event":"end","slice":"t_pool","harness":"formal_fast.c","backend":"default","form":"assert","start_unix_ms":1700000000000,"end_unix_ms":1700000004210,"elapsed_ms":4210,"status":"pass"}
{"id":2,"event":"start","slice":"t_u64","harness":"formal_mul.c","backend":"pair","form":"assert","start_unix_ms":1700000005000}
{"id":2,"event":"end","slice":"t_u64","harness":"formal_mul.c","backend":"pair","form":"assert","start_unix_ms":1700000005000,"end_unix_ms":1700000029000,"elapsed_ms":24000,"status":"pass"}
{"id":3,"event":"start","slice":"t_vec","harness":"formal_push.c","backend":"default","form":"assert","start_unix_ms":1700000030000}
{"id":3,"event":"end","slice":"t_vec","harness":"formal_push.c","backend":"default","form":"assert","start_unix_ms":1700000030000,"end_unix_ms":1700000041800,"elapsed_ms":11800,"status":"pass"}
EOF
    git_base "$_dst"
    printf '%s' "$_dst"
}

make_clean_rf_root() {
    _dst=$(make_rf_root "$1")
    cat >"$_dst/in/verify.log" <<'EOF'
=== Dogfood verifying core/t_vec (29 gates) ===
Tartarus [verify] status=PASS slice=t_vec
  - L1-gcc               pass    (120ms)
  - L5-cbmc              pass    (4210ms)
ok  	github.com/itsAndrewHolder/Tartarus/internal/gates	1.500s
--- PASS: TestE2E/lane-a (120.00s)
--- SKIP: TestE2E/lane-b (0.00s)
EOF
    printf '%s' "$_dst"
}

make_gb_root() {
    _dst=$(new_root "$1")
    cat >"$_dst/docs/v0.4.0/checkpoints/index.md" <<'EOF'
# v0.4.0 checkpoint index (Fixture)

**Totals:** **4 checkpoint rows (4 active, 0 superseded, 0 moved)** in 1 milestone: M7 4.

## M7: Static memory, OS adapters and the standard library (4)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 7.19k | Card verify | 7.19h | Rev 8.3 Q16 | none | done |
| 7.19l | Print report figures and the next `/goal` block by script | 7.19h, 7.19k | Rev 8.3 Q15 | none | done |
| 7.20 | Build `t_host` on `t_os` (POSIX and UART; the Win32 fixture lands in M12) | 7.9, 7.12 | Q23, Q39 | 7.10 (modified) | todo |
| 7.21 | Add `t_opt` over `t_host` argv | 7.20 | Q23 | 7.11 (renumbered) | todo |
EOF
    cat >"$_dst/docs/v0.4.0/STATE.md" <<'EOF'
# v0.4.0 progress state (Fixture)

| Field | Value |
| :- | :- |
| Milestone | M7 in progress on branch `0.4.0-m7` |
| **Current** | **CP 7.19l done (2026-12-13).** Report scripts landed. Before that: CP 7.19k (done log). |
| **Next** | **CP 7.20: Build `t_host` on `t_os` (POSIX and UART; the Win32 fixture lands in M12)** (Q23, Q39; card in `checkpoints/M7.md`). |
| Branch | `0.4.0-m7` (from `main` at 7bc9473) |

## Done log

| Date | CP | Result |
| :- | :- | :- |
| 2026-12-13 | 7.19l | Report scripts landed. |

## Notes for later

### Carry-forward index: notes that bind a checkpoint not yet done (2026-12-10)

| Checkpoint | Read first (section in this file) | What it changes |
| :- | :- | :- |
| every checkpoint | "Andrew's ruling on L5 speed" | Gate scope per checkpoint. |
| every new slice | "Found during CP 7.11" | One slice, one prefix. |
| 7.19c onward | "Rev 8.3 decisions" (Q4, Q5, Q13, Q15–Q17) | Transcript E2E tests and closure table. |
| 7.16–7.27 | "Found during CP 7.12a" (prep drafts) | Prep drafts outside repo. |
| 12.8 | "Rev 8.3 decisions" → Q3 | Decoy M12 row. |
| 12.8, 12.9, 12.13 | "Found during CP 7.18" | Decoy M12 list. |
| 8.1–8.41, 8.44 | "Rev 8.3 decisions" → Q7 | Decoy M8 range. |
| 14.11 (and the M7 close) | "Found during CP 7.19d" | Release archives and M7 close. |
| M14 close | "Post-v0.4.0 direction" | Decoy M14 close. |
| 7.20a onward | "Letter suffix boundary" | Decoy after 7.20. |
EOF
    cat >"$_dst/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Static memory, OS adapters and the Tartarus standard library (Fixture)

### CP 7.19l: Print report figures and the next `/goal` block by script

| Field | Value |
| :- | :- |
| Previous / Next | 7.19k / 7.20 |
| Depends on | 7.19h, 7.19k |

**Goal.** Print the figures and the goal block.

### CP 7.20: Build `t_host` on `t_os` (POSIX and UART; the Win32 fixture lands in M12)

| Field | Value |
| :- | :- |
| Milestone | M7: Static memory, OS adapters and the Tartarus standard library |
| Previous / Next | 7.19l / 7.21 |
| Depends on | 7.9, 7.12 |
| Decisions | Q23: audited hosted shell |
| Rev 7 source | modified from Rev 7 7.10 |

**Goal.** `core/t_host` gives executable slices argv.

**Files.** `core/t_host/` *(new)*: `t_host.h`, `t_host.c`; `examples/host_cat/` *(new)*.

**Verify.**
```bash
true
```

### CP 7.21: Add `t_opt` over `t_host` argv

| Field | Value |
| :- | :- |
| Previous / Next | 7.20 / 7.22 |
| Depends on | 7.20 |

**Files.** `core/t_opt/` (no new marker here), `internal/gates/registry.go`.
EOF
    printf '%s' "$_dst"
}

git_base() {
    "$SCRIPT_DIR/strictness-inputs.sh" "$1" || fail "strictness-inputs.sh in $1"
    if ! git -C "$1" init -q -b main >/dev/null ||
        ! git -C "$1" add -A >/dev/null ||
        ! git -C "$1" -c user.name=t -c user.email=t@example.invalid \
            -c commit.gpgsign=false commit -qm base >/dev/null; then
        fail "could not create a fixture git repo in $1"
    fi
}

clone_root() {
    _dst="$1"
    rm -rf "$_dst"
    cp -R "$2" "$_dst"
    printf '%s' "$_dst"
}

# ===========================================================================
# T1. report-figures.sh: all four inputs (text) + index.md + --top + env var.
# ===========================================================================
F1=$(make_rf_root "$WORK/rf1")
run_rf --verify-log "$F1/in/verify.log" \
    --image-report "$F1/in/image-report.txt" \
    --cleanup-json "$F1/in/cleanup.json" \
    --l5-timing "$F1/in/l5.jsonl" \
    --root "$F1"
expect_rc 0 "T1 all inputs"
[ ! -s "$ERR_FILE" ] || { dump "T1 all inputs"; fail "T1: expected empty stderr"; }
expect_figure_block "T1"

expect_out_has "checkpoints=2 done, 2 todo (4 rows / 4 active; 0 superseded, 0 moved)" "T1 index counts"
expect_out_has "slices=2" "T1 dogfood slices"
expect_out_has "gates=4 pass/0 fail/1 skip/0 warn" "T1 gate counts"
expect_out_has "go_test=3 ok/0 fail" "T1 go test pkgs"
expect_out_has "tests=2 pass/1 fail/1 skip" "T1 test counts"
expect_out_has "gates=12525ms" "T1 gate ms sum"
expect_out_has "slowest_gate=L5-cbmc@8100ms" "T1 slowest gate"
expect_out_has "go_test=2.25s" "T1 go test sum"
expect_out_has "slowest_test=TestE2E/lane-a@196.00s" "T1 slowest test"
expect_out_has "delta=+170482603 B" "T1 image delta"
expect_out_has "headroom=+810000000 B" "T1 image headroom"
expect_out_has "removed=0 kept=0" "T1 orphans"
expect_out_has "programs=3 (pass=3, fail=0, listed=0, unfinished=0) elapsed_ms=40010" "T1 l5 totals"

# Slowest first order: t_u64/formal_mul.c[pair]@24000ms, t_vec/formal_push.c@11800ms, t_pool/formal_fast.c@4210ms
python3 - "$OUT_FILE" <<'PY' || { dump "T1 l5 order"; fail "T1: Top L5 not ordered slowest first"; }
import sys
tops = [l for l in open(sys.argv[1], encoding="utf-8").read().splitlines() if l.startswith("Top L5:")]
assert len(tops) == 1, tops
line = tops[0]
want = ["t_u64/formal_mul.c[pair]@24000ms", "t_vec/formal_push.c@11800ms", "t_pool/formal_fast.c@4210ms"]
pos = [line.find(w) for w in want]
assert all(p >= 0 for p in pos), line
assert pos == sorted(pos), line
PY

# --top 2 truncates to the two slowest.
run_rf --verify-log "$F1/in/verify.log" \
    --image-report "$F1/in/image-report.txt" \
    --cleanup-json "$F1/in/cleanup.json" \
    --l5-timing "$F1/in/l5.jsonl" \
    --top 2 --root "$F1"
expect_rc 0 "T1 --top 2"
expect_figure_block "T1 --top 2"
expect_out_has "t_u64/formal_mul.c[pair]@24000ms" "T1 --top 2 first"
expect_out_has "t_vec/formal_push.c@11800ms" "T1 --top 2 second"
expect_out_lacks "t_pool/formal_fast.c" "T1 --top 2 drops third"

# Env var fallback TARTARUS_L5_TIMING_FILE.
set +e
TARTARUS_L5_TIMING_FILE="$F1/in/l5.jsonl" "$RF" \
    --verify-log "$F1/in/verify.log" \
    --image-report "$F1/in/image-report.txt" \
    --cleanup-json "$F1/in/cleanup.json" \
    --root "$F1" >"$OUT_FILE" 2>"$ERR_FILE"
RC=$?
set -e
expect_rc 0 "T1 env l5 timing"
expect_out_has "t_u64/formal_mul.c[pair]@24000ms" "T1 env l5 reads file"

# ===========================================================================
# T2. report-figures.sh: JSON verify log (diag.Report), JSON image-report,
#     cleanup --json with kept 1.
# ===========================================================================
F2=$(new_root "$WORK/rf2")
make_index_rf "$F2"
cat >"$F2/in/verify.json" <<'EOF'
{
  "report_schema": 2,
  "status": "pass",
  "phase": "verify",
  "slice": "t_vec",
  "gates": [
    {"name": "L1-gcc", "status": "pass", "duration_ms": 110},
    {"name": "L4-diff-exec", "status": "skipped", "duration_ms": 0},
    {"name": "L5-cbmc", "status": "pass", "duration_ms": 3400}
  ],
  "diagnostics": []
}
EOF
cat >"$F2/in/image-report.json" <<'EOF'
{
  "report_schema": 2,
  "image": "tartarus:dev",
  "total_bytes": 3690000000,
  "cap_bytes": 4500000000,
  "release_bytes": 3519517397,
  "allowed_bytes": 4500000000,
  "wine_allowance_bytes": 0,
  "status": "pass",
  "phase": "doctor",
  "diagnostics": []
}
EOF
cat >"$F2/in/cleanup.json" <<'EOF'
{
  "report_schema": 2,
  "status": "pass",
  "phase": "cleanup",
  "gates": [
    {"name": "docker-cleanup", "status": "pass", "duration_ms": 5, "summary": "removed 0 orphaned ephemeral container(s); kept 1 of live runs"}
  ],
  "diagnostics": []
}
EOF
run_rf --verify-log "$F2/in/verify.json" \
    --image-report "$F2/in/image-report.json" \
    --cleanup-json "$F2/in/cleanup.json" \
    --root "$F2"
expect_rc 0 "T2 json inputs"
expect_figure_block "T2"
expect_out_has "slices=1 gates=2 pass/0 fail/1 skip/0 warn diag=0" "T2 json counts"
expect_out_has "gates=3510ms slowest_gate=L5-cbmc@3400ms" "T2 json verify time"
expect_out_has "delta=+170482603 B" "T2 json image delta"
expect_out_has "headroom=+810000000 B" "T2 json image headroom"
expect_out_has "removed=0 kept=1" "T2 json cleanup kept"

# ===========================================================================
# T3. Missing optional inputs print n/a and never invoke docker/tartarus.
# ===========================================================================
F3=$(new_root "$WORK/rf3")
make_index_rf "$F3"
FAKEBIN="$WORK/noshell"
mkdir -p "$FAKEBIN" "$F3/bin"
for bad in docker tartarus; do
    cat >"$FAKEBIN/$bad" <<EOF
#!/bin/sh
printf '%s called\n' "$bad" >>"$WORK/noshell.sentinel"
exit 1
EOF
    chmod +x "$FAKEBIN/$bad"
done
cp "$FAKEBIN/tartarus" "$F3/bin/tartarus"
rm -f "$WORK/noshell.sentinel"

set +e
PATH="$FAKEBIN:$PATH" TARTARUS_L5_TIMING_FILE="" "$RF" --root "$F3" \
    >"$OUT_FILE" 2>"$ERR_FILE"
RC=$?
set -e
expect_rc 0 "T3 no optional inputs"
expect_figure_block "T3"
[ ! -e "$WORK/noshell.sentinel" ] \
    || { cat "$WORK/noshell.sentinel" >&2; fail "T3: invoked docker/tartarus"; }
expect_out_has "Verify time: n/a" "T3 verify n/a"
expect_out_has "Image delta: n/a" "T3 image n/a"
expect_out_has "Orphans:     n/a" "T3 orphans n/a"
expect_out_has "Top L5:      n/a" "T3 l5 n/a"

# T3b: small negative delta (-1000 B -> -<0.1 MiB) and zero delta (0.0 MiB).
cat >"$F3/in/small-neg.json" <<'EOF'
{"report_schema":2,"image":"tartarus:dev","total_bytes":3519516397,"cap_bytes":4500000000,"release_bytes":3519517397,"allowed_bytes":3519517397,"wine_allowance_bytes":0,"status":"pass","phase":"doctor","diagnostics":[]}
EOF
run_rf --image-report "$F3/in/small-neg.json" --root "$F3"
expect_rc 0 "T3b small negative delta"
expect_out_has "delta=-1000 B (-<0.1 MiB)" "T3b small negative MiB"

cat >"$F3/in/zero-delta.json" <<'EOF'
{"report_schema":2,"image":"tartarus:dev","total_bytes":3519517397,"cap_bytes":4500000000,"release_bytes":3519517397,"allowed_bytes":3519517397,"wine_allowance_bytes":0,"status":"pass","phase":"doctor","diagnostics":[]}
EOF
run_rf --image-report "$F3/in/zero-delta.json" --root "$F3"
expect_rc 0 "T3b zero delta"
expect_out_has "delta=0 B (0.0 MiB)" "T3b zero MiB"

# ===========================================================================
# T4. --strict mode: clean passes (rc 0); dirty fails (rc 1) AND prints block.
# ===========================================================================
F4C=$(make_clean_rf_root "$WORK/rf4_clean")
run_rf --strict --verify-log "$F4C/in/verify.log" \
    --image-report "$F4C/in/image-report.txt" \
    --cleanup-json "$F4C/in/cleanup.json" \
    --l5-timing "$F4C/in/l5.jsonl" --root "$F4C"
expect_rc 0 "T4 strict clean"
expect_figure_block "T4 strict clean"

# T4a: removed 3 orphans.
F4A=$(make_clean_rf_root "$WORK/rf4_removed")
cat >"$F4A/in/cleanup.json" <<'EOF'
{"report_schema":2,"status":"pass","phase":"cleanup","gates":[{"name":"docker-cleanup","status":"pass","summary":"removed 3 orphaned ephemeral container(s)"}],"diagnostics":[]}
EOF
run_rf --strict --verify-log "$F4A/in/verify.log" \
    --image-report "$F4A/in/image-report.txt" \
    --cleanup-json "$F4A/in/cleanup.json" \
    --l5-timing "$F4A/in/l5.jsonl" --root "$F4A"
expect_rc 1 "T4a strict removed 3"
expect_figure_block "T4a strict removed 3"
expect_out_has "removed=3" "T4a strict removed 3 figure"

# T4b: image status=FAIL.
F4B=$(make_clean_rf_root "$WORK/rf4_imgfail")
sed 's/status=PASS/status=FAIL/' "$F4C/in/image-report.txt" >"$F4B/in/image-report.txt"
run_rf --strict --verify-log "$F4B/in/verify.log" \
    --image-report "$F4B/in/image-report.txt" \
    --cleanup-json "$F4B/in/cleanup.json" \
    --l5-timing "$F4B/in/l5.jsonl" --root "$F4B"
expect_rc 1 "T4b strict image fail"
expect_figure_block "T4b strict image fail"
expect_out_has "status=fail" "T4b strict image fail figure"

# T4c: L5 timing has an unfinished start (no matching end).
F4D=$(make_clean_rf_root "$WORK/rf4_openl5")
cat >"$F4D/in/l5.jsonl" <<'EOF'
{"id":1,"event":"start","slice":"t_pool","harness":"formal_fast.c","backend":"default","form":"assert","start_unix_ms":1700000000000}
{"id":1,"event":"end","slice":"t_pool","harness":"formal_fast.c","backend":"default","form":"assert","start_unix_ms":1700000000000,"end_unix_ms":1700000004210,"elapsed_ms":4210,"status":"pass"}
{"id":2,"event":"start","slice":"t_u64","harness":"formal_hang.c","backend":"default","form":"assert","start_unix_ms":1700000005000}
EOF
run_rf --strict --verify-log "$F4D/in/verify.log" \
    --image-report "$F4D/in/image-report.txt" \
    --cleanup-json "$F4D/in/cleanup.json" \
    --l5-timing "$F4D/in/l5.jsonl" --root "$F4D"
expect_rc 1 "T4c strict open l5"
expect_figure_block "T4c strict open l5"
expect_out_has "unfinished=1" "T4c unfinished count"

# T4d: verify log has a FAIL.
F4E=$(make_clean_rf_root "$WORK/rf4_fail")
printf -- '--- FAIL: TestE2E/lane-z (3.00s)\n' >>"$F4E/in/verify.log"
run_rf --strict --verify-log "$F4E/in/verify.log" \
    --image-report "$F4E/in/image-report.txt" \
    --cleanup-json "$F4E/in/cleanup.json" \
    --l5-timing "$F4E/in/l5.jsonl" --root "$F4E"
expect_rc 1 "T4d strict verify fail"
expect_figure_block "T4d strict verify fail"
expect_out_has "1 fail" "T4d verify fail figure"

# T4e: go test [build failed] is counted as a hard failure under --strict.
F4F=$(make_clean_rf_root "$WORK/rf4_buildfail")
printf 'FAIL\tgithub.com/itsAndrewHolder/Tartarus/internal/gates [build failed]\n' >"$F4F/in/verify.log"
run_rf --strict --verify-log "$F4F/in/verify.log" --root "$F4F"
expect_rc 1 "T4e strict build failed"
expect_figure_block "T4e strict build failed"
expect_out_has "go_test=0 ok/1 fail" "T4e build failed count"

# T4g (CP 9.19a): a log without one line that the script knows has said nothing.
F4H=$(make_clean_rf_root "$WORK/rf4_unknown")
printf '[gate L5-cbmc] FAIL\n' >"$F4H/in/verify.log"
run_rf --strict --verify-log "$F4H/in/verify.log" --root "$F4H"
[ "$RC" -ne 0 ] || { dump "T4g"; fail "T4g: a log in an unknown form passes"; }
grep -qF 'has no line that this script can read' "$ERR_FILE" || { dump "T4g"; fail "T4g: the refusal does not say why"; }

# T4f: --run-live handles non-zero exit with valid JSON (over-budget + docker-down cleanup).
F4G=$(new_root "$WORK/rf4_live")
make_index_rf "$F4G"
mkdir -p "$F4G/bin"
cat >"$F4G/bin/tartarus" <<'EOF'
#!/bin/sh
case "${1:-}" in
doctor)
    printf '{"report_schema":2,"image":"tartarus:dev","total_bytes":4600000000,"cap_bytes":4500000000,"release_bytes":3519517397,"allowed_bytes":4500000000,"wine_allowance_bytes":0,"status":"fail","phase":"doctor","diagnostics":[]}\n'
    exit 1
    ;;
cleanup)
    printf '{"report_schema":2,"status":"fail","phase":"cleanup","gates":[{"name":"docker-cleanup","status":"fail","summary":"docker daemon unavailable"}],"diagnostics":[]}\n'
    exit 1
    ;;
*)
    exit 2
    ;;
esac
EOF
chmod +x "$F4G/bin/tartarus"
run_rf --run-live --root "$F4G"
expect_rc 0 "T4f run-live failing JSON prints block"
expect_figure_block "T4f run-live"
expect_out_has "status=fail total=4600000000 B" "T4f live image fail"
expect_out_has "status=fail removed=? kept=? err=docker daemon unavailable" "T4f live cleanup fail"
run_rf --run-live --strict --root "$F4G"
expect_rc 1 "T4f run-live strict exits 1"
expect_figure_block "T4f run-live strict still prints block"

# ===========================================================================
# T5. report-figures.sh refusals (rc 1, empty stdout).
# ===========================================================================
F5=$(make_rf_root "$WORK/rf5")

printf '{"status":"pass","gates":[{"name":\n' >"$F5/in/bad-cleanup.json"
run_rf --cleanup-json "$F5/in/bad-cleanup.json" --root "$F5"
expect_refusal "json" "T5a malformed cleanup json"

printf '{"id":1,"event":"start"}\n{not json\n' >"$F5/in/bad-l5.jsonl"
run_rf --l5-timing "$F5/in/bad-l5.jsonl" --root "$F5"
expect_refusal "jsonl" "T5b malformed l5 jsonl"

printf 'Tartarus [doctor] status=PASS image=tartarus:dev\n  total_bytes 100\n' >"$F5/in/bad-image.txt"
run_rf --image-report "$F5/in/bad-image.txt" --root "$F5"
expect_refusal "incomplete" "T5c incomplete image report"

printf 'line one\r\nline two\r\n' >"$F5/in/crlf.log"
run_rf --verify-log "$F5/in/crlf.log" --root "$F5"
expect_refusal "crlf" "T5d crlf verify log"

ln -s "$F5/in/verify.log" "$F5/in/verify-link.log"
run_rf --verify-log "$F5/in/verify-link.log" --root "$F5"
expect_refusal "symlink" "T5e symlink input (abs)"

run_rf --verify-log "in/verify-link.log" --root "$F5"
expect_refusal "symlink" "T5f symlink input (rel)"

# ===========================================================================
# T6. Injection & single-line safety: untrusted payloads never execute or wrap.
# ===========================================================================
F6=$(make_rf_root "$WORK/rf6")
SENTINEL6="$WORK/injected_t6"
rm -f "$SENTINEL6"
python3 - "$F6/in/cleanup.json" "$SENTINEL6" <<'PY'
import json, sys
p, sentinel = sys.argv[1], sys.argv[2]
payload = "$(touch " + sentinel + ") `touch " + sentinel + "` ; rm -rf /"
data = json.load(open(p, encoding="utf-8"))
data["gates"][1]["summary"] = "removed 0 " + payload + "\nInjected: line"
with open(p, "w", encoding="utf-8") as fh:
    json.dump(data, fh)
PY
run_rf --verify-log "$F6/in/verify.log" --image-report "$F6/in/image-report.txt" \
    --cleanup-json "$F6/in/cleanup.json" --l5-timing "$F6/in/l5.jsonl" --root "$F6"
expect_rc 0 "T6 injection safety"
expect_figure_block "T6 injection safety"
[ ! -e "$SENTINEL6" ] || fail "T6: injected command executed"
# shellcheck disable=SC2016
expect_out_has '$(touch ' "T6 payload preserved literally on one line"

# ===========================================================================
# T7. report-figures.sh bad CLI usage (exit 2).
# ===========================================================================
run_rf --bogus
expect_rc 2 "T7a unknown flag"

run_rf --top 0
expect_rc 2 "T7b --top 0"

run_rf --top abc
expect_rc 2 "T7c --top abc"

run_rf --root "$WORK/no-such-dir"
expect_rc 2 "T7d missing root"

# ===========================================================================
# T8. goal-block.sh: CP 7.20 fixture matches the 4 carry-forward rows,
#     excludes all 6 decoys, cites STATE.md:<line>.
# ===========================================================================
G8=$(make_gb_root "$WORK/gb8")
run_gb --root "$G8"
expect_rc 0 "T8 next 7.20"
[ ! -s "$ERR_FILE" ] || { dump "T8 next 7.20"; fail "T8: expected empty stderr"; }

_first=$(head -n 1 "$OUT_FILE")
# shellcheck disable=SC2016
_want1='/goal Complete CP 7.20: Build `t_host` on `t_os` (POSIX and UART; the Win32 fixture lands in M12).'
if [ "$_first" != "$_want1" ]; then
    dump "T8 line 1"
    fail "T8: expected line 1 '$_want1', got '$_first'"
fi

_n_goal=$(grep -c '^/goal ' "$OUT_FILE" || true)
[ "$_n_goal" = "1" ] || { dump "T8 goal count"; fail "T8: expected 1 '^/goal ' line, got $_n_goal"; }
_n_fence=$(grep -c '^```' "$OUT_FILE" || true)
[ "$_n_fence" = "0" ] || { dump "T8 fences"; fail "T8: expected 0 code fence lines, got $_n_fence"; }

expect_out_has "docs/v0.4.0/RESUME.md" "T8 recipe RESUME.md"
expect_out_has "PROCEDURES.md §5.5" "T8 recipe PROCEDURES.md"
expect_out_has "Depends on: 7.9, 7.12" "T8 depends on"
expect_out_has "scripts/checkpoint-close.sh 7.20 --next 7.21" "T8 close hint"

for _needle in "every checkpoint" "every new slice" "7.19c onward" "7.16–7.27"; do
    expect_out_has "$_needle" "T8 carry-forward '$_needle'"
done
for _decoy in "12.8" "12.9" "8.1–8.41" "14.11" "M14 close" "7.20a onward"; do
    expect_out_lacks "$_decoy" "T8 decoy '$_decoy' excluded"
done

expect_last_matches 'Goal condition met: CP 7\.20 \(<commit>\)$' "T8 end line"

python3 - "$OUT_FILE" "$G8/docs/v0.4.0/STATE.md" <<'PY' || { dump "T8 citations"; fail "T8: carry-forward citations mismatch"; }
import re, sys
out = open(sys.argv[1], encoding="utf-8").read().splitlines()
state = open(sys.argv[2], encoding="utf-8").read().splitlines()
wanted = ["every checkpoint", "every new slice", "7.19c onward", "7.16–7.27"]
cited = 0
for line in out:
    m = re.search(r"STATE\.md:(\d+)", line)
    if not m:
        continue
    cited += 1
    n = int(m.group(1))
    assert 1 <= n <= len(state), (n, len(state))
    assert any(w in state[n - 1] for w in wanted), (n, state[n - 1])
assert cited == 4, f"expected 4 cited rows, got {cited}"
PY

# ===========================================================================
# T9. goal-block.sh: non-new-slice drops 'every new slice'; hyphen range works.
# ===========================================================================
G9=$(make_gb_root "$WORK/gb9")
run_gb 7.21 --root "$G9"
expect_rc 0 "T9 non-new-slice"
expect_out_has "every checkpoint" "T9 keeps every checkpoint"
expect_out_lacks "every new slice" "T9 drops every new slice"
expect_out_has "7.16–7.27" "T9 en-dash range"
# CP 9.19a (Andrew, 2026-12-28): the Stop hook reads only the goal's own text.
FAULTY="If the card turns out to be faulty, ask through the question dialog with the evidence and a recommendation; a ruling of Andrew's that changes, splits, postpones or drops the card replaces the target line above, and this goal is met when that ruling is carried out and committed."
expect_out_has "$FAULTY" "T9 a ruling on a faulty card ends the goal"

python3 - "$G9/docs/v0.4.0/STATE.md" <<'PY'
import sys
p = sys.argv[1]
txt = open(p, encoding="utf-8").read().replace("| 7.16–7.27 |", "| 7.16-7.27 |")
open(p, "w", encoding="utf-8").write(txt)
PY
run_gb 7.21 --root "$G9"
expect_rc 0 "T9 hyphen range"
expect_out_has "7.16-7.27" "T9 hyphen range matches"
expect_out_lacks "every new slice" "T9 hyphen drops every new slice"

# ===========================================================================
# T10. goal-block.sh: milestone close Next (**M7 close**).
# ===========================================================================
G10=$(make_gb_root "$WORK/gb10")
python3 - "$G10/docs/v0.4.0/STATE.md" <<'PY'
import sys
p = sys.argv[1]
txt = open(p, encoding="utf-8").read()
old = "| **Next** | **CP 7.20: Build `t_host` on `t_os` (POSIX and UART; the Win32 fixture lands in M12)** (Q23, Q39; card in `checkpoints/M7.md`). |"
new = "| **Next** | **M7 close** (see `checkpoints/M7.md`). |"
assert old in txt
open(p, "w", encoding="utf-8").write(txt.replace(old, new))
PY
run_gb --root "$G10"
expect_rc 0 "T10 M7 close"
_first=$(head -n 1 "$OUT_FILE")
[ "$_first" = "/goal Complete the M7 close." ] || { dump "T10"; fail "T10: unexpected line 1 '$_first'"; }
expect_out_has "every checkpoint" "T10 every checkpoint"
expect_out_has "14.11 (and the M7 close)" "T10 parenthetical M7 close matched"
expect_out_lacks "M14 close" "T10 M14 close excluded"
expect_out_has "$FAULTY" "T10 a ruling on a faulty card ends the goal"
expect_last_matches 'Goal condition met: M7 close \(<commit>\)$' "T10 end line"

# ===========================================================================
# T11. goal-block.sh: positional <cp> overrides STATE.md Next.
# ===========================================================================
G11=$(make_gb_root "$WORK/gb11")
run_gb 7.19l --root "$G11"
expect_rc 0 "T11 override done card"
_first=$(head -n 1 "$OUT_FILE")
case $_first in
"/goal Complete CP 7.19l:"*) ;;
*) dump "T11"; fail "T11: expected CP 7.19l line 1, got '$_first'" ;;
esac
expect_out_lacks "CP 7.20: Build" "T11 omits Next target"

# ===========================================================================
# T11b (CP 9.19a). The next plan, whose index has other columns: goal-block.sh
# and report-figures.sh read it once every card of v0.4.0 is done.
# ===========================================================================
G11B=$(make_gb_root "$WORK/gb11b")
sed -i 's/| todo |$/| done |/' "$G11B/docs/v0.4.0/checkpoints/index.md"
mkdir -p "$G11B/docs/v0.4.1/checkpoints"
sed -e 's/CP 7\.20: .*/CP 1.1: First card** |/' -e 's/^| 2026-12-13 | 7\.19l .*//' \
    "$G11B/docs/v0.4.0/STATE.md" >"$G11B/docs/v0.4.1/STATE.md"
cat >"$G11B/docs/v0.4.1/checkpoints/index.md" <<'EOF'
# v0.4.1 checkpoint index (Fixture)

## M1: Every bug class (2)

| Status | ID | Title | Serves |
| :-: | :- | :- | :- |
| todo | [1.1](M1.md#cp-11) | First card | E1 |
| todo | [1.2](M1.md#cp-12) | Second card | E1 |
EOF
sed -n '/^### CP 7.20:/,$p' "$G11B/docs/v0.4.0/checkpoints/M7.md" \
    | sed 's/^### CP 7.20: .*/### CP 1.1: First card/; /^### CP 7/,$d' >"$G11B/docs/v0.4.1/checkpoints/M1.md"
run_gb --root "$G11B"
expect_rc 0 "T11b the next plan"
_first=$(head -n 1 "$OUT_FILE")
case $_first in
"/goal Complete CP 1.1: First card"*) ;;
*) dump "T11b"; fail "T11b: expected CP 1.1 on line 1, got '$_first'" ;;
esac
run_rf --root "$G11B"
expect_rc 0 "T11b figures of the next plan"
expect_out_has "2 rows" "T11b figures of the next plan"

# ===========================================================================
# T12. goal-block.sh refusals (rc 1, empty stdout).
# ===========================================================================
G12=$(make_gb_root "$WORK/gb12base")

# T12a: missing Next row.
R=$(clone_root "$WORK/gb12a" "$G12")
grep -v '^| \*\*Next\*\* |' "$G12/docs/v0.4.0/STATE.md" >"$R/docs/v0.4.0/STATE.md"
run_gb --root "$R"
expect_refusal "Next" "T12a missing Next row"

# T12b: duplicate Next row in top table.
R=$(clone_root "$WORK/gb12b" "$G12")
python3 - "$G12/docs/v0.4.0/STATE.md" "$R/docs/v0.4.0/STATE.md" <<'PY'
import sys
lines = open(sys.argv[1], encoding="utf-8").read().splitlines()
out = []
for ln in lines:
    out.append(ln)
    if ln.startswith("| **Next** |"):
        out.append(ln)
open(sys.argv[2], "w", encoding="utf-8").write("\n".join(out) + "\n")
PY
run_gb --root "$R"
expect_refusal "Next" "T12b duplicate Next row"

# T12c: Next CP marked done in index.md (drift).
R=$(clone_root "$WORK/gb12c" "$G12")
sed 's/^| 7\.20 | \(.*\) | todo |$/| 7.20 | \1 | done |/' \
    "$G12/docs/v0.4.0/checkpoints/index.md" >"$R/docs/v0.4.0/checkpoints/index.md"
run_gb --root "$R"
expect_refusal "drift" "T12c index done drift"

# T12d: missing card heading.
R=$(clone_root "$WORK/gb12d" "$G12")
sed 's/^### CP 7\.20: /### CP 7.99: /' "$G12/docs/v0.4.0/checkpoints/M7.md" \
    >"$R/docs/v0.4.0/checkpoints/M7.md"
run_gb --root "$R"
expect_refusal "no card" "T12d missing card heading"

# T12e: duplicate card heading.
R=$(clone_root "$WORK/gb12e" "$G12")
printf '\n### CP 7.20: Duplicate heading\n' >>"$R/docs/v0.4.0/checkpoints/M7.md"
run_gb --root "$R"
expect_refusal "duplicate" "T12e duplicate card heading"

# T12f: title mismatch against both card and index.md.
R=$(clone_root "$WORK/gb12f" "$G12")
python3 - "$G12/docs/v0.4.0/STATE.md" "$R/docs/v0.4.0/STATE.md" <<'PY'
import sys
txt = open(sys.argv[1], encoding="utf-8").read()
txt = txt.replace(
    "**CP 7.20: Build `t_host` on `t_os` (POSIX and UART; the Win32 fixture lands in M12)**",
    "**CP 7.20: Completely different title**",
)
open(sys.argv[2], "w", encoding="utf-8").write(txt)
PY
run_gb --root "$R"
expect_refusal "title drift" "T12f title drift"

# T12g: unparseable carry-forward cell (7.20ish).
R=$(clone_root "$WORK/gb12g" "$G12")
printf '| 7.20ish | "Bad section" | Unparseable cell. |\n' >>"$R/docs/v0.4.0/STATE.md"
run_gb --root "$R"
expect_refusal "unparseable carry-forward" "T12g unparseable carry-forward"

# T12h: CRLF STATE.md.
R=$(clone_root "$WORK/gb12h" "$G12")
awk '{ printf "%s\r\n", $0 }' "$G12/docs/v0.4.0/STATE.md" >"$R/docs/v0.4.0/STATE.md"
run_gb --root "$R"
expect_refusal "crlf" "T12h crlf STATE.md"

# T12i: symlink STATE.md.
R=$(clone_root "$WORK/gb12i" "$G12")
cp "$G12/docs/v0.4.0/STATE.md" "$WORK/gb12i-outside.md"
rm "$R/docs/v0.4.0/STATE.md"
ln -s "$WORK/gb12i-outside.md" "$R/docs/v0.4.0/STATE.md"
run_gb --root "$R"
expect_refusal "symlink" "T12i symlink STATE.md"

# T12j: symlink M7.md.
R=$(clone_root "$WORK/gb12j" "$G12")
cp "$G12/docs/v0.4.0/checkpoints/M7.md" "$WORK/gb12j-outside.md"
rm "$R/docs/v0.4.0/checkpoints/M7.md"
ln -s "$WORK/gb12j-outside.md" "$R/docs/v0.4.0/checkpoints/M7.md"
run_gb --root "$R"
expect_refusal "symlink" "T12j symlink M7.md"

# ===========================================================================
# T13. goal-block.sh bad CLI usage (exit 2).
# ===========================================================================
run_gb --bogus
expect_rc 2 "T13a unknown flag"

run_gb 7.x --root "$G12"
expect_rc 2 "T13b invalid CP id"

run_gb ../etc/passwd --root "$G12"
expect_rc 2 "T13c traversal CP id"

run_gb --root "$WORK/no-such-dir"
expect_rc 2 "T13d missing root"

# ===========================================================================
# T14. report-figures.sh: a git fixture root with no loosening ledger prints
#      the sixth line 'Loosening:   none'.
# ===========================================================================
F14=$(make_rf_root "$WORK/rf14")
run_rf --root "$F14"
expect_rc 0 "T14 git root no ledger"
expect_figure_block "T14 git root no ledger"
expect_loosening '^Loosening: +none$' "T14 git root no ledger"

# ===========================================================================
# T15. report-figures.sh: a loosening ledger entry added after the base commit
#      is named on the Loosening line and carries the strictness-check FAIL.
# ===========================================================================
F15=$(make_rf_root "$WORK/rf15")
cat >"$F15/docs/loosening-ledger.json" <<'EOF'
{"schema":1,"namespace":"tartarus-loosening","entries":[{"id":"L-001","date":"2026-12-14","checkpoint":"8.11a","what":"w","kind":"j","paths":["a.c:1 x"],"reason":"r"}]}
EOF
run_rf --root "$F15"
expect_rc 0 "T15 ledger entry added"
expect_figure_block "T15 ledger entry added"
expect_loosening '^Loosening: +L-001 \(strictness-check FAIL: [0-9]+ problem\(s\)\)$' "T15 ledger entry added"

# ===========================================================================
# T15b. report-figures.sh: every free dependency re-pin (CP 8.13) is named on
#       the Loosening line.
# ===========================================================================
F15B=$(make_rf_root "$WORK/rf15b")
mkdir -p "$F15B/core/t_a" "$F15B/core/t_b"
printf '{"slice": "t_a", "lock_digest": "a1"}\n' >"$F15B/core/t_a/.tartarus-lock.json"
printf '{"slice": "t_b", "dep_locks": {"t_a": "a1"}, "lock_digest": "b1"}\n' >"$F15B/core/t_b/.tartarus-lock.json"
if ! git -C "$F15B" add -A >/dev/null ||
    ! git -C "$F15B" -c user.name=t -c user.email=t@example.invalid \
        -c commit.gpgsign=false commit -qm locks >/dev/null; then
    fail "T15b: could not commit the fixture locks"
fi
# strictness-check.sh compares a branch with where it left main.
git -C "$F15B" checkout -q -b work || fail "T15b: could not make a branch"
git -C "$F15B" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false \
    commit -q --allow-empty -m next || fail "T15b: could not commit on the branch"
printf '{"slice": "t_a", "lock_digest": "a2"}\n' >"$F15B/core/t_a/.tartarus-lock.json"
printf '{"slice": "t_b", "dep_locks": {"t_a": "a2"}, "dep_refresh": {"prev_lock_digest": "b1", "moved": ["t_a"]}, "lock_digest": "b2"}\n' >"$F15B/core/t_b/.tartarus-lock.json"
run_rf --root "$F15B"
expect_rc 0 "T15b free re-pin"
expect_figure_block "T15b free re-pin"
expect_loosening '^Loosening: +none; dependency re-pins: t_b \(t_a\)$' "T15b free re-pin"

# ===========================================================================
# T16. report-figures.sh: a root that is not a git checkout cannot be checked,
#      so the Loosening line reads 'unknown' and --strict counts it as a
#      failing figure.
# ===========================================================================
F16=$(new_root "$WORK/rf16")
make_index_rf "$F16"
run_rf --root "$F16"
expect_rc 0 "T16 non-git root"
expect_figure_block "T16 non-git root"
expect_loosening '^Loosening: +unknown \(strictness-check exit [0-9]+\)$' "T16 non-git root"

run_rf --strict --root "$F16"
expect_rc 1 "T16b strict unknown loosening"
expect_figure_block "T16b strict unknown loosening"
if ! grep -Fq -- 'loosening' "$ERR_FILE"; then
    dump "T16b strict unknown loosening"
    fail "T16b: strict stderr does not mention the unknown loosening figure"
fi

printf '%s\n' 'report-scripts: all tests passed'
