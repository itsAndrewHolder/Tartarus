/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 tagged-union negative fixture" */
#include "tu.h"

int main(void)
{
    constexpr t_u32 in_v = 5U;
    tu_c23_var_t v;
    v.tag = TU_C23_K_U32;
    v.u.as_u32 = in_v;
    t_u32 r = tu_run(&v);
    t_assert(r == 5U);
    return (r == 5U) ? 0 : 1;
}
