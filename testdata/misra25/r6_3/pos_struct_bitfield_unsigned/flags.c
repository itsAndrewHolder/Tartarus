/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "flags.h"

struct payload {
    t_u32 maximum : 4;
};

t_u32 flags_clamp(t_u32 value)
{
    const struct payload limit = { 8U };
    t_u32 out = value;

    t_assert(value < 1000U);
    if (out > limit.maximum) {
        out = limit.maximum;
    }
    t_assert(out <= 8U);
    return out;
}
