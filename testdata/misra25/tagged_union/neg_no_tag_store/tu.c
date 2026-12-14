/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tu.h"

static void tu_set_payload_only(tu_var_t *vp, t_u32 x)
{
    t_assert(vp != NULL);
    if (vp != NULL) {
        vp->u.as_u32 = x;
    }
}

t_u32 tu_run(t_u32 x)
{
    tu_var_t v;
    t_assert(x <= 1000U);
    v.tag = TU_TAG_U32;
    tu_set_payload_only(&v, x);
    if (v.tag == TU_TAG_U32) {
        return v.u.as_u32;
    }
    return 0U;
}
