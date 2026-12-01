/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "bigstk.h"

t_u8 bigstk_sum(t_u32 n)
{
    t_u8 buf[2100];
    t_u32 i;
    t_u8 acc = (t_u8)0U;

    T_ASSERT(n <= (t_u32)16U);
    for (i = (t_u32)0U; i < n; i = i + (t_u32)1U) {
        buf[i] = (t_u8)i;
        acc = (t_u8)(acc + buf[i]);
    }
    return acc;
}
