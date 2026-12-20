#!/bin/sh
# Regenerate docs/cwe/coverage.md (the CWE coverage map) from docs/cwe/*.json,
# docs/misra/c2025-cwe.json and docs/misra/coverage.json (CP 8.17).
# TestCWECoverageInSync fails when the committed file differs from what this writes.
set -eu
cd "$(dirname "$0")/.."
out=$(TARTARUS_UPDATE_CWE_COVERAGE=1 go test ./internal/cwe/ -run '^TestCWECoverageInSync$' -count=1 2>&1) || {
	printf '%s\n' "$out" >&2; echo "gen-cwe-coverage: FAILED" >&2; exit 1; }
echo "wrote docs/cwe/coverage.md"
