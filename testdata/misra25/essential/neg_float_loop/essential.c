/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

t_u32 essential_steps(void)
{
    double x;
    t_u32 n = 0U;

    for (x = 0.0; x < 1.0; x += 0.25) {
        n = n + 1U;
    }
    return n;
}
