/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

t_bool essential_reaches(t_u32 steps, double limit)
{
    double acc = 0.0;
    t_u32 i;
    t_u32 left = steps;

    for (i = 0U; i < steps; ++i) {
        acc = acc + 0.25;
    }
    while ((left > 0U) && (limit > 0.0)) {
        left = left - 1U;
    }
    t_assert(left <= steps);
    return ((acc >= limit) && (left == 0U)) ? T_TRUE : T_FALSE;
}
