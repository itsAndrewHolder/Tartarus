/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r11_11.h"

t_u32 r11_11_read(const t_u32 *p, t_u32 fallback)
{
    t_u32 value = fallback;
    const t_u32 *q = NULL;
    t_assert(fallback <= 1000U);
    if (p && !q) {
        value = *p;
    }
    return value;
}
