/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hot_assert.h"

t_u32 hot_assert_clamp(t_u32 x)
{
    t_u32 r = x;
    if (r > (t_u32)100U) {
        r = (t_u32)100U;
    }
    t_hot_assert(r <= (t_u32)100U);
    return r;
}

t_u32 hot_assert_limit(t_u32 a)
{
    t_hot_assert(a < (t_u32)1000U);
    return a / (t_u32)2U;
}

t_u32 hot_assert_sum(const t_u8 *p, t_u32 n)
{
    t_u32 i;
    t_u32 s = (t_u32)0U;
    t_assert(p != NULL);
    t_hot_assert(n <= (t_u32)8U);
    for (i = (t_u32)0U; (i < n) && (i < (t_u32)8U); ++i) {
        s += (t_u32)p[i];
    }
    return s;
}

t_u32 hot_assert_odd(t_u32 x)
{
    t_u32 c = hot_assert_clamp(x);
    if (c > (t_u32)100U) {
        t_hot_assert(c != (t_u32)0U);
        c = (t_u32)0U;
    }
    return c;
}
