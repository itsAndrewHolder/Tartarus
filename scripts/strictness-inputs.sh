#!/bin/sh
# scripts/strictness-inputs.sh <dir> (CP 9.13i): the smallest tree that
# scripts/strictness-check.sh reads without "NOTHING READ": one file of each of its
# INPUTS, written only where <dir> has none. For the fixtures of the tests.
set -eu
[ "$#" -eq 1 ] && [ -d "$1" ] || { echo "usage: scripts/strictness-inputs.sh <dir>" >&2; exit 2; }
cd "$1"
put() { # <file> <text>
    [ -e "$1" ] && return 0
    mkdir -p "$(dirname "$1")"
    printf '%s\n' "$2" >"$1"
}
for f in docs/misra/coverage.json docs/misra/grp.json docs/misra/own-findings.json docs/bug-classes.json \
    docs/runtime-size-budget.json docs/bench/assert-baseline.json docs/bench/obj-constants-baseline.json \
    examples/fixture/tartarus.json examples/fixture/.tartarus-lock.json; do
    put "$f" '{}'
done
put docs/asm-budget.json '{"hand_written": {"files": 0, "lines": 0}, "generated": {"files": 0, "lines": 0}}'
put docs/allowed_signers ''
put scripts/runtime-sources.txt 'lint include/a.c'
put docs/v0.4.0/checkpoints/M0.md '# M0'
put internal/gates/gates.go 'package gates'
put internal/contract/contract.go 'package contract'
put tools/tartarus-lint/src/lint.cpp ''
