#!/usr/bin/env bash
# scripts/bench-irqs.sh -- keep movable device interrupts off the bench CPUs
# (CP 8.21l; Andrew 2026-12-17, "Move now + keep").
#
# Timing steps (scripts/run-alone.sh) measure on the bench CPU
# (scripts/host-budget.sh bench-cpu, default 11). An interrupt handled there,
# or on its SMT sibling, lands inside a measurement. Most device interrupts
# can be moved; a kernel-managed queue interrupt (an NVMe queue bound to one
# CPU) cannot, and fires only when a task on that CPU does I/O.
#
# Usage: scripts/bench-irqs.sh [--cpu N] <mode>
#   check      Fails (exit 1) when an interrupt can land on the bench CPUs
#              that apply has not tried to move, or when the default for new
#              interrupts includes them. --quiet prints only a failure line.
#   count      Snapshot: interrupts taken so far on the bench CPU, one line
#              per device interrupt ("<irq> <count> <name>") and per IPI kind
#              ("RES|CAL|TLB <count>").
#   delta F    One line: what the bench CPU took since snapshot file F.
#   apply      Root: moves every interrupt that can land on the bench CPUs to
#              the other online CPUs, and the default for new ones; records
#              the ones the kernel keeps (managed) in /run, then runs check.
#   install    Root: a root-owned copy in /usr/local/lib/tartarus and a boot
#              service (tartarus-bench-irqs.service) that runs apply, then
#              apply now. Never runs this checkout's copy at boot.
#   uninstall  Root: removes both (interrupts go back at the next boot).
# --cpu N names the bench CPU (default: TARTARUS_BENCH_CPU, else
# scripts/host-budget.sh bench-cpu); the installed copy is given it.
#
# Test tree (scripts/test-bench-irqs.sh): BENCH_IRQS_PROC, BENCH_IRQS_SYS,
# BENCH_IRQS_RUN and BENCH_IRQS_ROOT replace /proc, /sys, /run and / ; with
# BENCH_IRQS_PROC set, apply and install run without root on that tree.
set -euo pipefail

me=bench-irqs
PROC=${BENCH_IRQS_PROC:-/proc}
SYS=${BENCH_IRQS_SYS:-/sys}
RUN=${BENCH_IRQS_RUN:-/run}
ROOT=${BENCH_IRQS_ROOT:-}
KEPT=$RUN/tartarus-bench-irqs.kept
UNIT_NAME=tartarus-bench-irqs.service
LIB_DIR=$ROOT/usr/local/lib/tartarus
UNIT_FILE=$ROOT/etc/systemd/system/$UNIT_NAME

die() {
	printf '%s: %s\n' "$me" "$*" >&2
	exit 2
}

# expand <list>: "0-3,8" -> "0 1 2 3 8"
expand() {
	local -a parts out=()
	local p a b i
	IFS=, read -r -a parts <<<"$1"
	for p in "${parts[@]}"; do
		case $p in
		'') ;;
		*-*)
			a=${p%-*} b=${p#*-}
			for ((i = a; i <= b; i++)); do out+=("$i"); done
			;;
		*) out+=("$p") ;;
		esac
	done
	echo "${out[*]}"
}

# compress <sorted numbers...>: "0 1 2 3 8" -> "0-3,8"
compress() {
	local out='' start='' prev='' n
	for n in "$@"; do
		if [ -n "$prev" ] && [ "$n" -eq $((prev + 1)) ]; then
			prev=$n
			continue
		fi
		[ -z "$start" ] || out+=${out:+,}$([ "$start" = "$prev" ] && echo "$start" || echo "$start-$prev")
		start=$n prev=$n
	done
	[ -z "$start" ] || out+=${out:+,}$([ "$start" = "$prev" ] && echo "$start" || echo "$start-$prev")
	echo "$out"
}

cpu=
quiet=0
args=()
while [ "$#" -gt 0 ]; do
	case $1 in
	--cpu)
		[ "$#" -ge 2 ] || die "--cpu needs a CPU number"
		cpu=$2
		shift 2
		;;
	--quiet)
		quiet=1
		shift
		;;
	*)
		args+=("$1")
		shift
		;;
	esac
done
set -- "${args[@]}"
[ "$#" -ge 1 ] || die "usage: bench-irqs.sh [--cpu N] check [--quiet]|count|delta <snapshot>|apply|install|uninstall"
mode=$1
shift

if [ -z "$cpu" ]; then
	if [ -n "${TARTARUS_BENCH_CPU:-}" ]; then
		cpu=$TARTARUS_BENCH_CPU
	else
		cpu=$("$(dirname -- "${BASH_SOURCE[0]}")/host-budget.sh" bench-cpu) || die "scripts/host-budget.sh bench-cpu FAILED (or pass --cpu N)"
	fi
fi
case $cpu in '' | *[!0-9]*) die "the bench CPU is a CPU number (got '$cpu')" ;; esac

# The bench CPUs: the bench CPU and its SMT siblings.
siblings=$(cat "$SYS/devices/system/cpu/cpu$cpu/topology/thread_siblings_list" 2>/dev/null || echo "$cpu")
declare -A bench=()
for c in $(expand "$siblings") "$cpu"; do bench[$c]=1; done
# shellcheck disable=SC2046 # word splitting of the sorted CPU numbers is wanted
bench_list=$(compress $(printf '%s\n' "${!bench[@]}" | sort -n))
online=$(cat "$SYS/devices/system/cpu/online") || die "cannot read $SYS/devices/system/cpu/online"
others=()
for c in $(expand "$online"); do [ -n "${bench[$c]:-}" ] || others+=("$c"); done
[ "${#others[@]}" -gt 0 ] || die "no online CPU outside the bench CPUs $bench_list"
allowed=$(compress "${others[@]}")

# touches_bench <list>: does the CPU list include a bench CPU?
touches_bench() {
	local c
	for c in $(expand "$1"); do [ -z "${bench[$c]:-}" ] || return 0; done
	return 1
}

# handler <irq>: the names of the irq's handlers ("" when it has none), in C
# order: the boot service and a user's shell must spell a name the same way,
# or the kept record would not match.
handler() {
	find "$PROC/irq/$1" -mindepth 1 -maxdepth 1 -type d -printf '%f\n' 2>/dev/null | LC_ALL=C sort | paste -sd, -
}

# mask_bit <hex mask> <cpu>: is the CPU's bit set? default_has_bench <hex
# mask>: is any bench CPU's?
mask_bit() {
	local m=${1//,/} c=$2 d
	[ $((c / 4)) -lt ${#m} ] || return 1
	d=${m:$((${#m} - 1 - c / 4)):1}
	[ $(((16#$d >> (c % 4)) & 1)) -eq 1 ]
}
default_has_bench() {
	local c
	for c in "${!bench[@]}"; do ! mask_bit "$1" "$c" || return 0; done
	return 1
}

# mask_without_bench <hex mask>: the mask with the bench CPUs' bits cleared,
# commas where they were.
mask_without_bench() {
	local m=$1 out='' i ch digit=0 v c
	for ((i = ${#m} - 1; i >= 0; i--)); do
		ch=${m:i:1}
		if [ "$ch" = , ]; then
			out=",$out"
			continue
		fi
		v=$((16#$ch))
		for c in "${!bench[@]}"; do
			[ $((c / 4)) -ne "$digit" ] || v=$((v & ~(1 << (c % 4))))
		done
		out=$(printf '%x' "$v")$out
		digit=$((digit + 1))
	done
	echo "$out"
}

# mask_of_cpus <hex mask> <cpu>...: a mask of the same shape (digits and
# commas) with exactly the given CPUs' bits set.
mask_of_cpus() {
	local m=$1 out='' i ch digit=0 v c
	shift
	for ((i = ${#m} - 1; i >= 0; i--)); do
		ch=${m:i:1}
		if [ "$ch" = , ]; then
			out=",$out"
			continue
		fi
		v=0
		for c in "$@"; do
			[ $((c / 4)) -ne "$digit" ] || v=$((v | (1 << (c % 4))))
		done
		out=$(printf '%x' "$v")$out
		digit=$((digit + 1))
	done
	echo "$out"
}

# mask_is_empty <hex mask>: no bit set.
mask_is_empty() {
	case ${1//[0,]/} in '') return 0 ;; *) return 1 ;; esac
}

# owned_safely <path>: the path and every directory above it (up to / , or
# the test root) belong to root (the caller, under BENCH_IRQS_ROOT) and nobody else
# can write them; else prints why. The boot service runs the installed copy
# as root, so a user who could replace it, or rename a directory above it,
# could run anything as root at the next boot.
owned_safely() {
	local p=$1 want=0 o m
	[ -z "$ROOT" ] || want=$(id -u)
	while :; do
		read -r o m < <(stat -c '%u %a' -- "$p" 2>/dev/null) || {
			echo "$p: cannot stat"
			return 1
		}
		[ "$o" = "$want" ] || {
			echo "$p belongs to uid $o, not $want"
			return 1
		}
		[ $((8#$m & 8#022)) -eq 0 ] || {
			echo "$p is writable by its group or others (mode $m)"
			return 1
		}
		[ "$p" != / ] && [ "$p" != "${ROOT:-/}" ] || return 0
		p=$(dirname -- "$p")
	done
}

# join <items...>: "a; b; c"
join() {
	local out='' x
	for x in "$@"; do out+=${out:+; }$x; done
	echo "$out"
}

# kept_has <irq> <name>: did apply record this interrupt as kept by the kernel?
kept_has() {
	[ -r "$KEPT" ] && grep -qxF -- "$1 $2" "$KEPT"
}

do_check() {
	local d irq aff name movable=() kept=() default fail=0
	for d in "$PROC"/irq/[0-9]*; do
		irq=${d##*/}
		aff=$(cat "$d/smp_affinity_list" 2>/dev/null) || continue
		name=$(handler "$irq")
		[ -n "$name" ] || continue
		touches_bench "$aff" || continue
		if kept_has "$irq" "$name"; then
			# No effective CPU: a chained interrupt (a GPIO line behind its
			# pin controller), handled wherever its parent interrupt is.
			if [ -n "$(cat "$d/effective_affinity_list" 2>/dev/null)" ]; then
				kept+=("$irq $name ($aff)")
			else
				kept+=("$irq $name (chained: runs where its parent interrupt does)")
			fi
		else
			movable+=("$irq $name ($aff)")
		fi
	done
	default=$(cat "$PROC/irq/default_smp_affinity" 2>/dev/null || echo '')
	if [ "$quiet" -eq 0 ]; then
		echo "$me: bench CPUs $bench_list (bench CPU $cpu and its SMT siblings); other online CPUs $allowed"
		[ "${#kept[@]}" -eq 0 ] || echo "$me: the kernel refused to move (a managed queue fires only for I/O from its own CPU): $(join "${kept[@]}")"
		if [ -e "$LIB_DIR/bench-irqs.sh" ] && ! cmp -s "$LIB_DIR/bench-irqs.sh" "${BASH_SOURCE[0]}"; then
			echo "$me: the boot service's copy ($LIB_DIR/bench-irqs.sh) differs from this script: sudo scripts/bench-irqs.sh install updates it"
		fi
	fi
	if [ "${#movable[@]}" -gt 0 ]; then
		fail=1
		[ "$quiet" -eq 1 ] || echo "$me: can land on the bench CPUs: $(join "${movable[@]}")"
	fi
	if [ -n "$default" ] && default_has_bench "$default"; then
		fail=1
		[ "$quiet" -eq 1 ] || echo "$me: the default for new interrupts includes the bench CPUs ($default)"
	fi
	if [ -e "$UNIT_FILE" ] && ! why=$(owned_safely "$LIB_DIR/bench-irqs.sh"); then
		echo "$me: check FAILED: the boot service runs $LIB_DIR/bench-irqs.sh as root, but $why: sudo scripts/bench-irqs.sh uninstall, fix the owner or mode, then install"
		return 1
	fi
	if [ "$fail" -eq 1 ]; then
		if [ "${#movable[@]}" -gt 0 ]; then
			echo "$me: check FAILED: ${#movable[@]} interrupt(s) can land on the bench CPUs $bench_list (or new ones can): sudo scripts/bench-irqs.sh apply moves them, install keeps them moved across reboots"
		else
			echo "$me: check FAILED: new interrupts can land on the bench CPUs $bench_list (the default mask): sudo scripts/bench-irqs.sh apply moves them, install keeps them moved across reboots"
		fi
		return 1
	fi
	[ "$quiet" -eq 1 ] || echo "$me: check OK: no movable interrupt can land on the bench CPUs $bench_list"
}

# do_count: the bench CPU's column of /proc/interrupts.
do_count() {
	awk -v want="CPU$cpu" '
		NR == 1 { for (i = 1; i <= NF; i++) if ($i == want) col = i; next }
		!col { exit 2 }
		{
			label = $1; sub(/:$/, "", label)
			if (label ~ /^[0-9]+$/) { print label, $(col + 1), $NF }
			else if (label == "RES" || label == "CAL" || label == "TLB") { print label, $(col + 1) }
		}' "$PROC/interrupts" || die "CPU $cpu is not a column of $PROC/interrupts (offline?)"
}

do_delta() {
	local snap=$1
	[ -s "$snap" ] || die "delta: no snapshot $snap (or an empty one)"
	do_count | awk -v cpu="$cpu" '
		NR == FNR { before[$1] = $2; next }
		{
			d = $2 - ($1 in before ? before[$1] : 0)
			if ($1 ~ /^[0-9]+$/) { dev += d; if (d > 0) { n++; name[n] = $3; cnt[n] = d } }
			else { ipi += d; kind[$1] = d }
		}
		END {
			for (i = 1; i <= n; i++) for (j = i + 1; j <= n; j++) if (cnt[j] > cnt[i]) {
				t = cnt[i]; cnt[i] = cnt[j]; cnt[j] = t; t = name[i]; name[i] = name[j]; name[j] = t }
			top = ""
			for (i = 1; i <= n && i <= 3; i++) top = top (i > 1 ? ", " : "") name[i] " " cnt[i]
			if (n > 3) top = top ", ..."
			printf "bench-irqs: bench CPU %d took %d device interrupt(s) during the step%s and %d IPI(s) (RES %d, CAL %d, TLB %d)\n",
				cpu, dev, (top == "" ? "" : " (" top ")"), ipi, kind["RES"], kind["CAL"], kind["TLB"]
		}' "$snap" -
}

need_root() {
	[ "$(id -u)" -eq 0 ] || [ -n "${BENCH_IRQS_PROC:-}" ] || die "$mode needs root: sudo $0 $mode"
	case $mode in install | uninstall)
		# A test tree replaces / too, or install would touch the real one.
		[ -z "${BENCH_IRQS_PROC:-}" ] || [ -n "$ROOT" ] || die "$mode on a test tree (BENCH_IRQS_PROC) needs BENCH_IRQS_ROOT"
		;;
	esac
}

do_apply() {
	local d irq aff name moved=0 tmp default new
	need_root
	tmp=$(mktemp "$RUN/.tartarus-bench-irqs.XXXXXX") || die "mktemp in $RUN FAILED"
	for d in "$PROC"/irq/[0-9]*; do
		irq=${d##*/}
		aff=$(cat "$d/smp_affinity_list" 2>/dev/null) || continue
		name=$(handler "$irq")
		[ -n "$name" ] || continue
		touches_bench "$aff" || continue
		if { printf '%s\n' "$allowed" >"$d/smp_affinity_list"; } 2>/dev/null &&
			! touches_bench "$(cat "$d/smp_affinity_list")"; then
			echo "$me: moved $irq $name: $aff -> $allowed"
			moved=$((moved + 1))
		else
			echo "$me: kept $irq $name on $aff (the kernel refused the move)"
			printf '%s %s\n' "$irq" "$name" >>"$tmp"
		fi
	done
	chmod 644 "$tmp"
	mv -f "$tmp" "$KEPT"
	default=$(cat "$PROC/irq/default_smp_affinity") || die "cannot read $PROC/irq/default_smp_affinity"
	if default_has_bench "$default"; then
		# Never an empty default: one that named only bench CPUs becomes the
		# other online CPUs.
		new=$(mask_without_bench "$default")
		! mask_is_empty "$new" || new=$(mask_of_cpus "$default" $(expand "$allowed"))
		mask_is_empty "$new" && die "no CPU left for new interrupts (default $default): FAILED"
		printf '%s\n' "$new" >"$PROC/irq/default_smp_affinity" ||
			die "writing $PROC/irq/default_smp_affinity FAILED"
		echo "$me: default for new interrupts: $default -> $(cat "$PROC/irq/default_smp_affinity")"
	fi
	echo "$me: moved $moved interrupt(s) off the bench CPUs $bench_list"
	do_check
}

do_install() {
	local own=(-o root -g root) why unit
	need_root
	[ -z "$ROOT" ] || own=()
	install -D "${own[@]}" -m 0755 "${BASH_SOURCE[0]}" "$LIB_DIR/bench-irqs.sh" || die "install $LIB_DIR/bench-irqs.sh FAILED"
	why=$(owned_safely "$LIB_DIR/bench-irqs.sh") || {
		rm -f "$LIB_DIR/bench-irqs.sh"
		die "refusing to enable a boot service that runs $LIB_DIR/bench-irqs.sh as root: $why (nothing enabled)"
	}
	mkdir -p "$(dirname -- "$UNIT_FILE")"
	unit=$(mktemp "$RUN/.tartarus-bench-irqs-unit.XXXXXX") || die "mktemp in $RUN FAILED"
	cat >"$unit" <<EOF
# Installed by Tartarus scripts/bench-irqs.sh install (CP 8.21l): keeps
# movable interrupts off the bench CPUs $bench_list. Remove with
# scripts/bench-irqs.sh uninstall.
[Unit]
Description=Tartarus: keep movable interrupts off the bench CPUs
After=systemd-modules-load.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/lib/tartarus/bench-irqs.sh --cpu $cpu apply

[Install]
WantedBy=multi-user.target
EOF
	install "${own[@]}" -m 0644 "$unit" "$UNIT_FILE" || {
		rm -f "$unit"
		die "install $UNIT_FILE FAILED"
	}
	rm -f "$unit"
	systemctl daemon-reload || die "systemctl daemon-reload FAILED"
	systemctl enable "$UNIT_NAME" || die "systemctl enable $UNIT_NAME FAILED"
	echo "$me: installed $LIB_DIR/bench-irqs.sh and $UNIT_FILE (enabled: runs apply at every boot)"
	do_apply
}

do_uninstall() {
	need_root
	systemctl disable "$UNIT_NAME" 2>/dev/null || :
	rm -f "$UNIT_FILE" "$LIB_DIR/bench-irqs.sh"
	rmdir "$LIB_DIR" 2>/dev/null || :
	systemctl daemon-reload || die "systemctl daemon-reload FAILED"
	echo "$me: removed $UNIT_FILE and $LIB_DIR/bench-irqs.sh (interrupts return to the bench CPUs at the next boot)"
}

case $mode in
check) do_check ;;
count) do_count ;;
delta)
	[ "$#" -eq 1 ] || die "usage: bench-irqs.sh delta <snapshot>"
	do_delta "$1"
	;;
apply) do_apply ;;
install) do_install ;;
uninstall) do_uninstall ;;
*) die "unknown mode '$mode' (check, count, delta, apply, install, uninstall)" ;;
esac
