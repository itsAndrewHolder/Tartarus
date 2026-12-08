/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="Attempting to downgrade a previously portable slice back to c99_strict" */
#include "mc99w.h"

t_u32 mc99w_add(t_u32 a, t_u32 b) {
    t_assert(a <= 1000U);
    t_assert(b <= 1000U);
    return a + b;
}
