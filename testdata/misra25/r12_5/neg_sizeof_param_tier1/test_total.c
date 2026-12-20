/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=c89_lp64 */
#include "total.h"

int main(void)
{
    const t_u32 values[4] = { 1U, 2U, 3U, 4U };
    const t_u32 sum = total_of(values);

    t_assert(sum <= 10U);
    t_assert(sum > 0U);
    return (sum == 10U) ? 0 : 1;
}
