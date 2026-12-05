#!/bin/sh
# Regenerate docs/misra/mechanisms.md (the compliant-mechanism catalogue)
# from docs/misra/mechanisms.json (CP 2.14). TestMechanismsMDInSync fails
# when the committed file differs from what this writes.
set -eu
cd "$(dirname "$0")/.."
TARTARUS_UPDATE_MECHANISMS=1 go test ./internal/misra/ -run '^TestMechanismsMDInSync$' -count=1 >/dev/null
echo "wrote docs/misra/mechanisms.md"
