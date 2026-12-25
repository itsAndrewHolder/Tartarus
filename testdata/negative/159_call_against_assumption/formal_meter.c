/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "meter.h"

int main(void)
{
    meter_t m;
    t_u32 v = t_nondet_u32();

    m.limit = 100U;
    t_assume((v < 50U) ? T_TRUE : T_FALSE);
    t_assert((meter_half(v) < 25U) ? T_TRUE : T_FALSE);
    if (v > 100U) {
        t_assert((meter_over(&m, v) == T_TRUE) ? T_TRUE : T_FALSE);
    }
    return 0;
}
