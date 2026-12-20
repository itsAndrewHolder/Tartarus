/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 tagged-union positive fixture" */
#include "tu.h"

int main(void)
{
    constexpr t_u32 in_a = 5U;
    constexpr t_u32 in_b = 7U;
    t_u32 a = tu_run(0U, in_a);
    t_u32 b = tu_run(1U, in_b);
    t_assert(a == 10U);
    t_assert(b == 14U);
    return ((a == 10U) && (b == 14U)) ? 0 : 1;
}
