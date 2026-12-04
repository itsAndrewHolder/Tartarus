#!/usr/bin/env bash
# scripts/gen-foreign-deps-md.sh: regenerate docs/foreign-deps.md from
# docs/foreign-deps.json (CP 0.9). The renderer lives in
# internal/ledger/ledger_test.go so the generator and the sync test cannot disagree.
set -euo pipefail
cd "$(dirname "$0")/.."
FOREIGN_DEPS_WRITE=1 go test -count=1 ./internal/ledger -run '^TestForeignDepsMarkdownInSync$' >/dev/null
echo "wrote docs/foreign-deps.md"
