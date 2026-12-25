/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "urok.h"

void urok_acc(t_u64 *acc, t_u32 v)
{
    if (acc != NULL) {
        *acc = t_u64_add(*acc, t_u64_from_u32(v));
    }
}

t_u64 urok_max(t_u64 a, t_u64 b)
{
    t_u64 r;
    r = (t_u64_cmp(a, b) >= 0) ? a : b;
    return r;
}

t_u32 urok_mul_hi(t_u32 a, t_u32 b, t_u32 *lo)
{
    const t_u64 p = t_u64_mul_32x32(a, b);
    if (lo != NULL) {
        *lo = t_u64_lo(p);
    }
    return t_u64_hi(p);
}
