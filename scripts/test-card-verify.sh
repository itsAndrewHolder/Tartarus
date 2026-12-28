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

# 0. Syntax checks on both scripts and shellcheck.
sh -n "$CV" || fail "sh -n failed on $CV"
sh -n "$0" || fail "sh -n failed on $0"
rc=0
"$SCRIPT_DIR/shellcheck.sh" "$CV" "$0" || rc=$?
[ "$rc" -eq 0 ] || [ "$rc" -eq 3 ] || fail "shellcheck.sh ended with $rc" # 3: it did not run, and said so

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
        printf '%s\n' "--- stdout ($_label) ---" >&2
        cat "$OUT_FILE" >&2
        printf '%s\n' "--- stderr ($_label) ---" >&2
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
        printf '%s\n' "--- stdout ($_label) ---" >&2
        cat "$OUT_FILE" >&2
        fail "$_label: expected last stdout line '$_want', got '$_got'"
    fi
}

expect_stderr_contains() {
    _needle="$1"
    _label="$2"
    if ! grep -Fq -- "$_needle" "$ERR_FILE"; then
        printf '%s\n' "--- stderr ($_label) ---" >&2
        cat "$ERR_FILE" >&2
        fail "$_label: stderr missing '$_needle'"
    fi
}

# CP 8.21d/8.21j: card-verify runs a fixed spine before the card's lines: by
# default the fast spine (scripts/card-preflight.sh <cp>, make image,
# make build, scripts/trailing-verify.sh last-pass -> make test-e2e-affected
# BASE=<sha> or make test-e2e, scripts/trailing-verify.sh wait-idle), and
# with --full the CP 8.21d spine (preflight, image, build,
# VERIFY_RUN_KEEP=1 make verify-run, wait-idle). Fixture roots carry silent
# stubs of the preflight and trailing-verify scripts and of the Makefile
# targets, so the cases below test the block runner; T17-T19 test the --full
# spine and the timing itself, T20-T25 the fast spine.
# HOME is private to this run: the stub's kept cache and the timing JSON land
# under it, never in the real ~/.cache.
export HOME="$WORK/home"
mkdir -p "$HOME"
TARTARUS_CARD_TIMING_DIR="$WORK/timing"
export TARTARUS_CARD_TIMING_DIR
# CP 9.19a: a pass leaves a stamp (the tree, the block, the image's id): the
# fixtures are git repositories, docker is a stub, the stamps are private.
TARTARUS_STAMP_DIR="$WORK/stamps"
export TARTARUS_STAMP_DIR
# "make verify-units IMAGE=..." hands its IMAGE down to this test.
unset TARTARUS_IMAGE IMAGE 2>/dev/null || true
mkdir -p "$WORK/fakebin"
cat >"$WORK/fakebin/docker" <<'EOF'
#!/bin/sh
if [ "$1 $2" != "image inspect" ] || [ -n "${FAKE_DOCKER_FAIL:-}" ]; then
    echo "stub docker: $*" >&2
    exit 1
fi
cat "$FAKE_IMAGE_FILE" 2>/dev/null || echo sha256:aaaa
EOF
chmod +x "$WORK/fakebin/docker"
FAKE_IMAGE_FILE="$WORK/image-id"
PATH="$WORK/fakebin:$PATH"
export PATH FAKE_IMAGE_FILE

write_stub_spine() {
    mkdir -p "$1/scripts"
    cat >"$1/Makefile" <<'MK'
image:
	@:
build:
	@:
verify-run:
	@mkdir -p "$$HOME/.cache/tartarus/runs" && d=$$(mktemp -d "$$HOME/.cache/tartarus/runs/run-XXXXXX") && echo "verify-run: gate cache $$d" >&2 && echo "verify-run: kept gate cache $$d" >&2
test-e2e:
	@echo "fixture: test-e2e"
test-e2e-affected:
	@echo "fixture: test-e2e-affected BASE=$(BASE)"
MK
    printf '#!/bin/sh\nexit 0\n' >"$1/scripts/card-preflight.sh"
    chmod +x "$1/scripts/card-preflight.sh"
    cat >"$1/scripts/trailing-verify.sh" <<'TV'
#!/bin/sh
# Stub of scripts/trailing-verify.sh for the card-verify spine: last-pass
# prints $FIXTURE_LAST_PASS (possibly empty); wait-idle prints a marker.
set -eu
case ${1:-} in
last-pass)
    printf '%s\n' "${FIXTURE_LAST_PASS:-}"
    ;;
wait-idle)
    echo "fixture: wait-idle"
    ;;
*)
    echo "fixture: trailing-verify stub: unexpected args: $*" >&2
    exit 2
    ;;
esac
TV
    chmod +x "$1/scripts/trailing-verify.sh"
}

make_fixture_root() {
    _dir="$WORK/$1"
    mkdir -p "$_dir/docs/v0.4.0/checkpoints"
    write_stub_spine "$_dir"
    git -C "$_dir" init -q -b main || fail "git init $_dir"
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
test -d docs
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
printf '# M7\r\n### CP 7.1: CRLF\r\n**Verify.**\r\n%sbash\r\ntrue\r\n%s\r\n' '```' '```' >"$F7C/docs/v0.4.0/checkpoints/M7.md"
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
# CP 8.21d: the spine prints first; the block's 2000 lines then hit the
# closed pipe, which is what this case tests.
if [ "$PIPE_FIRST" != "card-verify: spine 0/4: wait while a trailing verify-run is going" ]; then
    fail "T14 head -1: expected the spine's first line, got '$PIPE_FIRST'"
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
set -- "$REPO_ROOT"/docs/v0.4.0/checkpoints/M*.md
[ -f "$1" ] || fail "T16: no checkpoint cards to read (docs/v0.4.0/checkpoints/M*.md)"
if grep -Eq 'command[[:space:]]+grep' "$@"; then
    fail "T16: found 'command grep' in a checkpoint card, which bypasses card-verify.sh's SIGPIPE-safe grep wrapper"
fi

# ---------------------------------------------------------------------------
# T17. Timing (CP 8.21d, --full): a two-line fixture card prints the per-line
#      table on stdout before the result line and writes the JSON (spine rows
#      + both card lines, wall time and island CPU use per line).
# ---------------------------------------------------------------------------
F17=$(make_fixture_root f17_timing)
cat >"$F17/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Two timed lines

**Verify.**
```bash
sleep 1
echo two
```
EOF
rm -rf "$TARTARUS_CARD_TIMING_DIR"
run_cv 7.1 --root "$F17" --full
expect_rc 0 "T17 timing pass"
expect_stdout_last "card-verify 7.1: pass" "T17 timing stdout"
grep -Fq 'card-verify 7.1: timing (island ' "$OUT_FILE" || fail "T17: no timing table on stdout"
grep -Eq '^  1 +[0-9]+\.[0-9] .* sleep 1$' "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T17: no table row for card line 1"; }
grep -Eq '^  S[0-9]+ .*make verify-run' "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T17: no spine row"; }
set -- "$TARTARUS_CARD_TIMING_DIR"/7.1-*.json
if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then fail "T17: expected one timing JSON, got: $*"; fi
python3 -I - "$1" <<'PYCHK' || fail "T17: timing JSON check failed"
import json, sys
d = json.load(open(sys.argv[1]))
assert d["cp"] == "7.1" and d["status"] == "pass", d
assert d["island_cpus"] >= 1 and d["island"], d
card = [r for r in d["lines"] if r["region"] == "card"]
spine = [r for r in d["lines"] if r["region"] == "spine"]
assert [r["line"] for r in card] == [1, 2], card
assert card[0]["command"] == "sleep 1" and card[0]["wall_s"] >= 0.9, card[0]
assert card[0]["card_line"] == 7, card[0]
assert any("make verify-run" in r["command"] for r in spine), spine
for r in d["lines"]:
    assert r["wall_s"] >= 0, r
    if r["wall_s"] >= 1.0:
        assert r["island_cpus_busy"] >= 0 and 0 <= r["island_cpu_pct"], r
    else:
        assert r["island_cpus_busy"] is None and r["island_cpu_pct"] is None, r
assert card[0]["island_cpus_busy"] is not None, card[0]
assert d["total_wall_s"] >= 1.0, d
PYCHK

# ---------------------------------------------------------------------------
# T18. Spine hand-off (--full, CP 8.21d): the card's lines see
#      TARTARUS_CACHE_DIR set to the kept fresh cache, lines that repeat a
#      spine command are skipped with "done by the spine" (timeout prefix
#      included), and the kept cache is removed when card-verify exits.
# ---------------------------------------------------------------------------
F18=$(make_fixture_root f18_spine)
cat >"$F18/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Spine hand-off

**Verify.**
```bash
set -euo pipefail
scripts/card-preflight.sh 7.1
make image
make build   # comment
timeout 3600 make verify-run
case "$TARTARUS_CACHE_DIR" in "$HOME"/.cache/tartarus/runs/run-*) ;; *) echo "bad cache $TARTARUS_CACHE_DIR"; exit 1 ;; esac
test -d "$TARTARUS_CACHE_DIR"
printf '%s\n' "$TARTARUS_CACHE_DIR" > "$HOME/seen-cache"
make image IMAGE=other
printf '{"time":%s,"slice":"t_x","cached":3,"gates":4}\n' "$EPOCHREALTIME" >>"$TARTARUS_CACHE_LOG"
```
EOF
cat >>"$F18/Makefile" <<'MK'
.PHONY: never
MK
python3 -I - "$F18/Makefile" <<'PYMK'
import sys
p = sys.argv[1]
s = open(p).read().replace("image:\n\t@:\n", "image:\n\t@test -z \"$(IMAGE)\" || echo \"image ran with IMAGE=$(IMAGE)\"\n")
open(p, "w").write(s)
PYMK
rm -f "$HOME/seen-cache"
run_cv 7.1 --root "$F18" --full
expect_rc 0 "T18 spine pass"
for want in 'card-verify: done by the spine: scripts/card-preflight.sh 7.1' \
            'card-verify: done by the spine: make image' \
            'card-verify: done by the spine: make build   # comment' \
            'card-verify: done by the spine: timeout 3600 make verify-run' \
            'image ran with IMAGE=other'; do
    grep -Fxq -- "$want" "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T18: missing stdout line '$want'"; }
done
grep -Eq '^  10 .* 3/4  printf ' "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T18: cache use 3/4 not on line 10"; }
seen=$(cat "$HOME/seen-cache")
[ -n "$seen" ] || fail "T18: card lines saw no cache"
[ ! -e "$seen" ] || fail "T18: kept cache $seen not removed"

# ---------------------------------------------------------------------------
# T19. A failing preflight stops the run before the long spine (--full) and
#      before any card line; the failure names the spine step.
# ---------------------------------------------------------------------------
F19=$(make_fixture_root f19_preflight_fail)
printf '#!/bin/sh\necho "planted preflight failure" >&2\nexit 1\n' >"$F19/scripts/card-preflight.sh"
cat >"$F19/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Never reached

**Verify.**
```bash
touch "$HOME/t19-ran"
```
EOF
rm -f "$HOME/t19-ran"
before=$(find "$HOME/.cache/tartarus/runs" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l)
run_cv 7.1 --root "$F19" --full
expect_rc 1 "T19 preflight fail"
expect_stderr_contains 'card-verify 7.1: fail spine step: scripts/card-preflight.sh' "T19 names the spine step"
[ ! -e "$HOME/t19-ran" ] || fail "T19: a card line ran after the preflight failed"
grep -Fq 'spine 4/4' "$OUT_FILE" && fail "T19: verify-run started after the preflight failed"
after=$(find "$HOME/.cache/tartarus/runs" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l)
[ "$before" -eq "$after" ] || fail "T19: a cache directory was left behind"

# ---------------------------------------------------------------------------
# T20. Fast spine (CP 8.21j): with a last pass stamp it runs
#      `make test-e2e-affected BASE=<sha>` and never make verify-run; no gate
#      cache is kept.
# ---------------------------------------------------------------------------
F20=$(make_fixture_root f20_fast_affected)
cat >"$F20/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Fast spine affected

**Verify.**
```bash
set -euo pipefail
echo "card-line-one"
test -d docs
```
EOF
BASE20=0123456789abcdef0123456789abcdef01234567
FIXTURE_LAST_PASS="$BASE20"
export FIXTURE_LAST_PASS
before20=$(find "$HOME/.cache/tartarus/runs" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l)
run_cv 7.1 --root "$F20"
unset FIXTURE_LAST_PASS 2>/dev/null || true
expect_rc 0 "T20 fast affected pass"
expect_stdout_last "card-verify 7.1: pass" "T20 fast affected stdout"
grep -Fxq "fixture: test-e2e-affected BASE=$BASE20" "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T20: make test-e2e-affected did not run with BASE=$BASE20"; }
if grep -Fq "verify-run: gate cache" "$ERR_FILE"; then
    cat "$ERR_FILE" >&2
    fail "T20: the fast spine ran make verify-run"
fi
after20=$(find "$HOME/.cache/tartarus/runs" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l)
[ "$before20" -eq "$after20" ] || fail "T20: the fast spine kept a gate cache"

# ---------------------------------------------------------------------------
# T21. Fast spine with no last pass stamp runs `make test-e2e` (not -affected).
# ---------------------------------------------------------------------------
F21=$(make_fixture_root f21_fast_e2e)
cat >"$F21/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Fast spine e2e

**Verify.**
```bash
set -euo pipefail
echo "card-line-one"
test -d docs
```
EOF
unset FIXTURE_LAST_PASS 2>/dev/null || true
run_cv 7.1 --root "$F21"
expect_rc 0 "T21 fast e2e pass"
expect_stdout_last "card-verify 7.1: pass" "T21 fast e2e stdout"
grep -Fxq 'fixture: test-e2e' "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T21: make test-e2e did not run"; }
grep -Fq 'card-verify: spine 4/4: make test-e2e (no commit on this line has a trailing pass stamp; warm gate cache)' "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T21: fast spine did not announce make test-e2e"; }
if grep -Fq 'fixture: test-e2e-affected' "$OUT_FILE"; then
    cat "$OUT_FILE" >&2
    fail "T21: make test-e2e-affected ran with no last pass stamp"
fi

# ---------------------------------------------------------------------------
# T22. Fast spine defers card lines `make verify-run` (timeout prefix
#      included) to the trailing run: they are not executed.
# ---------------------------------------------------------------------------
F22=$(make_fixture_root f22_deferred)
cat >"$F22/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Deferred verify-run

**Verify.**
```bash
set -euo pipefail
make verify-run
timeout 3600 make verify-run
echo "card-ran-after-deferred"
test -d docs
```
EOF
unset FIXTURE_LAST_PASS 2>/dev/null || true
run_cv 7.1 --root "$F22"
expect_rc 0 "T22 deferred pass"
expect_stdout_last "card-verify 7.1: pass" "T22 deferred stdout"
for want in 'card-verify: deferred to the trailing run: make verify-run' \
            'card-verify: deferred to the trailing run: timeout 3600 make verify-run' \
            'card-ran-after-deferred'; do
    grep -Fxq -- "$want" "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T22: missing stdout line '$want'"; }
done
if grep -Fq "verify-run: gate cache" "$ERR_FILE"; then
    cat "$ERR_FILE" >&2
    fail "T22: a deferred make verify-run executed"
fi

# ---------------------------------------------------------------------------
# T23. Card line `make test-e2e`: skipped as "done by the spine" in the fast
#      spine, executed normally under --full.
# ---------------------------------------------------------------------------
F23=$(make_fixture_root f23_test_e2e_line)
cat >"$F23/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Card test-e2e line

**Verify.**
```bash
set -euo pipefail
make test-e2e
```
EOF
unset FIXTURE_LAST_PASS 2>/dev/null || true
run_cv 7.1 --root "$F23"
expect_rc 0 "T23 fast test-e2e line"
expect_stdout_last "card-verify 7.1: pass" "T23 fast test-e2e stdout"
grep -Fxq 'card-verify: done by the spine: make test-e2e' "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T23: fast spine did not skip the card's make test-e2e"; }
n=$(grep -Fxc 'fixture: test-e2e' "$OUT_FILE" || true)
[ "$n" -eq 1 ] || { cat "$OUT_FILE" >&2; fail "T23: fast spine expected one make test-e2e (the spine's), got $n"; }
run_cv 7.1 --root "$F23" --full
expect_rc 0 "T23 full test-e2e line"
expect_stdout_last "card-verify 7.1: pass" "T23 full test-e2e stdout"
if grep -Fxq 'card-verify: done by the spine: make test-e2e' "$OUT_FILE"; then
    cat "$OUT_FILE" >&2
    fail "T23: --full skipped the card's make test-e2e"
fi
grep -Fxq 'fixture: test-e2e' "$OUT_FILE" || { cat "$OUT_FILE" >&2; fail "T23: --full did not run the card's make test-e2e"; }

# ---------------------------------------------------------------------------
# T24. The spine's wait-idle output appears before the card's first line.
# ---------------------------------------------------------------------------
F24=$(make_fixture_root f24_wait_idle)
cat >"$F24/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Wait-idle order

**Verify.**
```bash
set -euo pipefail
echo "card-output-after-wait-idle"
test -d docs
```
EOF
unset FIXTURE_LAST_PASS 2>/dev/null || true
run_cv 7.1 --root "$F24"
expect_rc 0 "T24 wait-idle pass"
expect_stdout_last "card-verify 7.1: pass" "T24 wait-idle stdout"
wline=$(grep -n -F 'fixture: wait-idle' "$OUT_FILE" | head -n 1 | cut -d: -f1)
cline=$(grep -n -Fx 'card-output-after-wait-idle' "$OUT_FILE" | head -n 1 | cut -d: -f1)
[ -n "$wline" ] || { cat "$OUT_FILE" >&2; fail "T24: wait-idle stub produced no output"; }
[ -n "$cline" ] || { cat "$OUT_FILE" >&2; fail "T24: the card's first line produced no output"; }
if [ "$wline" -ge "$cline" ]; then
    cat "$OUT_FILE" >&2
    fail "T24: wait-idle (line $wline) did not run before the card line (line $cline)"
fi
# CP 8.21j: the spine itself starts with a wait (a trailing run's timing step
# never shares the host with the spine), and waits again before the card lines.
pline=$(grep -n -F 'card-verify: spine 1/4: scripts/card-preflight.sh 7.1' "$OUT_FILE" | head -n 1 | cut -d: -f1)
if [ -z "$pline" ] || [ "$wline" -ge "$pline" ]; then cat "$OUT_FILE" >&2; fail "T24: the spine did not wait before the preflight (wait $wline, preflight $pline)"; fi
[ "$(grep -c -F 'fixture: wait-idle' "$OUT_FILE")" -eq 2 ] || { cat "$OUT_FILE" >&2; fail "T24: expected two waits (spine start, before the card lines)"; }

# ---------------------------------------------------------------------------
# T25. The timing JSON records the spine: "spine":"fast" by default,
#      "spine":"full" under --full.
# ---------------------------------------------------------------------------
F25=$(make_fixture_root f25_spine_field)
cat >"$F25/docs/v0.4.0/checkpoints/M7.md" <<'EOF'
# M7: Fixture

### CP 7.1: Fast spine timing field

**Verify.**
```bash
set -euo pipefail
echo "fast-one"
test -d docs
```

### CP 7.2: Full spine timing field

**Verify.**
```bash
set -euo pipefail
echo "full-one"
test -d docs
```
EOF
unset FIXTURE_LAST_PASS 2>/dev/null || true
rm -rf "$TARTARUS_CARD_TIMING_DIR"
run_cv 7.1 --root "$F25"
expect_rc 0 "T25 fast spine field"
set -- "$TARTARUS_CARD_TIMING_DIR"/7.1-*.json
if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then fail "T25: expected one fast timing JSON, got: $*"; fi
python3 -I - "$1" <<'PYCHK' || fail "T25: fast timing JSON does not say spine=fast"
import json, sys
d = json.load(open(sys.argv[1]))
assert d["cp"] == "7.1" and d["spine"] == "fast", d
PYCHK
rm -rf "$TARTARUS_CARD_TIMING_DIR"
run_cv 7.2 --root "$F25" --full
expect_rc 0 "T25 full spine field"
set -- "$TARTARUS_CARD_TIMING_DIR"/7.2-*.json
if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then fail "T25: expected one full timing JSON, got: $*"; fi
python3 -I - "$1" <<'PYCHK' || fail "T25: full timing JSON does not say spine=full"
import json, sys
d = json.load(open(sys.argv[1]))
assert d["cp"] == "7.2" and d["spine"] == "full", d
PYCHK

# ---------------------------------------------------------------------------
# T26 (CP 9.19a). A block passes only when it ran to its end: the runner's own
#      last line leaves the token of this run, whatever the exit code says.
# ---------------------------------------------------------------------------
F26=$(make_fixture_root f26_token)
block_card() { # <root> <cp> <<block: one card with that Verify block
    # shellcheck disable=SC2016
    printf '# M7\n\n### CP %s: Fixture\n\n**Verify.**\n```bash\n%s\n```\n\n**Do not.** Nothing.\n' \
        "$2" "$(cat)" >"$1/docs/v0.4.0/checkpoints/M7.md"
}
refused_block() { # <label> <message> <<block
    block_card "$F26" 7.1
    run_cv 7.1 --root "$F26"
    expect_rc 1 "T26 $1"
    expect_stderr_contains "$2" "T26 $1 msg"
    [ ! -e "$TARTARUS_STAMP_DIR/cards/v0.4.0-7.1.json" ] || fail "T26 $1: a stamp was left"
}
NOT_TO_END="the block did not run to its end"
refused_block exit-first "$NOT_TO_END" <<'EOF'
set -euo pipefail
exit 0
false
EOF
refused_block exit-middle "$NOT_TO_END" <<'EOF'
set -euo pipefail
if true; then echo early; exit 0; fi
false
EOF
refused_block exec "$NOT_TO_END" <<'EOF'
exec true
false
EOF
refused_block exit-trap "$NOT_TO_END" <<'EOF'
trap 'exit 0' EXIT
false
true
EOF
refused_block open-heredoc "does not end with a whole command" <<'EOF'
cat <<'NEVER' >/dev/null
false
EOF
refused_block errexit-off "switches errexit or pipefail off" <<'EOF'
set +e
false
EOF
refused_block pipefail-off "switches errexit or pipefail off" <<'EOF'
set -e +o pipefail
false | true
EOF
refused_block errexit-off-and-on "switches errexit or pipefail off" <<'EOF'
set +e
false
set -e
EOF
refused_block errexit-off-by-shopt "switches errexit or pipefail off" <<'EOF'
shopt -uo errexit
false
EOF
refused_block errexit-off-among-others "switches errexit or pipefail off" <<'EOF'
set +u +e
false
EOF
refused_block errexit-off-in-eval "switches errexit or pipefail off" <<'EOF'
eval "set +e"; false; eval "set -e"
test -d docs
EOF
refused_block errexit-off-by-variable "ended with errexit or pipefail off" <<'EOF'
o=+e
set $o
test -d docs
EOF
refused_block code-unread "switches errexit or pipefail off" <<'EOF'
set +e; false; rc=$?; set -e
test -d docs
EOF
# What errexit does not see: a list, a "!", each in the middle and at the end.
# shellcheck disable=SC2016 # the text of a block
for line in 'false && echo ok' '! true' '[ 1 = 2 ] && echo same' '! grep -q Fixture docs/v0.4.0/checkpoints/M7.md' \
    'if test -d docs; then false; fi' '(false && echo ok)'; do
    refused_block "last: $line" "fail line 2 (docs/v0.4.0/checkpoints/M7.md:8): $line [exit 1]" <<EOF
test -d docs
$line
EOF
    refused_block "in the middle: $line" "fail line 1 (docs/v0.4.0/checkpoints/M7.md:7): $line [exit 1]" <<EOF
$line

# a comment
test -d docs
EOF
done
refused_block "after a command of three lines" "fail line 2 " <<'EOF'
test -d docs
! {
    test -d docs
}
test -d docs
EOF
own="hides its failure when it is not a command of its own in the block: write 'if ...; then ...; exit 1; fi'"
# shellcheck disable=SC2016 # the text of a block
for line in 'test -d "$i" && echo "$i"' '! test -d "$i"' 'echo "$i"; test -d "$i" && echo yes # || no' \
    'echo "$i" | grep -q docs && echo ok' 'test -d "$i" && { echo "$i"; }' '! (test -d "$i")' 'test -d "$i" && (echo "$i")'; do
    refused_block "in a loop: $line" "$own" <<EOF
for i in docs nothing; do
    $line
    echo "--- \$i"
done
EOF
    refused_block "in a loop of one line: $line" "$own" <<EOF
for i in docs nothing; do ${line% #*}; done
EOF
done
for line in 'false && echo ok; test -d docs' '! true; test -d docs' 'if test -d docs; then false && echo ok; fi' \
    '{ false && echo ok; test -d docs; }' 'case x in x) false && echo ok; test -d docs ;; esac'; do
    refused_block "in one line: $line" "$own" <<EOF
$line
EOF
done
# shellcheck disable=SC2016 # the text of a block
for line in 'grep -q Nothing .gitignore && { echo "FAILED"; exit 1; }' 'for i in 1 2; do test -d "$i" && exit 1; done'; do
    refused_block "leaves with the wrong code: $line" "fails also when a does: write 'if a; then ...; exit 1; fi'" <<EOF
$line
test -d docs
EOF
done
# In front of && and ||, behind ! and in a condition bash looks at the last command only.
# shellcheck disable=SC2016 # the text of a block
for line in '(cd docs; false; test -d v0.4.0) || { echo FAILED; exit 1; }' '{ false; true; } && test -d docs' \
    'for i in nothing docs; do test -d "$i"; done || exit 1' '! { test -d nothing; false; }' 'if { false; test -d docs; }; then test -d docs; fi' \
    'if false; test -d docs; then test -d docs; fi' 'if test -d docs; then false; test -d docs; fi || exit 1' '! (false; false)' \
    'if if false; then false; fi; then test -d docs; fi' 'test -d nothing || if { false; true; }; then test -d docs; fi' \
    '(! if test -d docs; then false; false; fi)' '{ true; (true; false; ! false) && true || (true; false); }'; do
    refused_block "only the last counts: $line" "and this one can fail unseen (end it with '|| exit 1', or take the list apart)" <<EOF
$line
test -d docs
EOF
done
for line in 'if ! grep -q Nothing .gitignore; then echo FAILED; fi' 'if false; then echo yes; else printf "no\n" >&2; fi'; do
    refused_block "prints only: $line" "an 'if' that only prints decides nothing" <<EOF
$line
test -d docs
EOF
done
# shellcheck disable=SC1003 # a line that ends with a backslash
for line in 'false &&' 'test -d docs || \' 'test -d docs |' 'if test -d docs; then'; do
    refused_block "unfinished: $line" "does not end with a whole command" <<EOF
test -d docs
$line
EOF
done
refused_block "in a substitution" "[exit 1]" <<'EOF'
x=$(false; echo hi)
test -d docs
EOF
for line in 'false & wait' 'test -d docs & test -d nothing &' '(false) &'; do
    refused_block "a job: $line" "starts a job in the background" <<EOF
$line
test -d docs
EOF
done
# shellcheck disable=SC2016 # the text of a block
for line in 'false || true;' 'false || echo no; test -d docs' 'x=$(( 1 << 2 )); false || true' 'false || echo "it FAILED"' 'false || true' 'false || : # no matter' 'false || printf "no\n" >&2' \
    'false || { echo "it FAILED (see the log)"; }' 'false || cat .gitignore' 'false || tail -n 3 .gitignore | cat' '(false || true)' '((false) || true)' \
    'rc=0; false || rc=$?' 'bad=0; false || bad=1; test -d docs' \
    'if test -d nothing || true; then test -d docs; fi' 'false || true && test -d docs' '(false || echo no) && test -d docs'; do
    refused_block "hidden: $line" "a failure of this line passes" <<EOF
$line
test -d docs
EOF
done
# What is no command does not hide one: a comment that names a here-document, a
# quote in a comment, a quote in a command in a quote, a line that goes on.
hidden='a failure of this line passes'
refused_block "behind a comment with <<" "$hidden" <<'EOF'
# write it with cat <<END
false || true
cat >/dev/null <<END
END
test -d docs
EOF
refused_block "behind a comment with a quote" "$hidden" <<'EOF'
true;# note: don't
false || true
test -d docs # it's fine
EOF
refused_block "behind nested quotes" "$hidden" <<'EOF'
n="$(grep -c "it's" docs/nothing docs/v0.4.0/checkpoints/M7.md 2>/dev/null | cat)" # it's "$n"
false || true
test -n "$n"
EOF
refused_block "on the next line" "$hidden" <<'EOF'
test -d docs
test -d nothing \
    || true
EOF
refused_block "on the line behind ||" "$hidden" <<'EOF'
false ||
    # a comment
    echo "it FAILED"
test -d docs
EOF
# The same inside of one command, where only the quotes tell the lines apart. What
# the reader of the quotes cannot follow is refused and never passed over.
cat >"$WORK/quoted" <<'EOF'
x="$(cat <<"END"
don't "x
END
)"@n="`echo 'a "b'`"@echo "${x:-"a"}" "${i#"'"}" ${i#\'} # it's@cat <<END
	END
it's $( `
END@cat <<-"END T" >/dev/null || exit 1
	don't )
	END T@echo $'it\'s' $"it's" "a\\" 'b\'@[[ $i =~ (1|2) && "'" ]]@a=("x
y" 'z')@case $i in 1) echo 'q)' ;; (2) echo "'" ;; esac@: $(( (1 << 2) & 3 ))@cat <<A <<B
'
A
"
B@
EOF
for i in 1 2 3 4 5 6 7 8 9 10 11; do
    quoted=$(awk -v RS='@' -v n="$i" 'NR == n' "$WORK/quoted")
    [ -n "$quoted" ] || fail "T26: no quoted text $i"
    refused_block "in a loop behind quotes $i" "exit 1; }': false || true;" <<EOF
for i in 1; do
$quoted
false || true
done
EOF
done
refused_block "quotes that cannot be followed" "cannot be followed, write it in a simpler way" <<'EOF'
for i in 1; do
    echo "$(case x in x) echo "it's" ;; esac)"
done
EOF
mkdir -p "$F26/internal/x"
printf 'package x\n\nfunc TestReal(t *testing.T) {}\nfunc BenchmarkReal(b *testing.B) {}\n' >"$F26/internal/x/x_test.go"
mkdir "$F26/internal/x/folder_test.go"
for line in "go test -run '^TestNoSuch\$' ./internal/x" "go test -run BenchmarkReal ./internal/x" "timeout 9 go test ./... -run 'TestReal|TestOther' -v" \
    "go test -run='^(TestReal|TestRea)\$' ./internal/x" "go test ./internal/y -run TestReal" \
    "out=\"\$(go test -run '^TestNoSuch\$' ./internal/x 2>&1)\"" "(go test -run '^TestNoSuch\$' ./internal/x)" \
    "go -C internal/x test -run TestNoSuch" "go -C internal/x test -run '^\$'"; do
    refused_block "no test: $line" "no test is called" <<EOF
$line
EOF
done
for f in testdata/x/golden.o core/t_x/list.out tools/gen/table.o; do
    mkdir -p "$F26/${f%/*}"
    printf '*.o\n*.out\nbin/\nassert_sites.json\nmisra-texts*\n' >"$F26/.gitignore"
    echo x >"$F26/$f"
    echo x >"$F26/${f%/*}/assert_sites.json"
    mkdir -p "$F26/bin" "$F26/misra-texts.d"
    echo x >"$F26/bin/x.o"
    echo x >"$F26/misra-texts.d/x.o"
    refused_block "ignored: $f" "git ignores these files, so the commit will not have them; delete them or name them otherwise: $f" <<EOF
test -f $f
EOF
    rm "$F26/$f"
done
for only in '# only a comment' 'set -euo pipefail' "trap 'echo bye' EXIT" 'true' ':' 'echo checked' 'make verify-run'; do
    refused_block "no command: $only" "has no command" <<EOF
$only

# and a comment
EOF
done
# The usual way to look at an exit code stays: off, the command, its code, on.
block_card "$F26" 7.1 <<'EOF'
set -euo pipefail
trap 'echo bye' EXIT
set +e; (exit 3); rc=$?; set -e
test "$rc" -eq 3
# and so does everything else that a card does
! grep -q Nothing .gitignore || false
test -d docs && test -d docs/v0.4.0
if test -d nothing; then
    echo no
else
    n=$(grep -c "a & b" docs/v0.4.0/checkpoints/M7.md || true)
fi
test "$n" -eq 2 || { echo "a & b FAILED"; exit 1; }
cat <<'TEXT' >/dev/null
it's && not a command &
TEXT
for i in 1 2; do test "$i" -gt 0; done 2>&1 |
    cat
test -d docs || \
    false
for i in 1 2; do
    test -d docs && test -d docs/v0.4.0 || exit 1
    if test -d docs && ! test -d nothing; then test "it's && $i"; fi
done
for i in 1 2; do
    test -d docs && test "$i" -gt 0 \
        || exit 1
done
for i in 1 2; do
    [ "$i" = 1 ] && continue
    grep -q Nothing .gitignore && { echo "it's FAILED"; exit 1; }
    [[ -d docs && $i = 2 ]]
    (cd docs && test -d v0.4.0)
    if test -d docs &&
        test -d nothing; then
        echo "no it's"
    elif test "$i" = 3; then exit 1; fi
done
if { test -d docs; }; then test -d docs; fi
(cd docs || exit 1; echo "$PWD"; test -d v0.4.0 || exit 1; test -d v0.4.0/checkpoints) || { echo "docs FAILED"; exit 1; }
test -d docs &&
    test -d docs/v0.4.0
(cd docs &&
    test -d v0.4.0)
rc=0
(exit 4) || rc=$?
[ "$rc" = 4 ] || exit 1
test $(( (n >> 1) & 0xFF )) -eq 1; test "$(( n & (1 << 1) ))" -eq 2; ((n & 2))
case $n in 2 | 3) ;; *) exit 1 ;; esac 2>&1
x=$'it\'s && || true'; test "${#x}" -gt 3; : "${x#it} & y"
sh -c 'cat >/dev/null; test "$1" = "a || true"' sh "a || true" <<-"END" && test -d docs
	false || true &
	END
test -d docs # never "|| true", and set +e only with its code read, x & y
d=$(mktemp -d); echo 'x || true' >"$d/x"; rm "$d/x"; rmdir "$d"
EOF
run_cv 7.1 --root "$F26"
expect_rc 0 "T26 a right block"
# And random blocks whose meaning is known: none may pass with a failure that nobody saw.
python3 "$SCRIPT_DIR/test-verify-blocks.py" 1 300 || fail "T26: a random block"
# The caller's shell has no say in what the block runs.
block_card "$F26" 7.1 <<'EOF'
test ! -d nothing
grep -c x nothing | cat
EOF
echo 'set +eu; test() { :; }' >"$WORK/bash_env"
run_with() { # <setting>...: run_cv with these in the environment
    RC=0
    env "$@" "$CV" 7.1 --root "$F26" >"$OUT_FILE" 2>"$ERR_FILE" || RC=$?
}
run_with BASH_ENV="$WORK/bash_env" 'BASH_FUNC_grep%%=() { :; }'
expect_rc 1 "T26 a caller's BASH_ENV and function"
expect_stderr_contains "fail line 2 " "T26 a caller's BASH_ENV and function msg"
for v in GOFLAGS=-short GOFLAGS=-run=TestOne IMAGE=tartarus:debug TARTARUS_IMAGE=tartarus:debug; do
    run_with TARTARUS_IMAGE=tartarus:dev "$v"
    expect_rc 2 "T26 $v"
done
expect_stderr_contains "make builds the image tartarus:dev and the checks would use tartarus:debug" "T26 image msg"

# ---------------------------------------------------------------------------
# T27 (CP 9.19a). A pass leaves a stamp that fits this tree, block and image, and
#      nothing else; a run that fails takes an older one away.
# ---------------------------------------------------------------------------
F27=$(make_fixture_root f27_stamp)
LIB="$SCRIPT_DIR/closelib.py"
STAMP="$TARTARUS_STAMP_DIR/cards/v0.4.0-7.1.json"
rm -f "$STAMP" # of the last case of T26
cat >"$F27/docs/v0.4.0/checkpoints/index.md" <<'EOF'
## M7: Fixture (1)

| ID | Title | Depends on | Decisions | Rev 7 source | Status |
| :- | :- | :- | :- | :- | :- |
| 7.1 | Fixture | none | none | new | todo |
EOF
echo '# state' >"$F27/docs/v0.4.0/STATE.md"
echo one >"$F27/code.c"
echo 'ignored' >"$F27/.gitignore"
block_card "$F27" 7.1 <<'EOF'
test -f code.c
EOF
printf '\n### CP 7.2: The next one\n\n**Verify.**\n%sbash\ntest -d scripts\n%s\n' '```' '```' >>"$F27/docs/v0.4.0/checkpoints/M7.md"
stamp_says() { # <want rc> <label> [message]
    RC=0
    python3 -I "$LIB" stamp 7.1 --root "$F27" >"$OUT_FILE" 2>"$ERR_FILE" || RC=$?
    expect_rc "$1" "T27 $2"
    [ -z "${3:-}" ] || expect_stderr_contains "$3" "T27 $2 msg"
}
stamp_says 1 "no stamp before the run" "has no stamp"
echo sha256:aaaa >"$FAKE_IMAGE_FILE"
run_cv 7.1 --root "$F27"
expect_rc 0 "T27 pass"
[ -f "$STAMP" ] || fail "T27: no stamp after a pass"
stamp_says 0 "right after the run"
[ -z "$(git -C "$F27" ls-files)" ] || fail "T27: the repository's own index changed"
# What the paperwork changes, and ignored files, leave it good.
echo '# state, later' >"$F27/docs/v0.4.0/STATE.md"
sed -i 's/| todo |/| done |/' "$F27/docs/v0.4.0/checkpoints/index.md"
sed -i 's/^\*\*Do not/**Evidence.** Ran.\n\n&/' "$F27/docs/v0.4.0/checkpoints/M7.md"
echo '{"entries": []}' >"$F27/docs/loosening-ledger.json"
echo x >"$F27/ignored"
stamp_says 0 "after the paperwork"
# Anything else does not: a changed, a new, a removed file, a mode, the block, the image.
echo two >"$F27/code.c"
stamp_says 1 "a changed file" "1 file(s) are not as scripts/card-verify.sh 7.1 saw them: code.c"
git -C "$F27" add code.c
git -C "$F27" update-index --assume-unchanged code.c
echo three >"$F27/code.c"
stamp_says 1 "a changed file that the index calls unchanged" "saw them: code.c"
git -C "$F27" rm -q --cached code.c
echo one >"$F27/code.c"
stamp_says 0 "the file as it was"
echo new >"$F27/red_test.go"
stamp_says 1 "a new file" "saw them: red_test.go"
rm "$F27/red_test.go"
chmod +x "$F27/code.c"
stamp_says 1 "a changed mode" "saw them: code.c"
chmod -x "$F27/code.c"
mv "$F27/code.c" "$F27/ignored"
stamp_says 1 "a removed file" "saw them: code.c"
mv "$F27/ignored" "$F27/code.c"
echo '{"classes": 9}' >"$F27/docs/bug-classes.json"
stamp_says 1 "a plan table" "saw them: docs/bug-classes.json"
rm "$F27/docs/bug-classes.json"
echo sha256:bbbb >"$FAKE_IMAGE_FILE"
stamp_says 1 "another image" "the image tartarus:dev is not the one that CP 7.1 was verified with"
echo sha256:aaaa >"$FAKE_IMAGE_FILE"
export FAKE_DOCKER_FAIL=1
stamp_says 1 "no docker" "the id of the image tartarus:dev cannot be read"
unset FAKE_DOCKER_FAIL
cp "$F27/docs/v0.4.0/checkpoints/M7.md" "$WORK/m7.keep"
sed -i 's/^test -f code.c$/true  # test -f code.c/' "$F27/docs/v0.4.0/checkpoints/M7.md"
stamp_says 1 "another block" "the Verify block of CP 7.1 is not the one that ran"
cp "$WORK/m7.keep" "$F27/docs/v0.4.0/checkpoints/M7.md"
sed -i 's/^test -d scripts$/true/' "$F27/docs/v0.4.0/checkpoints/M7.md"
stamp_says 1 "the block of another card in the file" "saw them: docs/v0.4.0/checkpoints/M7.md"
cp "$WORK/m7.keep" "$F27/docs/v0.4.0/checkpoints/M7.md"
printf '\nA note.\n\n### CP 7.9: New\n\n**Verify.**\n%sbash\ntest -d docs\n%s\n' '```' '```' >>"$F27/docs/v0.4.0/checkpoints/M7.md"
stamp_says 0 "a note in another card, and a new card"
cp "$WORK/m7.keep" "$F27/docs/v0.4.0/checkpoints/M7.md"
cp "$STAMP" "$WORK/stamp.keep"
echo '{"schema": 1}' >"$STAMP"
stamp_says 1 "a damaged stamp" "cannot be read"
sed 's/"7.1"/"7.2"/' "$WORK/stamp.keep" >"$STAMP"
stamp_says 1 "the stamp of another card" "cannot be read"
sed 's/"tree": "[0-9a-f]*"/"tree": "HEAD"/' "$WORK/stamp.keep" >"$STAMP"
stamp_says 1 "a stamp without the id of a tree" "it names no tree"
cp "$WORK/stamp.keep" "$STAMP"
stamp_says 0 "all as it was"
# A card that lies elsewhere: git keeps the name of a link, not what it says.
mv "$F27/docs/v0.4.0/checkpoints/M7.md" "$F27/ignored"
ln -s ../../../ignored "$F27/docs/v0.4.0/checkpoints/M7.md"
stamp_says 1 "a card behind a link" "docs/v0.4.0/checkpoints/M7.md is a symbolic link"
rm "$F27/docs/v0.4.0/checkpoints/M7.md"
mv "$F27/ignored" "$F27/docs/v0.4.0/checkpoints/M7.md"
stamp_says 0 "the card is back"
ln -s "$WORK/m7.keep" "$F27/elsewhere"
stamp_says 1 "a link that leaves the repository" "refusing symlink that leaves the repository: elsewhere"
rm "$F27/elsewhere"
git -C "$F27" init -q nested
stamp_says 1 "a repository in the repository" "nested/ is a git repository of its own"
rm -rf "${F27:?}/nested"
stamp_says 0 "both are gone"
# A run that fails, here in the spine, takes the stamp of the run before away.
printf '#!/bin/sh\nexit 1\n' >"$F27/scripts/card-preflight.sh"
run_cv 7.1 --root "$F27"
expect_rc 1 "T27 failing preflight"
[ ! -e "$STAMP" ] || fail "T27: a failed run left the stamp of the run before"

# ---------------------------------------------------------------------------
# T28 (CP 9.19a). No stamp, and no pass, when the tree changed while the block
#      ran (paperwork may), when the image cannot be named, or outside git.
# ---------------------------------------------------------------------------
F28=$(make_fixture_root f28_during)
echo one >"$F28/code.c"
block_card "$F28" 7.1 <<'EOF'
echo two >code.c
test -f code.c
EOF
run_cv 7.1 --root "$F28"
expect_rc 1 "T28 a file changed during the run"
expect_stderr_contains "changed while the checks ran: code.c" "T28 changed msg"
block_card "$F28" 7.1 <<'EOF'
echo later >docs/v0.4.0/STATE.md
test -f code.c
EOF
run_cv 7.1 --root "$F28"
expect_rc 0 "T28 paperwork during the run"
export FAKE_DOCKER_FAIL=1
run_cv 7.1 --root "$F28"
unset FAKE_DOCKER_FAIL
expect_rc 1 "T28 no image id"
expect_stderr_contains "the id of the image tartarus:dev cannot be read" "T28 no image msg"
rm -rf "${F28:?}/.git"
run_cv 7.1 --root "$F28"
expect_rc 1 "T28 outside git"
[ ! -e "$TARTARUS_STAMP_DIR/cards/v0.4.0-7.1.json" ] || fail "T28: a stamp was left"

printf '%s\n' 'card-verify: all tests passed'
