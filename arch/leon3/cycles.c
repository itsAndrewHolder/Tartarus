/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * LEON3 timing counter (CP 6.10c; was cycles.sparc.S). GPTIMER timer 1 is a
 * memory-mapped register block that arch/leon3/leon3.ld places at
 * 0x80000310 as the object t_leon3_gptimer1, so C reads it as a volatile
 * object: no assembly and no integer-to-pointer conversion. The Tartarus
 * startup (t_leon3_start) runs it as a full-width auto-reloading
 * downcounter before main; t_cycles_lo complements it so ticks increase
 * modulo 2^32, and the high word is zero.
 */
#include "tartarus.h"
#include "tartarus_cycles.h"
#include "t_leon3_regs.h"

t_u32 t_cycles_lo(void)
{
    return ~t_leon3_gptimer1.value;
}

t_u32 t_cycles_hi(void)
{
    return (t_u32)0U;
}
