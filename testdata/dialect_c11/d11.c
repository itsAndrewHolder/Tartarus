/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 strict dialect fixture using _Static_assert (CP 4.2)" */
#include "d11.h"

_Static_assert(sizeof(t_u32) == 4U, "t_u32 must be 4 bytes");

t_u32 d11_add(t_u32 a, t_u32 b) {
    T_ASSERT(a <= 1000U);
    T_ASSERT(b <= 1000U);
    return a + b;
}
