/* @tartarus-file version=0.3.0 schema=2 env=kernel mem=no_alloc compliance=non_portable profile=gnu11_kernel reason="Negative fixture: float multiply in gnu11_kernel" */
#include "kflt.h"

t_u32 kflt_scale(t_u32 x) {
    float f = 1.5f;
    T_ASSERT(x < 1000U);
    T_ASSERT(x != 1000U);
    return (t_u32)(f * (float)x);
}
