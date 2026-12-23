#!/usr/bin/env bash
# scripts/cache-audit-check.sh <cache dir> <percent> (CP 9.13e): the last step
# of `make verify-run`. Fails when the sampled cache audit (TARTARUS_CACHE_AUDIT)
# found a reused result that a fresh run contradicts. The reports alone do not
# show it: a fixture that must fail passes its test with one more error in it.
# Fails too when an audit was asked for and no reused result was compared.
set -euo pipefail

[ $# -eq 2 ] || { echo "usage: scripts/cache-audit-check.sh <cache dir> <percent>" >&2; exit 2; }
log=$1/gates/audit.jsonl

if [ "$2" = 0 ]; then
	echo "cache audit: off"
	exit 0
fi
if [ -e "$1/gates/audit.lost" ]; then
	echo "cache audit FAILED: a compared result could not be written to $log" >&2
	exit 1
fi
if [ ! -s "$log" ]; then
	echo "cache audit FAILED: at $2% no reused result was compared ($log is missing or empty)" >&2
	exit 1
fi
total=$(wc -l <"$log")
same=$(grep -c '"match":true' "$log" || true)
if [ "$same" -ne "$total" ] || grep -q '"match":false' "$log"; then
	echo "cache audit FAILED: $((total - same)) of $total compared results differ from a fresh run:" >&2
	grep -v '"match":true' "$log" | head -20 >&2
	exit 1
fi
echo "cache audit: $total reused results compared with a fresh run at $2%, 0 differ"
