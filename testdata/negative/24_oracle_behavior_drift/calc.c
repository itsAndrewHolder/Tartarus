#include "calc.h"

t_u32 calc_step(t_u32 x)
{
    if (x > 1000UL) {
        return 0UL;
    }
    t_assert(x <= 1000UL);
    /* Intentional silent behavior drift vs legacy oracle (adds 89 instead of 95). */
    return x + (t_u32)89U;
}
