#!/bin/sh
# Regenerate or verify the generated CLI command table in skills/tartarus/SKILL.md
# from `tartarus help --json` (CP 7.19i, Rev 8.3 Q17).
#
# Usage:
#   scripts/gen-skill-commands.sh          # update skills/tartarus/SKILL.md in place
#   scripts/gen-skill-commands.sh --check  # fail if skills/tartarus/SKILL.md is stale
set -eu
cd "$(dirname "$0")/.."

command -v go >/dev/null 2>&1 || {
	echo "error: go toolchain not found in PATH" >&2
	exit 1
}

if [ "$#" -eq 0 ]; then
	out=$(TARTARUS_UPDATE_SKILL_COMMANDS=1 go test ./cmd/tartarus -run '^TestSkillCommandsInSync$' -count=1 2>&1) || {
		printf '%s\n' "$out" >&2
		exit 1
	}
	echo "wrote skills/tartarus/SKILL.md"
elif [ "$#" -eq 1 ] && [ "$1" = "--check" ]; then
	out=$(go test ./cmd/tartarus -run '^TestSkillCommandsInSync$' -count=1 2>&1) || {
		printf '%s\n' "$out" >&2
		exit 1
	}
	echo "ok: skills/tartarus/SKILL.md is in sync with tartarus help --json"
else
	echo "usage: scripts/gen-skill-commands.sh [--check]" >&2
	exit 2
fi
