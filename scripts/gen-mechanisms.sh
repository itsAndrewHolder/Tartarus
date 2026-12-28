#!/bin/sh
# Regenerate docs/misra/mechanisms.md (the compliant-mechanism catalogue)
# from docs/misra/mechanisms.json (CP 2.14). TestMechanismsMDInSync fails
# when the committed file differs from what this writes.
set -eu
cd "$(dirname "$0")/.."
TARTARUS_UPDATE_MECHANISMS=1 scripts/named-test.sh ./internal/misra TestMechanismsMDInSync
echo "wrote docs/misra/mechanisms.md"
