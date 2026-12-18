/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

t_u32 essential_count(t_u32 a, t_u32 b)
{
    return (a == b) ? 1U : 0U;
}

essential_color_t essential_color(t_u8 raw)
{
    static const essential_color_t colors[3] = { ESSENTIAL_RED, ESSENTIAL_GREEN, ESSENTIAL_BLUE };
    const essential_color_t c = colors[(t_u32)raw % 3U];

    t_assert((t_u32)c < 3U);
    return c;
}
