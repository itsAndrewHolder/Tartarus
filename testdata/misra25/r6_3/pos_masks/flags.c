/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "flags.h"

t_u32 flags_clamp(t_u32 value)
{
    t_u32 out = value & 15U;

    t_assert(value < 1000U);
    if (out > 8U) {
        out = 8U;
    }
    t_assert(out <= 8U);
    return out;
}
