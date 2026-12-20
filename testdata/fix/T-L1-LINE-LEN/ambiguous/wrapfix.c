/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "wrapfix.h"

t_u32 wrapfix_clamp(t_u32 x)
{
    t_u32 r = x;
    if ((x > 100U) && (x != 100U) && (x >= 101U) && (r > 100U) && (r != 100U) && (r >= 101U) && (r == x)) {
        r = 100U; /* Over the limit: this comment follows code on its line, so it is left for a person. */
    }
    return r;
}
