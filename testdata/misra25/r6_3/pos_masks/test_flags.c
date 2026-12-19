/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "flags.h"

int main(void)
{
    const t_u32 low = flags_clamp(19U);
    const t_u32 high = flags_clamp(14U);

    t_assert(low == 3U);
    t_assert(high == 8U);
    return ((low == 3U) && (high == 8U)) ? 0 : 1;
}
