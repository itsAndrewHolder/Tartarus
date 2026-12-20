/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r19_3.h"

typedef enum {
    R19_3_TAG_U32 = 0,
    R19_3_TAG_I32 = 1
} r19_3_tag_t;

typedef struct {
    r19_3_tag_t tag;
    union {
        t_u32 as_u32;
        t_i32 as_i32;
    } u;
} r19_3_val_t;

static void r19_3_store_i32(r19_3_val_t *p, t_i32 v)
{
    t_assert(p != NULL);
    if (p != NULL) {
        p->tag = R19_3_TAG_I32;
        p->u.as_i32 = v;
    }
}

t_u32 r19_3_run(t_u32 x)
{
    r19_3_val_t v = { R19_3_TAG_U32, { 1U } };
    r19_3_val_t copy = { R19_3_TAG_U32, { 2U } };
    r19_3_val_t escaped;
    t_u32 out = 0U;
    t_u32 next;
    t_u32 sz = (t_u32)sizeof(v.u.as_i32);
    t_assert(x <= 1000U);
    if (v.tag == R19_3_TAG_U32) {
        out = v.u.as_u32;
    }
    v.tag = R19_3_TAG_U32;
    v.u.as_u32 = x + out;
    if (v.tag == R19_3_TAG_U32) {
        out = v.u.as_u32;
    }
    next = out + 1U;
    v.tag = R19_3_TAG_I32;
    v.u.as_i32 = (t_i32)next;
    if (v.tag == R19_3_TAG_I32) {
        out = (t_u32)v.u.as_i32;
    }
    if (copy.tag == R19_3_TAG_U32) {
        out += copy.u.as_u32;
    }
    copy = v;
    if ((x > 0U) && (copy.tag == R19_3_TAG_I32)) {
        out += (t_u32)copy.u.as_i32;
    }
    escaped.tag = R19_3_TAG_U32;
    escaped.u.as_u32 = x;
    r19_3_store_i32(&escaped, (t_i32)x);
    if (escaped.tag == R19_3_TAG_I32) {
        out += (t_u32)escaped.u.as_i32;
    }
    out += sz;
    return out;
}
