#!/usr/bin/env bash
# check-cleanroom-visibility.sh — enforce Rev 8.2 Q1 visibility boundary.
# Fails if any declared upstream path or known upstream reference clone lives
# inside the implementer workspace root (default: ~/Work).
set -euo pipefail

WORKSPACE="${TARTARUS_WORKSPACE_ROOT:-$HOME/Work}"
UPSTREAMS=()

while [ "$#" -gt 0 ]; do
    case "$1" in
        --workspace)
            shift
            [ "$#" -gt 0 ] || { echo "error: --workspace requires a path" >&2; exit 2; }
            WORKSPACE="$1"
            ;;
        --upstream)
            shift
            [ "$#" -gt 0 ] || { echo "error: --upstream requires a path" >&2; exit 2; }
            UPSTREAMS+=("$1")
            ;;
        -h|--help)
            echo "usage: $0 [--workspace <dir>] [--upstream <path>]..."
            exit 0
            ;;
        *)
            echo "error: unknown argument: $1" >&2
            exit 2
            ;;
    esac
    shift
done

WS_REAL=$(realpath -m "$WORKSPACE")
FAIL=0

is_inside_workspace() {
    local target_real
    target_real=$(realpath -m "$1")
    case "$target_real" in
        "$WS_REAL"|"$WS_REAL"/*) return 0 ;;
        *) return 1 ;;
    esac
}

for up in "${UPSTREAMS[@]}"; do
    if is_inside_workspace "$up"; then
        echo "FAIL: declared upstream path is inside implementer workspace ($WS_REAL): $up" >&2
        FAIL=1
    fi
done

if [ -d "$WS_REAL" ]; then
    while IFS= read -r hit; do
        [ -n "$hit" ] || continue
        echo "FAIL: upstream reference clone found inside implementer workspace ($WS_REAL): $hit" >&2
        FAIL=1
    done < <(
        find "$WS_REAL" -maxdepth 3 \
            \( -path "$WS_REAL/.subagent-drafts" -o -path "$WS_REAL/Tartarus" -o -name .git \) -prune \
            -o -type d \( -name 'jsmn' -o -name 'xr0' -o -name 'xr0-repo' -o -name 'bcon-sha256' -o -name 'crypto-algorithms' \) \
            -print 2>/dev/null
    )
fi

if [ "$FAIL" -ne 0 ]; then
    exit 1
fi

echo "cleanroom-visibility: PASS (workspace=$WS_REAL, checked=${#UPSTREAMS[@]} explicit, 0 upstream clones inside workspace)"
