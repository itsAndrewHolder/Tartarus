/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * DOS timing counter, C half (CP 6.10c). The counter is 32 bits wide, so
 * the high word is always zero: plain C, no instruction C lacks. The low
 * word needs port I/O with interrupts masked and stays in cycles.asm.
 */
#include "tartarus.h"
#include "tartarus_cycles.h"

t_u32 t_cycles_hi(void)
{
    return (t_u32)0U;
}
