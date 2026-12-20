/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "unused.h"

static const t_u32 k_spare = 9U;

t_u32 unused_clamp(t_u32 value)
{
    const t_u32 out = (value > 8U) ? 8U : value;

    t_assert(value < 1000U);
    t_assert(out <= 8U);
    return out;
}
