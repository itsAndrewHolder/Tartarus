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

UPSTREAM_DIR_HASHES="e4ae0d3b6180c26ffc8ed8f5c98d5e8700088f8d032a5e777845ccbb3ecab037 dec0f2b5eae9fb6f36d09badc867328617986704d64724f783432d947fa3beea 0764caae46b916511e930ea6d038be344174261b9872fc94c12b7df12cc0091e 088dbfbe049ae93c01ffc6f7803e68afd36d00cb3bb593eaeb8d1755b458f27e 6a65c7903e9ab28b543386e841a4dfd967540741e57198d20f7cd0b6174438da"

if [ -d "$WS_REAL" ]; then
    while IFS= read -r hit; do
        [ -n "$hit" ] || continue
        echo "FAIL: upstream reference clone found inside implementer workspace ($WS_REAL): $hit" >&2
        FAIL=1
    done < <(
        # Upstream checkout names are matched by SHA-256 of the lower-case
        # basename (same set as internal/cleanroom/visibility.go), so this
        # public script never names the projects.
        find "$WS_REAL" -maxdepth 3 \
            \( -path "$WS_REAL/.subagent-drafts" -o -path "$WS_REAL/Tartarus" -o -name .git \) -prune \
            -o -type d -print 2>/dev/null |
        while IFS= read -r dir; do
            base=$(basename "$dir")
            sum=$(printf '%s' "${base,,}" | sha256sum | cut -c1-64)
            case " $UPSTREAM_DIR_HASHES " in *" $sum "*) printf '%s\n' "$dir" ;; esac
        done
    )
fi

if [ "$FAIL" -ne 0 ]; then
    exit 1
fi

echo "cleanroom-visibility: PASS (workspace=$WS_REAL, checked=${#UPSTREAMS[@]} explicit, 0 upstream clones inside workspace)"
