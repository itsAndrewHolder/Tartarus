/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "hdrcode.h"

#include "hdrcode_impl.h"

t_u32 hdrcode_max(t_u32 a, t_u32 b)
{
    const t_u32 r = hdrcode_pick(a, b);
    t_assert(r <= 1000U);
    return r;
}
