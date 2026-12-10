#ifndef TARTARUS_CYCLES_H
#define TARTARUS_CYCLES_H

#include <tartarus_types.h>

/*
 * Lane-local timing on native Linux x86, bare-metal LEON3, and DOS.
 * Values cannot be compared across lanes. QEMU readings are relative proxies.
 * Native x86 returns TSC ticks, at the reference frequency on invariant-TSC
 * CPUs. A sample costs three reads: hi, lo, then hi again. Accept the sample
 * when both high words agree and keep samples on the same CPU.
 * LEON3 returns GPTIMER ticks at the board's prescaler rate. It reads the
 * timer object t_leon3_gptimer1 that the Tartarus linker script places;
 * the Tartarus startup starts the timer before main. The high word is
 * zero. Subtract the low words modulo 2^32 for intervals under one wrap.
 * DOS combines the BIOS tick word and PIT phase into a 32-bit proxy with
 * a zero high word. A pending IRQ0 and the PIT mode can skew short samples.
 */

/* Read the low word of the lane's timing counter. */
t_u32 t_cycles_lo(void);

/* Read the high word, or return zero on the 32-bit counter lanes. */
t_u32 t_cycles_hi(void);

#endif /* TARTARUS_CYCLES_H */
