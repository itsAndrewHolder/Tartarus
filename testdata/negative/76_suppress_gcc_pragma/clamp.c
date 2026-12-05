/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "clamp.h"

#pragma GCC diagnostic ignored "-Wconversion"

t_u32 clamp_max(t_u32 v, t_u32 hi)
{
    t_u32 out = v;

    if (v > hi) {
        out = hi;
    }
    return out;
}
