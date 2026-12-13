/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason="Tier 3 recursion ban fixture (CP 7.7, Q22)" */
#include "rec.h"

int main(void)
{
    t_assert(rec_sum(3U) == 6U);
    t_assert(rec_even(4U) == 1U);
    t_assert(rec_odd(4U) == 0U);
    return 0;
}
