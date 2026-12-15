/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r9_1.h"

t_i32 r9_1_pick(t_u32 idx)
{
    t_i32 table[2];
    t_assert(idx < 2U);
    table[0] = 10;
    return (table[idx] > 10) ? 1 : 0;
}
