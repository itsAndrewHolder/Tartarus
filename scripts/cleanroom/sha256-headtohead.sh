#!/usr/bin/env bash
# Clean-room Team C tooling for core/t_sha256 (CP 4.0b): builds the pinned
# upstream oracle from a PATH (its source is compiled, never displayed),
# checks black-box parity of the 206 spec vectors against Python hashlib,
# and runs the interleaved -O2/-O3 head-to-head bench at 64 B, 1 KiB,
# 64 KiB and 1 MiB. Host-native, no containers.
#
# Usage: scripts/cleanroom/sha256-headtohead.sh [--upstream DIR] [--out FILE]
#        [--rounds N] [--target BYTES] [--sizes "64 1024 ..."] [--parity-only]
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
upstream="$HOME/Reference/bcon-sha256"
out=""
rounds=15
target=16777216
parity_only=0
sizes="64 1024 65536 1048576"
while [ $# -gt 0 ]; do
    case "$1" in
        --upstream) upstream="$2"; shift 2 ;;
        --out) out="$2"; shift 2 ;;
        --rounds) rounds="$2"; shift 2 ;;
        --target) target="$2"; shift 2 ;;
        --sizes) sizes="$2"; shift 2 ;;
        --parity-only) parity_only=1; shift ;;
        *) echo "unknown argument: $1" >&2; exit 2 ;;
    esac
done
[ -f "$upstream/sha256.c" ] && [ -f "$upstream/sha256.h" ] || {
    echo "upstream sha256.c/sha256.h not found under $upstream" >&2; exit 2; }

work="$(mktemp -d)"
trap 'rm -r -- "$work"' EXIT
cc="${CC:-gcc}"
inc=(-I"$repo/include" -I"$repo/core/t_sha256")
# Compile the same open-coded kernel as a production export at each optimization level.
"${TARTARUS_BIN:-$repo/bin/tartarus}" export "$repo/core/t_sha256" --modular \
    --no-verify --out "$work/lowered" || { echo "t_sha256 export FAILED" >&2; exit 1; }

# Compiler diagnostics could quote oracle source lines: keep them out of the
# terminal and report only pass/fail for the oracle's own translation unit.
build() { # $1 opt, $2 out-prefix
    local o="$1" p="$2"
    "$cc" -std=c99 "$o" -c "${inc[@]}" "$work/lowered/t_sha256.c" -o "$p-tsha.o"
    "$cc" -std=c99 "$o" -c "${inc[@]}" "$repo/include/tartarus_runtime.c" -o "$p-rt.o"
    "$cc" -std=c99 "$o" -I"$here/../../include" -c "$here/tsha_stub.c" -o "$p-stub.o"
    "$cc" -std=c99 "$o" -c -I"$here" "${inc[@]}" "$here/sha256_h2h_tartarus.c" -o "$p-ad-a.o" \
        -Dh2h_name=a_name -Dh2h_digest=a_digest -Dh2h_digest_steps=a_digest_steps \
        -Dh2h_refuses_double_final=a_refuses_double_final
    if ! "$cc" -std=c99 "$o" -w -c "$upstream/sha256.c" -o "$p-up.o" >/dev/null 2>&1; then
        echo "upstream oracle failed to compile at $o (diagnostics suppressed)" >&2; exit 1
    fi
    if ! "$cc" -std=c99 "$o" -w -c -I"$here" -I"$upstream" "$here/sha256_h2h_upstream.c" \
        -o "$p-ad-b.o" -Dh2h_name=b_name -Dh2h_digest=b_digest \
        -Dh2h_digest_steps=b_digest_steps -Dh2h_refuses_double_final=b_refuses_double_final \
        >/dev/null 2>&1; then
        echo "upstream adapter failed to compile at $o (diagnostics suppressed)" >&2; exit 1
    fi
}

build -O2 "$work/o2"
"$cc" -std=c99 -O2 "$here/sha256_h2h_parity.c" "$work"/o2-{tsha,rt,stub,ad-a,up,ad-b}.o \
    -o "$work/parity"
parity_json="$work/parity.json"
timeout 300 "$work/parity" | python3 -I "$here/sha256_parity_check.py" >"$parity_json"
cat "$parity_json"
if [ "$parity_only" = 1 ]; then
    [ -n "$out" ] && cp "$parity_json" "$out"
    exit 0
fi

build -O3 "$work/o3"
bench_lines="$work/bench.jsonl"
for opt in O2 O3; do
    lo="$(echo "$opt" | tr 'O' 'o')"
    "$cc" -std=c99 "-$opt" -D_POSIX_C_SOURCE=199309L "$here/sha256_h2h_bench.c" \
        "$work"/"$lo"-{tsha,rt,stub,ad-a,up,ad-b}.o -o "$work/bench-$opt"
done
for size in $sizes; do
    for opt in O2 O3; do
        line="$(timeout 600 "$work/bench-$opt" "$size" "$rounds" "$target")"
        echo "{\"opt\":\"-$opt\",${line#\{}" | tee -a "$bench_lines"
    done
done
python3 -I - "$parity_json" "$bench_lines" "${out:-/dev/stdout}" <<'PY'
import json, sys
parity = json.load(open(sys.argv[1]))
cells = [json.loads(l) for l in open(sys.argv[2]) if l.strip()]
summary = {"cc": "gcc", "cells": cells,
           "min_throughput_ratio": min(c["ratio"] for c in cells),
           "all_cells_ge_1": all(c["ratio"] >= 1.0 for c in cells),
           "parity": parity}
with open(sys.argv[3], "w") as f:
    json.dump(summary, f, indent=2)
    f.write("\n")
print("min_throughput_ratio=%.3f all_cells_ge_1=%s" % (summary["min_throughput_ratio"],
      summary["all_cells_ge_1"]), file=sys.stderr)
sys.exit(0 if summary["all_cells_ge_1"] else 1)
PY
