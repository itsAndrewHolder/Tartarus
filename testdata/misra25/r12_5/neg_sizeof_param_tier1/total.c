/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=c89_lp64 */
#include "total.h"

t_u32 total_of(const t_u32 values[4])
{
    const t_u32 count = (t_u32)(sizeof(values) / sizeof(values[0]));
    t_u32 sum = 0U;
    t_u32 i = 0U;

    t_assert(count > 0U);
    for (i = 0U; i < count; ++i) {
        t_assert(values[i] < 1000U);
        sum = sum + values[i];
    }
    t_assert(sum <= 3996U);
    return sum;
}
