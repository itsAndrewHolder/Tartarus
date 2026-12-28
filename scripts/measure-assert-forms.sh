#!/usr/bin/env bash
# scripts/measure-assert-forms.sh — CP 7.19g (Rev 8.3 Q5, S.4b)
#
# Measures every dogfood L5 program under both formal assert forms (halting and
# bare), paired, one program at a time (TARTARUS_L5_JOBS=1, cold proofs via
# TARTARUS_PROOF_CACHE=off), using the CP 7.19f internal/l5timing records, and
# writes the generated table docs/bench/l5-assert-forms.json.
#
# With core names as arguments it measures only those and keeps every other row
# of the table; each new row then says when it was measured and with which
# limit (CP 9.13m).
#
# Never hand-edit docs/bench/l5-assert-forms.json; re-run this script instead.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

IMAGE="${TARTARUS_IMAGE:-tartarus:dev}"
FORMAL_TIMEOUT="${TARTARUS_FORMAL_TIMEOUT:-210}"
OUT="${L5_ASSERT_FORMS_OUT:-docs/bench/l5-assert-forms.json}"
BIN="${TARTARUS_BIN:-$ROOT/bin/tartarus}"

DEFAULT_SLICES=(
  t_rtmath t_cscan t_json t_sha256 t_diff t_pcheck t_lock
  t_u64 t_f64 t_fixed t_arena t_page t_os t_page_policy
  t_spill t_pool t_vec t_map t_str t_fmt t_sb
)

if [ "$#" -gt 0 ]; then
  SLICES=("$@")
else
  SLICES=("${DEFAULT_SLICES[@]}")
fi

if [ ! -x "$BIN" ]; then
  echo "measure-assert-forms: $BIN not found; run make build first" >&2
  exit 1
fi

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

LIST_FILE="$WORK/programs.jsonl"
MEASURE_FILE="$WORK/measurements.jsonl"
: > "$LIST_FILE"
: > "$MEASURE_FILE"

echo "measure-assert-forms: discovering L5 programs across ${#SLICES[@]} slices (image=$IMAGE)..." >&2
for s in "${SLICES[@]}"; do
  slice_list="$WORK/list-${s}.jsonl"
  rm -f "$slice_list"
  disc_out="$WORK/disc-${s}.json"
  TARTARUS_IMAGE="$IMAGE" \
  TARTARUS_PROOF_CACHE=off \
  TARTARUS_L5_JOBS=1 \
  TARTARUS_L5_ONLY_PROGRAM=list \
  TARTARUS_L5_TIMING_FILE="$slice_list" \
    "$BIN" check "core/$s" --phase verify --only L5-cbmc --image "$IMAGE" --json >"$disc_out" || true
  if ! jq -e '.gates[] | select(.name == "L5-cbmc" and .status == "skipped" and (.summary | startswith("measurement only: listed ")))' "$disc_out" >/dev/null 2>&1 || [ ! -s "$slice_list" ]; then
    echo "measure-assert-forms: FAILED to discover L5 programs for core/$s" >&2
    cat "$disc_out" >&2
    exit 1
  fi
  cat "$slice_list" >> "$LIST_FILE"
done

mapfile -t PROGS < <(jq -r 'select(.event == "end" and .status == "listed") | "\(.slice)\t\(.harness)\t\(.backend)"' "$LIST_FILE")
if [ "${#PROGS[@]}" -eq 0 ]; then
  echo "measure-assert-forms: no L5 programs discovered" >&2
  exit 1
fi

echo "measure-assert-forms: measuring ${#PROGS[@]} L5 programs (paired, one at a time, formal_timeout=${FORMAL_TIMEOUT}s)..." >&2

run_one() {
  local slice="$1" harness="$2" backend="$3" form="$4" out_file="$5"
  local tmp_timing="$WORK/one-${slice}-${form}.jsonl"
  local tmp_report="$WORK/one-${slice}-${form}.json"
  rm -f "$tmp_timing" "$tmp_report"
  local rc=0
  TARTARUS_IMAGE="$IMAGE" \
  TARTARUS_PROOF_CACHE=off \
  TARTARUS_FORMAL_TIMEOUT="$FORMAL_TIMEOUT" \
  TARTARUS_L5_JOBS=1 \
  TARTARUS_L5_ONLY_PROGRAM="${harness}@${backend}" \
  TARTARUS_L5_NO_FALLBACK=1 \
  TARTARUS_L5_ASSERT_FORM="$form" \
  TARTARUS_L5_TIMING_FILE="$tmp_timing" \
    "$BIN" check "core/$slice" --phase verify --only L5-cbmc --image "$IMAGE" --json >"$tmp_report" || rc=$?
  if jq -e '.diagnostics[]? | select(.rule_id == "T-L5-SETUP" or .rule_id == "T-IMAGE-PULL")' "$tmp_report" >/dev/null 2>&1; then
    echo "measure-assert-forms: setup error on $slice $harness ($backend, $form, rc=$rc)" >&2
    cat "$tmp_report" >&2
    exit 1
  fi
  local rec=""
  if [ -s "$tmp_timing" ]; then
    rec="$(jq -c 'select(.event == "end")' "$tmp_timing" | tail -n 1 || true)"
  fi
  if [ -z "$rec" ]; then
    if ! jq -e '.diagnostics[]? | select(.rule_id == "T-L5-CBMC-TIMEOUT" or .rule_id == "T-L5-OOM")' "$tmp_report" >/dev/null 2>&1 && \
       ! grep -qi 'timed out' "$tmp_report" 2>/dev/null; then
      echo "measure-assert-forms: unexpected failure without timing record on $slice $harness ($backend, $form, rc=$rc)" >&2
      cat "$tmp_report" >&2
      exit 1
    fi
    # Sandbox timeout before end record: record formal timeout fail.
    local ms=$((FORMAL_TIMEOUT * 1000))
    rec="$(jq -nc --arg s "$slice" --arg h "$harness" --arg b "$backend" --arg f "$form" --argjson ms "$ms" \
      '{slice:$s, harness:$h, backend:$b, form:$f, elapsed_ms:$ms, status:"fail"}')"
  fi
  printf '%s\n' "$rec" > "$out_file"
}

idx=0
for line in "${PROGS[@]}"; do
  IFS=$'\t' read -r slice harness backend <<< "$line"
  h_file="$WORK/h.json"
  b_file="$WORK/b.json"

  # Alternate order across programs so neither form systematically runs first.
  if [ $((idx % 2)) -eq 0 ]; then
    run_one "$slice" "$harness" "$backend" halting "$h_file"
    run_one "$slice" "$harness" "$backend" bare "$b_file"
  else
    run_one "$slice" "$harness" "$backend" bare "$b_file"
    run_one "$slice" "$harness" "$backend" halting "$h_file"
  fi

  h_ms="$(jq -r '.elapsed_ms // 0' "$h_file")"
  h_st="$(jq -r '.status // "fail"' "$h_file")"
  b_ms="$(jq -r '.elapsed_ms // 0' "$b_file")"
  b_st="$(jq -r '.status // "fail"' "$b_file")"

  if [ "$h_st" != "pass" ] && [ "$b_st" != "pass" ]; then
    echo "measure-assert-forms: FAILED: both forms failed on $slice $harness ($backend): halting=$h_st bare=$b_st" >&2
    exit 1
  fi

  if [ "$b_st" = "pass" ] && [ "$h_st" = "pass" ]; then
    if [ "$b_ms" -lt "$h_ms" ]; then
      winner="bare"
    else
      winner="halting"
    fi
  elif [ "$h_st" = "pass" ]; then
    winner="halting"
  else
    winner="bare"
  fi

  jq -nc \
    --arg slice "$slice" \
    --arg harness "$harness" \
    --arg backend "$backend" \
    --arg form "$winner" \
    --argjson halting_ms "$h_ms" \
    --argjson bare_ms "$b_ms" \
    --arg halting_status "$h_st" \
    --arg bare_status "$b_st" \
    '{slice:$slice, harness:$harness, backend:$backend, form:$form, halting_ms:$halting_ms, bare_ms:$bare_ms, halting_status:$halting_status, bare_status:$bare_status}' \
    >> "$MEASURE_FILE"

  printf '[%2d/%2d] %-14s %-28s %-14s halting=%6dms(%s) bare=%6dms(%s) -> %s\n' \
    $((idx + 1)) "${#PROGS[@]}" "$slice" "$harness" "$backend" "$h_ms" "$h_st" "$b_ms" "$b_st" "$winner" >&2
  idx=$((idx + 1))
done

MEASURED_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
TMP_OUT="$WORK/l5-assert-forms.json"
if [ "$#" -gt 0 ] && [ -s "$OUT" ]; then
  jq -s \
    --slurpfile old "$OUT" \
    --arg measured_at "$MEASURED_AT" \
    --argjson timeout_s "$FORMAL_TIMEOUT" \
    '($ARGS.positional) as $named
    | $old[0] + {
      programs: ([$old[0].programs[] | select(.slice as $s | $named | index($s) | not)]
        + [.[] + {measured_at: $measured_at, formal_timeout_s: $timeout_s}]
        | sort_by(.slice, .harness, .backend))
    }' "$MEASURE_FILE" --args "$@" > "$TMP_OUT"
else
  jq -s \
    --arg measured_at "$MEASURED_AT" \
    --argjson timeout_s "$FORMAL_TIMEOUT" \
    '{
      schema: "l5-assert-forms/1",
      generated_by: "scripts/measure-assert-forms.sh",
      measured_at: $measured_at,
      formal_timeout_s: $timeout_s,
      programs: (sort_by(.slice, .harness, .backend))
    }' "$MEASURE_FILE" > "$TMP_OUT"
fi

mkdir -p "$(dirname "$OUT")"
mv "$TMP_OUT" "$OUT"
echo "measure-assert-forms: wrote $OUT (${#PROGS[@]} programs)" >&2
