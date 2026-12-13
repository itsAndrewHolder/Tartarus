/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r0_0.h"

/* Clean helper name that must pass T-M25-R0-0 (CP 8.1). */
static t_u32 m25_example_ok(t_u32 x)
{
    t_assert(x <= 1000U);
    return x + 1U;
}

t_u32 r0_0_eval(t_u32 x)
{
    t_assert(x <= 1000U);
    return m25_example_ok(x);
}
