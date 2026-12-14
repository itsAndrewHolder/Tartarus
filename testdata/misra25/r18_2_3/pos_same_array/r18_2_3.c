/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_2_3.h"

t_bool r18_2_3_ordered(t_u32 lo, t_u32 hi)
{
    const t_u32 arr[4] = {1U, 2U, 3U, 4U};
    const t_u32 *p;
    const t_u32 *q;
    t_bool ok = T_FALSE;

    t_assert((lo < 4U) && (hi < 4U));
    p = &arr[lo];
    q = &arr[hi];
    if (p < q) {
        ok = T_TRUE;
    }
    return ok;
}
