#!/bin/sh
# Regenerate or verify docs/rules.md from internal/diag/rules.go (ruleRegistry)
# (CP 7.19i, Rev 8.3 Q17).
#
# Usage:
#   scripts/gen-rules-md.sh          # update docs/rules.md in place
#   scripts/gen-rules-md.sh --check  # fail if docs/rules.md is stale
set -eu
cd "$(dirname "$0")/.."

command -v go >/dev/null 2>&1 || {
	echo "error: go toolchain not found in PATH" >&2
	exit 1
}

if [ "$#" -eq 0 ]; then
	out=$(TARTARUS_UPDATE_RULES_MD=1 go test ./internal/diag -run '^TestRulesMDInSync$' -count=1 2>&1) || {
		printf '%s\n' "$out" >&2
		exit 1
	}
	echo "wrote docs/rules.md"
elif [ "$#" -eq 1 ] && [ "$1" = "--check" ]; then
	out=$(go test ./internal/diag -run '^TestRulesMDInSync$' -count=1 2>&1) || {
		printf '%s\n' "$out" >&2
		exit 1
	}
	echo "ok: docs/rules.md is in sync with internal/diag/rules.go"
else
	echo "usage: scripts/gen-rules-md.sh [--check]" >&2
	exit 2
fi
