/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 tagged-union positive fixture" */
#include "tu.h"

static t_u32 tu_read_c23(const tu_c23_var_t *vp)
{
    constexpr tu_c23_tag_t k_u32 = TU_C23_U32;
    constexpr tu_c23_tag_t k_i32 = TU_C23_I32;
    t_assert(vp != nullptr);
    if (vp == nullptr) {
        return 0U;
    }
    typeof_unqual(*vp) local_v = *vp;
    struct {
        typeof_unqual(vp->tag) tag;
        typeof_unqual(vp->u) u;
    } mirror;
    typeof_unqual(local_v.u.as_u32) out = 0U;
    if (local_v.tag == k_u32) {
        out = local_v.u.as_u32;
        mirror.tag = k_u32;
        mirror.u.as_u32 = out;
    } else {
        out = (t_u32)local_v.u.as_i32;
        mirror.tag = k_i32;
        mirror.u.as_i32 = (t_i32)out;
    }
    switch (mirror.tag) {
    case k_u32:
        return out + mirror.u.as_u32;
    case k_i32:
        return out + (t_u32)mirror.u.as_i32;
    default:
        return out;
    }
}

t_u32 tu_run(t_u32 sel, t_u32 x)
{
    constexpr tu_c23_tag_t k_u32 = TU_C23_U32;
    constexpr tu_c23_tag_t k_i32 = TU_C23_I32;
    tu_c23_var_t v;
    t_assert(x <= 1000U);
    if (sel == 0U) {
        v.tag = k_u32;
        v.u.as_u32 = x;
    } else {
        v.tag = k_i32;
        v.u.as_i32 = (t_i32)x;
    }
    return tu_read_c23(&v);
}
