#!/usr/bin/env bash
# scripts/test-card-preflight.sh (CP 8.21d): plants six faults (the card's
# five and the L-046 Markdown rule), each in its own fixture tree, and checks that scripts/card-preflight.sh fails on each at
# the step that owns it, within five minutes:
#   closure   a stale internal/gates/closure_gen.go        -> step 1 build
#   ledger    a loosening-ledger entry with no signature    -> step 2 gates
#   lock      a slice header changed without an amendment   -> step 4 slices
#   lint      a slice lint finding (an over-long line)      -> step 4 slices
#   cmake     a deleted path still named in a CMakeLists    -> step 5 deleted
#   mdlink    a Markdown link to a deleted path (prose naming
#             it is allowed and must not be reported)       -> step 5 deleted
# and one plan-only case (CP 8.21j, ledger L-053):
#   base      the default base is the newest trailing pass stamp when it is
#             newer than the milestone base, else the milestone base; the
#             deleted-path step keeps the milestone base
#
# A fixture tree is a git worktree of a snapshot of the current tree
# (tracked and untracked files, written through a throwaway index, so the
# real index is untouched), plus the planted fault; the preflight runs with
# --base at the snapshot, so the fault is the card's whole change. The
# worktrees belong to a scratch mirror that borrows this repo's objects, never
# to this repo (CP 8.27b): adding one here changes .git's modification time,
# and Go would run again every package whose tests walk the repo. Mirror and
# worktrees live under $HOME/.cache/tartarus (disk, not the RAM-backed /tmp)
# and are removed on exit.
#
# Usage: scripts/test-card-preflight.sh [fault ...]   (default: all six)
# Exit 0 when every fault fails at its step in time; prints one line each.
set -euo pipefail

REPO=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$REPO"
LIMIT_S=${CARD_PREFLIGHT_LIMIT_S:-300}
FAULTS=("$@")
[ "${#FAULTS[@]}" -gt 0 ] || FAULTS=(base closure ledger lock lint cmake mdlink)

mkdir -p "$HOME/.cache/tartarus"
WORK=$(mktemp -d "$HOME/.cache/tartarus/preflight-fixtures.XXXXXX")
FX="$WORK/fx"
cleanup() {
	rm -rf "$WORK"
}
trap cleanup EXIT
trap 'cleanup; exit 130' HUP INT TERM

fail() {
	echo "test-card-preflight: FAIL: $*" >&2
	exit 1
}

GIT_ID=(-c user.name=card-preflight-fixture -c user.email=fixture@invalid -c commit.gpgsign=false)
export GIT_OPTIONAL_LOCKS=0
HEAD_SHA=$(git rev-parse HEAD)
MIRROR="$WORK/repo.git"
git clone -q --mirror --shared "$REPO" "$MIRROR" || fail "could not make the scratch mirror"
EXCLUDE=$(git rev-parse --git-path info/exclude)
if [ -f "$EXCLUDE" ]; then
	mkdir -p "$MIRROR/info"
	cp "$EXCLUDE" "$MIRROR/info/exclude"
fi
mgit() { git --git-dir="$MIRROR" "$@"; }
export GIT_INDEX_FILE="$WORK/index"
mgit read-tree "$HEAD_SHA"
mgit --work-tree="$REPO" add -A
TREE=$(mgit write-tree)
unset GIT_INDEX_FILE
SNAP=$(mgit "${GIT_ID[@]}" commit-tree "$TREE" -p "$HEAD_SHA" -m "card-preflight fixture snapshot")

# subst <file> <old> <new>: replace exactly one occurrence.
subst() {
	python3 -I - "$1" "$2" "$3" <<'PY'
import sys
p, old, new = sys.argv[1:4]
s = open(p).read()
assert s.count(old) == 1, f"{p}: {old!r} occurs {s.count(old)} times"
open(p, "w").write(s.replace(old, new))
PY
}

plant() {
	case "$1" in
	closure)
		python3 -I - "$FX/internal/gates/closure_gen.go" <<'PY'
import re, sys
p = sys.argv[1]
s = open(p).read()
m = re.search(r'"layer1":\s*"([0-9a-f])', s)
assert m, "no layer1 digest"
flip = "0" if m.group(1) != "0" else "1"
open(p, "w").write(s[:m.start(1)] + flip + s[m.end(1):])
PY
		;;
	ledger)
		python3 -I - "$FX/docs/loosening-ledger.json" <<'PY'
import json, sys
p = sys.argv[1]
d = json.load(open(p))
e = dict(d["entries"][-1])
e.pop("signature", None)
e["id"] = "L-999"
e["what"] = "planted by scripts/test-card-preflight.sh: an entry nobody signed"
d["entries"].append(e)
open(p, "w").write(json.dumps(d, indent=2) + "\n")
PY
		;;
	lock)
		printf '/* planted: a header edit without an amendment */\n' >>"$FX/core/t_prng/t_prng.h"
		;;
	lint)
		printf '/* %s */\n' "$(printf 'x%.0s' $(seq 1 120))" >>"$FX/core/t_prng/t_prng.c"
		;;
	cmake)
		mkdir -p "$FX/scripts/preflight-fixture"
		printf 'add_library(fx STATIC ../../scripts/preflight-fixture/gone.c)\n' >"$FX/scripts/preflight-fixture/CMakeLists.txt"
		printf 'int fx_gone;\n' >"$FX/scripts/preflight-fixture/gone.c"
		git -C "$FX" add scripts/preflight-fixture
		git -C "$FX" "${GIT_ID[@]}" commit -q -m "fixture base: gone.c exists"
		BASE=$(git -C "$FX" rev-parse HEAD)
		rm "$FX/scripts/preflight-fixture/gone.c"
		;;
	mdlink)
		# L-046: Markdown prose may name a retired file; a link to it fails.
		mkdir -p "$FX/scripts/preflight-fixture"
		printf 'int fx_gone;\n' >"$FX/scripts/preflight-fixture/gone.c"
		printf 'Prose may name scripts/preflight-fixture/gone.c after it is gone.\n\nA link may not: [gone](gone.c).\n' >"$FX/scripts/preflight-fixture/README.md"
		git -C "$FX" add scripts/preflight-fixture
		git -C "$FX" "${GIT_ID[@]}" commit -q -m "fixture base: gone.c exists"
		BASE=$(git -C "$FX" rev-parse HEAD)
		rm "$FX/scripts/preflight-fixture/gone.c"
		;;
	*) fail "unknown fault $1" ;;
	esac
}

# A line the failure must not name (the Markdown prose mention).
want_absent() {
	case "$1" in
	mdlink) echo "scripts/preflight-fixture/README.md:1:" ;;
	*) echo "" ;;
	esac
}

want_step() {
	case "$1" in
	closure) echo "FAIL step 1 build: the gate code table is stale" ;;
	ledger) echo "FAIL step 2 gates:" ;;
	lock | lint) echo "FAIL step 4 slices: Layer 1 of core/t_prng" ;;
	cmake | mdlink) echo "FAIL step 5 deleted:" ;;
	esac
}

# The finding each fault must name (beyond the step).
want_detail() {
	case "$1" in
	closure) echo "closure_gen.go is stale" ;;
	ledger) echo "L-999" ;;
	lock) echo "T-L0-CONTRACT-DRIFT" ;;
	lint) echo "T-L1-LINE-LEN" ;;
	cmake) echo "scripts/preflight-fixture/CMakeLists.txt:1:" ;;
	mdlink) echo "scripts/preflight-fixture/README.md:3: link to deleted scripts/preflight-fixture/gone.c" ;;
	esac
}

# check_base: the default base (no --base), from --plan's first line, with
# stamps in a private directory.
check_base() {
	local st head mbase old line want
	st="$WORK/stamps"
	mkdir -p "$st"
	head=$(git -C "$FX" rev-parse HEAD)
	local main_ref=main
	if ! git -C "$FX" rev-parse --verify --quiet "main^{commit}" >/dev/null &&
		git -C "$FX" rev-parse --verify --quiet "origin/main^{commit}" >/dev/null; then
		main_ref=origin/main
	fi
	mbase=$(git -C "$FX" merge-base HEAD "$main_ref")
	old=$(git -C "$FX" rev-parse "$mbase~1")
	plan_line() { TARTARUS_STAMP_DIR="$st" scripts/card-preflight.sh 8.21d --root "$FX" --plan 2>&1 | sed -n 1p; }
	ndel() { sed -n 's/.* \([0-9][0-9]*\) deleted path(s)$/\1/p'; }
	line=$(plan_line)
	want="card-preflight 8.21d: base ${mbase:0:7} (the milestone base; deleted paths since ${mbase:0:7});"
	case $line in "$want"*) ;; *) fail "base: no stamps: got '$line', want '$want...'" ;; esac
	local del0
	del0=$(printf '%s\n' "$line" | ndel)
	printf '%s pass /logs/old.log\n' "$old" >"$st/$old"
	line=$(plan_line)
	case $line in "$want"*) ;; *) fail "base: a stamp older than the milestone base must not move the base: got '$line'" ;; esac
	printf '%s pass /logs/head.log\n' "$head" >"$st/$head"
	line=$(plan_line)
	want="card-preflight 8.21d: base ${head:0:7} (the newest trailing pass stamp; deleted paths since ${mbase:0:7});"
	case $line in "$want"*) ;; *) fail "base: a pass stamp on HEAD: got '$line', want '$want...'" ;; esac
	[ "$(printf '%s\n' "$line" | ndel)" = "$del0" ] || fail "base: the deleted-path step lost the milestone base: $line"
	printf '%s fail /logs/head.log\n' "$head" >"$st/$head"
	line=$(plan_line)
	want="card-preflight 8.21d: base ${mbase:0:7} (the milestone base;"
	case $line in "$want"*) ;; *) fail "base: a fail stamp must not move the base: got '$line'" ;; esac
	# A package that only the tests of another one import (CP 9.19a): both run.
	printf '\n// planted\n' >>"$FX/internal/scripttest/scripttest.go"
	line=$(scripts/card-preflight.sh 8.21d --root "$FX" --base "$head" --plan 2>&1 | grep '^  go test:') || fail "base: no go test line"
	for want in internal/scripttest internal/cards; do
		case "$line " in *"/$want "*) ;; *) fail "base: a change of internal/scripttest does not run the tests of $want: $line" ;; esac
	done
	echo "test-card-preflight: base picks the newest trailing pass, keeps the milestone base otherwise and for deleted paths"
}

for f in "${FAULTS[@]}"; do
	mgit worktree add -q --detach "$FX" "$SNAP"
	if [ "$f" = base ]; then
		check_base
		mgit worktree remove --force "$FX"
		continue
	fi
	BASE=$SNAP
	plant "$f"
	log="$WORK/$f.log"
	t0=$(date +%s)
	set +e
	scripts/card-preflight.sh 8.21d --root "$FX" --base "$BASE" >"$log" 2>&1
	rc=$?
	set -e
	dt=$(($(date +%s) - t0))
	step=$(want_step "$f")
	detail=$(want_detail "$f")
	if [ "$rc" -ne 1 ] || ! grep -Fq -- "card-preflight 8.21d: $step" "$log" || ! grep -Fq -- "$detail" "$log"; then
		tail -40 "$log" >&2
		fail "$f: want exit 1 with '$step' naming '$detail', got exit $rc"
	fi
	absent=$(want_absent "$f")
	if [ -n "$absent" ] && grep -Fq -- "$absent" "$log"; then
		tail -40 "$log" >&2
		fail "$f: the failure names '$absent', which the rule allows"
	fi
	if [ "$dt" -ge "$LIMIT_S" ]; then
		fail "$f: caught after ${dt} s, over the ${LIMIT_S} s limit"
	fi
	echo "test-card-preflight: $f caught at '${step%%:*}' in ${dt} s"
	mgit worktree remove --force "$FX"
done
nf=0
base_ok=""
for f in "${FAULTS[@]}"; do
	if [ "$f" = base ]; then base_ok=", and the base rule holds"; else nf=$((nf + 1)); fi
done
echo "test-card-preflight: all $nf planted faults caught$base_ok"
