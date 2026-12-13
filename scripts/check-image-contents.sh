#!/usr/bin/env bash
# scripts/check-image-contents.sh <image> -- fail if the image redistributes
# opt-in content (CP 0.6, Q36): the Microsoft Windows SDK/UCRT (users fetch it
# with `tartarus setup-msvc` into ~/.cache, mounted read-only at run time) or any
# MISRA guideline text. Also fails if the image ships tartarus-runner (CP 7.19d:
# the host builds it and mounts it read-only at run time). Runs through scripts/docker-bounded.sh (bounded, no network).
set -euo pipefail
image="${1:?usage: check-image-contents.sh <image>}"
here="$(cd "$(dirname "$0")" && pwd)"
"$here/docker-bounded.sh" run --rm --network none --entrypoint /bin/sh "$image" -c '
set -eu
bad=0
if [ -d /opt/tartarus/msvc-sdk ] && [ -n "$(ls -A /opt/tartarus/msvc-sdk)" ]; then
	echo "image ships files under /opt/tartarus/msvc-sdk (must be mounted from the user cache)"; bad=1
fi
if [ -e /usr/local/bin/tartarus-runner ]; then
	echo "image ships /usr/local/bin/tartarus-runner (must be mounted from the host: make build)"; bad=1
fi
hits=$(find / -xdev \( -path /proc -o -path /sys \) -prune -o -type f \( \
	-ipath "*/sdk/lib/um/*" -o -ipath "*/sdk/include/um/*" -o -ipath "*/crt/lib/x86_64/*" \
	-o -iname "*ucrt*.lib" -o -iname "*vcruntime*.lib" -o -iname "*msvcprt*.lib" \
	-o -iname "*misra*.pdf" -o -iname "*misra*.txt" -o -iname "*misra*rules*" \) -print 2>/dev/null | head -20)
if [ -n "$hits" ]; then
	echo "image ships opt-in content:"; echo "$hits"; bad=1
fi
[ "$bad" -eq 0 ] && echo "image contents ok: no MS SDK, no MISRA text, no tartarus-runner"
exit "$bad"
'
