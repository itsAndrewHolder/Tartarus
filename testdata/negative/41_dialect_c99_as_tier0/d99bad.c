/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d99bad.h"

t_u32 d99bad_add(t_u32 a, t_u32 b) {
    t_assert(a <= 1000U);
    t_assert(b <= 1000U);
    t_u32 sum = a + b;
    return sum;
}
