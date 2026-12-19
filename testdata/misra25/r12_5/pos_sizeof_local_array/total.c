/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "total.h"

t_u32 total_of(t_u32 scale)
{
    const t_u32 values[4] = { 1U, 2U, 3U, 4U };
    const t_u32 count = (t_u32)(sizeof(values) / sizeof(values[0]));
    t_u32 sum = 0U;
    t_u32 i = 0U;

    t_assert((scale > 0U) && (scale < 10U));
    for (i = 0U; i < count; ++i) {
        t_assert(values[i] < 10U);
        sum = sum + (values[i] * scale);
    }
    t_assert(sum <= 3996U);
    return sum;
}
