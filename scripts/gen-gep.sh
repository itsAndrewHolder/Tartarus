#!/bin/sh
# Regenerate docs/misra/gep.md (the Tier 0 Guideline Enforcement Plan) from
# docs/misra/coverage.json and docs/misra/grp.json (CP 2.9). TestGEPInSync
# fails when the committed file differs from what this writes.
set -eu
cd "$(dirname "$0")/.."
TARTARUS_UPDATE_GEP=1 scripts/named-test.sh ./internal/misra TestGEPInSync
echo "wrote docs/misra/gep.md"
