/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 mixed declarations and line comments" */
#include "d99.h"

// C99 mixed declaration after statement
t_u32 d99_add(t_u32 a, t_u32 b) {
    t_assert(a <= 1000U);
    t_assert(b <= 1000U);
    t_u32 sum = a + b;
    return sum;
}
