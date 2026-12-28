/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "split.h"

t_i32 split_positive(t_i32 n, t_i32 d)
{
    return (d > 0) ? (n / d) : 0;
}

t_i32 split_rest(t_i32 n, t_i32 d)
{
    if ((d != 0) && (d != -1)) {
        return n % d;
    }
    return 0;
}

t_i32 split_small(t_i32 n, t_i32 d)
{
    if ((d == 0) || (n < -2147483647)) {
        return 0;
    }
    return n / d;
}

t_i32 split_weeks(t_i32 days)
{
    return days / 7;
}

t_u32 split_unsigned(t_u32 n, t_u32 d)
{
    return (d != 0U) ? (n / d) : 0U;
}
