/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_6.h"

static t_i32 d4_6_same(int value)
{
    return value;
}

t_i32 d4_6_read(t_i32 value)
{
    return d4_6_same(value);
}
