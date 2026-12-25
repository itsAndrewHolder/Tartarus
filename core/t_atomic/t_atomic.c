/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_atomic.h"

void t_atomic_u32_init(t_atomic_u32 *a, t_u32 val)
{
    t_assert((a != NULL) ? T_TRUE : T_FALSE);
    if (a != NULL) {
        a->v = val;
    }
}
