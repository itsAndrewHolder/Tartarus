/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_7.h"

static r17_7_status_t r17_7_step(t_u32 *out, t_u32 x)
{
    t_assert(out != NULL);
    t_assert(x <= 1000U);
    *out = x + 1U;
    return R17_7_OK;
}

r17_7_status_t r17_7_run(t_u32 *out, t_u32 x)
{
    t_assert(out != NULL);
    t_assert(x <= 1000U);
    r17_7_step(out, x);
    return R17_7_OK;
}
