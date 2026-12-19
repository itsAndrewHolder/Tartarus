/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "unused.h"

int main(void)
{
    const t_u32 low = unused_clamp(3U);
    t_u32 high = 0U;

    t_assert(low == 3U);
    if (low != 3U) {
        goto cleanup;
    }
    high = unused_clamp(30U);
    t_assert(high == 8U);
cleanup:
    return (high == 8U) ? 0 : 1;
}
