#!/usr/bin/env bash
# scripts/docker-bounded.sh -- the single bounded Docker entry point for Tartarus.
#
# Every Docker build/run/pull/inspect in this repo goes through here so the host
# is protected: hard timeout, CPU/RAM/PID caps for containers, a cgroup-limited
# BuildKit builder for builds, and an exit trap that fails the run when
# `tartarus cleanup --json` does not report zero orphaned containers.
#
# Usage: scripts/docker-bounded.sh build|run|pull|inspect|island [docker args...]
#
# CP 7.15a: containers and the BuildKit builder are pinned to the host
# budget's CPU island (scripts/host-budget.sh; the desktop keeps the reserve),
# and `run` containers carry the tartarus.ephemeral label so `tartarus
# cleanup` reaps one a timeout left behind.
#
# Env:
#   DOCKER_TIMEOUT                   wall-clock limit in seconds
#                                    (default: 3600 for build, 900 for run/pull/inspect)
#   TARTARUS_BUILDER                 buildx builder name (default: tartarus-bounded)
#   TARTARUS_BIN                     tartarus CLI for the cleanup trap (default: ./bin/tartarus)
#   TARTARUS_BOUNDED_FORCE_FALLBACK  1 = skip BuildKit, use the systemd-run path (tests);
#                                    refused while TARTARUS_HOST_RESERVE_CPUS is not 0
#   TARTARUS_HOST_RESERVE_CPUS       CPUs the desktop keeps (default 4; see host-budget.sh)
#   TARTARUS_STAMP_DIR, TARTARUS_QUIET_WAIT, TARTARUS_QUIET_NOTE
#                                    quiet mode (CP 8.21l; see host-quiet.sh): every
#                                    mode but island and help is registered host work
set -euo pipefail

# shellcheck source=scripts/host-budget.sh
. "$(dirname "${BASH_SOURCE[0]}")/host-budget.sh"
# shellcheck source=scripts/host-quiet.sh
. "$(dirname "${BASH_SOURCE[0]}")/host-quiet.sh"

readonly MODE_TIMEOUT_BUILD=3600
readonly MODE_TIMEOUT_DEFAULT=900
readonly KILL_AFTER=30
readonly BUILDER="${TARTARUS_BUILDER:-tartarus-bounded}"
readonly TARTARUS="${TARTARUS_BIN:-./bin/tartarus}"

warn() { printf 'docker-bounded: %s\n' "$*" >&2; }

usage() {
	cat >&2 <<'EOF'
usage: docker-bounded.sh build|run|pull|inspect|island [docker args...]

  build    docker buildx build --builder "$TARTARUS_BUILDER" ... [--load]
           (the builder is pinned to the island; the systemd-run fallback
           around `docker build` is refused while a CPU reserve is set)
  run      docker run --init --label tartarus.ephemeral=true --cpuset-cpus <island>
           --cpus 2 --memory 4g --pids-limit 512 --ulimit core=1:1 ...
  pull     docker pull ...
  inspect  docker buildx imagetools inspect ...
  island   print the CPU island (no docker call)

Every mode runs under `timeout --kill-after=30` and an EXIT trap that runs
`tartarus cleanup --json` and fails the run if orphans remain.
EOF
}

# CP 7.17a: this script's owner label, "<pid>:<start time>:<pid namespace>" (field 22 of
# /proc/$$/stat, after the parenthesised command name). `tartarus cleanup`
# removes a container only when its owner is gone; the exit trap names this
# process as gone, since it is still alive while the trap runs.
# Computed once (OWNER below), so the label and the trap always agree.
self_owner() {
	local stat rest IFS=$' \t\n'
	stat="$(cat "/proc/$$/stat" 2>/dev/null)" || { printf '%s:' "$$"; return 0; }
	rest="${stat##*) }"
	# shellcheck disable=SC2086
	set -- $rest
	printf '%s:%s' "$$" "${20:-}"
}
OWNER="$(self_owner):$(readlink "/proc/$$/ns/pid" 2>/dev/null || true)"

# Verify the host is free of orphaned ephemeral containers.
verify_zero_orphans() {
	if ! command -v jq >/dev/null 2>&1; then
		warn "ERROR: jq not found; cannot verify that no orphaned containers remain"
		return 1
	fi
	if [ ! -x "$TARTARUS" ]; then
		warn "ERROR: tartarus CLI not found or not executable at '$TARTARUS' (set TARTARUS_BIN); cannot verify zero orphans"
		return 1
	fi

	local report status summary
	if ! report="$("$TARTARUS" cleanup --json --exited-owner "$OWNER")"; then
		warn "ERROR: '$TARTARUS cleanup --json' failed; cannot prove that no orphans remain"
		return 1
	fi

	status="$(printf '%s' "$report" | jq -r '.status // "unknown"' 2>/dev/null || true)"
	summary="$(printf '%s' "$report" | jq -r '(.gates[0].summary // "")' 2>/dev/null || true)"

	if printf '%s' "$report" |
		jq -e '.status == "pass" and ((.gates[0].summary // "") | startswith("removed 0 "))' >/dev/null 2>&1; then
		return 0
	fi

	warn "ORPHAN WARNING: 'tartarus cleanup --json' did not report a clean host"
	warn "  status:  ${status:-unknown}"
	warn "  summary: ${summary:-<empty>}"
	warn "  an orphaned container is a critical failure (see docs/v0.4.0/RESUME.md, Host safety)"
	return 1
}

on_exit() {
	local rc=$?
	trap - EXIT
	if verify_zero_orphans; then
		exit "$rc"
	fi
	if [ "$rc" -ne 0 ]; then
		warn "keeping the failing docker exit status ($rc)"
		exit "$rc"
	fi
	warn "exit 3: host not proven free of orphaned containers"
	exit 3
}

builder_exists() {
	docker buildx inspect "$BUILDER" >/dev/null 2>&1
}

# True when the builder was created with exactly our driver options.
builder_matches() {
	local opts
	opts="$(docker buildx inspect "$BUILDER" 2>/dev/null | sed -n 's/^Driver Options:[[:space:]]*//p' | head -n 1)"
	local want
	for want in 'memory="6g"' 'cpu-period="100000"' 'cpu-quota="200000"' "cpuset-cpus=\"$1\""; do
		case " $opts " in *" $want "*) ;; *) return 1 ;; esac
	done
}

# True when the caller already chose where the build result goes.
args_emit_output() {
	local a
	for a in "$@"; do
		case "$a" in
		--output | --output=* | -o | -o=* | --push | --load) return 0 ;;
		esac
	done
	return 1
}

fallback_build() {
	# The scope bounds only the docker CLI, so it cannot keep the build daemon
	# off the desktop's CPUs (CP 7.15a).
	if [ "${TARTARUS_HOST_RESERVE_CPUS:-4}" != "0" ]; then
		warn "ERROR: the systemd-run fallback cannot pin the build to the CPU island ($(host_island)); refused while TARTARUS_HOST_RESERVE_CPUS is not 0 (set it to 0 to build unpinned, which also unpins the sandbox)"
		return 1
	fi
	warn "WARNING: BuildKit docker-container driver unavailable; falling back to 'systemd-run --user --scope'."
	warn "WARNING: that scope bounds the docker CLI client process only -- not the build daemon or the containers it starts."
	timeout --kill-after="$KILL_AFTER" "$TIMEOUT" \
		systemd-run --user --scope -p CPUQuota=200% -p MemoryMax=6G -p TasksMax=2048 \
		docker build "$@" || return
	tidy_after_build
}

do_build() {
	if [ "${TARTARUS_BOUNDED_FORCE_FALLBACK:-0}" = "1" ]; then
		warn "TARTARUS_BOUNDED_FORCE_FALLBACK=1: using the systemd-run build path"
		fallback_build "$@"
		return
	fi

	local island
	island="$(host_island)"
	# CP 7.15a: a builder made with other options (before the island existed,
	# or under another reserve) is recreated; --keep-state keeps its cache.
	local have=0
	if builder_exists; then have=1; fi
	if [ "$have" = 1 ] && ! builder_matches "$island"; then
		warn "BuildKit builder '$BUILDER' is not pinned to CPUs $island: recreating it (cache kept)"
		timeout --kill-after="$KILL_AFTER" 120 docker buildx rm --keep-state "$BUILDER" >/dev/null
		have=0
	fi
	if [ "$have" = 0 ]; then
		local create_err
		if create_err="$(docker buildx create --name "$BUILDER" --driver docker-container \
			--driver-opt memory=6g --driver-opt cpu-period=100000 --driver-opt cpu-quota=200000 \
			--driver-opt "cpuset-cpus=$island" 2>&1)"; then
			warn "created cgroup-limited BuildKit builder '$BUILDER' (memory=6g cpu-quota=200000 cpuset-cpus=$island)"
		else
			printf '%s\n' "$create_err" >&2
			fallback_build "$@"
			return
		fi
	fi

	local -a build_args=("$@")
	if ! args_emit_output "$@"; then
		build_args+=(--load)
	fi
	local rc=0
	timeout --kill-after="$KILL_AFTER" "$TIMEOUT" \
		docker buildx build --builder "$BUILDER" ${build_args[@]+"${build_args[@]}"} || rc=$?
	if [ "$rc" -eq 0 ]; then
		tidy_after_build
	fi
	return "$rc"
}

# Every build leaves the image it replaced untagged and grows the builder's
# cache (2026-12-11: 225 dangling images, 61 GB, and 86 GB of BuildKit cache
# after ten days of M7). After a successful build, remove the dangling images
# that carry Tartarus's label (an image a container still uses is kept by
# docker) and trim the builder's cache to its newest
# TARTARUS_BUILD_CACHE_MAX (default 20gb), so the next build still hits the
# cache. TARTARUS_BUILD_TIDY=0 turns it off. A failure only warns.
tidy_after_build() {
	[ "${TARTARUS_BUILD_TIDY:-1}" = "1" ] || return 0
	timeout --kill-after="$KILL_AFTER" 300 \
		docker image prune -f --filter label=org.tartarus.verify-cache-protocol >/dev/null ||
		warn "pruning dangling Tartarus images failed (ignored)"
	builder_exists || return 0 # the fallback path builds without our builder
	timeout --kill-after="$KILL_AFTER" 600 \
		docker buildx prune --builder "$BUILDER" --max-used-space "${TARTARUS_BUILD_CACHE_MAX:-20gb}" -f >/dev/null ||
		warn "trimming the build cache of '$BUILDER' failed (ignored)"
	# CP 7.15a: an idle builder still holds its 6g cap; stop it (its cache
	# stays, the next build starts it) so the caps live during a verification
	# stay inside the host budget.
	timeout --kill-after="$KILL_AFTER" 120 docker buildx stop "$BUILDER" >/dev/null ||
		warn "stopping the builder '$BUILDER' failed (ignored)"
}

main() {
	local mode="${1:-}"
	if [ "$#" -gt 0 ]; then
		shift
	fi

	case "$mode" in
	build | run | pull | inspect) ;;
	island)
		host_island
		exit 0
		;;
	-h | --help | help)
		usage
		exit 0
		;;
	'')
		usage
		exit 2
		;;
	*)
		warn "unknown mode '$mode'"
		usage
		exit 2
		;;
	esac

	# CP 8.21l quiet mode (scripts/host-quiet.sh): a Docker job is registered
	# host work, so a timing step waits for it and it waits for a timing step.
	# Inside make or host-bounded.sh it is already covered. The registration
	# ends with this script: a BuildKit builder left by a failed build, or a
	# container a timeout orphaned, is the cleanup trap's, not quiet mode's.
	quiet_register docker-bounded "$mode" "$@"

	trap on_exit EXIT

	case "$mode" in
	build)
		TIMEOUT="${DOCKER_TIMEOUT:-$MODE_TIMEOUT_BUILD}"
		do_build "$@"
		;;
	run)
		# core=1:1: no core dumps reach the host crash reporter (a pipe
		# core_pattern ignores a 0 limit; the kernel skips the dump at 1).
		TIMEOUT="${DOCKER_TIMEOUT:-$MODE_TIMEOUT_DEFAULT}"
		timeout --kill-after="$KILL_AFTER" "$TIMEOUT" \
			docker run --init --label tartarus.ephemeral=true --label "tartarus.owner=$OWNER" --label "tartarus.job=$OWNER" --cpuset-cpus "$(host_island)" \
			--cpus 2 --memory 4g --pids-limit 512 --ulimit core=1:1 "$@"
		;;
	pull)
		TIMEOUT="${DOCKER_TIMEOUT:-$MODE_TIMEOUT_DEFAULT}"
		timeout --kill-after="$KILL_AFTER" "$TIMEOUT" docker pull "$@"
		;;
	inspect)
		TIMEOUT="${DOCKER_TIMEOUT:-$MODE_TIMEOUT_DEFAULT}"
		timeout --kill-after="$KILL_AFTER" "$TIMEOUT" docker buildx imagetools inspect "$@"
		;;
	esac
}

main "$@"
