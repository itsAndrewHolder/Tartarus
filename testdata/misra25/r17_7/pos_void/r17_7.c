/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_7.h"

static void r17_7_touch(t_u32 *out, t_u32 x)
{
    t_assert(out != NULL);
    t_assert(x <= 1000U);
    if (out != NULL) {
        *out = x + 1U;
    }
}

static t_u32 r17_7_calc(t_u32 x)
{
    t_assert(x <= 1000U);
    return x + 2U;
}

t_u32 r17_7_run(t_u32 *out, t_u32 x)
{
    t_assert(out != NULL);
    t_assert(x <= 1000U);
    if (out == NULL) {
        return 0U;
    }
    r17_7_touch(out, x);
    (void)r17_7_calc(x);
    return *out;
}
