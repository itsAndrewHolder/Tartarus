/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "fixlock.h"

t_u32 fixlock_inc(t_u32 x)
{
    T_ASSERT(x < (t_u32)1000U);
    return x + (t_u32)1U;
}
