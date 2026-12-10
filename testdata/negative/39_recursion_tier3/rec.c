/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason="Tier 3 recursion ban fixture (CP 7.7, Q22)" */
#include "rec.h"

/* Direct recursion: rec_sum calls itself. */
t_u32 rec_sum(t_u32 n)
{
    t_u32 r = 0U;
    t_assert(n <= 100U);
    if (n > 0U) {
        r = n + rec_sum(n - 1U);
    }
    return r;
}

/* Mutual recursion: rec_even and rec_odd call each other. */
t_u32 rec_even(t_u32 n)
{
    t_u32 r = 1U;
    t_assert(n <= 100U);
    if (n > 0U) {
        r = rec_odd(n - 1U);
    }
    return r;
}

t_u32 rec_odd(t_u32 n)
{
    t_u32 r = 0U;
    t_assert(n <= 100U);
    if (n > 0U) {
        r = rec_even(n - 1U);
    }
    return r;
}
