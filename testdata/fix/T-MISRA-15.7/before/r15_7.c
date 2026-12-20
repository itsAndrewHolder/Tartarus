/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r15_7.h"

t_u32 r15_7_step(t_u32 x)
{
    t_u32 r = x;
    if (x > 100U) {
        r = 100U;
    } else if (x < 10U) {
        r = 10U;
    }
    return r;
}
