/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "wrapfix.h"

int main(void)
{
    t_u32 low = wrapfix_clamp(7U);
    t_u32 high = wrapfix_clamp(700U);
    t_assert(low == 7U);
    t_assert(high == 100U);
    return ((low == 7U) && (high == 100U)) ? 0 : 1;
}
