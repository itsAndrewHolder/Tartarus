/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "unused.h"

t_u32 unused_clamp(t_u32 value)
{
    t_u32 out = value;

    t_assert(value < 1000U);
spare:
    if (out > 8U) {
        out = 8U;
    }
    t_assert(out <= 8U);
    return out;
}
