/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

const t_u32 *r18_6_fill_caller(t_u32 *buf, t_u32 len, t_u32 seed, const t_u32 **out_last)
{
    static const t_u32 fallback = 0U;
    const t_u32 *res = &fallback;

    t_assert((buf != NULL) && (out_last != NULL));
    t_assert((len <= 8U) && (seed < 1000U));
    if ((buf == NULL) || (out_last == NULL)) {
        return res;
    }
    if (len > 0U) {
        t_u32 i;
        for (i = 0U; i < len; ++i) {
            buf[i] = seed + i;
        }
        res = &buf[len - 1U];
    }
    *out_last = res;
    return res;
}
