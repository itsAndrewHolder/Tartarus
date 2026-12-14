/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tu.h"

static t_u32 tu_read_if_ptr(const tu_var16_t *vp)
{
    t_assert(vp != NULL);
    if ((vp != NULL) && (vp->tag == 0U)) {
        return vp->u.as_u32;
    }
    if ((vp != NULL) && (vp->tag == 1U)) {
        return (t_u32)vp->u.as_i32;
    }
    return 0U;
}

t_u32 tu_run(t_u32 sel, t_u32 x)
{
    tu_var16_t v;
    t_u32 a;
    t_u32 b;
    t_assert(x <= 1000U);
    if (sel == 0U) {
        v.tag = (t_u16)0U;
        v.u.as_u32 = x;
    } else {
        v.tag = (t_u16)1U;
        v.u.as_i32 = (t_i32)x;
    }
    if (v.tag == 0U) {
        a = v.u.as_u32;
    } else {
        a = (t_u32)v.u.as_i32;
    }
    b = tu_read_if_ptr(&v);
    return a + b;
}
