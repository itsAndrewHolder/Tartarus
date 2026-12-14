/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r19_3.h"

static t_u32 r19_3_read_switch(const r19_3_variant_t *v)
{
    t_assert(v != NULL);
    if (v == NULL) {
        return 0U;
    }
    switch (v->tag) {
    case R19_3_TAG_U32:
        return v->u.as_u32;
    case R19_3_TAG_I32:
        return (t_u32)v->u.as_i32;
    default:
        return 0U;
    }
}

t_u32 r19_3_run(t_u32 sel, t_u32 x)
{
    r19_3_variant_t local_v;
    r19_3_variant_t ptr_v;
    t_u32 a;
    t_u32 b;
    t_assert(x <= 1000U);
    if (sel == 0U) {
        local_v.tag = R19_3_TAG_U32;
        local_v.u.as_u32 = x;
        ptr_v.tag = R19_3_TAG_U32;
        ptr_v.u.as_u32 = x;
    } else {
        local_v.tag = R19_3_TAG_I32;
        local_v.u.as_i32 = (t_i32)x;
        ptr_v.tag = R19_3_TAG_I32;
        ptr_v.u.as_i32 = (t_i32)x;
    }
    if (local_v.tag == R19_3_TAG_U32) {
        a = local_v.u.as_u32;
    } else {
        a = (t_u32)local_v.u.as_i32;
    }
    b = r19_3_read_switch(&ptr_v);
    return a + b;
}
