/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_atomic.h"

t_u32 t_atomic_model_load_relaxed(const t_atomic_u32 *a)
{
    return a->v;
}

t_u32 t_atomic_model_load_acquire(const t_atomic_u32 *a)
{
    return a->v;
}

void t_atomic_model_store_relaxed(t_atomic_u32 *a, t_u32 val)
{
    t_assert((a != NULL) ? T_TRUE : T_FALSE);
    if (a != NULL) {
        a->v = val;
    }
}

void t_atomic_model_store_release(t_atomic_u32 *a, t_u32 val)
{
    t_assert((a != NULL) ? T_TRUE : T_FALSE);
    if (a != NULL) {
        a->v = val;
    }
}

t_u32 t_atomic_model_exchange_acqrel(t_atomic_u32 *a, t_u32 val)
{
    t_u32 old = a->v;

    a->v = val;
    return old;
}

t_bool t_atomic_model_cas_acqrel(t_atomic_u32 *a, t_u32 *expected, t_u32 desired)
{
    t_u32 cur = a->v;

    if (cur == *expected) {
        a->v = desired;
        return T_TRUE;
    }
    *expected = cur;
    return T_FALSE;
}

t_u32 t_atomic_model_fetch_add_acqrel(t_atomic_u32 *a, t_u32 delta)
{
    t_u32 old = a->v;

    a->v = t_wrap_add_u32(old, delta);
    return old;
}

t_u32 t_atomic_model_fetch_sub_acqrel(t_atomic_u32 *a, t_u32 delta)
{
    t_u32 old = a->v;

    a->v = t_wrap_sub_u32(old, delta);
    return old;
}

t_u32 t_atomic_model_fetch_or_acqrel(t_atomic_u32 *a, t_u32 mask)
{
    t_u32 old = a->v;

    a->v = old | mask;
    return old;
}

t_u32 t_atomic_model_fetch_and_acqrel(t_atomic_u32 *a, t_u32 mask)
{
    t_u32 old = a->v;

    a->v = old & mask;
    return old;
}

void t_atomic_model_fence_seqcst(void)
{
}
