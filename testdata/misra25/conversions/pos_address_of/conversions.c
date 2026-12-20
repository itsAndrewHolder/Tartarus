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
    const conversions_step_t step = ((k % 2U) == 1U) ? &conversions_thrice : &conversions_twice;

    t_assert(n < 1000U);
    return (step == &conversions_twice) ? (conversions_twice)(n) : step(n);
}
