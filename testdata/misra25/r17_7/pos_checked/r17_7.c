/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_7.h"

static r17_7_status_t r17_7_step(t_u32 *out, t_u32 x)
{
    t_assert(out != NULL);
    if ((out == NULL) || (x > 1000U)) {
        return R17_7_ERR_RANGE;
    }
    *out = x + 1U;
    return R17_7_OK;
}

static t_u32 r17_7_add(t_u32 a, t_u32 b)
{
    t_assert(a <= 1001U);
    t_assert(b <= 100U);
    return a + b;
}

r17_7_status_t r17_7_run(t_u32 *out, t_u32 x)
{
    r17_7_status_t st;
    t_assert(out != NULL);
    if (out == NULL) {
        return R17_7_ERR_RANGE;
    }
    st = r17_7_step(out, x);
    if (st != R17_7_OK) {
        return st;
    }
    *out = r17_7_add(*out, 1U);
    return R17_7_OK;
}
