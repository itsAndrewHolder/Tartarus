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

t_u32 r17_13_apply(t_u32 k, t_u32 n)
{
    const volatile r17_13_step_fn *const even = &r17_13_twice;
    r17_13_step_fn const *const odd = &r17_13_thrice;
    const r17_13_step_fn *const step = ((k % 2U) == 0U) ? even : odd;

    t_assert(n < 1000U);
    return step(n);
}
