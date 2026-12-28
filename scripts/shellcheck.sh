#!/usr/bin/env bash
# scripts/shellcheck.sh [file...] (CP 9.13i): shellcheck over the scripts that
# guard a close, or over the files given. It takes the shellcheck of this
# computer or, without one, the pinned image through docker-bounded.sh (never
# pulled here). Where neither is there it says so and exits 3: a suite then goes
# on, and scripts/card-preflight.sh, which every close starts with, does not.
# Exit 0 clean, 1 findings, 2 no file to read or a run that broke, 3 did not run.
# No rule is left out for all files: a line that means it says so itself.
set -euo pipefail
files=()
for f in "$@"; do files+=("$(realpath -m -- "$f")"); done
cd "$(dirname "$0")/.."
IMAGE=koalaman/shellcheck@sha256:c9a9cafadb136460fb5a362f6d111427486be1762adb3493d80a56a53c1cc00f
OPTS=(-x)

if [ "$#" -eq 0 ]; then
	files=(install.sh)
	for s in shellcheck cache-audit-check card-preflight card-verify checkpoint-close docker-bounded drift-check \
		goal-block host-bounded image-tests lint-runtimes named-test plan-coherence preflight-slices report-figures \
		rule-inventory run-alone sign-loosening strictness-check strictness-inputs trailing-verify \
		test-card-preflight test-card-verify test-checkpoint-close test-drift-check test-image-tests \
		test-install test-report-scripts test-shellcheck test-strictness-check test-trailing-liveness test-trailing-verify; do
		files+=("scripts/$s.sh")
	done
fi
for i in "${!files[@]}"; do
	f=$(realpath -m --relative-to=. -- "${files[$i]}")
	[ -s "$f" ] || { echo "shellcheck: ${files[$i]} is missing or empty" >&2; exit 2; }
	case $f in ../*) echo "shellcheck: ${files[$i]} is not in $PWD" >&2; exit 2 ;; esac
	files[i]=$f
done

if command -v shellcheck >/dev/null 2>&1; then
	shellcheck "${OPTS[@]}" -- "${files[@]}"
	how=$(shellcheck --version | sed -n 's/^version: //p')
elif [ -x "${TARTARUS_BIN:-./bin/tartarus}" ] && docker image inspect "$IMAGE" >/dev/null 2>&1; then
	rc=0
	scripts/docker-bounded.sh run --rm --init --network none --memory 1g --cpus 2 --pids-limit 64 \
		-v "$PWD:/mnt:ro" "$IMAGE" "${OPTS[@]}" -- "${files[@]}" || rc=$?
	[ "$rc" -le 1 ] || { echo "shellcheck: the run in the image FAILED (exit $rc)" >&2; exit 2; }
	[ "$rc" -eq 0 ] || exit 1
	how="image ${IMAGE#*sha256:}"
else
	echo "shellcheck: DID NOT RUN over ${#files[@]} files: it is not installed, and here is no $IMAGE, or no bin/tartarus to run it with" >&2
	exit 3
fi
echo "shellcheck: ${#files[@]} files clean ($how)"
