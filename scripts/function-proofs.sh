#!/usr/bin/env bash
# scripts/function-proofs.sh (CP 9.13l): what the proofs say of the exported
# functions, as Markdown, from the reports of `tartarus check --json`.
#
# Usage: scripts/function-proofs.sh <report.json>...
#   One row for each slice, then each function that is not proved for every
#   input with the reason, and the duties of the callers. Exit 1 when a report
#   has no numbers or they do not add up.
set -euo pipefail
[ $# -gt 0 ] || { echo "usage: function-proofs.sh <report.json>..." >&2; exit 2; }
for f in "$@"; do
    jq -e '[.gates[] | select(.name == "L5-cbmc") | .functions] | length == 1 and
        (.[0] | . != null and .exported == .every_input + .test_values + .not_at_all and
         ((.gaps // []) | length) == .test_values + .not_at_all)' "$f" >/dev/null ||
        { echo "function-proofs: $f: no numbers of functions, or they do not add up" >&2; exit 1; }
done
rows() { jq -r '(.slice // "?") as $s | .gates[] | select(.name == "L5-cbmc") | .functions | '"$1" "${@:2}"; }
echo "| Slice | Exported | Every input | The tests' values only | Not at all |"
echo "| :- | -: | -: | -: | -: |"
rows '"\($s) \(.exported) \(.every_input) \(.test_values) \(.not_at_all)"' "$@" | LC_ALL=C sort |
    awk '{ printf "| `%s` | %d | %d | %d | %d |\n", $1, $2, $3, $4, $5; for (i = 2; i <= 5; i++) sum[i] += $i }
         END { printf "| **together** | %d | %d | %d | %d |\n", sum[2], sum[3], sum[4], sum[5] }'
printf '\n| Not proved for every input | Proved | Why |\n| :- | :- | :- |\n'
# Which limit a program without an answer met first depends on what ran beside it.
rows '.gaps // [] | .[] | "| `\($s)`: `\(.function)` | \(if .proved == "nothing" then "nothing" else "the tests'"'"' values" end) | \(.why |
    sub("^(no answer within .*|no time was left in this check.*|the prover needs more memory than its share.*)$"; "no answer in the time and memory of a check") | gsub("\\|"; "\\|")) |"' "$@" | LC_ALL=C sort
printf '\n| Duty of the caller | Condition | Where |\n| :- | :- | :- |\n'
rows '.duties // [] | .[] | "| `\($s)`: `\(.function)` | `\(.condition | gsub("\\|"; "\\|"))` | `\(.file):\(.line)` |"' "$@" | LC_ALL=C sort
