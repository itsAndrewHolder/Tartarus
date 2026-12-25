/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "evenly.h"

t_u32 evenly_low(t_u32 n)
{
    return n & 0xFFFFFFFEUL;
}
