/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/*
 * DOS interrupt-masking port kit in C (CP 9.5, Assembly ruling A1, Andrew
 * 2026-12-17): Open Watcom's _disable/_enable intrinsics compiled inline with
 * -oi (one cli or sti instruction each, no assembly file and no library call).
 *
 * Single-core interrupt exclusion only (not multiprocessor memory ordering).
 * Open Watcom exposes void _disable(void) and void _enable(void) with no
 * FLAGS-read intrinsic, so this port-kit pair assumes interrupts were enabled
 * on entry and does not preserve a pre-existing IF == 0 state (e.g. ISRs).
 * Linked into a DOS program only when a selected source calls it.
 */
#include <i86.h>
#include "tartarus.h"
#include "tartarus_rt_asm.h"

void t_dos_irq_disable(void)
{
    _disable();
}

void t_dos_irq_enable(void)
{
    _enable();
}
