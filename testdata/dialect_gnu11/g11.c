/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason="Tier 3 gnu11_linux fixture using __attribute__ and typeof" */
#include "g11.h"

t_u32 g11_add(t_u32 a, t_u32 b) {
    typeof(a) sum = 0U;
    t_assert(a <= 1000U);
    t_assert(b <= 1000U);
    sum = a + b;
    return sum;
}
