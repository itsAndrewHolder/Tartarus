/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "unused.h"

int main(void)
{
    const t_u32 low = unused_clamp(3U);
    const t_u32 high = unused_clamp(30U);

    t_assert(low == 3U);
    t_assert(high == 8U);
    return ((low == 3U) && (high == 8U)) ? 0 : 1;
}
