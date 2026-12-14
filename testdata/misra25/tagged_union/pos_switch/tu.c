/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tu.h"

static t_u32 tu_read_ptr(const tu_var_t *vp)
{
    t_u32 acc = 0U;
    t_assert(vp != NULL);
    if (vp == NULL) {
        return 0U;
    }
    switch (vp->tag) {
    case TU_TAG_U32:
        acc = vp->u.as_u32;
        acc += vp->u.as_u32;
        return acc;
    case TU_TAG_I32:
        acc = (t_u32)vp->u.as_i32;
        return acc;
    default:
        return 0U;
    }
}

static t_u32 tu_read_byte(const tu_byte_var_t *bp)
{
    t_assert(bp != NULL);
    if (bp == NULL) {
        return 0U;
    }
    switch (bp->tag) {
    case 0U:
        return bp->u.as_u32;
    case 1U:
        return (t_u32)bp->u.as_i32;
    default:
        return 0U;
    }
}

t_u32 tu_run(t_u32 sel, t_u32 x)
{
    tu_var_t v;
    tu_byte_var_t b;
    t_assert(x <= 1000U);
    if (sel == 0U) {
        v.u.as_u32 = x;
        v.tag = TU_TAG_U32;
        b.tag = (t_u8)0U;
        b.u.as_u32 = x;
    } else {
        v.u.as_i32 = (t_i32)x;
        v.tag = TU_TAG_I32;
        b.tag = (t_u8)1U;
        b.u.as_i32 = (t_i32)x;
    }
    return tu_read_ptr(&v) + tu_read_byte(&b);
}
