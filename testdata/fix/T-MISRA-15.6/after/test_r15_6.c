/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r15_6.h"

int main(void)
{
    t_u32 low = r15_6_clamp(7U);
    t_u32 high = r15_6_clamp(700U);
    t_u32 sum = r15_6_sum(20U);
    t_u32 digit = r15_6_digit(12U);
    t_assert(low == 7U);
    t_assert(high == 100U);
    t_assert(sum == 90U);
    t_assert(digit == 9U);
    return ((low == 7U) && (high == 100U) && (sum == 90U) && (digit == 9U)) ? 0 : 1;
}
