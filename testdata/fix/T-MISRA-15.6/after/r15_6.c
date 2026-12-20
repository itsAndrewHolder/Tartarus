/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r15_6.h"

t_u32 r15_6_clamp(t_u32 x)
{
    t_u32 r;
    if (x > 100U) {
        r = 100U; /* the limit */
    }
    else {
        r = x;
    }
    return r;
}

t_u32 r15_6_sum(t_u32 n)
{
    t_u32 total = 0U;
    t_u32 i;
    t_assert(n <= 1000U);
    for (i = 0U; i < n; i++) {
        total += i;
    }
    while (total >= 100U) {
        total -= 100U;
    }
    return total;
}

t_u32 r15_6_digit(t_u32 x)
{
    t_u32 r = x;
    if (x > 9U) { r = 9U; }
    return r;
}
