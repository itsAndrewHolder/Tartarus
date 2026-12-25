/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "gauge.h"

/* For every v, gauge_percent is at most 100, and v itself up to there. */
int main(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 p = gauge_percent(v);

    t_assert((p <= 100U) ? T_TRUE : T_FALSE);
    t_assert(((v > 100U) || (p == v)) ? T_TRUE : T_FALSE);
    return 0;
}
