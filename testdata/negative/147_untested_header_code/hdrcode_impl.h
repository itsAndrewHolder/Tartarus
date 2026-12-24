/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef HDRCODE_IMPL_H
#define HDRCODE_IMPL_H

#include "tartarus.h"

/* Returns v, or 1000 for a larger one. PLANTED: it returns 0. */
static t_u32 hdrcode_cap(t_u32 v)
{
    t_u32 r = v;
    if (v > 1000U) {
        r = 0U;
    }
    return r;
}

/* Returns the larger of two values, capped. */
static t_u32 hdrcode_pick(t_u32 a, t_u32 b)
{
    t_u32 r = b;
    if (a > b) {
        r = a;
    }
    if (r > 1000U) {
        r = hdrcode_cap(r);
    }
    return r;
}

#endif /* HDRCODE_IMPL_H */
