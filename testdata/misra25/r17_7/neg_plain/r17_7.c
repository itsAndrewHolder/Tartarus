/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_7.h"

static t_u32 r17_7_helper(t_u32 x)
{
    t_assert(x <= 1000U);
    return x + 1U;
}

t_u32 r17_7_run(t_u32 x)
{
    t_assert(x <= 1000U);
    r17_7_helper(x);
    return x;
}
