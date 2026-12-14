/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

static t_u32 sum_pair(const t_u32 *pair)
{
    t_assert(pair != NULL);
    return pair[0] + pair[1];
}

t_u32 r18_6_local_sum(t_u32 base)
{
    t_u32 vals[2];
    const t_u32 *p;
    t_u32 total;

    t_assert(base < 1000U);
    vals[0] = base;
    vals[1] = base + 1U;
    p = &vals[0];
    total = sum_pair(p);
    return total;
}
