/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "xc.h"

t_u32 xc_inc(t_u32 x)
{
    return t_wrap_add_u32(x, (t_u32)1U);
}
