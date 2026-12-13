/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r8_18_19.h"

/* Tentative object definition in .c (no static/extern, no initializer): Rule 8.18. */
const t_u32 r8_18_19_val;

t_u32 r8_18_19_read(t_u32 x)
{
    t_assert(x <= 1000U);
    return x + r8_18_19_val;
}
