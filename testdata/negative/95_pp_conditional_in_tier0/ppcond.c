/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "ppcond.h"

t_u32 ppcond_twice(t_u32 a)
{
    t_assert(a <= 0x7FFFFFFFU);
    return t_wrap_add_u32(a, a);
}
