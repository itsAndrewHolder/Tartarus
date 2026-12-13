#!/usr/bin/env bash
# scripts/image-rollback.sh -- the rollback tag around a checkpoint's one
# image rebuild (CP 7.15a, "one verification on the real image").
#
#   begin <cp>    tag the current tartarus:dev as tartarus:pre-<cp>, then run
#                 `make image` yourself and verify once on tartarus:dev with
#                 a fresh run cache (make verify-run). Any change after that verification:
#                 `make image` again and the full verification again.
#   pass <cp>     the verification passed: remove tartarus:pre-<cp> and prune
#                 the dangling images that carry Tartarus's label at once.
#   abandon <cp>  give the rebuild up: tartarus:pre-<cp> becomes tartarus:dev
#                 again and the rollback tag goes.
#
# A rollback tag this script never removed (a session that ended early) is
# reaped by agent-brain auto-tidy.sh after 7 days; tartarus:dev never is.
set -euo pipefail

readonly DEV=tartarus:dev
readonly LABEL=org.tartarus.verify-cache-protocol

die() {
	printf 'image-rollback: %s\n' "$*" >&2
	exit 1
}

# image_id sets ID to the image's ID and succeeds; it fails quietly only when
# the image does not exist, and dies on any other error (daemon down,
# timeout), so an unreachable daemon is never taken for a missing tag. Never
# call it in $(...): die would only leave the subshell.
ID=''
image_id() {
	local out rc=0
	ID=''
	out=$(timeout 60 docker image inspect --format '{{.Id}}' "$1" 2>&1) || rc=$?
	if [ "$rc" -eq 0 ]; then
		ID=$out
		return 0
	fi
	case $out in
	*"No such image"* | *"no such image"*) return 1 ;;
	esac
	die "docker image inspect $1 failed (exit $rc): $out"
}

[ "$#" -eq 2 ] || die "usage: image-rollback.sh begin|pass|abandon <cp>  (e.g. begin 7.16)"
mode=$1
cp=$2
case $cp in
'' | *[!0-9a-z.]*) die "checkpoint id '$cp': use digits, dots and lower-case letters (7.16, 7.15a)" ;;
esac
readonly PRE="tartarus:pre-$cp"

case $mode in
begin)
	image_id "$DEV" || die "$DEV does not exist: nothing to roll back to"
	dev_id=$ID
	if image_id "$PRE"; then
		[ "$ID" = "$dev_id" ] || die "$PRE already exists and is not $DEV: finish (pass or abandon) that rebuild first"
	fi
	timeout 60 docker tag "$DEV" "$PRE" || die "tagging $PRE failed"
	printf 'image-rollback: %s = %s; now run make image and one verification on a fresh run cache (make verify-run; L5 proofs reused on an exact key)\n' "$PRE" "${dev_id#sha256:}"
	;;
pass)
	image_id "$DEV" || die "$DEV does not exist"
	if image_id "$PRE"; then
		timeout 120 docker image rm "$PRE" >/dev/null || die "removing $PRE failed"
		printf 'image-rollback: removed %s\n' "$PRE"
	else
		printf 'image-rollback: no %s (already removed)\n' "$PRE"
	fi
	out=$(timeout 300 docker image prune -f --filter "label=$LABEL") || die "pruning dangling Tartarus images failed"
	printf 'image-rollback: dangling Tartarus images: %s\n' "${out##*$'\n'}"
	;;
abandon)
	image_id "$PRE" || die "$PRE does not exist: nothing to restore"
	timeout 60 docker tag "$PRE" "$DEV" || die "restoring $DEV failed"
	timeout 120 docker image rm "$PRE" >/dev/null || die "removing $PRE failed"
	out=$(timeout 300 docker image prune -f --filter "label=$LABEL") || die "pruning dangling Tartarus images failed"
	printf 'image-rollback: %s restored from %s; dangling Tartarus images: %s\n' "$DEV" "$PRE" "${out##*$'\n'}"
	;;
*) die "unknown mode '$mode' (begin, pass or abandon)" ;;
esac
