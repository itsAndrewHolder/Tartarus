/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r10_3.h"

t_u8 r10_3_low(t_u32 word)
{
    t_u8 low;
    t_u8 high;
    low = word; high = word;
    return (t_u8)(low | high);
}

t_u8 r10_3_pick(t_u32 other)
{
    return (t_u8)other;
}
