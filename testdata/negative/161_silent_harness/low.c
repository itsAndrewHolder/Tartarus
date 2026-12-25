/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "low.h"

t_u32 low_part(t_u32 v)
{
    return v & 7U;
}
