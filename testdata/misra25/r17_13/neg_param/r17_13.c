/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_13.h"

static t_u32 r17_13_twice(t_u32 n)
{
    t_assert(n < 1000U);
    return n * 2U;
}

static t_u32 r17_13_thrice(t_u32 n)
{
    t_assert(n < 1000U);
    return n * 3U;
}

static t_u32 r17_13_run(const r17_13_step_fn step, t_u32 n)
{
    t_assert(n < 1000U);
    return step(n);
}

t_u32 r17_13_apply(t_u32 k, t_u32 n)
{
    r17_13_step_fn *const step = ((k % 2U) == 0U) ? &r17_13_twice : &r17_13_thrice;

    t_assert(n < 1000U);
    return r17_13_run(step, n);
}
