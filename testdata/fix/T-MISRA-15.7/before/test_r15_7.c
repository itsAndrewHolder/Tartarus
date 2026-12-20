/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r15_7.h"

int main(void)
{
    t_u32 low = r15_7_step(7U);
    t_u32 mid = r15_7_step(50U);
    t_u32 high = r15_7_step(700U);
    t_assert(low == 10U);
    t_assert(mid == 50U);
    t_assert(high == 100U);
    return ((low == 10U) && (mid == 50U) && (high == 100U)) ? 0 : 1;
}
