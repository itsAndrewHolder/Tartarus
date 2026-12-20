/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_15.h"

t_i32 d4_15_bad_trunc(double x)
{
    t_i32 i;

    i = (t_i32)x;
    return i;
}
