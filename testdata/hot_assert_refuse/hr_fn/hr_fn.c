/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hr_fn.h"

static t_bool hr_fn_small(t_u32 v)
{
    return (v <= (t_u32)0xFFFFU) ? T_TRUE : T_FALSE;
}

t_u32 hr_fn_low(t_u32 x)
{
    t_u32 r = x & (t_u32)0xFFFFU;
    t_hot_assert(hr_fn_small(r));
    return r;
}
