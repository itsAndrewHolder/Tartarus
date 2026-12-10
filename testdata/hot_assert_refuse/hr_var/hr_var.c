/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hr_var.h"

t_u32 hr_var_param(t_u32 x, t_u32 y)
{
    t_hot_assert((x & y) <= x);
    return x;
}

t_u32 hr_var_local(t_u32 x)
{
    t_u32 m = x & (t_u32)0xFFU;
    t_hot_assert(m <= (t_u32)0xFFU);
    return x;
}
