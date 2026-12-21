#!/usr/bin/env bash
# scripts/image-rollback.sh -- the rollback tag around a checkpoint's one
# image rebuild (CP 7.15a, "one verification on the real image").
#
#   begin <cp>              tag the current tartarus:dev as tartarus:pre-<cp>,
#                           then run `make image` yourself and verify once on
#                           tartarus:dev with a fresh run cache (make verify-run).
#   pass <cp>               the verification passed: remove tartarus:pre-<cp>
#                           (and any auto-saved tartarus:pre-last) and prune the
#                           dangling images that carry Tartarus's label at once.
#   abandon <cp>            give the rebuild up: tartarus:pre-<cp> becomes
#                           tartarus:dev again and the rollback tag goes.
#   auto-save               called by `make image` before overwriting tartarus:dev:
#                           if tartarus:dev exists and no tartarus:pre-* tag
#                           already points to its ID, tag it as tartarus:pre-last.
#   recover <cp> <commit>   rebuild <commit> in a temporary git worktree (hits
#                           BuildKit cache) and tag it as tartarus:pre-<cp>
#                           without modifying tartarus:dev.
#
# A rollback tag this script never removed (a session that ended early) is
# reaped by agent-brain auto-tidy.sh after 7 days; tartarus:dev never is.
set -euo pipefail

readonly DEV=tartarus:dev
readonly AUTO_PRE=tartarus:pre-last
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

validate_cp() {
	case $1 in
	'' | *[!0-9a-z.]*) die "checkpoint id '$1': use digits, dots and lower-case letters (7.16, 7.15a)" ;;
	esac
}

[ "$#" -ge 1 ] || die "usage: image-rollback.sh begin|pass|abandon <cp> | auto-save | recover <cp> <commit>"
mode=$1

case $mode in
auto-save)
	[ "$#" -eq 1 ] || die "usage: image-rollback.sh auto-save"
	if ! image_id "$DEV"; then
		exit 0
	fi
	dev_id=$ID
	# Skip if any tartarus:pre-* tag already preserves this exact image ID.
	existing=$(timeout 60 docker images --format '{{.Repository}}:{{.Tag}} {{.ID}}' --no-trunc "tartarus:pre-*" 2>/dev/null || true)
	while IFS=' ' read -r tag tid; do
		[ -n "$tag" ] || continue
		if [ "$tid" = "$dev_id" ]; then
			exit 0
		fi
	done <<< "$existing"
	timeout 60 docker tag "$DEV" "$AUTO_PRE" || die "tagging $AUTO_PRE failed"
	printf 'image-rollback: auto-saved previous %s as %s (%s)\n' "$DEV" "$AUTO_PRE" "${dev_id#sha256:}" >&2
	exit 0
	;;
recover)
	[ "$#" -eq 3 ] || die "usage: image-rollback.sh recover <cp> <commit>"
	cp=$2
	commit=$3
	validate_cp "$cp"
	readonly PRE="tartarus:pre-$cp"
	SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
	REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)
	git -C "$REPO_ROOT" rev-parse --verify "${commit}^{commit}" >/dev/null 2>&1 || die "unknown commit '$commit'"
	WT=$(mktemp -d)
	cleanup_wt() {
		git -C "$REPO_ROOT" worktree remove --force "$WT" >/dev/null 2>&1 || true
		rm -rf "$WT"
	}
	trap cleanup_wt EXIT
	git -C "$REPO_ROOT" worktree add --detach "$WT" "$commit" >/dev/null
	ver_num=$(cat "$WT/VERSION" 2>/dev/null || true)
	[ -n "$ver_num" ] || die "VERSION missing in commit '$commit'"
	"$REPO_ROOT/scripts/docker-bounded.sh" build \
		--build-arg "TARTARUS_VERSION=v${ver_num}" \
		-t "$PRE" -f "$WT/docker/Dockerfile" "$WT" || die "building $PRE from $commit failed"
	image_id "$PRE" || die "built $PRE but inspect failed"
	pre_info=$(timeout 60 docker image inspect --format '{{.Id}} {{.Size}}' "$PRE")
	printf 'image-rollback: recovered %s from %s: %s\n' "$PRE" "$commit" "$pre_info"
	if image_id "$DEV"; then
		dev_info=$(timeout 60 docker image inspect --format '{{.Id}} {{.Size}}' "$DEV")
		printf 'image-rollback: current %s: %s\n' "$DEV" "$dev_info"
	fi
	exit 0
	;;
begin | pass | abandon)
	[ "$#" -eq 2 ] || die "usage: image-rollback.sh begin|pass|abandon <cp>  (e.g. begin 7.16)"
	cp=$2
	validate_cp "$cp"
	readonly PRE="tartarus:pre-$cp"
	;;
*)
	die "unknown mode '$mode' (begin, pass, abandon, auto-save or recover)"
	;;
esac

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
	if image_id "$AUTO_PRE"; then
		timeout 120 docker image rm "$AUTO_PRE" >/dev/null || die "removing $AUTO_PRE failed"
		printf 'image-rollback: removed %s\n' "$AUTO_PRE"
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
esac
