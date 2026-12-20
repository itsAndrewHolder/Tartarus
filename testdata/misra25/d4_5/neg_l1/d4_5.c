/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_5.h"

t_u32 d4_5_read(t_u32 value)
{
    t_u32 total = value;
    t_u32 tota1 = total;
    t_assert(tota1 == value);
    return tota1;
}
