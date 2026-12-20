/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tu.h"

t_u32 tu_run(t_u32 x)
{
    tu_var_t v;
    t_assert(x <= 1000U);
    v.tag = TU_TAG_U32;
    v.u.as_u32 = x;
    return v.u.as_u32;
}
