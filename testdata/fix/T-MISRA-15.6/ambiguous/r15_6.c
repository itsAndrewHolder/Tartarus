/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r15_6.h"

t_u32 r15_6_clamp(t_u32 x)
{
    t_u32 r;
    if (x > 100U) r = 100U; else r = x;
    return r;
}
