/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

t_u32 essential_count(t_u32 a, t_u32 b)
{
    t_u32 n = 0U;

    n = n + (t_u32)(a == b);
    return n;
}
