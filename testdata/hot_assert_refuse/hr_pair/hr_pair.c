/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hr_pair.h"

t_u32 hr_pair_keep(t_u32 x, t_u32 n)
{
    t_hot_assert((x & n) <= x);
    t_hot_assert((x | n) >= n);
    return x;
}
