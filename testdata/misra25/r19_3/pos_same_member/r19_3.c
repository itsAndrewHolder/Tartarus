/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r19_3.h"

union r19_3_val {
    t_u32 as_u32;
    t_i32 as_i32;
};

static void r19_3_store_i32(union r19_3_val *p, t_i32 v)
{
    t_assert(p != NULL);
    if (p != NULL) {
        p->as_i32 = v;
    }
}

t_u32 r19_3_run(t_u32 x)
{
    union r19_3_val u = { 1U };
    union r19_3_val copy = { 2U };
    union r19_3_val escaped;
    t_u32 out;
    t_u32 next;
    t_u32 sz = (t_u32)sizeof(u.as_i32);
    t_assert(x <= 1000U);
    out = u.as_u32;
    u.as_u32 = x + out;
    out = u.as_u32;
    next = out + 1U;
    u.as_i32 = (t_i32)next;
    out = (t_u32)u.as_i32;
    out += copy.as_u32;
    copy = u;
    if (x > 0U) {
        out += (t_u32)copy.as_i32;
    }
    escaped.as_u32 = x;
    r19_3_store_i32(&escaped, (t_i32)x);
    out += (t_u32)escaped.as_i32;
    out += sz;
    return out;
}
