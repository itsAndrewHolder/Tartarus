#!/bin/sh
# CP 8.21f near-assembly experiment: build, check and measure one lane inside
# the tartarus image. TestNearAsmExperiment (internal/timing) runs it through
# docker.RunToolInSandbox with the repository mounted read-only as the working
# directory; everything it builds goes to a fresh directory under /tmp.
#
#   run.sh <lane> time <first> <count> <case>[=<calls>]...
#                                           build, diff-exec (driver check),
#                                           code sizes, then paired timing on
#                                           TARTARUS_BENCH_CPU, one case at a
#                                           time, nothing else running: rounds
#                                           <first> to <first>+<count>-1, each
#                                           implementation's round in a fresh
#                                           process of its own after a
#                                           discarded warm-up round (CP
#                                           8.21k), in an order the round
#                                           rotates; every process but the
#                                           twin's ends with the replay of its
#                                           timed input stream beside the
#                                           twin. The batch
#                                           sizes are calibrated once per case
#                                           (CALLS <case> <n>..., n per
#                                           implementation), or given as
#                                           <case>=<n>,<n>,... by an earlier
#                                           run of the same case, so a case
#                                           split over several runs keeps one
#                                           calibration
#   run.sh <lane> count <case>...           build, then the dynamic
#                                           instruction count of each call
#                                           under QEMU (-one-insn-per-tb, one
#                                           "Trace" line per instruction)
#
# Lanes: x86_64-gcc, i386-gcc. C flags are the lanes' slice flags (-std=c89
# -pedantic-errors -O2 -ffp-contract=off, -ffreestanding for the routines,
# -m32 -msse2 -mfpmath=sse on i386-gcc). Controls (Andrew's scope,
# 2026-12-16): the twins' own sources again at -O3 (suffix _o3) and at
# -O2 -march=x86-64-v3 (suffix _v3), renamed with objcopy after the build.
set -eu

lane=${1:?usage: run.sh <lane> time <first> <count> <case>[=<calls>]... | run.sh <lane> count <case>...}
mode=${2:?mode}
shift 2

case $lane in
x86_64-gcc) laneflags=""; asm=asm_x86_64.S; qemu=qemu-x86_64 ;;
i386-gcc) laneflags="-m32 -msse2 -mfpmath=sse"; asm=asm_i386.S; qemu=qemu-i386 ;;
*) echo "run.sh: unknown lane $lane" >&2; exit 2 ;;
esac

src=testdata/near-asm
out=$(mktemp -d /tmp/near-asm.XXXXXX)
# shellcheck disable=SC2086 # laneflags is a word list
common="-std=c89 -pedantic-errors -ffp-contract=off -Wall -Wextra -Werror $laneflags -I$src -I$src/lane/$lane -Iinclude/lanes/$lane -Iinclude"

cc_obj() {
	obj=$1
	shift
	# shellcheck disable=SC2086
	gcc $common "$@" -c -o "$out/$obj" || { echo "run.sh: compile $obj FAILED" >&2; exit 1; }
}

# control <suffix> <flags...>: the twins rebuilt with other flags, the
# routines renamed _twin -> _<suffix> and every other global localized (the
# slice's own API would clash with the -O2 twin), except the i386 PIC thunks
# GCC emits in COMDAT groups shared with the other objects. objcopy renames
# first, so -G names the new symbols.
control() {
	sfx=$1
	shift
	cc_obj "twin_$sfx.tmp" -ffreestanding "$@" "$src/twin.c"
	cc_obj "twin_sha_$sfx.tmp" -ffreestanding -Icore/t_sha256 "$@" "$src/twin_sha.c"
	objcopy -w -G "na_copy_$sfx" -G "na_add8_$sfx" -G "na_addmul8_$sfx" -G '__x86.get_pc_thunk.*' \
		--redefine-sym na_copy_twin="na_copy_$sfx" --redefine-sym na_add8_twin="na_add8_$sfx" \
		--redefine-sym na_addmul8_twin="na_addmul8_$sfx" "$out/twin_$sfx.tmp" "$out/twin_$sfx.o" ||
		{ echo "run.sh: objcopy twin_$sfx FAILED" >&2; exit 1; }
	objcopy -w -G "na_sha_$sfx" -G '__x86.get_pc_thunk.*' --redefine-sym na_sha_twin="na_sha_$sfx" \
		"$out/twin_sha_$sfx.tmp" "$out/twin_sha_$sfx.o" ||
		{ echo "run.sh: objcopy twin_sha_$sfx FAILED" >&2; exit 1; }
}

cc_obj twin.o -O2 -ffreestanding "$src/twin.c"
cc_obj twin_sha.o -O2 -ffreestanding -Icore/t_sha256 "$src/twin_sha.c"
control o3 -O3
control v3 -O2 -march=x86-64-v3
cc_obj proto.o -O2 -ffreestanding "$src/proto.c"
cc_obj proto_bignum.o -O2 -ffreestanding "$src/lane/$lane/proto_bignum.c"
cc_obj gen_copy.o -O2 -ffreestanding "$src/gen_copy.c"
cc_obj gen_sha.o -O2 -ffreestanding "$src/gen_sha.c"
cc_obj gen_bignum.o -O2 -ffreestanding "$src/lane/$lane/gen_bignum.c"
cc_obj wrap.o -O2 -ffreestanding "$src/wrap.c"
# The one C99 file (CP 8.21k data point): -std=c99 after common's -std=c89.
cc_obj ll.o -O2 -ffreestanding -std=c99 "$src/ll.c"
cc_obj driver.o -O2 "$src/driver.c"
# shellcheck disable=SC2086
gcc $laneflags -c -o "$out/asm.o" "$src/$asm" || { echo "run.sh: assemble $asm FAILED" >&2; exit 1; }
# shellcheck disable=SC2086
gcc $laneflags -static -o "$out/driver" "$out"/*.o || { echo "run.sh: link FAILED" >&2; exit 1; }

# Code size, as data for the test: every text symbol of the routines' own
# objects (FN <addr> <size> <name>) and every direct call between them
# (CALL <caller addr> <callee addr>), so a routine's size counts the helpers
# it reaches (the twin SHA's entry is a 31-byte wrapper).
codemap() {
	nm -S --defined-only "$out/driver" >"$out/nm.txt" || { echo "run.sh: nm FAILED" >&2; exit 1; }
	for o in "$out"/*.o; do
		case $o in */driver.o) continue ;; esac
		nm --defined-only "$o" | awk '$2 ~ /^[tT]$/ { print $3 }'
	done | sort -u >"$out/ours.txt"
	awk 'NR == FNR { ours[$1] = 1; next } NF == 4 && ($3 == "t" || $3 == "T") && ($4 in ours) { print "FN", $1, $2, $4 }' \
		"$out/ours.txt" "$out/nm.txt" >"$out/fn.txt"
	cat "$out/fn.txt"
	# Fixed-width hex addresses: a plain sort orders them.
	lo=$(awk '{ print $2 }' "$out/fn.txt" | sort | head -n 1)
	last=$(sort -k 2,2 "$out/fn.txt" | tail -n 1)
	# shellcheck disable=SC2086 # split the FN line into its fields
	set -- $last
	hi=$(printf '%x' $((0x$2 + 0x$3)))
	# A call, or a jump to another function's first byte (a tail call, or a
	# branch to a ".cold" part GCC split off), is an edge.
	objdump -d --no-show-raw-insn --start-address="0x$lo" --stop-address="0x$hi" "$out/driver" >"$out/dis.txt" ||
		{ echo "run.sh: objdump FAILED" >&2; exit 1; }
	# MN <function addr> <mnemonic> <count>: what each function is made of,
	# the evidence for a gap's cause (adc, setc, mul, vector moves, ...).
	awk '/^[0-9a-f]+ <[^>]*>:$/ { cur = $1; next }
		$1 ~ /^[0-9a-f]+:$/ && NF >= 2 && cur != "" {
			m = $2
			if (m == "rep" || m == "repz" || m == "repnz" || m == "lock" || m == "notrack" || m == "bnd" || m == "data16") { m = m "_" $3 }
			n[cur " " m]++
		}
		$2 ~ /^call/ && $3 ~ /^[0-9a-f]+$/ { print "CALL", cur, $3 }
		$2 ~ /^j/ && $3 ~ /^[0-9a-f]+$/ && $4 ~ /^<[^+>]*>$/ { print "CALL", cur, $3 }
		END { for (k in n) print "MN", k, n[k] }' "$out/dis.txt"
}

case $mode in
time)
	first=${1:?first round}
	count=${2:?round count}
	shift 2
	case $first$count in *[!0-9]*)
		echo "run.sh: time: <first> and <count> are whole numbers" >&2
		exit 2
		;;
	esac
	"$out/driver" check || { echo "run.sh: driver check FAILED" >&2; exit 1; }
	codemap
	cpu=${TARTARUS_BENCH_CPU:?TARTARUS_BENCH_CPU unset}
	# CP 8.21k layout spread: the batch sizes are calibrated once per case,
	# then every implementation's round runs in a fresh process (its own
	# memory layout) that warms up for one round and discards it.
	for arg in "$@"; do
		c=${arg%%=*}
		if [ "$c" = "$arg" ]; then
			calls=$(taskset -c "$cpu" "$out/driver" calls "$c") || { echo "run.sh: calls $c FAILED" >&2; exit 1; }
		else
			calls=$(printf '%s\n' "${arg#*=}" | tr ',' ' ')
		fi
		# shellcheck disable=SC2086 # calls is a word list
		echo CALLS "$c" $calls
		# shellcheck disable=SC2086 # calls is a word list: one per implementation
		np=$(printf '%s\n' $calls | wc -l)
		r=$first
		while [ "$r" -lt $((first + count)) ]; do
			# One process per implementation (CP 8.21k: each is its process's
			# first and only runner), in the order the round rotates.
			slot=0
			while [ "$slot" -lt "$np" ]; do
				# shellcheck disable=SC2086 # calls is a word list
				taskset -c "$cpu" "$out/driver" time "$c" "$r" "$slot" $calls ||
					{ echo "run.sh: time $c round $r slot $slot FAILED" >&2; exit 1; }
				slot=$((slot + 1))
			done
			r=$((r + 1))
		done
	done
	;;
count)
	for c in "$@"; do
		case $c in copy1048576*) k=1 ;; copy4096*) k=4 ;; *) k=16 ;; esac
		impls=$("$out/driver" impls "$c") || { echo "run.sh: impls $c FAILED" >&2; exit 1; }
		base=$($qemu -cpu max -one-insn-per-tb -d exec,nochain "$out/driver" count "$c" twin 0 2>&1 >/dev/null | grep -c '^Trace') ||
			{ echo "run.sh: count $c base FAILED" >&2; exit 1; }
		for impl in $impls; do
			n=$($qemu -cpu max -one-insn-per-tb -d exec,nochain "$out/driver" count "$c" "$impl" "$k" 2>&1 >/dev/null | grep -c '^Trace') ||
				{ echo "run.sh: count $c $impl FAILED" >&2; exit 1; }
			echo "COUNT $c $impl $k $base $n"
		done
	done
	;;
*)
	echo "run.sh: unknown mode $mode" >&2
	exit 2
	;;
esac
