/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "meter.h"

int main(void)
{
    meter_t m;
    t_bool ok = T_TRUE;

    m.limit = 100U;
    if ((meter_half(9U) != 4U) || (meter_over(NULL, 101U) != T_FALSE)) {
        ok = T_FALSE;
    }
    if ((meter_over(&m, 101U) != T_TRUE) || (meter_over(&m, 100U) != T_FALSE)) {
        ok = T_FALSE;
    }
    t_emit_u32("ok", (ok == T_TRUE) ? 1U : 0U);
    return (ok == T_TRUE) ? 0 : 1;
}
