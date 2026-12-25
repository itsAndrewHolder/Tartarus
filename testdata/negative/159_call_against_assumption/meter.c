/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "meter.h"

t_u32 meter_half(t_u32 v)
{
    return v / 2U;
}

t_bool meter_over(const meter_t *m, t_u32 v)
{
    if (m == NULL) {
        return T_FALSE;
    }
    return (v > m->limit) ? T_TRUE : T_FALSE;
}
