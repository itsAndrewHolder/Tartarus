/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "conversions.h"

static t_u32 conversions_twice(t_u32 n)
{
    t_assert(n < 1000U);
    return n * 2U;
}

static t_u32 conversions_thrice(t_u32 n)
{
    t_assert(n < 1000U);
    return n * 3U;
}

t_u32 conversions_apply(t_u32 k, t_u32 n)
{
    static const conversions_step_t steps[2] = { &conversions_twice, &conversions_thrice };
    const void *slot = (const void *)steps[k % 2U];

    t_assert(n < 1000U);
    return (slot != NULL) ? steps[k % 2U](n) : n;
}
