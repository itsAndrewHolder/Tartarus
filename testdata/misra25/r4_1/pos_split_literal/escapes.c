/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "escapes.h"

t_u32 escapes_clamp(t_u32 value)
{
    const char * const text = "\x2e" "Z";
    t_u32 out = value;

    t_assert(value < 1000U);
    t_assert(text[0] != '\0');
    if (out > 8U) {
        out = 8U;
    }
    t_assert(out <= 8U);
    return out;
}
