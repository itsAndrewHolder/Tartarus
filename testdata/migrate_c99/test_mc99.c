/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 line comments and mixed declarations awaiting Tier 0 migration" */
#include "mc99.h"

// Exercise mc99_add_bounded across boundary values
int main(void) {
    t_assert(mc99_add_bounded(0U, 0U) == 0U);
    t_u32 res = mc99_add_bounded(12U, 30U);
    t_assert(res == 42U);
    t_u32 top = mc99_add_bounded(1000U, 1000U);
    t_assert(top == 2000U);
    return 0;
}
