#!/usr/bin/env bash
# Clean-room Team C tooling for core/t_json (CP 4.0c): builds the pinned
# upstream tokenizer from a PATH in its strict mode with parent links (its
# source is compiled, never displayed), checks black-box parity against
# Python's json module as the independent oracle (H1-H6 of
# docs/specs/t_json.md), and runs the interleaved -O2/-O3 head-to-head bench
# on the five spec payload profiles. Host-native, no containers.
#
# Usage: scripts/cleanroom/json-headtohead.sh [--upstream DIR] [--out FILE]
#        [--rounds N] [--target BYTES] [--parity-only]
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
upstream="$HOME/Reference/jsmn"
out=""
rounds=15
target=16777216
parity_only=0
while [ $# -gt 0 ]; do
    case "$1" in
        --upstream) upstream="$2"; shift 2 ;;
        --out) out="$2"; shift 2 ;;
        --rounds) rounds="$2"; shift 2 ;;
        --target) target="$2"; shift 2 ;;
        --parity-only) parity_only=1; shift ;;
        *) echo "unknown argument: $1" >&2; exit 2 ;;
    esac
done
[ -f "$upstream/jsmn.h" ] || { echo "upstream jsmn.h not found under $upstream" >&2; exit 2; }

work="$(mktemp -d)"
trap 'rm -r -- "$work"' EXIT
cc="${CC:-gcc}"
inc=(-I"$repo/include" -I"$repo/core/t_json")
# Compile the same open-coded kernel as a production export at each optimization level.
"${TARTARUS_BIN:-$repo/bin/tartarus}" export "$repo/core/t_json" --modular \
    --no-verify --out "$work/lowered" || { echo "t_json export FAILED" >&2; exit 1; }

# Compiler diagnostics could quote oracle source lines: keep them out of the
# terminal and report only pass/fail for the upstream adapter's translation unit.
build() { # $1 opt, $2 out-prefix
    local o="$1" p="$2"
    "$cc" -std=c99 "$o" -c "${inc[@]}" "$work/lowered/t_json.c" -o "$p-tjson.o" ||
        { echo "t_json build FAILED at $o" >&2; exit 1; }
    "$cc" -std=c99 "$o" -c "${inc[@]}" "$repo/include/tartarus_runtime.c" -o "$p-rt.o" ||
        { echo "runtime build FAILED at $o" >&2; exit 1; }
    "$cc" -std=c99 "$o" -I"$here/../../include" -c "$here/tsha_stub.c" -o "$p-stub.o" ||
        { echo "stub build FAILED at $o" >&2; exit 1; }
    "$cc" -std=c99 "$o" -c -I"$here" "${inc[@]}" "$here/json_h2h_tartarus.c" -o "$p-ad-a.o" \
        -Dh2h_name=a_name -Dh2h_parse=a_parse -Dh2h_store=a_store \
        -Dh2h_bench_parse=a_bench_parse || { echo "tartarus adapter build FAILED" >&2; exit 1; }
    if ! "$cc" -std=c99 "$o" -w -c -I"$here" -I"$upstream" "$here/json_h2h_upstream.c" \
        -o "$p-ad-b.o" -Dh2h_name=b_name -Dh2h_parse=b_parse -Dh2h_store=b_store \
        -Dh2h_bench_parse=b_bench_parse >/dev/null 2>&1; then
        echo "upstream adapter failed to compile at $o (diagnostics suppressed)" >&2; exit 1
    fi
}

echo "== build -O2" >&2
build -O2 "$work/o2"
"$cc" -std=c99 -O2 -I"$here" "${inc[@]}" "$here/json_h2h_parity.c" \
    "$work"/o2-{tjson,rt,stub,ad-a,ad-b}.o -o "$work/parity" || { echo "parity driver build FAILED" >&2; exit 1; }
echo "== generate corpora" >&2
python3 -I "$here/json_parity_check.py" gen "$repo/docs/specs/t_json.md" "$work" >&2 ||
    { echo "corpus generation FAILED" >&2; exit 1; }
echo "== run parity driver" >&2
timeout 900 "$work/parity" parse "$work/corpus.bin" >"$work/parse.txt" || { echo "parse mode FAILED" >&2; exit 1; }
timeout 900 "$work/parity" escape "$work/escape.bin" >"$work/escape.txt" || { echo "escape mode FAILED" >&2; exit 1; }
timeout 300 "$work/parity" resume "$work/mixed4k.json" >"$work/resume.json" || { echo "resume mode FAILED" >&2; exit 1; }
parity_json="$work/parity.json"
parity_rc=0
python3 -I "$here/json_parity_check.py" check "$work" >"$parity_json" || parity_rc=$?
cat "$parity_json"
if [ "$parity_rc" -ne 0 ]; then
    echo "parity FAILED (see summary above)" >&2
    exit 1
fi
if [ "$parity_only" = 1 ]; then
    if [ -n "$out" ]; then cp "$parity_json" "$out"; fi
    exit 0
fi

echo "== build -O3 and bench" >&2
build -O3 "$work/o3"
bench_lines="$work/bench.jsonl"
for opt in O2 O3; do
    lo="$(echo "$opt" | tr 'O' 'o')"
    "$cc" -std=c99 "-$opt" -D_POSIX_C_SOURCE=199309L "$here/json_h2h_bench.c" \
        "$work"/"$lo"-{tjson,rt,stub,ad-a,ad-b}.o -o "$work/bench-$opt" || { echo "bench build FAILED" >&2; exit 1; }
done
for prof in small strings numbers deep mixed; do
    for opt in O2 O3; do
        line="$(timeout 900 "$work/bench-$opt" "$work/prof_$prof.json" "$rounds" "$target" "$prof")" ||
            { echo "bench $prof -$opt FAILED" >&2; exit 1; }
        echo "{\"opt\":\"-$opt\",${line#\{}" | tee -a "$bench_lines"
    done
done
python3 -I - "$parity_json" "$bench_lines" "${out:-/dev/stdout}" "$(${cc} --version | head -1)" <<'PY'
import json, sys
parity = json.load(open(sys.argv[1]))
cells = [json.loads(l) for l in open(sys.argv[2]) if l.strip()]
summary = {"cc": sys.argv[4], "cells": cells,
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
