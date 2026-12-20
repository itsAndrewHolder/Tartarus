#!/usr/bin/env bash
# scripts/test-bench-irqs.sh -- tests scripts/bench-irqs.sh (CP 8.21l) on a
# fake /proc, /sys, /run and / : no root, nothing on the host changes. A
# kernel-managed interrupt is a read-only smp_affinity_list (so run this as a
# normal user: root ignores the mode).
# Run from anywhere: bash scripts/test-bench-irqs.sh
set -euo pipefail

SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
BI="$SCRIPT_DIR/bench-irqs.sh"

fail() {
	printf 'test-bench-irqs: FAIL: %s\n' "$*" >&2
	exit 1
}

[ "$(id -u)" -ne 0 ] || fail "run as a normal user: the fake managed interrupt is a read-only file, which root can write"
WORK=$(mktemp -d "${TMPDIR:-/tmp}/bench-irqs-test.XXXXXX") || fail "mktemp failed"
trap 'chmod -R u+w "$WORK" 2>/dev/null; rm -rf "$WORK"' EXIT HUP INT TERM

# tree <dir> <online> <default mask>: a fake machine, bench CPU 11 with SMT
# sibling 10, and these interrupts:
#   0   no handler                    (skipped)
#   1   i8042         0-9,12-15       (already off the bench CPUs)
#   42  PCIe bwctrl, PCIe PME 0-15    (movable; a name with spaces)
#   101 nvme0q8       11, read-only   (kernel-managed)
#   115 snd_hda_intel:card1 0-15      (movable)
#   120 PIXA3854:00   0-15, read-only, no effective CPU (chained GPIO)
tree() {
	local t=$1 n
	mkdir -p "$t/sys/devices/system/cpu/cpu11/topology" "$t/proc/irq" "$t/run" "$t/root"
	printf '%s\n' "$2" >"$t/sys/devices/system/cpu/online"
	printf '10-11\n' >"$t/sys/devices/system/cpu/cpu11/topology/thread_siblings_list"
	printf '%s\n' "$3" >"$t/proc/irq/default_smp_affinity"
	for n in 0 1 42 101 115 120; do mkdir -p "$t/proc/irq/$n"; done
	printf '0-15\n' >"$t/proc/irq/0/smp_affinity_list"
	printf '0-9,12-15\n' >"$t/proc/irq/1/smp_affinity_list"
	mkdir -p "$t/proc/irq/1/i8042"
	printf '0-15\n' >"$t/proc/irq/42/smp_affinity_list"
	mkdir -p "$t/proc/irq/42/PCIe bwctrl" "$t/proc/irq/42/PCIe PME"
	printf '11\n' >"$t/proc/irq/101/smp_affinity_list"
	printf '11\n' >"$t/proc/irq/101/effective_affinity_list"
	chmod 444 "$t/proc/irq/101/smp_affinity_list"
	printf '0-15\n' >"$t/proc/irq/120/smp_affinity_list"
	: >"$t/proc/irq/120/effective_affinity_list"
	chmod 444 "$t/proc/irq/120/smp_affinity_list"
	mkdir -p "$t/proc/irq/120/PIXA3854:00"
	mkdir -p "$t/proc/irq/101/nvme0q8"
	printf '0-15\n' >"$t/proc/irq/115/smp_affinity_list"
	mkdir -p "$t/proc/irq/115/snd_hda_intel:card1"
}

# interrupts <dir> <nvme on CPU 11> <audio on CPU 11> <RES> <CAL> <TLB>
interrupts() {
	{
		printf '%11s' ''
		for c in $(seq 0 15); do printf ' %10s' "CPU$c"; done
		printf '\n'
		row() {
			printf '%4s:' "$1"
			for c in $(seq 0 15); do
				if [ "$c" -eq 11 ]; then printf ' %10s' "$2"; else printf ' %10s' 7; fi
			done
			shift 2
			printf ' %s\n' "$*"
		}
		row 101 "$2" IR-PCI-MSIX-0000:02:00.0 8-edge nvme0q8
		row 115 "$3" IR-PCI-MSI-0000:c1:00.6 0-edge snd_hda_intel:card1
		row LOC 9999 Local timer interrupts
		row RES "$4" Rescheduling interrupts
		row CAL "$5" Function call interrupts
		row TLB "$6" TLB shootdowns
	} >"$1/proc/interrupts"
}

use() {
	export BENCH_IRQS_PROC=$1/proc BENCH_IRQS_SYS=$1/sys BENCH_IRQS_RUN=$1/run BENCH_IRQS_ROOT=$1/root
}

T=$WORK/m1
tree "$T" 0-15 ffff
interrupts "$T" 100 20 5 6 7
use "$T"

# --- 1: check lists every interrupt that can land on the bench CPUs ---
rc=0
out=$("$BI" --cpu 11 check 2>&1) || rc=$?
[ "$rc" -eq 1 ] || fail "1: check passed with movable interrupts on the bench CPUs (rc $rc): $out"
for want in '115 snd_hda_intel:card1 (0-15)' '42 PCIe PME,PCIe bwctrl (0-15)' '101 nvme0q8 (11)' '120 PIXA3854:00 (0-15)' 'default for new interrupts includes the bench CPUs (ffff)' 'check FAILED: 4 interrupt(s)' 'bench CPUs 10-11'; do
	printf '%s\n' "$out" | grep -qF -- "$want" || fail "1: check output lacks '$want': $out"
done
! printf '%s\n' "$out" | grep -qE '(^|; )1 i8042|(^|; )0 ' || fail "1: check listed an interrupt off the bench CPUs or without a handler: $out"
rc=0
out=$("$BI" --cpu 11 check --quiet 2>&1) || rc=$?
[ "$rc" -eq 1 ] && [ "$(printf '%s\n' "$out" | wc -l)" -eq 1 ] || fail "1: check --quiet is not one failure line (rc $rc): $out"

# --- 2: apply moves the movable ones and the default, records the kept one ---
out=$("$BI" --cpu 11 apply 2>&1) || fail "2: apply failed: $out"
[ "$(cat "$T/proc/irq/115/smp_affinity_list")" = 0-9,12-15 ] || fail "2: 115 not moved: $(cat "$T/proc/irq/115/smp_affinity_list")"
[ "$(cat "$T/proc/irq/42/smp_affinity_list")" = 0-9,12-15 ] || fail "2: 42 not moved"
[ "$(cat "$T/proc/irq/101/smp_affinity_list")" = 11 ] || fail "2: the managed interrupt changed"
[ "$(cat "$T/proc/irq/1/smp_affinity_list")" = 0-9,12-15 ] || fail "2: an interrupt off the bench CPUs changed"
[ "$(cat "$T/proc/irq/0/smp_affinity_list")" = 0-15 ] || fail "2: an interrupt without a handler changed"
[ "$(cat "$T/proc/irq/default_smp_affinity")" = f3ff ] || fail "2: default not f3ff: $(cat "$T/proc/irq/default_smp_affinity")"
[ "$(cat "$T/proc/irq/120/smp_affinity_list")" = 0-15 ] || fail "2: the chained interrupt changed"
[ "$(cat "$T/run/tartarus-bench-irqs.kept")" = "$(printf '101 nvme0q8\n120 PIXA3854:00')" ] || fail "2: kept record: $(cat "$T/run/tartarus-bench-irqs.kept")"
printf '%s\n' "$out" | grep -qF 'check OK' || fail "2: apply did not end with a passing check: $out"

# --- 3: check passes now and names the kept interrupt; apply again is a no-op ---
out=$("$BI" --cpu 11 check 2>&1) || fail "3: check failed after apply: $out"
printf '%s\n' "$out" | grep -qF 'the kernel refused to move (a managed queue fires only for I/O from its own CPU): 101 nvme0q8 (11); 120 PIXA3854:00 (chained: runs where its parent interrupt does)' || fail "3: kept interrupts not named: $out"
[ -z "$("$BI" --cpu 11 check --quiet 2>&1)" ] || fail "3: check --quiet printed on a pass"
out=$("$BI" --cpu 11 apply 2>&1) || fail "3: a second apply failed: $out"
printf '%s\n' "$out" | grep -qF 'moved 0 interrupt(s)' || fail "3: a second apply moved something: $out"
# A record from another boot does not excuse an interrupt with another number.
printf '102 nvme0q8\n' >"$T/run/tartarus-bench-irqs.kept"
rc=0
"$BI" --cpu 11 check --quiet >/dev/null 2>&1 || rc=$?
[ "$rc" -eq 1 ] || fail "3: a stale kept record excused an interrupt"

# --- 4: a mask longer than 32 CPUs keeps its commas ---
T4=$WORK/m4
tree "$T4" 0-39 ff,ffffffff
interrupts "$T4" 0 0 0 0 0
use "$T4"
"$BI" --cpu 11 apply >/dev/null 2>&1 || fail "4: apply failed"
[ "$(cat "$T4/proc/irq/default_smp_affinity")" = ff,fffff3ff ] || fail "4: long mask: $(cat "$T4/proc/irq/default_smp_affinity")"
[ "$(cat "$T4/proc/irq/115/smp_affinity_list")" = 0-9,12-39 ] || fail "4: 115 on a 40-CPU machine: $(cat "$T4/proc/irq/115/smp_affinity_list")"

# --- 5: count and delta: what the bench CPU took during a step ---
use "$T"
"$BI" --cpu 11 count >"$WORK/snap" || fail "5: count failed"
grep -qx '101 100 nvme0q8' "$WORK/snap" || fail "5: count lacks the nvme line: $(cat "$WORK/snap")"
grep -qx 'CAL 6' "$WORK/snap" || fail "5: count lacks CAL: $(cat "$WORK/snap")"
! grep -q '^LOC' "$WORK/snap" || fail "5: count includes the timer"
interrupts "$T" 105 22 15 8 7
out=$("$BI" --cpu 11 delta "$WORK/snap") || fail "5: delta failed"
[ "$out" = 'bench-irqs: bench CPU 11 took 7 device interrupt(s) during the step (nvme0q8 5, snd_hda_intel:card1 2) and 12 IPI(s) (RES 10, CAL 2, TLB 0)' ] || fail "5: delta: $out"
: >"$WORK/empty"
! "$BI" --cpu 11 delta "$WORK/empty" >/dev/null 2>&1 || fail "5: delta accepted an empty snapshot"

# --- 6: install: a root-owned copy and a boot service running it, then apply ---
T6=$WORK/m6
tree "$T6" 0-15 ffff
interrupts "$T6" 0 0 0 0 0
use "$T6"
mkdir -p "$WORK/fakebin"
printf '#!/bin/sh\nprintf "systemctl %%s\\n" "$*" >>"%s/systemctl.log"\n' "$WORK" >"$WORK/fakebin/systemctl"
chmod +x "$WORK/fakebin/systemctl"
out=$(PATH="$WORK/fakebin:$PATH" "$BI" --cpu 11 install 2>&1) || fail "6: install failed: $out"
cmp -s "$BI" "$T6/root/usr/local/lib/tartarus/bench-irqs.sh" || fail "6: the installed copy differs from the script"
[ -x "$T6/root/usr/local/lib/tartarus/bench-irqs.sh" ] || fail "6: the installed copy is not executable"
unit=$T6/root/etc/systemd/system/tartarus-bench-irqs.service
grep -qx 'ExecStart=/usr/local/lib/tartarus/bench-irqs.sh --cpu 11 apply' "$unit" || fail "6: the service does not run the installed copy: $(cat "$unit")"
grep -qx 'WantedBy=multi-user.target' "$unit" || fail "6: the service is not started at boot"
grep -qx 'systemctl daemon-reload' "$WORK/systemctl.log" && grep -qx 'systemctl enable tartarus-bench-irqs.service' "$WORK/systemctl.log" ||
	fail "6: not reloaded and enabled: $(cat "$WORK/systemctl.log")"
[ "$(cat "$T6/proc/irq/115/smp_affinity_list")" = 0-9,12-15 ] || fail "6: install did not apply"
out=$("$BI" --cpu 11 check 2>&1) || fail "6: check failed after install: $out"
! printf '%s\n' "$out" | grep -q 'differs from this script' || fail "6: the fresh copy reported as different: $out"
printf '# edited\n' >>"$T6/root/usr/local/lib/tartarus/bench-irqs.sh"
out=$("$BI" --cpu 11 check 2>&1) || fail "6: check failed with a changed copy (it is information only): $out"
printf '%s\n' "$out" | grep -qF "the boot service's copy ($T6/root/usr/local/lib/tartarus/bench-irqs.sh) differs from this script: sudo scripts/bench-irqs.sh install updates it" ||
	fail "6: a changed copy was not reported: $out"
[ -z "$(find "$T6/run" -name '.tartarus-bench-irqs-unit.*')" ] || fail "6: install left its unit draft in run"
lib=$T6/root/usr/local/lib/tartarus
chmod g+w "$lib"
rc=0
out=$("$BI" --cpu 11 check 2>&1) || rc=$?
printf '%s\n' "$out" | grep -qF "check FAILED: the boot service runs $lib/bench-irqs.sh as root, but $lib is writable by its group or others (mode 775)" && [ "$rc" -eq 1 ] ||
	fail "6: a boot copy others can replace passed the check (rc $rc): $out"
chmod g-w "$lib"
out=$(PATH="$WORK/fakebin:$PATH" "$BI" --cpu 11 uninstall 2>&1) || fail "6: uninstall failed: $out"
[ ! -e "$unit" ] && [ ! -e "$T6/root/usr/local/lib/tartarus/bench-irqs.sh" ] || fail "6: uninstall left files"
grep -qx 'systemctl disable tartarus-bench-irqs.service' "$WORK/systemctl.log" || fail "6: uninstall did not disable the service"

# --- 6b: install refuses a directory others can write, and enables nothing ---
T6b=$WORK/m6b
tree "$T6b" 0-15 ffff
use "$T6b"
mkdir -p "$T6b/root/usr/local/lib/tartarus"
chmod 777 "$T6b/root/usr/local"
rc=0
out=$(PATH="$WORK/fakebin:$PATH" "$BI" --cpu 11 install 2>&1) || rc=$?
[ "$rc" -eq 2 ] && printf '%s\n' "$out" | grep -qF "refusing to enable a boot service that runs $T6b/root/usr/local/lib/tartarus/bench-irqs.sh as root: $T6b/root/usr/local is writable by its group or others (mode 777) (nothing enabled)" ||
	fail "6b: install into a directory others can write was not refused (rc $rc): $out"
[ ! -e "$T6b/root/usr/local/lib/tartarus/bench-irqs.sh" ] && [ ! -e "$T6b/root/etc/systemd/system/tartarus-bench-irqs.service" ] ||
	fail "6b: the refused install left a copy or a unit"
[ "$(cat "$T6b/proc/irq/115/smp_affinity_list")" = 0-15 ] || fail "6b: the refused install still applied"
chmod 755 "$T6b/root/usr/local"

# --- 8: a default naming only the bench CPUs becomes the other CPUs, never empty ---
T8=$WORK/m8
tree "$T8" 0-15 0c00
use "$T8"
out=$("$BI" --cpu 11 apply 2>&1) || fail "8: apply failed: $out"
[ "$(cat "$T8/proc/irq/default_smp_affinity")" = f3ff ] || fail "8: default became $(cat "$T8/proc/irq/default_smp_affinity"), want f3ff"
printf '0c00\n' >"$T8/proc/irq/default_smp_affinity"
rc=0
out=$("$BI" --cpu 11 check 2>&1) || rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -qF 'check FAILED: new interrupts can land on the bench CPUs 10-11 (the default mask)' ||
	fail "8: a check failing only on the default did not say so (rc $rc): $out"
use "$T"

# --- 7a: a test tree with the real / keeps the real boot service's rules ---
# (scripts/test-host-bounded.sh fakes only /proc and /sys: the ownership of a
# real installed copy is root's, never the caller's)
for m in install uninstall; do
	rc=0
	out=$(env -u BENCH_IRQS_ROOT "$BI" --cpu 11 "$m" 2>&1) || rc=$?
	[ "$rc" -eq 2 ] && printf '%s\n' "$out" | grep -qF "$m on a test tree (BENCH_IRQS_PROC) needs BENCH_IRQS_ROOT" ||
		fail "7a: $m on a half-faked tree was not refused (rc $rc): $out"
done
if [ -e /etc/systemd/system/tartarus-bench-irqs.service ]; then
	out=$(env -u BENCH_IRQS_ROOT "$BI" --cpu 11 check 2>&1) || :
	! printf '%s\n' "$out" | grep -q 'the boot service runs' || fail "7a: the real root-owned boot copy was judged against the caller: $out"
fi

# --- 7: on the real machine, apply and install refuse without root ---
for m in apply install uninstall; do
	rc=0
	out=$(env -u BENCH_IRQS_PROC -u BENCH_IRQS_SYS -u BENCH_IRQS_RUN -u BENCH_IRQS_ROOT "$BI" --cpu 11 "$m" 2>&1) || rc=$?
	[ "$rc" -eq 2 ] || fail "7: $m without root was not refused (rc $rc): $out"
	printf '%s\n' "$out" | grep -qF "$m needs root" || fail "7: $m: unexpected refusal: $out"
done

printf '%s\n' 'test-bench-irqs: all tests passed'
