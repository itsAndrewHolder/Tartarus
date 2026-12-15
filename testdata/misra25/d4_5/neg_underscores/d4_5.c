/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_5.h"

t_u32 d4_5_read(t_u32 value)
{
    t_u32 raw_count = value;
    t_u32 raw__count = raw_count;
    t_assert(raw__count == value);
    return raw__count;
}
