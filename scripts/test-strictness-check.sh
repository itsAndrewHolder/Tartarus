#!/bin/sh
# scripts/test-strictness-check.sh (CP 8.11a): hermetic test suite for
# scripts/strictness-check.sh and scripts/sign-loosening.sh over fixture git
# repositories. Throwaway ed25519 keys are generated per run; no real key is
# read. Every kind a-i has a detected loosening, a passing tightening and a
# passing signed entry; kind k and the ledger rules (unsigned, tampered,
# wrong namespace, wrong key, expired, pinned signers, one item per site)
# are covered too, and the CP 8.13 free re-pin listing; CP 8.21h adds names
# held in Go constants (kind g) and sign-loosening's key discovery without
# --key (temp HOME); CP 8.21c adds kind l (docs/bug-classes.json and
# docs/asm-budget.json); CP 9.13a adds the locks' spent amendments (kind e);
# CP 9.13g adds docs/core-size.json (kind l) and the entry of a new compiler;
# CP 9.13l holds a re-pin to the last amended lock (the cases of L-096, L-097).
#
# Usage: scripts/test-strictness-check.sh [rest|locks|sizes|guard]
#   Without an argument all parts run, side by side: they share nothing.
#   sizes is the part of docs/core-size.json, locks that of the pins and spent
#   amendments in the slices' locks, guard that of the scripts that close a card
#   and of the lists of what is checked (CP 9.19a), rest everything else.
# Ends with "test-strictness-check: all tests passed" when every part passed.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
CHECK="$SCRIPT_DIR/strictness-check.sh"
SIGN="$SCRIPT_DIR/sign-loosening.sh"

case ${1:-} in
rest | locks | sizes | guard) PART=$1 ;;
"")
    LOGS=$(mktemp -d "${TMPDIR:-/tmp}/strictness-check-logs.XXXXXX")
    trap 'rm -rf "$LOGS"' EXIT HUP INT TERM
    for part in rest locks sizes guard; do
        sh "$0" "$part" >"$LOGS/$part" 2>&1 &
    done
    wait
    rc=0
    for part in rest locks sizes guard; do
        cat "$LOGS/$part"
        grep -q "^test-strictness-check: $part passed\$" "$LOGS/$part" || rc=1
    done
    [ "$rc" -eq 0 ] || { echo "test-strictness-check: FAILED" >&2; exit 1; }
    echo "test-strictness-check: all tests passed"
    exit 0
    ;;
*)
    echo "usage: test-strictness-check.sh [rest|locks|sizes|guard]" >&2
    exit 2
    ;;
esac

WORK=$(mktemp -d "${TMPDIR:-/tmp}/strictness-check-test.XXXXXX")
trap 'rm -rf "$WORK"' EXIT HUP INT TERM

fail() {
    printf 'test-strictness-check: %s FAILED\n' "$1" >&2
    if [ -f "$WORK/out" ]; then
        sed 's/^/    /' "$WORK/out" >&2
    fi
    exit 1
}

# --- 0. Syntax and shellcheck ---
sh -n "$CHECK" "$SIGN" "$SCRIPT_DIR/test-strictness-check.sh" || fail "sh -n"
rc=0
"$SCRIPT_DIR/shellcheck.sh" "$CHECK" "$SIGN" "$SCRIPT_DIR/test-strictness-check.sh" || rc=$?
[ "$rc" -eq 0 ] || [ "$rc" -eq 3 ] || fail "shellcheck.sh ended with $rc" # 3: it did not run, and said so
command -v ssh-keygen >/dev/null 2>&1 || fail "ssh-keygen missing"
command -v git >/dev/null 2>&1 || fail "git missing"

# --- Keys: the fixture's "andrew" key and an outsider's key ---
ssh-keygen -q -t ed25519 -N '' -C fixture-andrew -f "$WORK/key" || fail "keygen"
ssh-keygen -q -t ed25519 -N '' -C fixture-other -f "$WORK/other" || fail "keygen other"

# subst <file> <old> <new>: replace text that occurs exactly once.
subst() {
    python3 -I -c '
import sys
p, old, new = sys.argv[1:4]
s = open(p).read()
if s.count(old) != 1:
    sys.exit("subst: %r occurs %d times in %s" % (old, s.count(old), p))
open(p, "w").write(s.replace(old, new))
' "$1" "$2" "$3" || fail "subst in $1"
}

gitc() {
    gitc_dir=$1
    shift
    git -C "$gitc_dir" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false "$@" 2>/dev/null
}

# stage <id> <kind> [expires_after expires_date]: append an unsigned entry
# whose paths are every uncovered loosening of <kind> the check reports now.
stage() {
    stage_id=$1
    stage_kind=$2
    shift 2
    "$CHECK" --root "$T" --json >"$WORK/json" 2>/dev/null || true
    python3 -I -c '
import json, sys
root, rid, kind = sys.argv[1:4]
rep = json.load(open(sys.argv[4]))
paths = ["%s:%d %s" % (x["path"], x["line"], x["detail"]) for x in rep["loosening"] if x["kind"] == kind]
if not paths and kind != "j":
    sys.exit("stage: no %s loosening to cover" % kind)
if kind == "j":
    paths = ["tools/tartarus-lint/src/x.cpp:1 declared narrowing"]
p = root + "/docs/loosening-ledger.json"
try:
    doc = json.load(open(p))
except OSError:
    doc = {"schema": 1, "namespace": "tartarus-loosening", "entries": []}
e = {"id": rid, "date": "2026-12-14", "checkpoint": "8.11a", "what": "fixture " + kind,
     "kind": kind, "paths": paths, "reason": "test"}
if len(sys.argv) > 5:
    e["expires_after"], e["expires_date"] = sys.argv[5], sys.argv[6]
doc["entries"].append(e)
json.dump(doc, open(p, "w"), indent=2)
' "$T" "$stage_id" "$stage_kind" "$WORK/json" "$@" || fail "stage $stage_id"
}

sign_all() {
    "$SIGN" --all --root "$T" --key "$WORK/key" >/dev/null 2>&1 || fail "sign-loosening --all"
}

expect_fail() { # <name> <grep pattern>
    if "$CHECK" --root "$T" >"$WORK/out" 2>&1; then
        fail "$1 (not detected)"
    fi
    grep -q -- "$2" "$WORK/out" || fail "$1 (no '$2')"
}

expect_pass() { # <name> [grep pattern]
    "$CHECK" --root "$T" >"$WORK/out" 2>&1 || fail "$1 (exit $?)"
    if [ $# -gt 1 ]; then
        grep -q -- "$2" "$WORK/out" || fail "$1 (no '$2')"
    fi
}

# --- Base fixture repository (branch main) ---
B="$WORK/base"
mkdir -p "$B/docs/misra" "$B/docs/v0.4.0/checkpoints" "$B/internal/gates" \
    "$B/internal/contract" "$B/tools/tartarus-lint/src" "$B/core/t_a"
cat >"$B/docs/misra/coverage.json" <<'EOF'
{
 "schema": 1,
 "rows": [
  {
   "id": "Rule 1.1",
   "status": "enforced",
   "enforcing_rule_ids": [
    "T-A",
    "T-B"
   ]
  },
  {
   "id": "Rule 2.2",
   "status": "partial",
   "enforcing_rule_ids": []
  }
 ]
}
EOF
cat >"$B/docs/misra/grp.json" <<'EOF'
{
 "schema": 1,
 "rules": [
  {
   "match": "category=required",
   "to": "mandatory"
  }
 ],
 "overrides": [
  {
   "id": "Rule 19.2",
   "to": "disapplied",
   "replaced_by": "T-TAG"
  }
 ]
}
EOF
cat >"$B/docs/misra/own-findings.json" <<'EOF'
{
 "schema_version": 1,
 "entries": [
  {
   "guideline": "Rule 8.7",
   "file": "arch/a.c",
   "line": 1,
   "note": "runtime"
  },
  {
   "guideline": "Rule 8.7",
   "file": "arch/b.c",
   "line": 2,
   "note": "runtime"
  }
 ]
}
EOF
cat >"$B/internal/gates/flags.go" <<'EOF'
package gates

var cflags = []string{"-fsanitize=address", "-Wall"}

func run(x bool) Status {
	if x {
		return StatusSkipped
	}
	return StatusPass
}
EOF
cat >"$B/internal/gates/catalogue.go" <<'EOF'
package gates

var Catalogue = []string{
	"L1-gcc",
	"L4-asan-ubsan",
	spillGate,
}
EOF
cat >"$B/internal/gates/verify.go" <<'EOF'
package gates

var VerifyGateNames = []string{
	"L1-gcc", "L4-asan-ubsan",
}
EOF
cat >"$B/internal/gates/limits.go" <<'EOF'
package gates

import "time"

const (
	CompileTimeout = 5 * time.Minute
	MinRatio       = 0.95
)

var cacheEntryLimit = 4 << 20
EOF
cat >"$B/internal/gates/keyed.go" <<'EOF'
package gates

func keyed(m *Manifest) bool {
	if m.Name == "t_a" {
		return true
	}
	return false
}
EOF
cat >"$B/internal/contract/manifest.go" <<'EOF'
package contract

const HardCeilingQuarantineShellLOC = 400
EOF
cat >"$B/tools/tartarus-lint/src/x.cpp" <<'EOF'
// lint fixture
static bool calleeCheck(const std::string &name) { return name == "memcpy"; }
EOF
cat >"$B/core/t_a/tartarus.json" <<'EOF'
{
  "name": "t_a",
  "triage": "tartarus_core",
  "memory": "no_alloc",
  "max_amendments": 3,
  "size_budget": {
    "text": 100
  },
  "bench_oracle": {
    "workload": "w",
    "min_throughput_ratio": 1.0
  }
}
EOF
cat >"$B/docs/v0.4.0/checkpoints/index.md" <<'EOF'
| ID | Title | Depends | Decisions | Source | Status |
| :- | :- | :- | :- | :- | :- |
| 1.1 | First card | - | - | - | done |
| 1.2 | Second card | 1.1 | - | - | todo |
EOF
cat >"$B/docs/v0.4.0/checkpoints/M1.md" <<'EOF'
# M1

### CP 1.1: First card

**Verify.**
```bash
set -euo pipefail
# a comment line
go test ./...   ||   { echo "go test FAILED"; exit 1; }
scripts/thing.sh --strict
```

### CP 1.2: Second card

**Verify.**
```bash
scripts/other.sh
```
EOF
mkdir -p "$B/scripts"
printf 'lint include/a.c\n' >"$B/scripts/runtime-sources.txt"
cat >"$B/docs/bug-classes.json" <<'EOF'
{
 "schema": 1,
 "releases": ["v1", "v2", "v3"],
 "plan_files": ["docs/a.md", "docs/b.md"],
 "risks": [{"id": "R1", "owner": "lane-a", "by": "v2"}],
 "markers": [
  "moved",
  "superseded"
 ],
 "stale_phrases": [
  {
   "text": "old plan",
   "decision": "d1"
  }
 ],
 "classes": [
  {
   "id": "BYTE-32",
   "catchers": [
    {
     "item": "lane:c3x",
     "how": "runs it"
    },
    {
     "item": "rule:width",
     "how": "flags it"
    }
   ]
  },
  {
   "id": "MEM-X",
   "catchers": [],
   "exception": {
    "decision": "d2",
    "why": "ruled"
   }
  }
 ]
}
EOF
cat >"$B/docs/asm-budget.json" <<'EOF'
{
 "schema": 1,
 "hand_written": {
  "files": 1,
  "lines": 156
 },
 "generated": {
  "files": 4,
  "lines": 478
 }
}
EOF
mkdir -p "$B/docs/bench"
cat >"$B/docs/runtime-size-budget.json" <<'EOF'
{
 "schema": 1,
 "probe": "testdata/site_assert_bench/t_rtonly",
 "lanes": {
  "dos16": {
   "text": 6083,
   "rodata": 164,
   "data": 120,
   "bss": 106
  },
  "leon3-bare": {
   "text": 12992,
   "rodata": 280,
   "data": 0,
   "bss": 64
  }
 }
}
EOF
cat >"$B/docs/bench/assert-baseline.json" <<'EOF'
{
 "schema": "assert-baseline/3",
 "text_size": {
  "dos16": {
   "t_json": 17030,
   "t_sha256": 13276
  }
 }
}
EOF
cat >"$B/docs/bench/obj-constants-baseline.json" <<'EOF'
{
 "schema": "obj-constants-baseline/2",
 "text_size": {
  "leon3-bare": {
   "ringbuf": 2152,
   "t_sha256": 13272
  }
 }
}
EOF
printf 'andrew %s\n' "$(cut -d' ' -f1,2 "$WORK/key.pub")" >"$B/docs/allowed_signers"
mkdir -p "$B/examples/ex" || fail "mkdir ex"
printf '{"name": "ex"}\n' >"$B/examples/ex/tartarus.json" || fail "write ex"
printf '{"slice": "ex", "lock_digest": "e1"}\n' >"$B/examples/ex/.tartarus-lock.json" || fail "write the lock of ex"
echo 0.0.0 >"$B/VERSION" || fail "write VERSION"
T="$B"
gitc "$B" init -q -b main || fail "git init"
gitc "$B" add -A || fail "git add"
gitc "$B" commit -qm fixture || fail "git commit"
# The one name-keyed condition of the base is signed in the base commit.
stage L-001 g
sign_all
gitc "$B" add -A || fail "git add ledger"
gitc "$B" commit -qm ledger || fail "git commit ledger"

# release: what T has committed is the base of what follows, as after a release
# (CP 9.13h: on main the base is the last release or milestone before HEAD).
release() {
    { printf '0.0.%d\n' "$(($(cut -d. -f3 "$T/VERSION") + 1))" >"$WORK/VERSION" && cp "$WORK/VERSION" "$T/VERSION"; } || fail "VERSION"
    { gitc "$T" add -A && gitc "$T" commit -qm release; } || fail "git commit release"
    gitc "$T" tag -a -m release "v$(cat "$T/VERSION")" || fail "git tag"
    gitc "$T" commit -q --allow-empty -m next || fail "git commit next"
}
release

fresh() {
    rm -rf "$WORK/t"
    cp -R "$B" "$WORK/t"
    T="$WORK/t"
}

if [ "$PART" = rest ]; then
# --- 1. Clean tree: the signed base entry covers the base inventory ---
fresh
expect_pass "clean tree" "OK: no unsigned loosening"

# --- 1b. An input that is empty says nothing, so it fails (CP 9.13i) ---
expect_pass "what was read" "^READ 10 tables, gate sources 5, contract sources 1, lint sources 1, manifests 2, locks 1, card files 1; [1-9][0-9]* files of the base$"
for x in "gate sources|internal/gates" "contract sources|internal/contract" "lint sources|tools/tartarus-lint" \
    "manifests|core examples" "locks|examples" "card files|docs/v0.4.0" "docs/asm-budget.json|docs/asm-budget.json"; do
    fresh; gitc "$T" checkout -qb work || fail "checkout work"
    # shellcheck disable=SC2086 # two folders
    { gitc "$T" rm -qr ${x#*|} && gitc "$T" commit -qm "without ${x%%|*}"; } || fail "commit without ${x%%|*}"
    gitc "$T" branch -f main work || fail "main without ${x%%|*}"
    # Its removal is signed and merged, so the base has none either.
    "$CHECK" --root "$T" --base HEAD >"$WORK/out" 2>&1 && fail "no ${x%%|*} (not detected)"
    grep -q "^NOTHING READ ${x%%|*}$" "$WORK/out" || fail "no ${x%%|*} (not said)"
done

# --- 2. Usage errors exit 2 ---
fresh
set +e
"$CHECK" --root "$T" --base no-such-commit >"$WORK/out" 2>&1; rc=$?
[ "$rc" -eq 2 ] || fail "bad --base exit 2 (got $rc)"
mkdir -p "$WORK/nogit"
"$CHECK" --root "$WORK/nogit" >"$WORK/out" 2>&1; rc=$?
[ "$rc" -eq 2 ] || fail "non-git root exit 2 (got $rc)"
"$CHECK" --root "$T" --bypass >"$WORK/out" 2>&1; rc=$?
[ "$rc" -eq 2 ] || fail "unknown option exit 2 (got $rc)"
set -e

# --- 2b. On main itself the last release is a base beside HEAD (CP 9.13h) ---
fresh; gitc "$T" tag -d v0.0.1 >/dev/null || fail "tag -d"
no_base() { # <name>
    set +e
    "$CHECK" --root "$T" >"$WORK/out" 2>&1; rc=$?
    set -e
    { [ "$rc" -eq 2 ] && grep -q "no tag of a release or milestone before HEAD" "$WORK/out"; } || fail "$1 (exit $rc)"
}
no_base "main without a release"
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
gitc "$T" commit -qam "loosen on main" || fail "commit on main"
gitc "$T" commit -q --allow-empty -m "one more" || fail "commit on main"
expect_fail "older loosening on main" "LOOSENING a "
# Any clone can hold any tag (CP 9.13i): these are no release and no milestone.
{ gitc "$T" tag v0.0.2 && gitc "$T" tag -a -m x v0.0.2-m1 && gitc "$T" tag -a -m x v9; } || fail "tag"
expect_fail "loosening under tags of nothing" "LOOSENING a "
gitc "$T" tag -f -a -m x v0.0.1 >/dev/null || fail "tag -f"; gitc "$T" commit -q --allow-empty -m "and one" || fail "commit on main"
no_base "the tag of a release moved along"
# The head of a branch that main merged is one, tagged as a milestone.
fresh; gitc "$T" checkout -qb work || fail "checkout work"
subst "$T/docs/misra/coverage.json" '"status": "partial"' '"status": "enforced"'
{ gitc "$T" commit -qam "tighten in a milestone" && gitc "$T" checkout -q main; } || fail "commit on work"
{ gitc "$T" merge -q --no-ff -m merge work && gitc "$T" commit -q --allow-empty -m next; } || fail "merge work"
expect_pass "a merge without its tag" "TIGHTENED a .*Rule 2.2"
gitc "$T" tag -a -m x v0.0.1-m1 work || fail "tag the milestone"
expect_pass "a milestone is the base" "OK: no unsigned loosening"
grep -q "TIGHTENED a" "$WORK/out" && fail "a milestone is the base (not taken)"
gitc "$T" checkout -q HEAD~2 -- docs/misra/coverage.json || fail "checkout the old table"
expect_fail "gain of a milestone taken back on main" "LOOSENING a .* enforced -> partial"
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
gitc "$T" commit -qam "loosen on main" || fail "commit on main"
git clone -q --depth 1 "file://$T" "$WORK/shallow" 2>/dev/null || fail "shallow clone"
set +e
"$CHECK" --root "$WORK/shallow" >"$WORK/out" 2>&1; rc=$?
set -e
[ "$rc" -eq 2 ] || fail "main without its history exits 2 (got $rc)"
fresh; subst "$T/docs/misra/coverage.json" '"status": "partial"' '"status": "enforced"'
gitc "$T" commit -qam "tighten on main" || fail "commit on main"
expect_pass "tightening on main" "TIGHTENED a "
gitc "$T" checkout -q HEAD^ -- docs/misra/coverage.json || fail "checkout the old table"
expect_fail "gain since the release taken back on main" "LOOSENING a .* enforced -> partial"
fresh; gitc "$T" rm -q docs/allowed_signers || fail "rm the signers"
gitc "$T" commit -qm unsigned || fail "commit no signers"; release
cp "$B/docs/allowed_signers" "$T/docs/allowed_signers"
{ gitc "$T" add -A && gitc "$T" commit -qm signers; } || fail "commit the signers"
printf 'andrew %s\n' "$(cut -d' ' -f1,2 "$WORK/other.pub")" >"$T/docs/allowed_signers"
expect_fail "signer key of main" "signer $(ssh-keygen -lf "$WORK/key.pub" | cut -d' ' -f2) from base"

# --- 3. Kinds a-i: loosening detected, tightening passes, signed entry passes ---
# (a) coverage.json
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
expect_fail "kind a status" "LOOSENING a docs/misra/coverage.json:.* Rule 1.1 status enforced -> partial"
stage L-100 a; sign_all; expect_pass "kind a signed"
fresh; subst "$T/docs/misra/coverage.json" '    "T-B"' '    "T-C"'
expect_fail "kind a lost id" "LOOSENING a .*Rule 1.1 enforcing_rule_ids lost T-B"
fresh; subst "$T/docs/misra/coverage.json" '"status": "partial"' '"status": "enforced"'
expect_pass "kind a tightening" "TIGHTENED a"

# (b) grp.json
fresh; subst "$T/docs/misra/grp.json" '"to": "mandatory"' '"to": "advisory"'
expect_fail "kind b lowered" "LOOSENING b .*rule category=required to mandatory -> advisory"
stage L-100 b; sign_all; expect_pass "kind b signed"
fresh; subst "$T/docs/misra/grp.json" '"replaced_by": "T-TAG"
  }' '"replaced_by": "T-TAG"
  },
  {
   "id": "Rule 8.7",
   "to": "disapplied"
  }'
expect_fail "kind b new override" "LOOSENING b .*new override Rule 8.7"
fresh; subst "$T/docs/misra/grp.json" '{
   "id": "Rule 19.2",
   "to": "disapplied",
   "replaced_by": "T-TAG"
  }' ''
expect_pass "kind b tightening" "TIGHTENED b"

# (c) flag literal removed from internal/gates
fresh; subst "$T/internal/gates/flags.go" ', "-Wall"' ''
expect_fail "kind c" 'LOOSENING c internal/gates/flags.go:3 flag "-Wall" removed'
stage L-100 c; sign_all; expect_pass "kind c signed"
fresh; subst "$T/internal/gates/flags.go" '"-Wall"' '"-Wall", "-Wextra"'
expect_pass "kind c tightening" "TIGHTENED c"
fresh; printf 'package gates\n\nvar t = []string{"-Wshadow"}\n' >"$T/internal/gates/flags_test.go"
gitc "$T" add internal/gates/flags_test.go
gitc "$T" commit -qm "test file"
release
rm "$T/internal/gates/flags_test.go"
expect_pass "kind c ignores test files"

# (d) gate registry and skip paths
fresh; subst "$T/internal/gates/catalogue.go" '	"L4-asan-ubsan",
' ''
expect_fail "kind d gate removed" 'LOOSENING d internal/gates/catalogue.go:.* gate "L4-asan-ubsan" removed'
stage L-100 d; sign_all; expect_pass "kind d signed"
fresh; subst "$T/internal/gates/verify.go" '"L1-gcc", ' ''
expect_fail "kind d verify-only gate removed" 'LOOSENING d internal/gates/verify.go'
fresh; subst "$T/internal/gates/flags.go" '	return StatusPass' '	if !x {
		return skip("new")
	}
	return StatusPass'
expect_fail "kind d new skip" "LOOSENING d internal/gates/flags.go:.* new skip path: return skip(\"new\")"
fresh; subst "$T/internal/gates/catalogue.go" '	spillGate,' '	spillGate,
	"L4-new",'
expect_pass "kind d tightening" "TIGHTENED d"

# (e) slice manifests
fresh; subst "$T/core/t_a/tartarus.json" '"max_amendments": 3' '"max_amendments": 4'
expect_fail "kind e max_amendments" "LOOSENING e core/t_a/tartarus.json:.* max_amendments 3 -> 4"
stage L-100 e; sign_all; expect_pass "kind e signed"
fresh; subst "$T/core/t_a/tartarus.json" '"tartarus_core"' '"foreign_quarantine"'
expect_fail "kind e triage" "LOOSENING e .*triage tartarus_core -> foreign_quarantine"
fresh; subst "$T/core/t_a/tartarus.json" '"no_alloc"' '"paged"'
expect_fail "kind e memory" "LOOSENING e .*memory no_alloc -> paged"
fresh; subst "$T/core/t_a/tartarus.json" '"text": 100' '"text": 120'
expect_fail "kind e size_budget" "LOOSENING e .*size_budget.text 100 -> 120"
fresh; subst "$T/core/t_a/tartarus.json" '"min_throughput_ratio": 1.0' '"min_throughput_ratio": 0.9'
expect_fail "kind e min ratio" "LOOSENING e .*bench_oracle.min_throughput_ratio 1.0 -> 0.9"
fresh; mkdir -p "$T/core/t_x"; printf '{"name": "t_x", "max_amendments": 9}\n' >"$T/core/t_x/tartarus.json"
expect_fail "kind e new slice above default" "LOOSENING e core/t_x/tartarus.json:.* max_amendments 3 -> 9"
fresh; sed 's/"max_amendments": 3/"max_amendments": 7/' "$T/core/t_a/tartarus.json" >"$WORK/looser.json"
rm "$T/core/t_a/tartarus.json"; ln -s "$WORK/looser.json" "$T/core/t_a/tartarus.json"
expect_fail "kind e through a symlink" "LOOSENING e core/t_a/tartarus.json:.* max_amendments 3 -> 7"
fresh; subst "$T/core/t_a/tartarus.json" '"max_amendments": 3' '"max_amendments": 2'
expect_pass "kind e tightening" "TIGHTENED e"
# A function without a proof (CP 9.13m): a new entry, a changed one, and one that goes.
gap='"proof_gaps": [{"function": "t_f", "unseen": "assembly", "covered_by": "test_f.c", "why": "a reason"}],'
fresh; subst "$T/core/t_a/tartarus.json" '"triage"' "$gap
  \"triage\""
expect_fail "kind e proof gap" "LOOSENING e core/t_a/tartarus.json:3 proof_gaps t_f added: .*a reason"
stage L-100 e; sign_all; expect_pass "kind e proof gap signed"
gitc "$T" add -A || fail "git add gap"
gitc "$T" commit -qm gap || fail "git commit gap"
release
subst "$T/core/t_a/tartarus.json" '"assembly"' '"os"'
expect_fail "kind e changed proof gap" "LOOSENING e core/t_a/tartarus.json:3 proof_gaps t_f changed: .*\"os\""
subst "$T/core/t_a/tartarus.json" '"os"' '"assembly"'
subst "$T/core/t_a/tartarus.json" "$gap" ''
expect_pass "kind e proof gap removed" "TIGHTENED e core/t_a/tartarus.json:.* proof_gaps t_f removed"
fresh; mkdir -p "$T/core/t_x"; printf '{"name": "t_x", "proof_gaps": {"function": "t_f"}}\n' >"$T/core/t_x/tartarus.json"
expect_fail "kind e proof gap of another shape" "LOOSENING e core/t_x/tartarus.json:.* proof_gaps t_f added"
# What a proof takes as true about an assembly function (CP 9.14a).
frame='"asm_writes": {"t_f": {"dst": "n"}},'
fresh; subst "$T/core/t_a/tartarus.json" '"triage"' "$frame
  \"triage\""
expect_fail "kind e frame" "LOOSENING e core/t_a/tartarus.json:3 asm_writes t_f added: .*\"dst\": \"n\""
stage L-100 e; sign_all; expect_pass "kind e frame signed"
gitc "$T" add -A || fail "git add frame"
gitc "$T" commit -qm frame || fail "git commit frame"
release
subst "$T/core/t_a/tartarus.json" '{"dst": "n"}' '{"dst": "1"}'
expect_fail "kind e changed frame" "LOOSENING e core/t_a/tartarus.json:3 asm_writes t_f changed: .*\"dst\": \"1\""
subst "$T/core/t_a/tartarus.json" '{"dst": "1"}' '{"dst": "n"}'
subst "$T/core/t_a/tartarus.json" "$frame" ''
expect_pass "kind e frame removed" "TIGHTENED e core/t_a/tartarus.json:.* asm_writes t_f removed"
fresh; mkdir -p "$T/core/t_x"; printf '{"name": "t_x", "asm_writes": ["t_f"]}\n' >"$T/core/t_x/tartarus.json"
expect_fail "kind e frame of another shape" "LOOSENING e core/t_x/tartarus.json:.* asm_writes entry 0 added"
fresh; mkdir -p "$T/examples/e_a"; printf '{"name": "e_a", "max_amendments": 5}\n' >"$T/examples/e_a/tartarus.json"
expect_fail "kind e examples manifest" "LOOSENING e examples/e_a/tartarus.json:.* max_amendments 3 -> 5"

fi

if [ "$PART" = locks ]; then
# Free dependency re-pins (CP 8.13): listed by name; a moved pin the
# dependency did not re-lock to is a loosening.
repin_base() {
    fresh; mkdir -p "$T/core/t_b"
    printf '{"slice": "t_a", "lock_digest": "a1"}\n' >"$T/core/t_a/.tartarus-lock.json"
    printf '{"slice": "t_b", "header_hash": "h", "dep_locks": {"t_a": "a1"}, "lock_digest": "b1"}\n' >"$T/core/t_b/.tartarus-lock.json"
    gitc "$T" add -A || fail "git add locks"
    gitc "$T" commit -qm locks || fail "git commit locks"
    release
}
repin_base
printf '{"slice": "t_a", "lock_digest": "a2"}\n' >"$T/core/t_a/.tartarus-lock.json"
printf '{"slice": "t_b", "header_hash": "h", "dep_locks": {"t_a": "a2"}, "dep_refresh": {"prev_lock_digest": "b1", "moved": ["t_a"]}, "lock_digest": "b2"}\n' >"$T/core/t_b/.tartarus-lock.json"
expect_pass "free re-pin listed" "REPIN t_b core/t_b/.tartarus-lock.json (moved: t_a)"
"$CHECK" --root "$T" --json >"$WORK/out" 2>&1 || fail "free re-pin json"
python3 -I -c '
import json, sys
r = json.load(open(sys.argv[1]))
assert r["repins"] == [{"path": "core/t_b/.tartarus-lock.json", "slice": "t_b", "moved": ["t_a"]}], r["repins"]
' "$WORK/out" || fail "free re-pin json shape"
repin_base
printf '{"slice": "t_b", "header_hash": "h", "dep_locks": {"t_a": "a9"}, "dep_refresh": {"prev_lock_digest": "b1", "moved": ["t_a"]}, "lock_digest": "b2"}\n' >"$T/core/t_b/.tartarus-lock.json"
expect_fail "free re-pin off the dependency's lock" "LOOSENING e core/t_b/.tartarus-lock.json:0 dependency re-pin of t_a does not match t_a's current lock"
repin_base
printf '{"slice": "t_b", "header_hash": "h", "dep_locks": {"t_a": "a1x"}, "dep_refresh": {"prev_lock_digest": "b1", "moved": ["t_a"]}, "lock_digest": "b2"}\n' >"$T/core/t_b/.tartarus-lock.json"
printf '{"slice": "t_a", "lock_digest": "a1x"}\n' >"$T/core/t_a/.tartarus-lock.json"
expect_pass "free re-pin with dependency re-lock" "REPIN t_b"
repin_base
# Pins moved, nothing owned changed, no record: still listed.
printf '{"slice": "t_a", "lock_digest": "a2"}\n' >"$T/core/t_a/.tartarus-lock.json"
printf '{"slice": "t_b", "header_hash": "h", "dep_locks": {"t_a": "a2"}, "lock_digest": "b2"}\n' >"$T/core/t_b/.tartarus-lock.json"
expect_pass "pins moved without a record are listed" "REPIN t_b core/t_b/.tartarus-lock.json (moved: t_a); no dep_refresh record"
# The record cannot hide a pin that its dependency never re-locked to.
printf '{"slice": "t_a", "lock_digest": "a1"}\n' >"$T/core/t_a/.tartarus-lock.json"
expect_fail "unrecorded pin without dependency re-lock" "LOOSENING e core/t_b/.tartarus-lock.json:0 dependency re-pin of t_a does not match t_a's current lock"
repin_base
# An amendment (own header changed) that also moves pins is budgeted, not listed.
printf '{"slice": "t_a", "lock_digest": "a2"}\n' >"$T/core/t_a/.tartarus-lock.json"
printf '{"slice": "t_b", "header_hash": "h2", "dep_locks": {"t_a": "a2"}, "lock_digest": "b3"}\n' >"$T/core/t_b/.tartarus-lock.json"
expect_pass "an amendment is no free re-pin" "OK: no unsigned loosening"
grep -q '^REPIN' "$WORK/out" && fail "amendment listed as a free re-pin"

# A re-pin is held to the last lock that an amendment wrote, not to the start of
# the branch (CP 9.13l: the cases of L-096 and L-097).
pin_lock() { # <slice> <digest> <own content> <count or empty> <pins as JSON> [refreshed pin]
    count='' record=''
    [ -z "$4" ] || count="\"amendments_spent\": $4, "
    [ -z "${6:-}" ] || record="\"dep_refresh\": {\"moved\": [\"$6\"]}, "
    mkdir -p "$T/core/$1"
    printf '{"slice": "%s", "header_hash": "%s", %s"dep_locks": %s, %s"lock_digest": "%s"}\n' \
        "$1" "$3" "$count" "$5" "$record" "$2" >"$T/core/$1/.tartarus-lock.json"
    python3 -I -m json.tool "$T/core/$1/.tartarus-lock.json" >/dev/null || fail "pin_lock $1"
}
pin_commit() {
    gitc "$T" add -A || fail "git add pins"
    gitc "$T" commit -qm pins || fail "git commit pins"
}
pin_base() { # <count of t_b in the base, or empty>
    fresh
    pin_lock t_a a1 h 0 '{}'
    pin_lock t_c c1 h 0 '{}'
    pin_lock t_b b1 h "$1" '{"t_a": "a1"}'
    pin_commit; release
    gitc "$T" checkout -qb work || fail "git checkout pins"
}
ADDED_C="LOOSENING e core/t_b/.tartarus-lock.json:0 dependency re-pin added or dropped t_c"
DROPPED_A="LOOSENING e core/t_b/.tartarus-lock.json:0 dependency re-pin added or dropped t_a"
repin_after_amendment() { # t_a moves, and t_b is pinned to it again for free
    pin_commit
    pin_lock t_a a2 h2 1 '{}'
    pin_lock t_b b3 h2 "$1" '{"t_a": "a2", "t_c": "c1"}' t_a
}
# L-097: an amendment of the branch added the pin.
pin_base 3; pin_lock t_b b2 h2 4 '{"t_a": "a1", "t_c": "c1"}'
expect_pass "a pin that an amendment adds" "OK: no unsigned loosening (1 covered"
repin_after_amendment 4
expect_pass "kind e L-097: a pin of an amendment, pinned again" "REPIN t_b core/t_b/.tartarus-lock.json (moved: t_a)"
grep -q '^REPIN t_b .*t_c' "$WORK/out" && fail "the pin of the amendment is listed as moved"
pin_commit; expect_pass "kind e L-097 committed" "REPIN t_b core/t_b/.tartarus-lock.json (moved: t_a)"
# L-096: the same from before the locks held a count, which came in between.
pin_base ''; pin_lock t_b b2 h2 '' '{"t_a": "a1", "t_c": "c1"}'; pin_commit
pin_lock t_b b2 h2 4 '{"t_a": "a1", "t_c": "c1"}'; repin_after_amendment 4
expect_pass "kind e L-096: an amendment without a count" "REPIN t_b core/t_b/.tartarus-lock.json (moved: t_a)"
# Without an amendment a pin that joins or leaves counts: in the working tree,
hand_join() { pin_lock t_b b9 "$1" "$2" '{"t_a": "a1", "t_c": "c1"}' "${3:-}"; }
pin_base 3; hand_join h 3 t_a; expect_fail "kind e pin joins" "$ADDED_C"
pin_base 3; hand_join h2 3; expect_fail "kind e pin joins beside an own change that no amendment paid" "$ADDED_C"
pin_base 3; pin_lock t_b b9 h 3 '{}'; expect_fail "kind e pin leaves" "$DROPPED_A"
pin_base 3; pin_lock t_b b2 h2 4 '{"t_a": "a1", "t_c": "c1"}'; pin_commit
pin_lock t_b b9 h2 4 '{"t_c": "c1"}'; expect_fail "kind e pin leaves after an amendment" "$DROPPED_A"
pin_base 3; pin_lock t_b b2 h2 4 '{"t_a": "a1"}'; pin_commit; hand_join h2 4; expect_fail "kind e pin joins after an amendment" "$ADDED_C"
# in an earlier commit of the branch, also with an amendment after it,
pin_commit; expect_fail "kind e pin joined in an earlier commit" "$ADDED_C"
printf 'x\n' >"$T/note"; pin_commit; expect_fail "kind e pin joined two commits ago" "$ADDED_C"
pin_lock t_b b10 h3 5 '{"t_a": "a1", "t_c": "c1"}'; expect_fail "kind e pin joined before an amendment" "$ADDED_C"
pin_commit; expect_fail "kind e pin joined before a committed amendment" "$ADDED_C"
stage L-100 e; sign_all; expect_pass "kind e joined pin signed"
pin_lock t_b b11 h3 5 '{"t_a": "a1"}'; rm "$T/docs/loosening-ledger.json"
gitc "$T" checkout -q "$(gitc "$T" merge-base HEAD main)" -- docs/loosening-ledger.json || fail "git checkout ledger"
expect_pass "a joined pin taken back" "OK: no unsigned loosening (1 covered"
# in a lock that was gone in between, and on a side branch.
pin_base 3; rm "$T/core/t_b/.tartarus-lock.json"; pin_commit; hand_join h 3
expect_fail "kind e pin joins in a lock that comes back" "$ADDED_C"
pin_base 3; gitc "$T" checkout -qb side || fail "git checkout side pins"
hand_join h 3; pin_commit
gitc "$T" checkout -q work || fail "git checkout work pins"
printf 'x\n' >"$T/note"; pin_commit
gitc "$T" merge -q --no-ff -m merge side || fail "git merge side pins"
expect_fail "kind e pin joined on a side branch" "$ADDED_C"
# A count that is lowered, or left out for a commit, and raised again pays for nothing.
WITH_C='{"t_a": "a1", "t_c": "c1"}' WITHOUT_C='{"t_a": "a1"}'
pin_base 3; pin_lock t_b b3 h 2 "$WITHOUT_C"; pin_commit; pin_lock t_b b4 h 3 "$WITH_C"
expect_fail "kind e pin joins as a lowered count goes back" "$ADDED_C"
pin_commit; expect_fail "kind e pin joined as a lowered count went back" "$ADDED_C"
pin_base 3; pin_lock t_b b2 h 4 "$WITHOUT_C"; pin_commit; pin_lock t_b b3 h 3 "$WITHOUT_C"; pin_commit
pin_lock t_b b4 h 4 "$WITH_C" t_a; expect_fail "kind e pin joins as the count of an amendment goes back" "$ADDED_C"
pin_base 3; pin_lock t_b b3 h2 '' "$WITH_C"; pin_commit; pin_lock t_b b4 h 3 "$WITH_C"
expect_fail "kind e pin joined while the count was gone" "$ADDED_C"
# A line that does not come from the base is held to it: another root, and a
# clone without the commits between.
pin_base 3; gitc "$T" checkout -q --orphan other || fail "git checkout other root"
hand_join h 3; pin_commit; gitc "$T" checkout -q work || fail "git checkout work of two roots"
printf 'x\n' >"$T/note"; pin_commit
gitc "$T" merge -q --no-ff --allow-unrelated-histories -X theirs -m merge other || fail "git merge other root"
expect_fail "kind e pin joined in a commit without parents" "$ADDED_C"
pin_base 3; hand_join h 3; pin_commit; printf 'x\n' >"$T/note"; pin_commit
WHOLE=$T T="$WORK/shallow"; rm -rf "$T"; git init -q "$T"
gitc "$T" fetch -q --depth 1 "file://$WHOLE" main:main || fail "git fetch main"
gitc "$T" fetch -q --depth 2 "file://$WHOLE" work:work || fail "git fetch work"
gitc "$T" checkout -q work || fail "git checkout shallow"
"$CHECK" --root "$T" --base "$(gitc "$T" rev-parse main)" >"$WORK/out" 2>&1 && fail "kind e pin joined in a shallow clone (not detected)"
grep -qF "$ADDED_C" "$WORK/out" || fail "kind e pin joined in a shallow clone (no finding)"
# Two lines that each spent the fourth amendment: a merge keeps the pins of one,
# those of both need the fifth.
two_lines() { # <count of the merged lock> <its pins>
    pin_base 3; gitc "$T" checkout -qb side || fail "git checkout side of two"
    pin_lock t_b b5 h2 4 '{}'; pin_commit; gitc "$T" checkout -q work || fail "git checkout work of two"
    pin_lock t_b b6 h3 4 "$WITH_C"; pin_commit
    gitc "$T" merge -q --no-ff -s ours -m merge side || fail "git merge two lines"
    pin_lock t_b b7 h4 "$1" "$2"; gitc "$T" commit -qa --amend --no-edit || fail "git commit two lines"
}
two_lines 4 '{"t_c": "c1"}'; expect_fail "kind e pins of two lines with one count" "$DROPPED_A"
two_lines 5 '{"t_c": "c1"}'; expect_pass "the pins of two lines, paid"
two_lines 4 "$WITH_C"; expect_pass "the pins of one line"
# An amendment and a free re-pin in one commit: the record is listed.
pin_base 3; pin_lock t_a a2 h2 1 '{}'; pin_lock t_b b2 h2 4 '{"t_a": "a2", "t_c": "c1"}' t_a; pin_commit
expect_pass "a re-pin beside an amendment is listed" "REPIN t_b core/t_b/.tartarus-lock.json"
# A pin that its dependency never locked to counts, after an amendment too.
pin_base 3; pin_lock t_b b2 h2 4 '{"t_a": "a1", "t_c": "c1"}'; repin_after_amendment 4
pin_lock t_a a3 h3 2 '{}'
expect_fail "kind e pin of an amended slice off its dependency" "LOOSENING e core/t_b/.tartarus-lock.json:0 dependency re-pin of t_a does not match t_a's current lock"
# Three wrong rules, each caught by a case above: every commit counts as an
# amendment, the count alone decides, a later amendment settles the pin.
wrong_rule() { # <name> <old text> <new text> <what the right rule says>
    cp "$CHECK" "$WORK/wrong.sh"; subst "$WORK/wrong.sh" "$2" "$3"
    "$CHECK" --root "$T" >"$WORK/out" 2>&1 && fail "$1: the right rule passes"
    grep -qF "$4" "$WORK/out" || fail "$1: the right rule says something else"
    sh "$WORK/wrong.sh" --root "$T" >"$WORK/out" 2>&1 || fail "$1: the wrong rule is caught by nothing"
}
pin_base 3; hand_join h 3 t_a; pin_commit
wrong_rule "every commit an amendment" 'paid = all(is_amended(b, lock) for b in before)' 'paid = True' "$ADDED_C"
pin_base 3; hand_join h2 3
wrong_rule "an own change as an amendment" 'if before.high is None:' 'if True:' "$ADDED_C"
pin_base 3; hand_join h 3 t_a; pin_commit; pin_lock t_b b10 h3 4 '{"t_a": "a1", "t_c": "c1"}'; pin_commit
wrong_rule "a later amendment settles it" 'all((dep in pins(b.lock)) != here for b in before))' 'True)' "$ADDED_C"

# Spent amendments (CP 9.13a): the lock's amendments_spent never drops below
# the base or any commit since.
spent_lock() { # <path under $T> <count or empty>
    if [ -n "$2" ]; then
        printf '{\n  "slice": "x",\n  "amendments_spent": %s,\n  "lock_digest": "d1"\n}\n' "$2" >"$T/$1/.tartarus-lock.json"
    else
        printf '{\n  "slice": "x",\n  "lock_digest": "d1"\n}\n' >"$T/$1/.tartarus-lock.json"
    fi
}
spent_commit() {
    gitc "$T" add -A || fail "git add spent"
    gitc "$T" commit -qm spent || fail "git commit spent"
}
spent_base() { # the count is in the base itself
    fresh; spent_lock core/t_a 3
    mkdir -p "$T/testdata/fx"
    printf '{"name": "fx"}\n' >"$T/testdata/fx/tartarus.json"
    spent_lock testdata/fx 0
    spent_commit; release
    gitc "$T" checkout -qb work || fail "git checkout spent"
}
spent_base; expect_pass "spent count unchanged"
spent_lock core/t_a 4; expect_pass "spent count raised"
spent_lock core/t_a 2
expect_fail "kind e spent count lowered" "LOOSENING e core/t_a/.tartarus-lock.json:3 amendments_spent 3 -> 2"
spent_lock core/t_a ''
expect_fail "kind e spent count dropped" "LOOSENING e core/t_a/.tartarus-lock.json:0 amendments_spent 3 -> removed"
spent_lock core/t_a '"3"'
expect_fail "kind e spent count unreadable" "LOOSENING e core/t_a/.tartarus-lock.json:0 amendments_spent 3 -> removed"
spent_base; rm "$T/core/t_a/.tartarus-lock.json"
expect_fail "kind e lock deleted" "LOOSENING e core/t_a/.tartarus-lock.json:0 amendments_spent 3 -> lock removed"
spent_commit; spent_lock core/t_a 0; spent_commit
expect_fail "kind e lock deleted and written again" "LOOSENING e core/t_a/.tartarus-lock.json:3 amendments_spent 3 -> 0"
stage L-100 e; sign_all; expect_pass "kind e spent count signed"
spent_base; spent_lock testdata/fx ''
expect_fail "kind e spent count of a fixture" "LOOSENING e testdata/fx/.tartarus-lock.json:0 amendments_spent 0 -> removed"
rm -r "$T/testdata/fx"; expect_pass "a retired fixture takes its lock along"
# Recorded on the branch only: the base has no count yet.
fresh; spent_lock core/t_a ''; spent_commit; release; gitc "$T" checkout -qb work || fail "git checkout spent 2"
spent_lock core/t_a 5; expect_pass "first count recorded"
spent_commit; spent_lock core/t_a 1; spent_commit
expect_fail "kind e count of this branch lowered" "LOOSENING e core/t_a/.tartarus-lock.json:3 amendments_spent 5 -> 1"
rm "$T/core/t_a/.tartarus-lock.json"
expect_fail "kind e lock of this branch deleted" "LOOSENING e core/t_a/.tartarus-lock.json:0 amendments_spent 5 -> lock removed"
# Recorded in a spelling that no line pattern finds, on an odd path, and in a
# directory with no manifest.
spent_base; mkdir -p "$T/testdata/f	x y"
printf '{"slice": "x",\n "\\u0061mendments_spent":\n 6}\n' | tee "$T/core/t_a/.tartarus-lock.json" >"$T/testdata/f	x y/.tartarus-lock.json"
spent_commit; spent_lock core/t_a 3; spent_lock "testdata/f	x y" 2
expect_fail "kind e escaped spelling" "LOOSENING e core/t_a/.tartarus-lock.json:3 amendments_spent 6 -> 3"
expect_fail "kind e odd path" "LOOSENING e testdata/f.x y/.tartarus-lock.json:3 amendments_spent 6 -> 2"
# Recorded on a side branch whose merge took the old lock back.
spent_base; gitc "$T" checkout -qb side || fail "git checkout side"
spent_lock core/t_a 6; spent_commit
gitc "$T" checkout -q work || fail "git checkout work"
printf 'x\n' >"$T/note"; spent_commit
gitc "$T" merge -q --no-ff -s ours -m merge side || fail "git merge side"
expect_fail "kind e count of a merged side branch" "LOOSENING e core/t_a/.tartarus-lock.json:3 amendments_spent 6 -> 3"
# A moved slice keeps its count; a fixture with the same slice name that stood
# beside it all along is no move.
spent_base; mv "$T/testdata/fx" "$T/testdata/fz"; expect_pass "a moved fixture with its count"
spent_base; spent_lock testdata/fx 4; spent_commit
mv "$T/testdata/fx" "$T/testdata/fz"; spent_lock testdata/fz 0; spent_commit
expect_fail "kind e count lost in a move" "LOOSENING e testdata/fz/.tartarus-lock.json:0 amendments_spent 4 (as testdata/fx/.tartarus-lock.json) -> 0"
grep -q 'core/t_a/.tartarus-lock.json' "$WORK/out" && fail "a neighbour with the same slice name was taken for the move"
# The old place now holds another slice, and the new place held another one.
mkdir -p "$T/testdata/fx"; printf '{"slice": "y", "amendments_spent": 9}\n' >"$T/testdata/fx/.tartarus-lock.json"
expect_fail "kind e count lost in a move, old place reused" "LOOSENING e testdata/fz/.tartarus-lock.json:0 amendments_spent 4 (as testdata/fx/.tartarus-lock.json) -> 0"
spent_base; spent_lock testdata/fx 4
mkdir -p "$T/testdata/fz"; printf '{"slice": "y", "amendments_spent": 0}\n' >"$T/testdata/fz/.tartarus-lock.json"; spent_commit
rm -r "$T/testdata/fx"; spent_lock testdata/fz 0
expect_fail "kind e count lost in a move onto another slice" "LOOSENING e testdata/fz/.tartarus-lock.json:0 amendments_spent 4 (as testdata/fx/.tartarus-lock.json) -> 0"
# A lock without a usable name is still counted.
spent_base; printf '{"slice": ["x"], "amendments_spent": 7}\n' >"$T/testdata/fx/.tartarus-lock.json"; spent_commit
printf '{"slice": ["x"], "amendments_spent": 6}\n' >"$T/testdata/fx/.tartarus-lock.json"
expect_fail "kind e lock without a name" "LOOSENING e testdata/fx/.tartarus-lock.json:1 amendments_spent 7 -> 6"

fi

if [ "$PART" = rest ]; then
# (f) Verify block of a done card
fresh; subst "$T/docs/v0.4.0/checkpoints/M1.md" 'scripts/thing.sh --strict' 'scripts/thing.sh'
expect_fail "kind f changed line" "LOOSENING f docs/v0.4.0/checkpoints/M1.md:3 CP 1.1 Verify lost: scripts/thing.sh --strict"
stage L-100 f; sign_all; expect_pass "kind f signed"
fresh; subst "$T/docs/v0.4.0/checkpoints/M1.md" 'go test ./...   ||   {' 'go test ./... || {'
subst "$T/docs/v0.4.0/checkpoints/M1.md" '# a comment line
' ''
expect_pass "kind f whitespace and comments ignored" "OK: no unsigned loosening"
fresh; subst "$T/docs/v0.4.0/checkpoints/M1.md" 'scripts/thing.sh --strict' 'scripts/thing.sh --strict
scripts/extra.sh'
subst "$T/docs/v0.4.0/checkpoints/M1.md" 'scripts/other.sh' 'true'
expect_pass "kind f added line and todo card" "OK: no unsigned loosening"

# (g) name-keyed conditions (absolute inventory)
fresh; printf 'static bool probe(const Cfg &Cfg_) { return Cfg_.slice_name == "t_x"; }\n' \
    >>"$T/tools/tartarus-lint/src/x.cpp"
expect_fail "kind g slice_name" 'LOOSENING g tools/tartarus-lint/src/x.cpp:3 static bool probe'
stage L-100 g; sign_all; expect_pass "kind g signed"
fresh; printf 'func f(p string) bool { return filepath.Base(p) == "t_b_posix.c" }\n' >>"$T/internal/gates/keyed.go"
expect_fail "kind g file name" "LOOSENING g internal/gates/keyed.go:.*t_b_posix.c"
fresh; printf 'var probeSlices = []string{"t_a"}\n' >>"$T/internal/contract/manifest.go"
expect_fail "kind g slice list" 'LOOSENING g internal/contract/manifest.go:.*probeSlices'
fresh; subst "$T/internal/gates/keyed.go" 'if m.Name == "t_a" {' 'if m.Name == "t_a" || m.Name == "t_b" {'
expect_fail "kind g widened site is a new site" 'LOOSENING g internal/gates/keyed.go:4'
fresh; printf 'ignored.go\n' >"$T/internal/gates/.gitignore"
printf 'package gates\n\nfunc ig(m *Manifest) bool { return m.Name == "t_z" }\n' >"$T/internal/gates/ignored.go"
expect_fail "kind g in a gitignored file" 'LOOSENING g internal/gates/ignored.go:3'
fresh; printf 'package gates\n\nfunc k(m *Manifest) bool { return m.Name == "t_z" }\n' >"$T/internal/gates/k_test.go"
expect_pass "kind g ignores test files"
fresh; subst "$T/internal/gates/keyed.go" '	if m.Name == "t_a" {
		return true
	}
' ''
expect_pass "kind g tightening (site removed)" "OK: no loosening"

# (g) names held in Go constants (CP 8.21h). in_base commits the tree with
# its kind g sites signed, as the base fixture does: the same condition in
# the base then passes.
in_base() { # <id>
    stage "$1" g
    sign_all
    gitc "$T" add -A || fail "git add in_base"
    gitc "$T" commit -qm "in base" || fail "git commit in_base"
    release
}
# A const-held slice name compared with ==.
fresh; printf 'package gates\n\nconst heldSlice = "t_a"\n\nfunc h(s string) bool { return s == heldSlice }\n' \
    >"$T/internal/gates/held.go"
expect_fail "kind g const slice name ==" \
    'LOOSENING g internal/gates/held.go:5 func h(s string) bool { return s == heldSlice } \[held: heldSlice = "t_a"\]'
grep -q 'LOOSENING g internal/gates/held.go:3 const heldSlice = "t_a"' "$WORK/out" \
    || fail "kind g slice-name literal on a declaration still a site"
in_base L-100; expect_pass "kind g const slice name in base" "OK: no unsigned loosening"
# A const-held path passed to HasPrefix (the declaration itself is no operand).
fresh
# shellcheck disable=SC2016
printf 'package gates\n\nimport "strings"\n\nconst (\n\theldDir = `/include/tartarus`\n)\n\nfunc d(p string) bool {\n\treturn strings.HasPrefix(p, heldDir)\n}\n' \
    >"$T/internal/gates/held.go"
expect_fail "kind g const path HasPrefix" \
    'LOOSENING g internal/gates/held.go:10 return strings.HasPrefix(p, heldDir) \[held: heldDir = "/include/tartarus"\]'
grep -q 'held.go:6' "$WORK/out" && fail "kind g const declaration is not a site"
in_base L-100; expect_pass "kind g const path in base" "OK: no unsigned loosening"
# Repointing the signed constant to another path is a new site.
# shellcheck disable=SC2016
subst "$T/internal/gates/held.go" '`/include/tartarus`' '`/include/other`'
expect_fail "kind g const repointed" 'LOOSENING g internal/gates/held.go:10 .*heldDir = "/include/other"'
# A const in another file of the same package.
fresh; printf 'package gates\n\nconst heldFile = "t_b_posix.c"\n' >"$T/internal/gates/heldconst.go"
printf 'package gates\n\nfunc o(p string) bool { return filepath.Base(p) == heldFile }\n' >"$T/internal/gates/helduse.go"
expect_fail "kind g const in another file" \
    'LOOSENING g internal/gates/helduse.go:3 .*\[held: heldFile = "t_b_posix.c"\]'
in_base L-100; expect_pass "kind g const in another file in base" "OK: no unsigned loosening"
# A const that names no slice, file or path is not a finding.
fresh; printf 'package gates\n\nconst greeting = "hello"\n\nfunc g(s string) bool { return s == greeting }\n' \
    >"$T/internal/gates/held.go"
expect_pass "kind g const naming nothing" "OK: no unsigned loosening"
# An exported const of another package, named through its import.
fresh; printf 'module example.invalid/fx\n\ngo 1.24\n' >"$T/go.mod"
printf 'package contract\n\nconst HeldPrefix = "core/t_a/"\n' >"$T/internal/contract/held.go"
printf 'package gates\n\nimport (\n\t"strings"\n\n\tc "example.invalid/fx/internal/contract"\n)\n\nfunc q(p string) bool { return strings.HasPrefix(p, c.HeldPrefix) }\n' \
    >"$T/internal/gates/helduse.go"
expect_fail "kind g const of an imported package" \
    'LOOSENING g internal/gates/helduse.go:9 .*\[held: c.HeldPrefix = "core/t_a/"\]'
in_base L-100; expect_pass "kind g imported const in base" "OK: no unsigned loosening"
# A package-level var assigned once counts; one assigned again is not a constant.
fresh; printf 'package gates\n\nvar heldVar = "/include/tartarus"\n\nfunc v(p string) bool { return strings.Contains(p, heldVar) }\n' \
    >"$T/internal/gates/held.go"
expect_fail "kind g single-assignment var" 'LOOSENING g internal/gates/held.go:5 .*\[held: heldVar = "/include/tartarus"\]'
printf 'func init() { heldVar = strings.ToLower(heldVar) }\n' >>"$T/internal/gates/held.go"
expect_pass "kind g reassigned var" "OK: no unsigned loosening"
fresh; printf 'package gates\n\nvar heldVar = "/include/tartarus"\n\nfunc v(p string) bool { return strings.Contains(p, heldVar) }\n' \
    >"$T/internal/gates/held.go"
printf 'package gates\n\nfunc ptr() *string { return &heldVar }\n' >"$T/internal/gates/heldptr.go"
expect_pass "kind g var with its address taken in another file" "OK: no unsigned loosening"
# Several names on one line, a const block's implicit repetition, a const
# named after another const, and a commented-out block that declares nothing.
fresh; printf 'package gates\n\nconst heldA, heldB = "hello", "/include/tartarus"\n\nconst (\n\theldC = "/arch/x"\n\theldD\n)\n\nconst heldE = heldC\n\n/*\nconst (\n*/\nfunc m(p string) bool {\n\treturn p == heldB || p == heldD || p == heldE || p == heldA\n}\n' \
    >"$T/internal/gates/held.go"
expect_fail "kind g multi-name, repeated and chained consts" \
    'LOOSENING g internal/gates/held.go:16 .*\[held: heldB = "/include/tartarus"; heldD = "/arch/x"; heldE = "/arch/x"\]'

# (h) own-findings
fresh; subst "$T/docs/misra/own-findings.json" '  {
   "guideline": "Rule 8.7",
   "file": "arch/b.c",' '  {
   "guideline": "Rule 8.7",
   "file": "arch/c.c",
   "line": 3,
   "note": "runtime"
  },
  {
   "guideline": "Rule 8.7",
   "file": "arch/b.c",'
expect_fail "kind h new key" "LOOSENING h docs/misra/own-findings.json:.* Rule 8.7 arch/c.c (runtime) #1"
stage L-100 h; sign_all; expect_pass "kind h signed"
fresh; subst "$T/docs/misra/own-findings.json" '"file": "arch/b.c",
   "line": 2,' '"file": "arch/a.c",
   "line": 2,'
expect_fail "kind h higher count" "LOOSENING h .*arch/a.c (runtime) #2"
fresh; subst "$T/docs/misra/own-findings.json" ',
  {
   "guideline": "Rule 8.7",
   "file": "arch/b.c",
   "line": 2,
   "note": "runtime"
  }' ''
expect_pass "kind h tightening" "TIGHTENED h"
# No gate may pass without an account (CP 9.13i): the list that named such gates
# (CP 9.13h) is gone, and none may come back, an empty or a committed one either.
list=docs/gates-without-account.json
fresh; printf '{"entries": []}\n' >"$T/$list"
expect_fail "kind h a list of gates" "LOOSENING h $list:0 a list of gates that may pass"
fresh; gitc "$T" checkout -qb work || fail "checkout work"
printf '{"entries": []}\n' >"$T/$list"; { gitc "$T" add -A && gitc "$T" commit -qm list; } || fail "commit a list"
expect_fail "kind h a committed list of gates" "LOOSENING h $list:0 a list of gates that may pass"
{ gitc "$T" rm -q "$list" && gitc "$T" commit -qm gone; } || fail "commit no list"
expect_fail "kind h the list is gone" "LOOSENING h $list:0 gone"
stage L-100 h; sign_all; expect_pass "kind h the list is gone, signed"
printf '{"entries": []}\n' >"$T/$list"
expect_fail "kind h the list is back" "LOOSENING h $list:0 a list of gates that may pass"

# (i) verdict constants
fresh; subst "$T/internal/gates/limits.go" '5 * time.Minute' '10 * time.Minute'
expect_fail "kind i timeout" "LOOSENING i internal/gates/limits.go:6 CompileTimeout 5 \\* time.Minute -> 10 \\* time.Minute"
stage L-100 i; sign_all; expect_pass "kind i signed"
fresh; subst "$T/internal/gates/limits.go" '0.95' '0.9'
expect_fail "kind i min ratio" "LOOSENING i .*MinRatio 0.95 -> 0.9"
fresh; subst "$T/internal/gates/limits.go" '4 << 20' '8 << 20'
expect_fail "kind i var limit" "LOOSENING i .*cacheEntryLimit 4 << 20 -> 8 << 20"
fresh; subst "$T/internal/contract/manifest.go" '= 400' '= 500'
expect_fail "kind i hard ceiling" "LOOSENING i internal/contract/manifest.go:3 HardCeilingQuarantineShellLOC 400 -> 500"
fresh; subst "$T/internal/gates/limits.go" '5 * time.Minute' 'otherTimeout'
expect_fail "kind i not evaluable" "LOOSENING i .*not evaluable"
fresh; subst "$T/internal/gates/limits.go" '5 * time.Minute' '4 * time.Minute'
subst "$T/internal/gates/limits.go" '0.95' '0.99'
expect_pass "kind i tightening" "TIGHTENED i"

# (j) declared narrowing: a signed j entry is valid and covers nothing else
fresh; stage L-100 j; sign_all; expect_pass "kind j signed entry"

# (k) the guard itself
fresh; mkdir -p "$T/scripts"; printf '#!/bin/sh\n' >"$T/scripts/strictness-check.sh"
expect_fail "kind k new guard file" "LOOSENING k scripts/strictness-check.sh:0 sha256="
stage L-100 k; sign_all; expect_pass "kind k signed"
printf '# tamper\n' >>"$T/scripts/strictness-check.sh"
expect_fail "kind k changed after signing" "LOOSENING k scripts/strictness-check.sh:0 sha256="
fresh; mkdir -p "$T/scripts"; printf 'x\nscripts/strictness-check.sh --root .\n' >"$T/scripts/drift-check.sh"
expect_fail "kind k new script that closes a card" "LOOSENING k scripts/drift-check.sh:0 sha256="

# (l) plan tables and budgets (CP 8.21c)
fresh; subst "$T/docs/bug-classes.json" '"item": "rule:width"' '"item": "rule:other"'
expect_fail "kind l catcher removed" "LOOSENING l docs/bug-classes.json:.* class BYTE-32 catcher rule:width removed"
grep -q 'TIGHTENED l .*class BYTE-32 catcher rule:other added' "$WORK/out" || fail "kind l catcher added (no TIGHTENED)"
stage L-100 l; sign_all; expect_pass "kind l signed"
fresh; subst "$T/docs/bug-classes.json" '"id": "BYTE-32",' '"id": "BYTE-32", "exception": {"decision": "d9", "why": "agent"},'
expect_fail "kind l new exception" "LOOSENING l .*class BYTE-32 new exception"
fresh; subst "$T/docs/bug-classes.json" '"why": "ruled"' '"why": "changed"'
expect_fail "kind l exception changed" "LOOSENING l .*class MEM-X exception changed"
fresh; subst "$T/docs/bug-classes.json" '"superseded"' '"superseded", "obsolete"'
expect_fail "kind l new marker" 'LOOSENING l docs/bug-classes.json:.* new marker "obsolete"'
fresh; subst "$T/docs/bug-classes.json" '"text": "old plan"' '"text": "older plan"'
expect_fail "kind l stale phrase removed" 'LOOSENING l .*stale phrase "old plan" removed'
# What the plan check reads, and the risks it holds to a date (CP 9.13i).
fresh; subst "$T/docs/bug-classes.json" '"docs/b.md"' '"docs/c.md"'
expect_fail "kind l plan file removed" "LOOSENING l docs/bug-classes.json:0 plan file docs/b.md removed"
grep -q "TIGHTENED l .*plan file docs/c.md added" "$WORK/out" || fail "kind l plan file added"
stage L-100 l; sign_all; expect_pass "kind l plan file removed, signed"
fresh; subst "$T/docs/bug-classes.json" '"id": "R1"' '"id": "R2"'
expect_fail "kind l risk removed" "LOOSENING l docs/bug-classes.json:0 risk R1 removed"
grep -q "TIGHTENED l .*risk R2 added" "$WORK/out" || fail "kind l risk added"
fresh; subst "$T/docs/bug-classes.json" '"owner": "lane-a"' '"owner": "lane-b"'
expect_fail "kind l risk with another owner" "LOOSENING l docs/bug-classes.json:[1-9][0-9]* risk R1 owner lane-a -> lane-b"
fresh; subst "$T/docs/bug-classes.json" '"by": "v2"' '"by": "v3"'
expect_fail "kind l risk with more time" "LOOSENING l .*risk R1 by v2 -> v3"
fresh; subst "$T/docs/bug-classes.json" '"by": "v2"' '"by": "v1"'
expect_pass "kind l risk with less time" "TIGHTENED l .*risk R1 by v2 -> v1"
fresh; subst "$T/docs/bug-classes.json" '"by": "v2"' '"by": "never"'
expect_fail "kind l risk with no date" "LOOSENING l .*risk R1 by v2 -> never"
fresh; subst "$T/docs/bug-classes.json" '"by": "v2"' '"by": "v3"'
subst "$T/docs/bug-classes.json" '"v1", "v2", "v3"' '"v1", "v3", "v2"'
expect_fail "kind l risk later in an order turned round" "LOOSENING l .*risk R1 by v2 -> v3"

# --- 8a. A runtime file that leaves the lint list (CP 9.13i) ---
fresh; mkdir -p "$T/include" "$T/scripts" && printf 'lint include/a.c\nlint include/b.c\n' >"$T/scripts/runtime-sources.txt"
printf 'int a;\n' >"$T/include/a.c"; printf 'int b;\n' >"$T/include/b.c"; release
printf 'lint include/a.c\nother include/b.c a reason\n' >"$T/scripts/runtime-sources.txt"
expect_fail "kind l runtime file not linted" "LOOSENING l scripts/runtime-sources.txt:0 include/b.c is not linted any more"
mv "$T/include/b.c" "$T/include/b2.c"; printf 'lint include/a.c\nother include/b2.c a reason\n' >"$T/scripts/runtime-sources.txt"
expect_fail "kind l runtime file not linted under a new name" "LOOSENING l scripts/runtime-sources.txt:0 include/b2.c is not linted"
mv "$T/include/b2.c" "$T/include/b.c"
rm "$T/include/b.c"; printf 'lint include/a.c\n' >"$T/scripts/runtime-sources.txt"
expect_pass "a runtime file that is gone" "OK: no unsigned loosening"
printf 'int c;\n' >"$T/include/c.c"; printf 'lint include/a.c\nlint include/c.c\n' >"$T/scripts/runtime-sources.txt"
expect_pass "a runtime file more" "TIGHTENED l .*include/c.c is linted"
fresh; subst "$T/docs/bug-classes.json" '"id": "MEM-X"' '"id": "MEM-Y"'
expect_fail "kind l class removed" "LOOSENING l docs/bug-classes.json:0 class MEM-X removed"
grep -q 'LOOSENING l .*class MEM-Y new exception' "$WORK/out" || fail "kind l renamed class keeps its exception (no LOOSENING)"
fresh; rm "$T/docs/bug-classes.json"
expect_fail "kind l table removed" "LOOSENING l docs/bug-classes.json:0 bug-classes.json removed"
fresh; printf '{' >"$T/docs/bug-classes.json"
expect_fail "kind l table unparseable" "LOOSENING l .*bug-classes.json unparseable"
fresh; subst "$T/docs/bug-classes.json" '"exception": {
    "decision": "d2",
    "why": "ruled"
   }' '"definition": "now caught"'
subst "$T/docs/bug-classes.json" '"moved",' ''
expect_pass "kind l tightening" "TIGHTENED l .*class MEM-X exception removed"
grep -q 'TIGHTENED l .*marker "moved" removed' "$WORK/out" || fail "kind l marker removed (no TIGHTENED)"
fresh; subst "$T/docs/asm-budget.json" '"lines": 156' '"lines": 160'
expect_fail "kind l budget raised" "LOOSENING l docs/asm-budget.json:0 hand_written.lines 156 -> 160"
stage L-100 l; sign_all; expect_pass "kind l budget signed"
fresh; subst "$T/docs/asm-budget.json" '"lines": 478' '"lines": "478"'
expect_fail "kind l budget not a number" "LOOSENING l .*generated.lines missing or not a whole number"
fresh; rm "$T/docs/asm-budget.json"
expect_fail "kind l budget removed" "LOOSENING l docs/asm-budget.json:0 asm-budget.json removed"
fresh; subst "$T/docs/asm-budget.json" '"files": 4' '"files": 3'
expect_pass "kind l budget lowered" "TIGHTENED l docs/asm-budget.json:0 generated.files 4 -> 3"

fresh; subst "$T/docs/runtime-size-budget.json" '"text": 6083' '"text": 6100'
expect_fail "kind l runtime raised" "LOOSENING l docs/runtime-size-budget.json:.* lane dos16 text 6083 -> 6100"
stage L-100 l; sign_all; expect_pass "kind l runtime signed"
fresh; subst "$T/docs/runtime-size-budget.json" '"bss": 64' '"bss": 60'
expect_pass "kind l runtime lowered" "TIGHTENED l .*lane leon3-bare bss 64 -> 60"
fresh; subst "$T/docs/runtime-size-budget.json" '"leon3-bare"' '"leon3-other"'
expect_fail "kind l runtime lane removed" "LOOSENING l docs/runtime-size-budget.json:0 lane leon3-bare removed"
grep -q 'TIGHTENED l .*lane leon3-other text new budget 12992' "$WORK/out" || fail "kind l runtime new lane (no TIGHTENED)"
fresh; subst "$T/docs/runtime-size-budget.json" '"rodata": 164' '"rodata": -1'
expect_fail "kind l runtime negative" "LOOSENING l .*lane dos16 rodata missing or not a whole number"
fresh; subst "$T/docs/bench/assert-baseline.json" '"t_sha256": 13276' '"t_sha256": 13300'
expect_fail "kind l baseline raised" "LOOSENING l docs/bench/assert-baseline.json:0 text_size dos16 t_sha256 13276 -> 13300"
fresh; subst "$T/docs/bench/assert-baseline.json" '"t_json": 17030,' ''
expect_fail "kind l baseline row removed" "LOOSENING l .*text_size dos16 t_json removed"
fresh; subst "$T/docs/bench/assert-baseline.json" '"t_json": 17030' '"t_json": 17000'
expect_pass "kind l baseline lowered" "TIGHTENED l .*text_size dos16 t_json 17030 -> 17000"
fresh; subst "$T/docs/bench/assert-baseline.json" '"assert-baseline/3"' '"assert-baseline/4"'
expect_fail "kind l baseline new schema" "LOOSENING l docs/bench/assert-baseline.json:0 schema assert-baseline/3 -> assert-baseline/4"
stage L-100 l; sign_all; expect_pass "kind l baseline new schema signed"
fresh; subst "$T/docs/bench/obj-constants-baseline.json" '"ringbuf": 2152' '"ringbuf": 2200'
expect_fail "kind l objconst raised" "LOOSENING l docs/bench/obj-constants-baseline.json:0 text_size leon3-bare ringbuf 2152 -> 2200"
fresh; subst "$T/docs/bench/obj-constants-baseline.json" '"ringbuf": 2152' '"ringbuf": 2100'
expect_pass "kind l objconst lowered" "TIGHTENED l .*obj-constants-baseline.json:0 text_size leon3-bare ringbuf 2152 -> 2100"
fresh; subst "$T/docs/bench/obj-constants-baseline.json" '"obj-constants-baseline/2"' '"obj-constants-baseline/3"'
expect_fail "kind l objconst new schema" "LOOSENING l docs/bench/obj-constants-baseline.json:0 schema obj-constants-baseline/2 -> obj-constants-baseline/3"

# --- 3b. Review-found escapes (CP 8.11a DeepSeek review) ---
fresh; subst "$T/docs/v0.4.0/checkpoints/index.md" '| 1.1 | First card | - | - | - | done |' '| 1.1 | First card | - | - | - | todo |'
expect_fail "kind f row un-done" "LOOSENING f docs/v0.4.0/checkpoints/index.md:3 CP 1.1 no longer done"
fresh; subst "$T/docs/v0.4.0/checkpoints/M1.md" 'scripts/thing.sh --strict' 'scripts/thing.sh'
cat >>"$T/docs/v0.4.0/checkpoints/M0.md" <<'CARD'
### CP 1.1: Shadow copy

**Verify.**
```bash
set -euo pipefail
go test ./... || { echo "go test FAILED"; exit 1; }
scripts/thing.sh --strict
```
CARD
expect_fail "kind f duplicate card heading" "CP 1.1 card heading appears 2 times"
fresh; subst "$T/internal/gates/flags.go" 'var cflags = []string{"-fsanitize=address", "-Wall"}' 'var cflags = []string{} // was "-fsanitize=address", "-Wall"'
expect_fail "kind c flag kept only in a comment" 'flag "-Wall" removed'
fresh; rm "$T/core/t_a/tartarus.json"
expect_fail "kind e manifest removed" "LOOSENING e core/t_a/tartarus.json:0 manifest removed"
fresh; subst "$T/core/t_a/tartarus.json" '"memory": "no_alloc",' '"memory": "no_alloc",
  "quarantine_caps": {"max_shell_loc": 10},'
gitc "$T" commit -qam caps; release
subst "$T/core/t_a/tartarus.json" '"max_shell_loc": 10' '"max_shell_loc": 20'
expect_fail "kind e quarantine_caps raised" "LOOSENING e .*quarantine_caps.max_shell_loc 10 -> 20"
fresh; subst "$T/internal/gates/limits.go" 'CompileTimeout = 5 * time.Minute' 'CompileTimeout = 5 *
		time.Minute'
gitc "$T" commit -qam multiline; release
subst "$T/internal/gates/limits.go" '		time.Minute' '		time.Hour'
expect_fail "kind i multi-line constant" "LOOSENING i .*CompileTimeout 5 \\* time.Minute -> 5 \\* time.Hour"
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "unenforced"'
subst "$T/docs/misra/coverage.json" '  {
   "id": "Rule 2.2",' '  {
   "id": "Rule 1.1",
   "status": "enforced",
   "enforcing_rule_ids": ["T-A", "T-B"]
  },
  {
   "id": "Rule 2.2",'
expect_fail "kind a duplicate row" "Rule 1.1 duplicate row"
fresh; subst "$T/docs/misra/coverage.json" ',
  {
   "id": "Rule 2.2",
   "status": "partial",
   "enforcing_rule_ids": []
  }' ''
expect_fail "kind a row removed" "LOOSENING a docs/misra/coverage.json:0 Rule 2.2 row removed"
fresh; subst "$T/docs/misra/grp.json" '"match": "category=required"' '"match": "category=advisory"'
expect_fail "kind b rule removed" "LOOSENING b docs/misra/grp.json:0 rule category=required removed"

# --- 4. Ledger rules ---
# Unsigned entry fails.
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
stage L-100 a
expect_fail "unsigned entry" "UNSIGNED L-100"
# Tampered "what" and "paths" fail.
sign_all
python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/loosening-ledger.json"
d = json.load(open(p)); d["entries"][-1]["what"] = "something else"; json.dump(d, open(p, "w"), indent=2)
' "$T"
expect_fail "tampered what" "BAD SIGNATURE L-100"
fresh; printf 'func g(m *Manifest) bool { return m.Name == "t_q" }\n' >>"$T/internal/gates/keyed.go"
stage L-100 g; sign_all
python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/loosening-ledger.json"
d = json.load(open(p)); d["entries"][-1]["paths"].append("internal/gates/keyed.go:99 widened"); json.dump(d, open(p, "w"), indent=2)
' "$T"
expect_fail "tampered paths" "BAD SIGNATURE L-100"
# Wrong namespace and wrong key fail.
for variant in namespace key; do
    fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
    stage L-100 a
    python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/loosening-ledger.json"
e = json.load(open(p))["entries"][-1]
body = dict((k, v) for k, v in e.items() if k != "signature")
open(sys.argv[2], "wb").write((json.dumps(body, sort_keys=True, separators=(",", ":"), ensure_ascii=True) + "\n").encode())
' "$T" "$WORK/data"
    rm -f "$WORK/data.sig"
    if [ "$variant" = namespace ]; then
        ssh-keygen -q -Y sign -f "$WORK/key" -n other-namespace "$WORK/data" || fail "sign other namespace"
    else
        ssh-keygen -q -Y sign -f "$WORK/other" -n tartarus-loosening "$WORK/data" || fail "sign other key"
    fi
    python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/loosening-ledger.json"
d = json.load(open(p)); d["entries"][-1]["signature"] = open(sys.argv[2]).read(); json.dump(d, open(p, "w"), indent=2)
' "$T" "$WORK/data.sig"
    expect_fail "wrong $variant" "BAD SIGNATURE L-100"
done
# The signer key is pinned by the base: swapping docs/allowed_signers in the
# tree and signing with the new key fails (and is itself a kind k loosening).
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
printf 'andrew %s\n' "$(cut -d' ' -f1,2 "$WORK/other.pub")" >"$T/docs/allowed_signers"
stage L-100 a
"$SIGN" --all --root "$T" --key "$WORK/other" >/dev/null 2>&1 || fail "sign with other key"
expect_fail "swapped signer key" "BAD SIGNATURE L-100"
grep -q "LOOSENING k docs/allowed_signers:0 sha256=" "$WORK/out" || fail "swapped signer key is kind k"
# Expiry: by checkpoint done in index.md, by date; a future expiry passes.
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
stage L-100 a 1.1 2999-12-31; sign_all
expect_fail "expired by checkpoint" "EXPIRED L-100"
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
stage L-100 a 1.2 2000-01-01; sign_all
expect_fail "expired by date" "EXPIRED L-100"
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
stage L-100 a 1.2 2999-12-31; sign_all
expect_pass "not yet expired" "OK: no unsigned loosening"
# One item covers one site: an entry for one site does not cover a second
# identical site, nor a different site in the same file.
fresh; printf 'func a(m *Manifest) bool { return m.Name == "t_q" }\n' >>"$T/internal/gates/keyed.go"
stage L-100 g; sign_all
printf 'func a(m *Manifest) bool { return m.Name == "t_q" }\n' >>"$T/internal/gates/keyed.go"
expect_fail "second identical site" "LOOSENING g internal/gates/keyed.go:10"
fresh; printf 'func a(m *Manifest) bool { return m.Name == "t_q" }\n' >>"$T/internal/gates/keyed.go"
stage L-100 g; sign_all
printf 'func b(m *Manifest) bool { return m.Name == "t_r" }\n' >>"$T/internal/gates/keyed.go"
expect_fail "new site in a signed file" "LOOSENING g internal/gates/keyed.go:10"
# Kind must match: a signed kind-a entry with the same text does not cover g.
fresh; printf 'func a(m *Manifest) bool { return m.Name == "t_q" }\n' >>"$T/internal/gates/keyed.go"
stage L-100 g
python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/loosening-ledger.json"
d = json.load(open(p)); d["entries"][-1]["kind"] = "a"; json.dump(d, open(p, "w"), indent=2)
' "$T"
sign_all
expect_fail "kind mismatch" "LOOSENING g internal/gates/keyed.go:9"
# Malformed ledger entries fail.
fresh; python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/loosening-ledger.json"
d = json.load(open(p)); d["entries"].append({"id": "L-1", "kind": "z"}); json.dump(d, open(p, "w"), indent=2)
' "$T"
expect_fail "malformed entry" "BAD LEDGER"

# --- 5. sign-loosening refusals ---
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
stage L-100 a
cp "$T/docs/loosening-ledger.json" "$WORK/ledger.before"
set +e
"$SIGN" L-100 --root "$T" --key "$WORK/other" >"$WORK/out" 2>&1; rc=$?
set -e
[ "$rc" -eq 1 ] || fail "sign-loosening refuses a key not in allowed_signers (got $rc)"
grep -q "does not verify" "$WORK/out" || fail "sign-loosening wrong-key message"
cmp -s "$T/docs/loosening-ledger.json" "$WORK/ledger.before" || fail "sign-loosening wrote after a wrong-key signature"
python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/loosening-ledger.json"
d = json.load(open(p)); d["entries"][-1]["signature"] = "caf\u00e9"; json.dump(d, open(p, "w"), indent=2)
' "$T"
expect_fail "non-ASCII signature" "BAD SIGNATURE L-100"
fresh
set +e
"$SIGN" L-001 --root "$T" --key "$WORK/key" >"$WORK/out" 2>&1; rc=$?
[ "$rc" -eq 1 ] || fail "sign-loosening refuses a signed entry (got $rc)"
grep -q "already signed" "$WORK/out" || fail "sign-loosening already-signed message"
"$SIGN" L-404 --root "$T" --key "$WORK/key" >"$WORK/out" 2>&1; rc=$?
[ "$rc" -eq 1 ] || fail "sign-loosening unknown id (got $rc)"
"$SIGN" --root "$T" --key "$WORK/key" >"$WORK/out" 2>&1; rc=$?
[ "$rc" -eq 2 ] || fail "sign-loosening needs <id> or --all (got $rc)"
set -e
cp "$T/docs/loosening-ledger.json" "$WORK/ledger.before"
"$SIGN" --all --root "$T" --key "$WORK/key" >"$WORK/out" 2>&1 || fail "sign-loosening --all with nothing to sign"
grep -q "no unsigned entries" "$WORK/out" || fail "sign-loosening nothing-to-sign message"
cmp -s "$T/docs/loosening-ledger.json" "$WORK/ledger.before" || fail "sign-loosening rewrote an all-signed ledger"

# --- 5a. sign-loosening without --key finds the allowed_signers key (CP 8.21h) ---
# A temp HOME: the matching key in a subfolder, a non-matching one beside it.
no_key_material() { # <case>: neither public blob nor a private-key body line in $WORK/out
    for blob in "$(cut -d' ' -f2 "$WORK/key.pub")" "$(cut -d' ' -f2 "$WORK/other.pub")" \
        "$(sed -n 2p "$WORK/key")" "$(sed -n 2p "$WORK/other")"; do
        grep -qF -- "$blob" "$WORK/out" && fail "sign-loosening printed key material ($1)"
    done
    return 0
}
mkhome() { # <dir>
    rm -rf "$1"
    mkdir -p "$1/.ssh/github"
    chmod 700 "$1/.ssh" "$1/.ssh/github"
}
mkhome "$WORK/home"
cp -p "$WORK/key" "$WORK/home/.ssh/github/id_match" || fail "copy key"
cp -p "$WORK/key.pub" "$WORK/home/.ssh/github/id_match.pub" || fail "copy key.pub"
cp -p "$WORK/other" "$WORK/home/.ssh/id_ed25519" || fail "copy other"
cp -p "$WORK/other.pub" "$WORK/home/.ssh/id_ed25519.pub" || fail "copy other.pub"
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
stage L-100 a
HOME="$WORK/home" "$SIGN" --all --root "$T" >"$WORK/out" 2>&1 || fail "sign-loosening picks the allowed_signers key"
grep -q "signing with $WORK/home/.ssh/github/id_match " "$WORK/out" || fail "sign-loosening names the key it picked"
no_key_material "picked key"
expect_pass "signed with the picked key" "OK: no unsigned loosening"
# No matching key: stops, ledger unchanged.
mkhome "$WORK/home"
cp -p "$WORK/other" "$WORK/home/.ssh/id_ed25519" || fail "copy other"
cp -p "$WORK/other.pub" "$WORK/home/.ssh/id_ed25519.pub" || fail "copy other.pub"
fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
stage L-100 a
cp "$T/docs/loosening-ledger.json" "$WORK/ledger.before"
set +e
HOME="$WORK/home" "$SIGN" --all --root "$T" >"$WORK/out" 2>&1; rc=$?
set -e
[ "$rc" -eq 1 ] || fail "sign-loosening with no matching key exits 1 (got $rc)"
grep -q "no key under .* matches the andrew line .*pass --key" "$WORK/out" || fail "sign-loosening no-match message"
no_key_material "no match"
cmp -s "$T/docs/loosening-ledger.json" "$WORK/ledger.before" || fail "sign-loosening wrote without a key"
# Only the public half: says so.
cp -p "$WORK/key.pub" "$WORK/home/.ssh/github/agent.pub" || fail "copy key.pub"
set +e
HOME="$WORK/home" "$SIGN" --all --root "$T" >"$WORK/out" 2>&1; rc=$?
set -e
[ "$rc" -eq 1 ] || fail "sign-loosening with a public half only exits 1 (got $rc)"
grep -q "public half only: $WORK/home/.ssh/github/agent.pub" "$WORK/out" || fail "sign-loosening public-half message"
# Several matching keys: stops and lists them.
cmp -s "$T/docs/loosening-ledger.json" "$WORK/ledger.before" || fail "sign-loosening wrote with a public half only"
cp -p "$WORK/key" "$WORK/home/.ssh/github/agent" || fail "copy key"
cp -p "$WORK/key" "$WORK/home/.ssh/copy" || fail "copy key"
cp -p "$WORK/key.pub" "$WORK/home/.ssh/copy.pub" || fail "copy key.pub"
set +e
HOME="$WORK/home" "$SIGN" --all --root "$T" >"$WORK/out" 2>&1; rc=$?
set -e
[ "$rc" -eq 1 ] || fail "sign-loosening with several matching keys exits 1 (got $rc)"
grep -q "several keys under .*; pass --key" "$WORK/out" || fail "sign-loosening several-keys message"
grep -qF "$WORK/home/.ssh/copy" "$WORK/out" || fail "sign-loosening several-keys lists copy"
grep -qF "$WORK/home/.ssh/github/agent" "$WORK/out" || fail "sign-loosening several-keys lists agent"
cmp -s "$T/docs/loosening-ledger.json" "$WORK/ledger.before" || fail "sign-loosening wrote with several keys"
no_key_material "several keys"
# A certificate-authority line, or one limited to other namespaces, is no
# signing key: with both keys in HOME the plain andrew line still decides.
for opt in cert-authority 'namespaces="git,file"'; do
    mkhome "$WORK/home"
    cp -p "$WORK/key" "$WORK/home/.ssh/id_match" || fail "copy key"
    cp -p "$WORK/key.pub" "$WORK/home/.ssh/id_match.pub" || fail "copy key.pub"
    cp -p "$WORK/other" "$WORK/home/.ssh/id_other" || fail "copy other"
    cp -p "$WORK/other.pub" "$WORK/home/.ssh/id_other.pub" || fail "copy other.pub"
    fresh; subst "$T/docs/misra/coverage.json" '"status": "enforced"' '"status": "partial"'
    printf 'andrew %s %s\n' "$opt" "$(cut -d' ' -f1,2 "$WORK/other.pub")" >>"$T/docs/allowed_signers"
    stage L-100 a
    HOME="$WORK/home" "$SIGN" --all --root "$T" >"$WORK/out" 2>&1 || fail "sign-loosening skips an andrew $opt line"
    grep -q "signing with $WORK/home/.ssh/id_match " "$WORK/out" || fail "sign-loosening picked past $opt"
done

# --- 6. --json shape ---
fresh; stage L-100 j
"$CHECK" --root "$T" --json >"$WORK/out" 2>&1 && fail "json run with unsigned entry should exit 1"
python3 -I -c '
import json, sys
r = json.load(open(sys.argv[1]))
assert r["ok"] is False, r
assert r["added_ids"] == ["L-100"], r["added_ids"]
assert "UNSIGNED L-100" in r["problems"], r["problems"]
assert r["signers"]["source"] == "base", r["signers"]
' "$WORK/out" || fail "json shape"

fi
if [ "$PART" = sizes ]; then
# --- 7. Kind l: docs/core-size.json, the size of every core (CP 9.13g) ---
# The repository of this section: two cores with a table on main, and the
# branch work, whose commits the check walks.
SZ="$WORK/sizes"
cp -a "$B" "$SZ" || fail "copy for core sizes"
mkdir -p "$SZ/core/t_b" || fail "mkdir t_b"
subst "$SZ/core/t_a/tartarus.json" '"memory": "no_alloc",' '"memory": "no_alloc", "header": "t_a.h", "sources": ["t_a.c"], "tests": ["test_t_a.c"],'
sed 's/t_a/t_b/g' "$SZ/core/t_a/tartarus.json" >"$SZ/core/t_b/tartarus.json" || fail "t_b manifest"
for c in t_a t_b; do
    printf '#ifndef H\n#define H\nint %s(void);\n#endif\n' "$c" >"$SZ/core/$c/$c.h" || fail "$c.h"
    printf '#include "%s.h"\n/* why */\nint %s(void)\n{\n    return 1;\n}\n' "$c" "$c" >"$SZ/core/$c/$c.c" || fail "$c.c"
    printf 'int main(void) { return 0; }\n' >"$SZ/core/$c/test_$c.c" || fail "test_$c.c"
done
python3 -I -c '
import json, sys
row = {"text": 1000, "rodata": 100, "data": 20, "bss": 0}
core = lambda: {"code": "", "reason": "first", "lanes": {"dos16": dict(row), "leon3-bare": dict(row)}}
json.dump({"schema": 1, "doc": "d", "gate": "L4-size", "compilers": {"dos16": "wcc: V1", "leon3-bare": "gcc: 14"},
           "cores": {"t_a": core(), "t_b": core()}}, open(sys.argv[1], "w"), indent=1)
' "$SZ/docs/core-size.json" || fail "write core-size.json"

# table <path>=<json value> ...: set (or with no value delete) fields of the
# table; a row is given as text/rodata/data/bss.
table() {
    python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/core-size.json"
t = json.load(open(p))
for arg in sys.argv[2:]:
    path, _, value = arg.partition("=")
    keys = path.split(".")
    at = t
    for k in keys[:-1]:
        at = at.setdefault(k, {})
    if value == "":
        del at[keys[-1]]
    elif value.count("/") == 3:
        at[keys[-1]] = dict(zip(("text", "rodata", "data", "bss"), map(int, value.split("/"))))
    else:
        at[keys[-1]] = json.loads(value)
json.dump(t, open(p, "w"), indent=1)
' "$T" "$@" || fail "table $*"
}
# recode <core> ...: write the digest of the core as it is now into the table.
recode() {
    "$CHECK" --root "$T" >"$WORK/recode" 2>&1 || true
    for recode_core in "$@"; do
        recode_new=$(sed -n "s/^BAD TABLE docs\/core-size.json: $recode_core: .*, its files give \([0-9a-f]\{64\}\)$/\1/p" "$WORK/recode")
        [ -n "$recode_new" ] || { cp "$WORK/recode" "$WORK/out"; fail "recode $recode_core"; }
        table "cores.$recode_core.code=\"$recode_new\""
    done
}
grown() { # <core> <return value>: change the core's code
    subst "$T/core/$1/$1.c" 'return 1;' "return $2;"
}
fresh_sizes() {
    rm -rf "$WORK/t"
    cp -R "$SZ" "$WORK/t" || fail "copy sizes fixture"
    T="$WORK/t"
}
keep() { # commit what is there
    { gitc "$T" add -A && gitc "$T" commit -qm "$1"; } || fail "commit $1"
}
# entry <id> <causes json> [<detail to leave out>]: sign one kind l entry over
# every open finding.
entry() {
    stage "$1" l
    python3 -I -c '
import json, sys
p, rid, causes, drop = sys.argv[1] + "/docs/loosening-ledger.json", sys.argv[2], json.loads(sys.argv[3]), sys.argv[4]
d = json.load(open(p))
for e in d["entries"]:
    if e["id"] == rid:
        if causes is not None:
            e["causes"] = causes
        if drop:
            n = len(e["paths"])
            e["paths"] = [x for x in e["paths"] if drop not in x]
            assert len(e["paths"]) == n - 1, (n, e["paths"])
json.dump(d, open(p, "w"), indent=2)
' "$T" "$1" "$2" "${3:-}" || fail "entry $1"
    sign_all
}
T="$SZ"
recode t_a t_b
expect_pass "core sizes: a first table" "TIGHTENED l docs/core-size.json:0 core-size.json new, 2 cores, 4 rows"
{ gitc "$T" add -A && gitc "$T" commit -qm sizes; } || fail "commit sizes"
gitc "$T" checkout -q -B work || fail "branch work"
fresh_sizes; expect_pass "core sizes unchanged" "(1 covered by 1 signed"

# Growth without new code asks for a signature, section by section.
fresh_sizes; table cores.t_a.lanes.dos16=1001/101/21/1 'cores.t_a.reason="another"'
expect_fail "core size grew, same code" "LOOSENING l docs/core-size.json:[0-9]* core size t_a dos16 text 1000 -> 1001, code [0-9a-f]* unchanged"
for x in "rodata 100 -> 101" "data 20 -> 21" "bss 0 -> 1"; do
    grep -q "LOOSENING l .* core size t_a dos16 $x, code" "$WORK/out" || fail "core size $x"
done
entry L-100 null; expect_pass "core size growth signed" "(5 covered by 2 signed"
fresh_sizes; subst "$T/core/t_a/t_a.c" '/* why */' '/* because */
'; subst "$T/core/t_a/test_t_a.c" 'return 0' 'return 1'
table cores.t_a.lanes.dos16=1001/100/20/0 'cores.t_a.reason="a comment"'
expect_fail "core size: a comment is no new code" "LOOSENING l .* core size t_a dos16 text 1000 -> 1001"
fresh_sizes; table cores.t_a.lanes.dos16=990/101/20/0
expect_fail "core size: a smaller sum hides nothing" "LOOSENING l .* core size t_a dos16 rodata 100 -> 101"
fresh_sizes; table cores.t_a.lanes.dos16=990/100/20/0
expect_pass "core size shrank" "TIGHTENED l .* core size t_a dos16 1000/100/20/0 -> 990/100/20/0"

# New code and a reason of its own: no signature.
fresh_sizes; grown t_a 2; table cores.t_a.lanes.dos16=1100/100/20/0 'cores.t_a.reason="returns two"'
expect_fail "core size: old digest" "BAD TABLE docs/core-size.json: t_a: code [0-9a-f]* is recorded, its files give"
recode t_a; expect_pass "core size: new code with a reason" "(1 covered by 1 signed"
table 'cores.t_a.reason="first"'
expect_fail "core size: the old reason" "BAD TABLE docs/core-size.json: t_a: grew with new code and gives no reason of its own"
keep "the old reason"
expect_fail "core size: the old reason, committed" "BAD TABLE docs/core-size.json: t_a: grew with new code and gives no reason of its own"
table 'cores.t_a.reason="  "'
expect_fail "core size: no reason" "BAD TABLE docs/core-size.json: t_a: no reason"
fresh_sizes; table cores.t_a.lanes.dos16=1100/100/20/0 'cores.t_a.reason="invented"' 'cores.t_a.code="'"$(printf '%064d' 7)"'"'
expect_fail "core size: a digest nobody computed" "BAD TABLE docs/core-size.json: t_a: code 0*7 is recorded, its files give"

# The commits of the branch count: neither a detour nor many steps hide growth.
fresh_sizes; grown t_a 2; table cores.t_a.lanes.dos16=1100/100/20/0 'cores.t_a.reason="two"'; recode t_a; keep there
subst "$T/core/t_a/t_a.c" 'return 2;' 'return 1;'; table 'cores.t_a.reason="and back"'; recode t_a
expect_fail "core size: new code and back" "LOOSENING l .* core size t_a dos16 text 1000 -> 1100"
fresh_sizes; table cores.t_a.lanes.dos16=1020/100/20/0; keep one; table cores.t_a.lanes.dos16=1040/100/20/0; keep two
expect_fail "core size: in steps" "LOOSENING l .* core size t_a dos16 text 1000 -> 1040"
fresh_sizes; table cores.t_a.lanes.dos16=
expect_fail "core size: row removed" "LOOSENING l docs/core-size.json:0 core size t_a dos16 removed"
keep gone; table cores.t_a.lanes.dos16=1100/100/20/0
expect_fail "core size: back and larger" "LOOSENING l .* core size t_a dos16 text 1000 -> 1100"
table cores.t_a.lanes.dos16=1000/100/20/0; expect_pass "core size: back as it was" "(1 covered by 1 signed"
fresh_sizes; table cores.t_a=
expect_fail "core size: core left out" "BAD TABLE docs/core-size.json: t_a: no entry for the core"
grep -q "LOOSENING l docs/core-size.json:0 core size t_a leon3-bare removed" "$WORK/out" || fail "core size: rows of the core left out"
fresh_sizes; table cores.t_a=; rm -r "$T/core/t_a" || fail "rm t_a"
stage L-100 e; sign_all; expect_pass "core size: a core that is gone" "OK: no unsigned loosening"

# A step of the branch owes what it owes, whatever comes after it.
fresh_sizes; table cores.t_a.lanes.dos16=1020/100/20/0; keep "unsigned growth"
grown t_a 2; table cores.t_a.lanes.dos16=1021/100/20/0 'cores.t_a.reason="two"'; recode t_a
expect_fail "core size: growth before new code" "LOOSENING l .* core size t_a dos16 text 1000 -> 1020"
fresh_sizes; table cores.t_a.lanes.dos16=1090/100/20/0 'cores.t_a.code="'"$(printf '%064d' 7)"'"'; keep "an invented digest"
table 'compilers.dos16="wcc: V2"' cores.t_a.lanes.dos16=1100/100/20/0; recode t_a
expect_fail "core size: an invented digest in a commit" "LOOSENING l .* core size t_a dos16 text 1000 -> 1090"
fresh_sizes; cp "$T/docs/core-size.json" "$WORK/table"; echo broken >"$T/docs/core-size.json"; keep "a broken table"
cp "$WORK/table" "$T/docs/core-size.json"; table cores.t_a.lanes.dos16=1100/100/20/0
expect_fail "core size: growth behind a broken table" "LOOSENING l .* core size t_a dos16 text 1000 -> 1100"
table cores.t_a.lanes.dos16=1000/100/20/0; expect_pass "core size: a broken table put right" "(1 covered by 1 signed"
fresh_sizes; grown t_a 2; table cores.t_a.lanes.dos16=1100/100/20/0 'cores.t_a.reason="two"'; recode t_a
subst "$T/core/t_a/t_a.c" 'return 2;' 'return 1;'; keep "the table first"; subst "$T/core/t_a/t_a.c" 'return 1;' 'return 2;'
expect_pass "core size: the table committed before its code" "(1 covered by 1 signed"
fresh_sizes; grown t_a 2; table cores.t_a.lanes.dos16=1300/100/20/0; recode t_a; keep "the old reason"
subst "$T/core/t_a/t_a.c" 'return 2;' 'return 3;'; recode t_a
expect_fail "core size: the old reason, two codes ago" "BAD TABLE docs/core-size.json: t_a: grew with new code and gives no reason of its own"
fresh_sizes; table 'cores.t_a.reason="\u200b"'
expect_fail "core size: a reason nobody can see" "BAD TABLE docs/core-size.json: t_a: no reason"
fresh_sizes; echo docs/core-size.json >"$T/.gitignore"; gitc "$T" rm -q --cached docs/core-size.json || fail "rm --cached"
expect_fail "core size: a table git does not see" "BAD TABLE docs/core-size.json: git ignores it"
# Growth that a later commit takes back owes nothing, whatever comes then (CP
# 9.13i; Andrew, 2026-12-23); what is not taken back, or only elsewhere, does.
fresh_sizes; table cores.t_a.lanes.dos16=1100/110/20/0; keep "a wrong size"
table cores.t_a.lanes.dos16=1000/100/20/0; keep "put right"
grown t_a 2; table cores.t_a.lanes.dos16=1200/100/20/0 'cores.t_a.reason="two"'; recode t_a
expect_pass "core size: put right, then new code" "(1 covered by 1 signed"
keep "new code"; expect_pass "core size: put right, then new code, committed" "(1 covered by 1 signed"
fresh_sizes; table cores.t_a.lanes.dos16=1100/110/20/0; keep "a wrong size"
table cores.t_a.lanes.dos16=1000/110/20/0; keep "half of it put right"
grown t_a 2; table cores.t_a.lanes.dos16=1200/110/20/0 'cores.t_a.reason="two"'; recode t_a
expect_fail "core size: half of it put right" "LOOSENING l .* core size t_a dos16 rodata 100 -> 110"
grep -q "LOOSENING l .* core size t_a dos16 text" "$WORK/out" && fail "core size: the half that was put right"
fresh_sizes; table cores.t_a.lanes.dos16=900/110/20/0; keep "less text, more rodata"
table cores.t_a.lanes.dos16=1000/100/20/0; keep "put right"
grown t_a 2; table 'cores.t_a.reason="two"'; recode t_a
expect_pass "core size: the row from before" "(1 covered by 1 signed"
fresh_sizes; grown t_a 2; table cores.t_a.lanes.dos16=1100/100/20/0 'cores.t_a.reason="two"'; recode t_a; keep "new code"
table cores.t_a.lanes.dos16=900/100/20/0; keep smaller; table cores.t_a.lanes.dos16=1100/100/20/0
expect_fail "core size: smaller, and as large as before" "LOOSENING l .* core size t_a dos16 text 900 -> 1100"
fresh_sizes; table cores.t_a.lanes.dos16=1100/100/20/0; keep "a wrong size"
grown t_a 2; table cores.t_a.lanes.dos16=1000/100/20/0 'cores.t_a.reason="two"'; recode t_a
expect_fail "core size: smaller, but with other code" "LOOSENING l .* core size t_a dos16 text 1000 -> 1100"
# Put right on a side branch only: the work that goes on beside it still owes it.
fresh_sizes; table cores.t_a.lanes.dos16=1100/100/20/0; keep "a wrong size"
gitc "$T" checkout -q -b side; table cores.t_a.lanes.dos16=1000/100/20/0; keep "put right beside it"
expect_pass "core size: put right on the side branch" "(1 covered by 1 signed"
gitc "$T" checkout -q work; grown t_a 2; table 'cores.t_a.reason="two"'; recode t_a; keep "new code"
gitc "$T" merge -q -s ours -m merged side || fail "merge side"
expect_fail "core size: put right only on a side branch" "LOOSENING l .* core size t_a dos16 text 1000 -> 1100"
fresh_sizes; gitc "$T" checkout -q -b side; grown t_b 2; table 'cores.t_b.reason="two"'; recode t_b; keep "work beside it"
gitc "$T" checkout -q work; table cores.t_a.lanes.dos16=1100/100/20/0; keep "a wrong size"
gitc "$T" merge -q -m merged side >/dev/null || fail "merge side"
expect_fail "core size: a side branch that never had it" "LOOSENING l .* core size t_a dos16 text 1000 -> 1100"
grown t_a 2; table cores.t_a.lanes.dos16=1100/100/20/0 'cores.t_a.reason="two"'; recode t_a; keep "new code"
expect_fail "core size: the same, after new code" "LOOSENING l .* core size t_a dos16 text 1000 -> 1100"
# What is again as it was at the base owes nothing.
fresh_sizes; table 'compilers.dos16="wcc: V2"' cores.t_a.lanes.dos16=1100/100/20/0 cores.t_a.lanes.leon3-bare=1100/100/20/0; keep mistake
gitc "$T" revert --no-edit HEAD >/dev/null || fail "revert"
expect_pass "core size: a mistake taken back" "(1 covered by 1 signed"
grown t_b 2; table cores.t_b.lanes.dos16=1100/100/20/0 'cores.t_b.reason="two"'; recode t_b
expect_pass "core size: ordinary work after it" "(1 covered by 1 signed"
fresh_sizes; { mv "$T/docs/core-size.json" "$T/docs/rows.json" && ln -s rows.json "$T/docs/core-size.json"; } || fail "link"
expect_fail "core size: a link for a table" "BAD TABLE docs/core-size.json: a symbolic link"
# The one DOS row: new code may need 32 bits, the same code may not.
fresh_sizes; table compilers.dos32='"wcc386: V1"' cores.t_a.lanes.dos16= cores.t_a.lanes.dos32=1500/100/20/0
expect_fail "core size: dos32 for dos16, same code" "LOOSENING l docs/core-size.json:0 core size t_a dos16 removed"
grown t_a 2; table 'cores.t_a.reason="needs 32 bits"'; recode t_a
expect_pass "core size: new code needs dos32" "(1 covered by 1 signed"
keep "dos32"; subst "$T/core/t_a/t_a.c" 'return 2;' 'return 1;'; table 'cores.t_a.reason="and back"'; recode t_a
expect_fail "core size: the old code stays in dos32" "LOOSENING l docs/core-size.json:0 core size t_a dos16 removed"

# Forms that say nothing or two things at once.
fresh_sizes; rm "$T/docs/core-size.json"
expect_fail "core size table removed" "LOOSENING l docs/core-size.json:0 core-size.json removed"
for x in '"text": 1000|"text": -1' '"text": 1000|"text": 1000.0' '"text": 1000|"text": true' '"text": 1000|"text": 1, "text": 1000' \
    '"text": 1000,|' '"schema": 1|"schema": 2' '"gate": "L4-size"|"gate": "L4-other"' '"wcc: V1"|""' '"compilers"|"compiler"' '"cores": {|"cores": ['; do
    fresh_sizes
    python3 -I -c '
import sys
p, x = sys.argv[1] + "/docs/core-size.json", sys.argv[2]
old, new = x.split("|")
s = open(p).read()
assert old in s, old
open(p, "w").write(s.replace(old, new, 1))
' "$T" "$x" || fail "core size edit $x"
    expect_fail "core size table with $x" "BAD TABLE docs/core-size.json: "
done

# A new compiler: one entry for its line and every changed row, with a cause
# for each row that grew by more than 5%.
v2() {
    fresh_sizes
    table 'compilers.dos16="wcc: V2"' cores.t_a.lanes.dos16=1060/100/19/0 cores.t_b.lanes.dos16=990/100/20/0
}
v2; expect_fail "new compiler" "LOOSENING l docs/core-size.json:[0-9]* core size compiler dos16 wcc: V1 -> wcc: V2"
grep -q "LOOSENING l .* core size t_a dos16 1000/100/20/0 -> 1060/100/19/0" "$WORK/out" || fail "new compiler: t_a listed"
grep -q "LOOSENING l .* core size t_b dos16 1000/100/20/0 -> 990/100/20/0" "$WORK/out" || fail "new compiler: t_b listed"
[ "$(grep -c '^LOOSENING' "$WORK/out")" -eq 3 ] || fail "new compiler: exactly three findings"
entry L-100 null; expect_fail "new compiler: no cause" "REFUSED L-100: no cause for t_a dos16, which grew by more than 5%"
v2; entry L-100 '{"t_b dos16": "smaller loops"}'; expect_fail "new compiler: cause of another row" "REFUSED L-100: no cause for t_a dos16"
v2; entry L-100 '{"t_a dos16": "unrolls the copy loop"}'; expect_pass "new compiler signed once" "(4 covered by 2 signed"
subst "$T/docs/loosening-ledger.json" 'unrolls the copy loop' 'nobody knows'
expect_fail "new compiler: the cause is signed" "BAD SIGNATURE L-100"
v2; entry L-100 '{"t_a dos16": "c"}' "t_b dos16"; expect_fail "new compiler: a row left out" "REFUSED L-100: leaves out core size t_b dos16 1000/100/20/0 -> 990/100/20/0"
grep -q "LOOSENING l .* core size t_a dos16" "$WORK/out" || fail "new compiler: a part covers nothing"
entry L-101 '{"t_a dos16": "c"}' "t_a dos16"; expect_fail "new compiler: two entries" "REFUSED L-101: leaves out core size t_a dos16"
v2; stage L-100 l
python3 -I -c '
import json, sys
p = sys.argv[1] + "/docs/loosening-ledger.json"
d = json.load(open(p))
d["entries"][-1]["causes"] = {"t_a dos16": " "}
json.dump(d, open(p, "w"), indent=2)
' "$T" || fail "blank cause"
"$SIGN" --all --root "$T" --key "$WORK/key" >"$WORK/out" 2>&1 && fail "a blank cause was signed"
grep -q "causes" "$WORK/out" || fail "blank cause: the signer says why"
expect_fail "new compiler: a blank cause" "BAD LEDGER L-100: causes"
for x in "1050/100/20/0|" "1051/100/20/0|t_a dos16" "1000/100/20/1|t_a dos16" "900/106/20/0|t_a dos16"; do
    fresh_sizes; table 'compilers.dos16="wcc: V2"' "cores.t_a.lanes.dos16=${x%%|*}"; entry L-100 null
    if [ -z "${x#*|}" ]; then
        expect_pass "new compiler: 5% needs no cause" "OK: no unsigned loosening"
    else
        expect_fail "new compiler: ${x%%|*} needs a cause" "REFUSED L-100: no cause for ${x#*|}"
    fi
done
# Once signed it stays signed, and ordinary work goes on without a signature.
v2; entry L-100 '{"t_a dos16": "c"}'; keep "new compiler"
expect_pass "new compiler committed" "(4 covered by 2 signed"
grown t_a 2; table cores.t_a.lanes.dos16=1200/100/19/0 'cores.t_a.reason="two"'; recode t_a
expect_pass "growth of a changed core after a new compiler" "(4 covered by 2 signed"
# Growth from before the new compiler does not go under in its entry.
fresh_sizes; table cores.t_b.lanes.dos16=1010/100/20/0; keep "unsigned growth"
table 'compilers.dos16="wcc: V2"'; entry L-100 null "t_b dos16 text"
expect_fail "growth before a new compiler" "LOOSENING l .* core size t_b dos16 text 1000 -> 1010"
# Nor does a row, or a whole lane, that was left out while the compiler changed.
fresh_sizes; table cores.t_a.lanes.dos16=; keep "row left out"; table 'compilers.dos16="wcc: V2"'; keep "new compiler"
table cores.t_a.lanes.dos16=1010/100/20/0
expect_fail "a row back after a new compiler" "LOOSENING l .* core size t_a dos16 1000/100/20/0 -> 1010/100/20/0"
fresh_sizes; table cores.t_a.lanes.dos16= cores.t_b.lanes.dos16= compilers.dos16=; keep "lane left out"
table 'compilers.dos16="wcc: V2"' cores.t_a.lanes.dos16=1010/100/20/0 cores.t_b.lanes.dos16=1000/100/20/0
expect_fail "a lane back with a new compiler" "LOOSENING l .* core size compiler dos16 wcc: V1 -> wcc: V2"
grep -q "LOOSENING l .* core size t_a dos16 1000/100/20/0 -> 1010/100/20/0" "$WORK/out" || fail "a lane back: t_a"
# A side branch that still has the old compiler makes no second change of it.
fresh_sizes; grown t_b 2; table 'cores.t_b.reason="two"'; recode t_b; gitc "$T" checkout -q -b side; keep side
gitc "$T" checkout -q work; table 'compilers.dos16="wcc: V2"'; entry L-100 null; keep "new compiler"
gitc "$T" merge -q -m merged side >/dev/null || fail "merge side"
expect_pass "new compiler and a side branch" "(2 covered by 2 signed"
# Nor does it when the new compiler comes to the branch that changed the core.
fresh_sizes; gitc "$T" checkout -q -b tools; table 'compilers.dos16="wcc: V2"' cores.t_b.lanes.dos16=1010/100/20/0; entry L-100 null; keep "new compiler"
gitc "$T" checkout -q work; grown t_a 2; table cores.t_a.lanes.leon3-bare=1100/100/20/0 'cores.t_a.reason="two"'; recode t_a; keep "changed core"
gitc "$T" merge -q -m merged tools || fail "merge tools"
expect_pass "a side branch with the new compiler" "(3 covered by 2 signed"
table cores.t_b.lanes.dos16=1011/100/20/0
expect_fail "growth after the merge" "LOOSENING l .* core size t_b dos16 text 1010 -> 1011"
# A new compiler that comes by a line of history without the base's rows.
fresh_sizes; table 'compilers.dos16="wcc: V2"' cores.t_a.lanes.dos16=1300/100/20/0; cp "$T/docs/core-size.json" "$WORK/table"
gitc "$T" checkout -q -f work; gitc "$T" checkout -q -b old main~1; cp "$WORK/table" "$T/docs/core-size.json"
cp -R "$SZ/core" "$T/" || fail "copy core"; keep "a table of its own"
gitc "$T" checkout -q work; gitc "$T" merge -q -s ours --no-commit old >/dev/null || fail "merge old"
cp "$WORK/table" "$T/docs/core-size.json"; keep merged
expect_fail "new compiler from an old branch" "LOOSENING l .* core size compiler dos16 wcc: V1 -> wcc: V2"
grep -q "LOOSENING l .* core size t_a dos16 1000/100/20/0 -> 1300/100/20/0" "$WORK/out" || fail "new compiler from an old branch: t_a"
# Nor do the base's own code by way of other code, and growth a commit later.
fresh_sizes; grown t_a 2; table 'compilers.dos16="wcc: V2"' 'cores.t_a.reason="two"'; recode t_a; keep "new code and compiler"
subst "$T/core/t_a/t_a.c" 'return 2;' 'return 1;'; table 'cores.t_a.reason="and back"' cores.t_a.lanes.dos16=1300/100/20/0; recode t_a
expect_fail "new compiler and back to the old code" "LOOSENING l .* core size t_a dos16 1000/100/20/0 -> 1300/100/20/0"
fresh_sizes; table 'compilers.dos16="wcc: V2"'; entry L-100 null; keep "only the version"
table cores.t_a.lanes.dos16=1300/100/20/0; entry L-101 null
expect_fail "growth a commit after the new compiler" "REFUSED L-101: no cause for t_a dos16"
# Where main has no table yet, the branch's first one is what the rest is held to.
fresh_sizes; cp "$T/docs/core-size.json" "$WORK/table"; gitc "$T" checkout -q -B main main~1; gitc "$T" checkout -q -B work
cp "$WORK/table" "$T/docs/core-size.json"; cp -R "$SZ/core" "$T/" || fail "copy core"; keep "first table"
grown t_a 2; table 'compilers.dos16="wcc: V2"' 'cores.t_a.reason="two"'; recode t_a; keep "new code and compiler"
subst "$T/core/t_a/t_a.c" 'return 2;' 'return 1;'; table 'cores.t_a.reason="and back"' cores.t_a.lanes.dos16=1300/100/20/0; recode t_a
expect_fail "no table on main: new compiler and back to the old code" "LOOSENING l .* core size t_a dos16 1000/100/20/0 -> 1300/100/20/0"
# Two compilers are two entries, also in one commit.
fresh_sizes; table 'compilers.dos16="wcc: V2"' cores.t_a.lanes.dos16=1010/100/20/0; entry L-100 null
table 'compilers.leon3-bare="gcc: 15"' cores.t_a.lanes.leon3-bare=1010/100/20/0; entry L-101 null
expect_pass "two new compilers, two entries" "(5 covered by 3 signed"

fi
if [ "$PART" = guard ]; then
# --- 9. The scripts that close a card, and what a card is checked with (CP 9.19a) ---
# A base that has them: the guard reads what a change of the last release says.
fresh
mkdir -p "$T/scripts" "$T/internal/e2e" "$T/core/t_b" "$T/testdata/negative/01_bad" "$T/docs/v0.4.1/checkpoints" || fail "mkdir guard base"
for s in checkpoint-close card-verify trailing-verify drift-check report-figures; do
    printf '#!/bin/sh\n# %s\nrun_the_checks || exit 1\nscripts/strictness-check.sh --root .\necho closed\n' "$s" >"$T/scripts/$s.sh"
done
printf 'def judge(stamp):\n    return stamp == "pass"\n' >"$T/scripts/closelib.py"
printf '#!/bin/sh\nset -eu\nmake image\n' >"$T/scripts/other.sh"
# shellcheck disable=SC2016 # the text of a script
printf '#!/bin/bash\nbad=0\nmake test || bad=1\n[ -s log ] || { echo no log; exit 1; }\nexit "$bad"\n' >"$T/scripts/test-other.sh"
cat >"$T/Makefile" <<'EOT'
IMAGE ?= tartarus:dev
CORES := t_a t_b

.PHONY: verify-run dogfood
# A comment about verify-run.
verify-run: dogfood
	./bin/tartarus check core/t_a
	go test ./...

dogfood:
	for s in t_a t_b; do ./bin/tartarus verify $$s || exit 1; done
EOT
cat >"$T/internal/e2e/affected.json" <<'EOT'
{"schema": "e2e-affected/2", "rules": [
  {"paths": ["scripts/**"], "except": ["scripts/other.sh"], "all": true},
  {"paths": ["core/**"], "tests": ["TestA", "TestB"]}
]}
EOT
cat >"$T/core/t_b/tartarus.json" <<'EOT'
{
  "name": "t_b",
  "concurrency": "concurrent",
  "sources": ["t_b.c", "t_b_dos.c"],
  "source_when": {"t_b_dos.c": {"asm_arch": "dos16|dos32"}},
  "tests": ["test_t_b.c", "test_t_b_two.c"],
  "formal_harnesses": ["formal_b.c", "formal_b_two.c"],
  "deps": ["t_a"],
  "cbmc_unwind": 12,
  "spill": {"workload": "spill_t_b.c", "deps": ["../t_a"]},
  "bench_oracle": {"workload": "add", "min_throughput_ratio": 1.0}
}
EOT
printf 'package gates\n\nfunc TestKept(t *testing.T) {}\n\nfunc TestTwo(t *testing.T) {}\n' >"$T/internal/gates/two_test.go"
printf 'int x;\n' >"$T/testdata/negative/01_bad/bad.c"
cat >"$T/docs/v0.4.1/checkpoints/index.md" <<'EOT'
| Status | ID | Title |
| :- | :- | :- |
| done | [1.1](M1.md#cp-11) | A card with a `|` in its title |
| todo | [1.2](M1.md#cp-12) | Second card |
EOT
cat >"$T/docs/v0.4.1/checkpoints/M1.md" <<'EOT'
### CP 1.1: A card of the next plan

**Verify.**
```bash
scripts/next.sh --strict
```
EOT
release
rm -rf "$WORK/guard"; cp -R "$T" "$WORK/guard" || fail "copy guard base"
planted() {
    { rm -rf "$WORK/t" && cp -R "$WORK/guard" "$WORK/t"; } || fail "copy of the guard base"
    T="$WORK/t"
}
step_commit() { { gitc "$T" add -A && gitc "$T" commit -qm "$1"; } || fail "commit $1"; }
planted; expect_pass "the guard's own base" "OK: no unsigned loosening"

# Any line of a script that closes a card, also far from the word "strictness".
for s in checkpoint-close.sh card-verify.sh trailing-verify.sh drift-check.sh report-figures.sh; do
    planted; subst "$T/scripts/$s" 'run_the_checks || exit 1' 'if false; then run_the_checks || exit 1; fi'
    expect_fail "kind k $s" "LOOSENING k scripts/$s:0 sha256="
done
stage L-100 k; sign_all; expect_pass "kind k a closing script, signed"
printf '# tamper\n' >>"$T/scripts/report-figures.sh"
expect_fail "kind k a closing script changed after signing" "LOOSENING k scripts/report-figures.sh:0 sha256="
planted; subst "$T/scripts/closelib.py" 'stamp == "pass"' 'True'
expect_fail "kind k closelib.py" "LOOSENING k scripts/closelib.py:0 sha256="
planted; rm "$T/scripts/card-verify.sh"
expect_fail "kind k card-verify.sh deleted" "LOOSENING k scripts/card-verify.sh:0 deleted"

# The Makefile, target by target.
planted; subst "$T/Makefile" '	go test ./...
' ''
expect_fail "kind k a step out of a target" "LOOSENING k Makefile:6 target verify-run sha256="
stage L-100 k; sign_all; expect_pass "kind k a step out of a target, signed"
planted; subst "$T/Makefile" '	go test ./...' '	-go test ./...'
expect_fail "kind k a step whose exit code is dropped" "LOOSENING k Makefile:6 target verify-run sha256="
planted; subst "$T/Makefile" 'verify-run: dogfood' 'verify-run:'
expect_fail "kind k a prerequisite less" "LOOSENING k Makefile:6 target verify-run sha256="
planted; subst "$T/Makefile" 'verify-run: dogfood' 'verify-run: dogfood t_x'
printf '\nt_x:\n\tgit checkout main -- internal\n' >>"$T/Makefile"
expect_fail "kind k a new target in front of an old one" "LOOSENING k Makefile:6 target verify-run sha256="
planted; subst "$T/Makefile" 'in t_a t_b;' 'in t_a;'
expect_fail "kind k a core out of a list" "LOOSENING k Makefile:10 target dogfood sha256="
planted; subst "$T/Makefile" 'CORES := t_a t_b' 'CORES := t_a'
expect_fail "kind k a variable" "LOOSENING k Makefile:0 outside the targets sha256="
planted
# shellcheck disable=SC2016 # the text of a Makefile
subst "$T/Makefile" 'dogfood:
	for s in t_a t_b; do ./bin/tartarus verify $$s || exit 1; done
' ''
expect_fail "kind k a target that is gone" "LOOSENING k Makefile:0 target dogfood removed"
planted; printf 'verify-run:\n\t@true\n' >>"$T/Makefile"
expect_fail "kind k a second rule for a target" "LOOSENING k Makefile:6 target verify-run sha256="
planted; printf 'include other.mk\n' >>"$T/Makefile"
expect_fail "kind k an include" "LOOSENING k Makefile:0 outside the targets sha256="
planted; rm "$T/Makefile"
expect_fail "kind k no Makefile" "LOOSENING k Makefile:0 target verify-run removed"
planted; subst "$T/Makefile" 'in t_a t_b;' 'in t_a t_b t_c;'
subst "$T/Makefile" 'CORES := t_a t_b' 'CORES := t_a t_b t_c'
subst "$T/Makefile" '# A comment about verify-run.' '# Another comment.'
subst "$T/Makefile" '.PHONY: verify-run dogfood' '.PHONY: verify-run dogfood extra'
printf '\nextra:\n\techo more\n' >>"$T/Makefile"
expect_pass "a core more, a target more, a comment" "OK: no unsigned loosening"

# Which tests a change selects.
A=internal/e2e/affected.json
planted; subst "$T/$A" '"TestA", "TestB"' '"TestA"'
expect_fail "kind k a test out of a rule" "LOOSENING k $A:0 [0-9]* path(s) select fewer tests, .* the first core/t_a/tartarus.json: TestB"
stage L-100 k; sign_all; expect_pass "kind k a test out of a rule, signed"
planted; subst "$T/$A" '"all": true' '"tests": ["TestA"]'
expect_fail "kind k no whole suite any more" "LOOSENING k $A:0 .*select fewer tests, .*: the whole suite"
planted; subst "$T/$A" '{"paths": ["core/**"]' '{"paths": ["Makefile"], "tests": []}, {"paths": ["core/**"]'
expect_fail "kind k a rule for a path that had none" "LOOSENING k $A:0 1 path(s) select fewer tests, .* the first Makefile: the whole suite"
planted; subst "$T/$A" '"except": ["scripts/other.sh"]' '"except": ["scripts/**"]'
subst "$T/$A" '{"paths": ["core/**"]' '{"paths": ["scripts/**"], "tests": ["TestA"]}, {"paths": ["core/**"]'
expect_fail "kind k a wider except" "LOOSENING k $A:0 .*select fewer tests"
planted; printf '{' >"$T/$A"
expect_fail "kind k affected.json unreadable" "LOOSENING k $A:0 removed or unparseable"
planted; subst "$T/$A" '"TestA", "TestB"' '"TestA", "TestB", "TestC"'
expect_pass "a test more in a rule" "OK: no unsigned loosening"

# A line in any other script that drops an exit code.
for line in 'make test || true' 'make test || :' 'make test || echo no' 'make test || echo no >&2' '(make test || echo no)' 'make test || { echo no; }' 'make test || cat log' 'set +e' 'exit 0' 'if false; then make test; fi' 'set +o pipefail'; do
    planted; printf '%s\n' "$line" >>"$T/scripts/other.sh"
    expect_fail "kind k '$line'" "LOOSENING k scripts/other.sh:4 new line drops an exit code: "
done
planted; printf '# exit 0 is a pass, set +e is none\nmake test || { echo no; exit 1; }\nmake test || { echo no; bad=1; }\n' >>"$T/scripts/other.sh"
expect_pass "a line that keeps the exit code" "OK: no unsigned loosening"

# A place that ended with a failure and does so no more, in any script of scripts/.
# shellcheck disable=SC2016 # the text of a script
for edit in 'exit 1; }:true; }' ' || bad=1:' 'exit "$bad":echo "$bad"' 'exit 1; }:bad=0; }'; do
    planted; subst "$T/scripts/test-other.sh" "${edit%%:*}" "${edit#*:}"
    expect_fail "kind k '$edit'" "LOOSENING k scripts/test-other.sh:0 2 places that end with a failure, of 3"
done
stage L-100 k; sign_all; expect_pass "kind k a failure less, signed"
planted; subst "$T/scripts/other.sh" 'set -eu' 'set -u'
expect_fail "kind k no errexit" "LOOSENING k scripts/other.sh:0 0 places that end with a failure, of 1"

# (e) A list of a manifest that lost an entry, and a lane that a file lost.
M=core/t_b/tartarus.json
planted; subst "$T/$M" ', "formal_b_two.c"' ''
expect_fail "kind e a harness less" "LOOSENING e $M:7 formal_harnesses lost formal_b_two.c"
stage L-100 e; sign_all; expect_pass "kind e a harness less, signed"
planted; subst "$T/$M" '"spill_t_b.c"' '"spill_t_b_short.c"'
expect_fail "kind e another spill workload" "LOOSENING e $M:10 spill lost workload/\"spill_t_b.c\""
planted; subst "$T/$M" ', "test_t_b_two.c"' ''
expect_fail "kind e a test less" "LOOSENING e $M:6 tests lost test_t_b_two.c"
planted; subst "$T/$M" 'dos16|dos32' 'dos16'
expect_fail "kind e a lane less" "LOOSENING e $M:5 source_when t_b_dos.c asm_arch dos16|dos32 -> dos16"
planted; subst "$T/$M" '{"t_b_dos.c"' '{"test_t_b.c": {"os_backend": "posix"}, "t_b_dos.c"'
expect_fail "kind e a test on fewer lanes" "LOOSENING e $M:5 source_when test_t_b.c os_backend every lane -> posix"
planted; subst "$T/$M" '"concurrent"' '"pure"'
expect_fail "kind e no longer concurrent" "LOOSENING e $M:3 concurrency concurrent -> pure"
planted; subst "$T/$M" '"cbmc_unwind": 12' '"cbmc_unwind": 4'
expect_fail "kind e fewer turns of a loop proven" "LOOSENING e $M:9 cbmc_unwind 12 -> 4"
planted; subst "$T/$M" '"formal_b_two.c"' '"formal_b_two.c", "formal_b_three.c"'
subst "$T/$M" 'dos16|dos32' 'dos16|dos32|leon3'
subst "$T/$M" '"deps": ["t_a"],' '"deps": [],'
subst "$T/$M" ', "deps": ["../t_a"]' ''; subst "$T/$M" ', "min_throughput_ratio": 1.0' ''
expect_pass "a harness and a lane more, a dependency less" "OK: no unsigned loosening"
# What the milestone added does not leave it again unseen.
gitc "$T" checkout -qb work || fail "checkout work"; step_commit "a harness more"
subst "$T/$M" ', "formal_b_three.c"' ''
expect_fail "kind e a harness of this milestone less" "LOOSENING e $M:7 formal_harnesses lost formal_b_three.c"

# (d) A Go test and a failing fixture that are gone.
planted; subst "$T/internal/gates/two_test.go" 'func TestTwo(t *testing.T) {}' ''
expect_fail "kind d a test is gone" "LOOSENING d internal/gates/two_test.go:0 test TestTwo removed"
stage L-100 d; sign_all; expect_pass "kind d a test is gone, signed"
planted; rm "$T/testdata/negative/01_bad/bad.c"; rmdir "$T/testdata/negative/01_bad"
expect_fail "kind d a failing fixture is gone" "LOOSENING d testdata/negative/01_bad:0 failing fixture removed"
planted; subst "$T/internal/gates/two_test.go" 'func TestTwo(t *testing.T) {}' ''
printf 'package gates\n\nfunc TestTwo(t *testing.T) {}\n' >"$T/internal/gates/three_test.go"
expect_pass "a test that moved" "OK: no unsigned loosening"
gitc "$T" checkout -qb work || fail "checkout work"; printf 'func TestNew(t *testing.T) {}\n' >>"$T/internal/gates/three_test.go"
step_commit "a test more"; subst "$T/internal/gates/three_test.go" 'func TestNew(t *testing.T) {}
' ''
expect_fail "kind d a test of this milestone is gone" "LOOSENING d internal/gates/three_test.go:0 test TestNew removed"

# (d) A test that the run on the image lets skip.
planted; printf "# ALLOWED= names them.\nALLOWED='\nTestSlow make test-timing\n'\n" >"$T/scripts/image-tests.sh"
# shellcheck disable=SC2016 # the text of a script
printf 'case "$ALLOWED" in *"$name "*) continue ;; esac\nexit 1\n' >>"$T/scripts/image-tests.sh"; release
expect_pass "the list of allowed skips" "OK: no unsigned loosening"
subst "$T/scripts/image-tests.sh" 'TestSlow make test-timing' 'TestSlow make test-timing
TestTwo nobody'
expect_fail "kind d a test may skip" "LOOSENING d scripts/image-tests.sh:4 test TestTwo may skip"
subst "$T/scripts/image-tests.sh" "ALLOWED='" "SKIPS='"
expect_fail "kind d the list of skips has another name" "LOOSENING d scripts/image-tests.sh:0 the list ALLOWED"
subst "$T/scripts/image-tests.sh" "SKIPS='" "ALLOWED='"; subst "$T/scripts/image-tests.sh" '
TestTwo nobody' ''
expect_pass "the list of allowed skips is back" "OK: no unsigned loosening"
# shellcheck disable=SC2016 # the text of a script
one='case "$ALLOWED"' two='case "$ALLOWED$MORE"'
subst "$T/scripts/image-tests.sh" "$one" "$two"
expect_fail "kind d a list beside the list of skips" "LOOSENING d scripts/image-tests.sh:5 test beside the list, by the line: case"
subst "$T/scripts/image-tests.sh" "$two" "$one"
printf "ALLOWED+=' TestTwo nobody'\\n" >>"$T/scripts/image-tests.sh"
expect_fail "kind d a second list of skips" "LOOSENING d scripts/image-tests.sh:0 the list ALLOWED"

# (f) The next plan, with other columns: its done cards count as well.
P=docs/v0.4.1/checkpoints
planted; subst "$T/$P/M1.md" 'scripts/next.sh --strict' 'scripts/next.sh'
expect_fail "kind f the next plan" "LOOSENING f $P/M1.md:1 CP 1.1 Verify lost: scripts/next.sh --strict"
planted; subst "$T/$P/index.md" '| done |' '| todo |'
expect_fail "kind f a done card of the next plan" "LOOSENING f $P/index.md:[0-9]* CP 1.1 no longer done"
planted; subst "$T/$P/index.md" '| Status | ID |' '| State | Card |'
expect_fail "an index in a form that the guard does not know" "$P/index.md: no table with the columns ID and Status"
printf '\n| ID | Status |\n| :- | :- |\n| none | - |\n' >>"$T/$P/index.md"
expect_fail "the same with another table that has them" "LOOSENING f $P/index.md:0 CP 1.1 no longer done"
# shellcheck disable=SC2016 # the text of a table
other='
| Card | State |
| :- | :- |
| [`1.3`](M1.md) | done |
'
planted; printf '%s' "$other" >>"$T/$P/index.md"
expect_fail "a card outside the table" "$P/index.md: no table with the columns ID and Status, or a card outside one"
# The base has one, and the milestone takes it away together with a done card.
release; subst "$T/$P/index.md" "$other" ''; subst "$T/$P/index.md" '| done |' '| todo |'
expect_fail "kind f a done card, and the base has a card outside the table" "LOOSENING f $P/index.md:[0-9]* CP 1.1 no longer done"
planted; printf '\n| Release | Note |\n| :- | :- |\n| 0.4.1 | next |\n' >>"$T/$P/index.md"
expect_pass "a table of versions" "OK: no unsigned loosening"
planted; subst "$T/$P/index.md" '| done |' '| todo |'; step_commit "nothing done"
gitc "$T" checkout -q -B main && gitc "$T" checkout -q -B work; rm "$T/$P/index.md"
expect_fail "kind f the index of a plan of the base is gone" "LOOSENING f $P/index.md:0 the index of a plan is gone"
# A card that this milestone closed, and a plan that it brought.
planted; gitc "$T" checkout -qb work || fail "checkout work"
subst "$T/$P/index.md" '| todo |' '| done |'
# shellcheck disable=SC2016 # the text of a card
printf '### CP 1.2: One more\n\n**Verify.**\n```bash\nscripts/more.sh --strict\n```\n' >>"$T/$P/M1.md"; step_commit "close 1.2"
subst "$T/$P/M1.md" 'scripts/more.sh --strict' 'scripts/more.sh'
expect_fail "kind f a card of this milestone" "LOOSENING f $P/M1.md:[0-9]* CP 1.2 Verify lost: scripts/more.sh --strict"
mkdir -p "$T/docs/v0.4.2/checkpoints"; cp "$WORK/guard/$P/index.md" "$WORK/guard/$P/M1.md" "$T/docs/v0.4.2/checkpoints/"
gitc "$T" checkout -q -- "$P"; step_commit "a plan"; rm "$T/docs/v0.4.2/checkpoints/index.md"
expect_fail "kind f a plan of this milestone is gone" "LOOSENING f docs/v0.4.2/checkpoints/index.md:0 the index of a plan is gone"
gitc "$T" checkout -q -- docs; printf 'def none():\n    pass\n' >"$T/scripts/sign-loosening.sh"; step_commit "a guard file of this milestone"
stage L-100 k; sign_all; step_commit "signed"; rm "$T/scripts/sign-loosening.sh"
expect_fail "kind k a guard file of this milestone is gone" "LOOSENING k scripts/sign-loosening.sh:0 deleted"

fi
echo "test-strictness-check: $PART passed"
