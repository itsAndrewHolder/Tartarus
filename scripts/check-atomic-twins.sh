#!/usr/bin/env bash
# CP 9.6: exercise the atomic-order visitor (tools/tartarus-lint/src/checks_atomics.cpp)
# on every branch the negative fixtures carry, by line, and on the passing twins:
#   T-L1-ATOMIC-ORDER-EXPLICIT  unsuffixed forwarding wrapper, function pointer, indirect call
#   T-L1-RELAXED-PUBLISH        relaxed store after a shared write, flag read with acquire
#   T-L1-MISRA-21-25            C11/C17 load, fence and compare-exchange failure order
# The slices' full `tartarus check` runs every gate; this probe pins the lines.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -f "$work"/{probe.c,probe.h,report.json}; rmdir "$work"' EXIT
image=${TARTARUS_IMAGE:-tartarus:dev}

# lint DIALECT COMPLIANCE SLICE FILE... : one lint run over the slice's files
# (one run, so a reader in another file counts for RELAXED-PUBLISH).
lint() {
    local dialect=$1 compliance=$2 slice=$3
    shift 3
    local files=()
    for f in "$@"; do files+=("/repo/$f"); done
    : >"$work/report.json"
    scripts/docker-bounded.sh run --rm --network none -v "$PWD:/repo:ro" \
        --entrypoint tartarus-lint "$image" \
        --dialect="$dialect" --compliance="$compliance" --env=hosted \
        --slice-dir="/repo/$slice" --mode=pure "${files[@]}" -- \
        -std="$dialect" -I/opt/tartarus/include -I/repo/core/t_atomic -I"/repo/$slice" \
        >"$work/report.json" || true
    jq -e 'type == "array"' "$work/report.json" >/dev/null || {
        echo "lint produced no report for $slice" >&2
        cat "$work/report.json" >&2
        exit 1
    }
}

# expect RULE FILE LINE...: exactly these lines carry RULE as an error.
expect() {
    local rule=$1 file=$2
    shift 2
    local want got
    want=$(printf '%s\n' "$@" | sort -n | paste -sd, -)
    got=$(jq -r --arg id "$rule" --arg f "$file" \
        '[.[] | select(.rule_id == $id and .severity == "error" and (.file | endswith($f))) | .line] | sort | map(tostring) | join(",")' \
        "$work/report.json")
    [ "$got" = "$want" ] || {
        echo "$rule in $file: lines [$got], want [$want]" >&2
        cat "$work/report.json" >&2
        exit 1
    }
}

# none RULE...: no diagnostic of these rules.
none() {
    for rule in "$@"; do
        if jq -e --arg id "$rule" 'any(.[]; .rule_id == $id)' "$work/report.json" >/dev/null; then
            echo "unexpected $rule" >&2
            cat "$work/report.json" >&2
            exit 1
        fi
    done
}

ours=(T-L1-ATOMIC-ORDER-EXPLICIT T-L1-RELAXED-PUBLISH T-L1-MISRA-21-25)

neg=$(ls -d testdata/negative/*_atomic_unordered)
lint c89 portable "$neg" "$neg/atomic_unordered.c" "$neg/test_atomic_unordered.c"
expect T-L1-ATOMIC-ORDER-EXPLICIT atomic_unordered.c 5 13 19
none T-L1-RELAXED-PUBLISH T-L1-MISRA-21-25

neg=$(ls -d testdata/negative/*_relaxed_publish)
lint c89 portable "$neg" "$neg/relaxed_publish.c" "$neg/test_relaxed_publish.c"
expect T-L1-RELAXED-PUBLISH relaxed_publish.c 17
jq -e 'any(.[]; .rule_id == "T-L1-RELAXED-PUBLISH" and (.message | contains("at line 15")))' \
    "$work/report.json" >/dev/null || { echo "RELAXED-PUBLISH does not name the write at line 15" >&2; exit 1; }
none T-L1-ATOMIC-ORDER-EXPLICIT T-L1-MISRA-21-25

# The reader in the same file is enough; with its load relaxed there is no
# acquirer, so the relaxed store publishes nothing and stays silent.
lint c89 portable "$neg" "$neg/relaxed_publish.c"
expect T-L1-RELAXED-PUBLISH relaxed_publish.c 17
sed 's/t_atomic_u32_load_acquire(&box->ready)/t_atomic_u32_load_relaxed(\&box->ready)/' \
    "$neg/relaxed_publish.c" >"$work/probe.c"
cp "$neg/relaxed_publish.h" "$work/probe.h"
sed -i 's/#include "relaxed_publish.h"/#include "probe.h"/' "$work/probe.c"
scripts/docker-bounded.sh run --rm --network none -v "$PWD:/repo:ro" -v "$work:/probe:ro" \
    --entrypoint tartarus-lint "$image" --dialect=c89 --compliance=portable --env=hosted \
    --slice-dir=/probe --mode=pure /probe/probe.c -- -std=c89 -I/opt/tartarus/include \
    -I/repo/core/t_atomic >"$work/report.json" || true
none T-L1-RELAXED-PUBLISH

for twin in testdata/atomics_ok core/t_atomic core/t_ring testdata/atomic_hosted; do
    mapfile -t files < <(jq -r '(.sources + .tests + (.benches // []) + (.formal_harnesses // []) + (.formal_models // []))[] | select(endswith(".c"))' "$twin/tartarus.json")
    lint c89 portable "$twin" "${files[@]/#/$twin/}"
    none "${ours[@]}"
done

for dialect in c11 c17; do
    sed "1s/profile=c11_strict/profile=${dialect}_strict/" testdata/c11_threads/atomic_twins.c >"$work/probe.c"
    scripts/docker-bounded.sh run --rm --network none -v "$work:/probe:ro" \
        --entrypoint tartarus-lint "$image" --dialect="$dialect" --compliance="${dialect}_strict" \
        --env=hosted --slice-dir=/probe --mode=pure /probe/probe.c -- \
        -std="$dialect" -I/opt/tartarus/include >"$work/report.json" || true
    none "${ours[@]}"
done

neg=$(ls -d testdata/negative/*_c11_21_25)
for dialect in c11 c17; do
    sed "1s/profile=c11_strict/profile=${dialect}_strict/" "$neg/c11_21_25.h" >"$work/probe.h"
    sed "1s/profile=c11_strict/profile=${dialect}_strict/;s/#include \"c11_21_25.h\"/#include \"probe.h\"/" \
        "$neg/c11_21_25.c" >"$work/probe.c"
    scripts/docker-bounded.sh run --rm --network none -v "$work:/probe:ro" \
        --entrypoint tartarus-lint "$image" --dialect="$dialect" --compliance="${dialect}_strict" \
        --env=hosted --slice-dir=/probe --mode=pure /probe/probe.c -- \
        -std="$dialect" -I/opt/tartarus/include >"$work/report.json" || true
    expect T-L1-MISRA-21-25 probe.c 11 12 13
    none T-L1-ATOMIC-ORDER-EXPLICIT T-L1-RELAXED-PUBLISH
done
# The same weak orders on C99 and Tier 0 dialects are outside Rule 21.25.
sed 's/profile=c11_strict/profile=c99_strict/' "$neg/c11_21_25.c" >"$work/probe.c"
sed -i 's/#include "c11_21_25.h"/#include "probe.h"/' "$work/probe.c"
scripts/docker-bounded.sh run --rm --network none -v "$work:/probe:ro" \
    --entrypoint tartarus-lint "$image" --dialect=c99 --compliance=c99_strict \
    --env=hosted --slice-dir=/probe --mode=pure /probe/probe.c -- \
    -std=c11 -I/opt/tartarus/include >"$work/report.json" || true
none T-L1-MISRA-21-25

echo 'atomic twins: three ORDER-EXPLICIT sites, one RELAXED-PUBLISH, three Rule 21.25 sites (C11, C17); twins clean'
