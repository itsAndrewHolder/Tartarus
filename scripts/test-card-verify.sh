#!/bin/sh
# scripts/test-card-verify.sh (CP 7.19k, Rev 8.3 Q16): self-contained test suite
# for scripts/card-verify.sh covering pass, fail (exact failing line + generic
# fallback), missing block, duplicate blocks, format/lookup/symlink refusals,
# SIGPIPE/pipefail handling, tee /dev/stderr log-truncation safety, broken-pipe
# caller safety, SIGTERM cleanup, cwd, and CLI usage errors.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)
CV="$REPO_ROOT/scripts/card-verify.sh"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/test-card-verify.XXXXXX")
cleanup() {
    chmod -R u+w "$WORK" 2>/dev/null || true
    rm -rf "$WORK"
}
trap cleanup EXIT
trap 'cleanup; exit 130' HUP INT TERM

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

command -v python3 >/dev/null 2>&1 || fail "python3 is required for test-card-verify.sh"

# 0. Syntax checks on both scripts (plus shellcheck if available).
sh -n "$CV" || fail "sh -n failed on $CV"
sh -n "$0" || fail "sh -n failed on $0"
if command -v shellcheck >/dev/null 2>&1; then
    shellcheck -s sh "$CV" "$0" || fail "shellcheck failed"
fi

# Helpers to capture stdout, stderr, and exit code without losing lines.
RC=0
OUT_FILE="$WORK/last.out"
ERR_FILE="$WORK/last.err"

run_cv() {
    set +e
    "$CV" "$@" >"$OUT_FILE" 2>"$ERR_FILE"
    RC=$?
    set -e
}

expect_rc() {
    _want="$1"
    _label="$2"
    if [ "$RC" -ne "$_want" ]; then
        printf '--- stdout (%s) ---\n' "$_label" >&2
        cat "$OUT_FILE" >&2
        printf '--- stderr (%s) ---\n' "$_label" >&2
        cat "$ERR_FILE" >&2
        fail "$_label: expected exit $_want, got $RC"
    fi
}

expect_stdout_last() {
    _want="$1"
    _label="$2"
    if [ ! -s "$OUT_FILE" ]; then
        fail "$_label: expected stdout ending with '$_want', but stdout was empty"
    fi
    _got=$(tail -n 1 "$OUT_FILE")
    if [ "$_got" != "$_want" ]; then
        printf '--- stdout (%s) ---\n' "$_label" >&2
        cat "$OUT_FILE" >&2
        fail "$_label: expected last stdout line '$_want', got '$_got'"
    fi
}

expect_stderr_contains() {
    _needle="$1"
    _label="$2"
    if ! grep -Fq -- "$_needle" "$ERR_FILE"; then
        printf '--- stderr (%s) ---\n' "$_label" >&2
        cat "$ERR_FILE" >&2
        fail "$_label: stderr missing '$_needle'"
    fi
}

make_fixture_root() {
    _dir="$WORK/$1"
    mkdir -p "$_dir/docs/v0.4.0/checkpoints"
    printf '%s' "$_dir"
}

# ---------------------------------------------------------------------------
# T1. Pass case: valid single bash Verify block.
# ---------------------------------------------------------------------------
F1=$(make_fixture_root f1_pass)
cat >"$F1/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Passing card

**Goal.** Pass.

**Verify.**
```bash
set -euo pipefail
echo "step-one-ok"
true
```

**Do not.** Nothing.
EOF

run_cv 7.1 --root "$F1"
expect_rc 0 "T1 pass"
expect_stdout_last "card-verify 7.1: pass" "T1 pass stdout"
if [ -s "$ERR_FILE" ]; then
    cat "$ERR_FILE" >&2
    fail "T1 pass: expected empty stderr"
fi

# ---------------------------------------------------------------------------
# T2. Fail case: reports exact failing block line and card line number.
# ---------------------------------------------------------------------------
F2=$(make_fixture_root f2_fail)
cat >"$F2/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.2: Failing card

**Verify.**
```bash
true
false
echo "unreachable"
```

**Do not.** Nothing.
EOF

run_cv 7.2 --root "$F2"
expect_rc 1 "T2 fail"
expect_stderr_contains "card-verify 7.2: fail line 2 (docs/v0.4.0/checkpoints/M7.md:8): false [exit 1]" "T2 failing line"
if grep -Fq "unreachable" "$OUT_FILE"; then
    fail "T2 fail: commands after failing line executed"
fi

# ---------------------------------------------------------------------------
# T3. Pipeline fail under pipefail (non-matching grep -q).
# ---------------------------------------------------------------------------
F3=$(make_fixture_root f3_pipefail)
cat >"$F3/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.3: Pipeline fail

**Verify.**
```bash
true
printf 'alpha\n' | grep -q 'beta'
```
EOF

run_cv 7.3 --root "$F3"
expect_rc 1 "T3 pipeline fail"
expect_stderr_contains "card-verify 7.3: fail line 2 (docs/v0.4.0/checkpoints/M7.md:8): printf 'alpha\n' | grep -q 'beta' [exit 1]" "T3 pipeline line"

# ---------------------------------------------------------------------------
# T4. Missing block (0 fenced blocks after **Verify.**) refused before exec.
# ---------------------------------------------------------------------------
F4=$(make_fixture_root f4_missing)
SENTINEL4="$WORK/ran_t4"
cat >"$F4/docs/v0.4.0/checkpoints/M7.md" <<EOF
# M7: Fixture

### CP 7.4: Missing verify block

**Verify.**
No fenced block here.
touch "$SENTINEL4"

**Do not.** Nothing.
EOF

run_cv 7.4 --root "$F4"
expect_rc 1 "T4 missing block"
expect_stderr_contains "found 0" "T4 missing block msg"
[ ! -e "$SENTINEL4" ] || fail "T4 missing block: executed prose"

# ---------------------------------------------------------------------------
# T5. Duplicate blocks (>=2 fenced blocks after **Verify.**) refused before exec.
# ---------------------------------------------------------------------------
F5=$(make_fixture_root f5_dup)
SENTINEL5="$WORK/ran_t5"
cat >"$F5/docs/v0.4.0/checkpoints/M7.md" <<EOF
# M7: Fixture

### CP 7.5: Duplicate verify blocks

**Verify.**
\`\`\`bash
touch "$SENTINEL5"
\`\`\`

\`\`\`bash
true
\`\`\`

**Do not.** Nothing.
EOF

run_cv 7.5 --root "$F5"
expect_rc 1 "T5 duplicate blocks"
expect_stderr_contains "found 2" "T5 duplicate blocks msg"
[ ! -e "$SENTINEL5" ] || fail "T5 duplicate blocks: executed first block before refusing"

# ---------------------------------------------------------------------------
# T6. Card lookup & section refusals: unknown card, duplicate heading,
#     missing milestone file, missing **Verify.**, duplicate **Verify.**.
# ---------------------------------------------------------------------------
F6=$(make_fixture_root f6_lookup)
cat >"$F6/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1a: Duplicate A

**Verify.**
```bash
true
```

### CP 7.1a: Duplicate B

**Verify.**
```bash
true
```

### CP 7.2: No verify header

**Goal.** Missing verify section.

### CP 7.3: Two verify headers

**Verify.**
```bash
true
```

**Verify.**
```bash
true
```
EOF

run_cv 7.99 --root "$F6"
expect_rc 1 "T6 unknown card"
expect_stderr_contains "no card '### CP 7.99:'" "T6 unknown card msg"

run_cv 7.1a --root "$F6"
expect_rc 1 "T6 duplicate heading"
expect_stderr_contains "duplicate card heading '### CP 7.1a:'" "T6 duplicate heading msg"

run_cv 7.2 --root "$F6"
expect_rc 1 "T6 missing verify header"
expect_stderr_contains "missing **Verify.** section" "T6 missing verify header msg"

run_cv 7.3 --root "$F6"
expect_rc 1 "T6 duplicate verify header"
expect_stderr_contains "duplicate **Verify.** sections" "T6 duplicate verify header msg"

run_cv 99.1 --root "$F6"
expect_rc 1 "T6 missing milestone file"
expect_stderr_contains "missing card file" "T6 missing milestone file msg"

# ---------------------------------------------------------------------------
# T7. Fence & file format refusals: non-bash fence, bare fence, unterminated,
#     empty block, file symlink, directory symlink, CRLF, plus 4-backtick pass.
# ---------------------------------------------------------------------------
F7=$(make_fixture_root f7_format)
cat >"$F7/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Non-bash fence

**Verify.**
```sh
true
```

### CP 7.2: Bare fence

**Verify.**
```
true
```

### CP 7.3: Empty block

**Verify.**
```bash

   
```

### CP 7.5: Four-backtick fence with inner triple backticks

**Verify.**
````bash
set -euo pipefail
x='```'
test "$x" = '```'
````

### CP 7.4: Unterminated fence

**Verify.**
```bash
true
EOF

run_cv 7.1 --root "$F7"
expect_rc 1 "T7 sh fence"
expect_stderr_contains "found 'sh'" "T7 sh fence msg"

run_cv 7.2 --root "$F7"
expect_rc 1 "T7 bare fence"
expect_stderr_contains "found ''" "T7 bare fence msg"

run_cv 7.3 --root "$F7"
expect_rc 1 "T7 empty block"
expect_stderr_contains "empty Verify block" "T7 empty block msg"

run_cv 7.5 --root "$F7"
expect_rc 0 "T7 four-backtick fence"
expect_stdout_last "card-verify 7.5: pass" "T7 four-backtick stdout"

run_cv 7.4 --root "$F7"
expect_rc 1 "T7 unterminated fence"
expect_stderr_contains "unterminated fenced block" "T7 unterminated fence msg"

# File symlink refusal
F7S=$(make_fixture_root f7_symlink)
ln -s "$F1/docs/v0.4.0/checkpoints/M7.md" "$F7S/docs/v0.4.0/checkpoints/M7.md"
run_cv 7.1 --root "$F7S"
expect_rc 1 "T7 file symlink refusal"
expect_stderr_contains "refusing symlink" "T7 file symlink msg"

# Intermediate directory symlink refusal
F7D="$WORK/f7_dir_symlink"
mkdir -p "$F7D/docs/v0.4.0"
ln -s "$F1/docs/v0.4.0/checkpoints" "$F7D/docs/v0.4.0/checkpoints"
run_cv 7.1 --root "$F7D"
expect_rc 1 "T7 dir symlink refusal"
expect_stderr_contains "refusing symlink" "T7 dir symlink msg"

# CRLF refusal
F7C=$(make_fixture_root f7_crlf)
printf '# M7\r\n### CP 7.1: CRLF\r\n**Verify.**\r\n```bash\r\ntrue\r\n```\r\n' >"$F7C/docs/v0.4.0/checkpoints/M7.md"
run_cv 7.1 --root "$F7C"
expect_rc 1 "T7 crlf refusal"
expect_stderr_contains "refusing CRLF" "T7 crlf msg"

# ---------------------------------------------------------------------------
# T8. SIGPIPE/pipefail carry-forward (producer PASSES):
#     First prove the raw pipeline fails with SIGPIPE (141) under bash
#     -euo pipefail (non-vacuity), then prove card-verify.sh passes both
#     `tee | grep -q` and bare `| grep -q`.
# ---------------------------------------------------------------------------
set +e
bash -euo pipefail -c 'python3 -c "import sys; print(\"--- PASS: TestSigpipe\"); sys.stdout.write(\"x\" * 1048576 + \"\\n\")" | tee /dev/stderr | grep -q -- "--- PASS: TestSigpipe"' >/dev/null 2>&1
RAW_SIGPIPE_RC=$?
set -e
if [ "$RAW_SIGPIPE_RC" -ne 141 ]; then
    fail "T8 non-vacuity: expected raw pipeline to exit 141 (SIGPIPE), got $RAW_SIGPIPE_RC"
fi

F8=$(make_fixture_root f8_sigpipe_pass)
cat >"$F8/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.19k: SIGPIPE producer passes

**Verify.**
```bash
set -euo pipefail
python3 -c 'import sys; print("--- PASS: TestSigpipe"); sys.stdout.write("x" * 1048576 + "\n")' | tee /dev/stderr | grep -q -- '--- PASS: TestSigpipe'
python3 -c 'import sys; print("--- PASS: TestBare"); sys.stdout.write("y" * 1048576 + "\n")' | grep -q -- '--- PASS: TestBare'
```
EOF

run_cv 7.19k --root "$F8"
expect_rc 0 "T8 SIGPIPE pass"
expect_stdout_last "card-verify 7.19k: pass" "T8 SIGPIPE pass stdout"

# ---------------------------------------------------------------------------
# T9. SIGPIPE anti-weakening (producer FAILS after printing match):
#     Must still fail under pipefail for BOTH `tee | grep -q` and bare `| grep -q`.
# ---------------------------------------------------------------------------
F9=$(make_fixture_root f9_sigpipe_fail)
cat >"$F9/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Producer fails with tee

**Verify.**
```bash
set -euo pipefail
python3 -c 'import sys; print("--- PASS: TestSub"); sys.stdout.write("x" * 1048576 + "\n"); sys.exit(1)' | tee /dev/stderr | grep -q -- '--- PASS: TestSub'
```

### CP 7.2: Producer fails bare grep -q

**Verify.**
```bash
set -euo pipefail
python3 -c 'import sys; print("--- PASS: TestSub"); sys.stdout.write("x" * 1048576 + "\n"); sys.exit(1)' | grep -q -- '--- PASS: TestSub'
```
EOF

run_cv 7.1 --root "$F9"
expect_rc 1 "T9 producer fails with tee"
expect_stderr_contains "card-verify 7.1: fail line 2 " "T9 tee failing line"

run_cv 7.2 --root "$F9"
expect_rc 1 "T9 producer fails bare"
expect_stderr_contains "card-verify 7.2: fail line 2 " "T9 bare failing line"

# ---------------------------------------------------------------------------
# T10. tee /dev/stderr must NEVER truncate a caller's redirected combined log.
# ---------------------------------------------------------------------------
F10=$(make_fixture_root f10_notrunc)
cat >"$F10/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Combined log preservation

**Verify.**
```bash
set -euo pipefail
echo "HEAD_MARKER_BEFORE_TEE"
python3 -c 'import sys; print("MID_MARKER_IN_TEE"); sys.stdout.write("z" * 262144 + "\n")' | tee /dev/stderr | grep -q 'MID_MARKER_IN_TEE'
echo "TAIL_MARKER_AFTER_TEE"
```
EOF

COMBINED_LOG="$WORK/combined.log"
set +e
"$CV" 7.1 --root "$F10" >"$COMBINED_LOG" 2>&1
RC=$?
set -e
expect_rc 0 "T10 combined log"
grep -Fq "HEAD_MARKER_BEFORE_TEE" "$COMBINED_LOG" || fail "T10: HEAD_MARKER truncated from combined log"
grep -Fq "MID_MARKER_IN_TEE" "$COMBINED_LOG" || fail "T10: MID_MARKER missing from combined log"
grep -Fq "TAIL_MARKER_AFTER_TEE" "$COMBINED_LOG" || fail "T10: TAIL_MARKER missing from combined log"
grep -Fq "card-verify 7.1: pass" "$COMBINED_LOG" || fail "T10: pass line missing from combined log"

# ---------------------------------------------------------------------------
# T11. grep() option edge cases: -qi, -qx, -q -e -q, -eq (not quiet!),
#      dangling -q -e (returns grep's own exit 2), file grep inside piped
#      subshell does not drain stdin, ! grep -q.
# ---------------------------------------------------------------------------
F11=$(make_fixture_root f11_grep_opts)
cat >"$F11/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: grep option edge cases

**Verify.**
```bash
set -euo pipefail
printf 'Hello\n' | grep -qi 'hello'
printf 'exact\n' | grep -qx 'exact'
printf -- '-q\n' | grep -q -e -q
out=$(printf 'q\n' | grep -eq)
test "$out" = "q"
set +e; printf 'x\n' | grep -q -e 2>/dev/null; bad_rc=$?; set -e
test "$bad_rc" -eq 2
f=$(mktemp)
trap 'rm -f "$f"' EXIT
printf 'needle\n' >"$f"
! grep -q 'absent' "$f" || false
got=$(printf 'keep-stdin\n' | (grep -q 'needle' "$f"; cat))
test "$got" = "keep-stdin"
```
EOF

run_cv 7.1 --root "$F11"
expect_rc 0 "T11 grep opts"
expect_stdout_last "card-verify 7.1: pass" "T11 grep opts stdout"

# ---------------------------------------------------------------------------
# T12. Multi-line loop failure reports inner line; set +e does not poison ERR;
#      explicit `exit 1` uses generic fallback; multi-line compound failure
#      sanitizes newlines cleanly.
# ---------------------------------------------------------------------------
F12=$(make_fixture_root f12_loop)
cat >"$F12/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Loop inner line

**Verify.**
```bash
set -euo pipefail
set +e; false; rc=$?; set -e
test "$rc" -eq 1
for i in 1 2; do
    test "$i" -eq 1
done
```

### CP 7.2: Explicit exit 1 generic fallback

**Verify.**
```bash
set -euo pipefail
if true; then
    echo "expected failure"
    exit 1
fi
```

### CP 7.3: Multi-line command failure

**Verify.**
```bash
set -euo pipefail
python3 -c '
import sys
sys.exit(1)
'
```
EOF

run_cv 7.1 --root "$F12"
expect_rc 1 "T12 loop fail"
expect_stderr_contains "card-verify 7.1: fail line 5 (docs/v0.4.0/checkpoints/M7.md:11): test \"\$i\" -eq 1 [exit 1]" "T12 loop inner line"

run_cv 7.2 --root "$F12"
expect_rc 1 "T12 explicit exit fallback"
expect_stderr_contains "card-verify 7.2: fail (docs/v0.4.0/checkpoints/M7.md:19, exit 1)" "T12 generic fallback msg"

run_cv 7.3 --root "$F12"
expect_rc 1 "T12 multi-line command fail"
expect_stderr_contains "card-verify 7.3: fail line 2 (docs/v0.4.0/checkpoints/M7.md:31): python3 -c ' [exit 1]" "T12 multiline diag line"

# ---------------------------------------------------------------------------
# T13. Working directory is the repo root (absolute and relative --root).
# ---------------------------------------------------------------------------
F13=$(make_fixture_root f13_cwd)
cat >"$F13/docs/v0.4.0/checkpoints/M7.md" <<EOF
# M7: Fixture

### CP 7.1: Cwd check

**Verify.**
\`\`\`bash
set -euo pipefail
test "\$PWD" = "$F13"
test -f docs/v0.4.0/checkpoints/M7.md
\`\`\`
EOF

(
    cd "$WORK"
    run_cv 7.1 --root f13_cwd
    expect_rc 0 "T13 relative root cwd"
    expect_stdout_last "card-verify 7.1: pass" "T13 relative root stdout"
)

# ---------------------------------------------------------------------------
# T14. Broken-pipe caller safety (`| head -n 1` produces no Python traceback)
#      and SIGTERM process-group + temp-dir cleanup.
# ---------------------------------------------------------------------------
F14=$(make_fixture_root f14_pipe_sig)
cat >"$F14/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Loud output for head -1

**Verify.**
```bash
set -euo pipefail
python3 -c 'for i in range(2000): print("line", i)'
```

### CP 7.2: Sleep for SIGTERM

**Verify.**
```bash
set -euo pipefail
echo "SLEEPING_READY"
sleep 30
```
EOF

PIPE_ERR="$WORK/pipe.err"
PIPE_FIRST=$("$CV" 7.1 --root "$F14" 2>"$PIPE_ERR" | head -n 1)
if [ "$PIPE_FIRST" != "line 0" ]; then
    fail "T14 head -1: expected 'line 0', got '$PIPE_FIRST'"
fi
if grep -Fq "Traceback" "$PIPE_ERR"; then
    cat "$PIPE_ERR" >&2
    fail "T14 head -1: Python traceback on broken pipe"
fi

SIG_TMP="$WORK/sigtmp"
mkdir -p "$SIG_TMP"
SIG_OUT="$WORK/sig.out"
SIG_ERR="$WORK/sig.err"
TMPDIR="$SIG_TMP" "$CV" 7.2 --root "$F14" >"$SIG_OUT" 2>"$SIG_ERR" &
SIG_PID=$!
_waited=0
while [ "$_waited" -lt 50 ]; do
    if [ -f "$SIG_OUT" ] && grep -Fq "SLEEPING_READY" "$SIG_OUT"; then
        break
    fi
    sleep 0.1
    _waited=$((_waited + 1))
done
kill -TERM "$SIG_PID" 2>/dev/null || true
set +e
wait "$SIG_PID"
SIG_RC=$?
set -e
if [ "$SIG_RC" -eq 0 ]; then
    fail "T14 SIGTERM: expected non-zero exit"
fi
if [ -n "$(ls -A "$SIG_TMP")" ]; then
    ls -la "$SIG_TMP" >&2
    fail "T14 SIGTERM: leaked temp dir under TMPDIR"
fi

# ---------------------------------------------------------------------------
# T15. Usage errors and invalid CP IDs exit 2.
# ---------------------------------------------------------------------------
run_cv
expect_rc 2 "T15 no args"

run_cv 7.1 --bogus
expect_rc 2 "T15 unknown flag"

run_cv 7.x --root "$F1"
expect_rc 2 "T15 bad cp id 7.x"
expect_stderr_contains "invalid checkpoint id" "T15 bad cp id msg"

run_cv ../etc/passwd --root "$F1"
expect_rc 2 "T15 traversal cp id"
expect_stderr_contains "invalid checkpoint id" "T15 traversal msg"

run_cv 7.19k/../x --root "$F1"
expect_rc 2 "T15 slash cp id"

run_cv 1234567.1 --root "$F1"
expect_rc 2 "T15 oversized cp id"

run_cv 7.1 --root "$WORK/does-not-exist"
expect_rc 2 "T15 nonexistent root"

# ---------------------------------------------------------------------------
# T16. Live-repo guard: no card uses `command grep` bypassing the SIGPIPE guard.
# ---------------------------------------------------------------------------
if grep -Eq 'command[[:space:]]+grep' "$REPO_ROOT"/docs/v0.4.0/checkpoints/M*.md; then
    fail "T16: found 'command grep' in a checkpoint card, which bypasses card-verify.sh's SIGPIPE-safe grep wrapper"
fi

printf '%s\n' 'card-verify: all tests passed'
