/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "stampfix.h"

t_u8 stampfix_low(t_u32 word)
{
    t_u8 low;
    low = (t_u8)word;
    return low;
}

t_u8 stampfix_pick(t_u32 other)
{
    t_u8 mid = (t_u8)other;
    return mid;
}
