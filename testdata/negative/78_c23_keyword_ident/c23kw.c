/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "c23kw.h"

t_u32 c23kw_low_bit(t_u32 flags)
{
    t_u32 bool = flags & 1U;

    return bool;
}
