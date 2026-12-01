/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "ratch.h"

t_u32 ratch_step_a(t_u32 x)
{
    t_u32 acc;
    if (x > 1000UL) {
        return 0UL;
    }
    acc = x;
    acc = acc + (t_u32)1U;
    acc = acc + (t_u32)2U;
    acc = acc + (t_u32)3U;
    acc = acc + (t_u32)4U;
    acc = acc + (t_u32)5U;
    acc = acc + (t_u32)6U;
    acc = acc + (t_u32)7U;
    acc = acc + (t_u32)8U;
    acc = acc + (t_u32)9U;
    acc = acc + (t_u32)10U;
    return acc;
}

t_u32 ratch_step_b(t_u32 x)
{
    t_u32 acc;
    if (x > 1000UL) {
        return 0UL;
    }
    acc = x;
    acc = acc + (t_u32)2U;
    acc = acc + (t_u32)4U;
    acc = acc + (t_u32)6U;
    acc = acc + (t_u32)8U;
    acc = acc + (t_u32)10U;
    acc = acc + (t_u32)12U;
    acc = acc + (t_u32)14U;
    acc = acc + (t_u32)16U;
    acc = acc + (t_u32)18U;
    acc = acc + (t_u32)20U;
    return acc;
}
