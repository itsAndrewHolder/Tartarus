#!/bin/sh
# Regenerate docs/misra/gep.md (the Tier 0 Guideline Enforcement Plan) from
# docs/misra/coverage.json and docs/misra/grp.json (CP 2.9). TestGEPInSync
# fails when the committed file differs from what this writes.
set -eu
cd "$(dirname "$0")/.."
TARTARUS_UPDATE_GEP=1 go test ./internal/misra/ -run '^TestGEPInSync$' -count=1 >/dev/null
echo "wrote docs/misra/gep.md"
