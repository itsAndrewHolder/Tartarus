#!/bin/sh
# Regenerate docs/cwe/coverage.md (the CWE coverage map) from docs/cwe/*.json,
# docs/misra/c2025-cwe.json and docs/misra/coverage.json (CP 8.17).
# TestCWECoverageInSync fails when the committed file differs from what this writes.
set -eu
cd "$(dirname "$0")/.."
TARTARUS_UPDATE_CWE_COVERAGE=1 scripts/named-test.sh ./internal/cwe TestCWECoverageInSync
echo "wrote docs/cwe/coverage.md"
