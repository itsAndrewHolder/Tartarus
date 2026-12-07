/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 line comments and mixed declarations awaiting Tier 0 migration" */
#include "mc99.h"

// Compute a + b for bounded inputs using C99 mixed declarations
t_u32 mc99_add_bounded(t_u32 a, t_u32 b) {
    T_ASSERT(a <= 1000U);
    T_ASSERT(b <= 1000U);
    t_u32 sum = a + b;
    T_ASSERT(sum <= 2000U);
    return sum;
}
