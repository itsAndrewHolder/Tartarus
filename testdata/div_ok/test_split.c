/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "split.h"

int main(void)
{
    const t_i32 smallest = -2147483647 - 1;

    t_assert(split_positive(-20, 3) == -6);
    t_assert(split_positive(smallest, -1) == 0);
    t_assert(split_rest(20, 3) == 2);
    t_assert(split_rest(smallest, -1) == 0);
    t_assert(split_rest(20, 0) == 0);
    t_assert(split_small(20, -1) == -20);
    t_assert(split_small(smallest, -1) == 0);
    t_assert(split_small(20, 0) == 0);
    t_assert(split_weeks(-15) == -2);
    t_assert(split_unsigned(0x80000000U, 0xFFFFFFFFU) == 0U);
    t_assert(split_unsigned(20U, 3U) == 6U);
    t_assert(split_unsigned(20U, 0U) == 0U);
    return 0;
}
