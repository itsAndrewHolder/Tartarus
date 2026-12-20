#!/usr/bin/env bash
# CP 9.4: exercise the native thread visitor in both supported dialects.
# Treat all probes as production code under the concurrent lock policy.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -f "$work"/{probe.c,probe.h,report.json}; rmdir "$work"' EXIT
probe() {
    local dialect=$1 source=$2
    sed "1s/profile=c11_strict/profile=${dialect}_strict/;s/^#include \"c11_[0-9_]*.h\"/#include \"probe.h\"/" "$source" >"$work/probe.c"
    : >"$work/report.json"
    grep -q "profile=${dialect}_strict" "$work/probe.c" || return 2
    scripts/docker-bounded.sh run --rm --network none -v "$work:/probe:ro" \
        --entrypoint tartarus-lint "${TARTARUS_IMAGE:-tartarus:dev}" \
        --dialect="$dialect" --compliance="${dialect}_strict" --env=hosted \
        --slice-dir=/probe --mode=concurrent /probe/probe.c -- \
        -std="$dialect" -I/opt/tartarus/include >"$work/report.json"
}
for dialect in c11 c17; do
    probe "$dialect" testdata/c11_threads/lock_twins.c && jq -e 'length == 0' "$work/report.json" >/dev/null || {
        echo "$dialect positive thread twins failed" >&2
        cat "$work/report.json" >&2
        exit 1
    }
done
for rule in 22_16 22_17 22_18 22_19 22_20 21_26; do
    sources=(testdata/negative/*_c11_"$rule"/c11_"$rule".c)
    src=${sources[0]}
    sed '1s/profile=c11_strict/profile=c17_strict/' "${src%.c}.h" >"$work/probe.h"
    if probe c17 "$src"; then
        echo "c17 negative $rule unexpectedly passed" >&2
        exit 1
    fi
    jq -e --arg id "T-L1-MISRA-${rule/_/-}" 'any(.[]; .rule_id == $id and .severity == "error")' "$work/report.json" >/dev/null || {
        echo "c17 negative $rule missing diagnostic" >&2
        cat "$work/report.json" >&2
        exit 1
    }
done
echo 'thread twins: C11 and C17 clean, six C17 negative diagnostics confirmed'
