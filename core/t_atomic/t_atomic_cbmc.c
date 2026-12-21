/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
/*
 * Sequential CBMC model for assembly lanes (CP 9.5, formal_models).
 * Compiled only by L5-cbmc on lanes that select t_atomic.<arch>.S so CBMC
 * verifies both core/t_atomic and downstream slices (core/t_ring, t_spinlock,
 * t_threads) against the exact C89 reference semantics.
 */
#include "t_atomic.h"

t_u32 t_atomic_u32_load_relaxed(const t_atomic_u32 *a)
{
    return a->v;
}

t_u32 t_atomic_u32_load_acquire(const t_atomic_u32 *a)
{
    return a->v;
}

void t_atomic_u32_store_relaxed(t_atomic_u32 *a, t_u32 val)
{
    a->v = val;
}

void t_atomic_u32_store_release(t_atomic_u32 *a, t_u32 val)
{
    a->v = val;
}

t_u32 t_atomic_u32_exchange_acqrel(t_atomic_u32 *a, t_u32 val)
{
    t_u32 old = a->v;

    a->v = val;
    return old;
}

t_bool t_atomic_u32_cas_acqrel(t_atomic_u32 *a, t_u32 *expected, t_u32 desired)
{
    t_u32 cur = a->v;

    if (cur == *expected) {
        a->v = desired;
        return T_TRUE;
    }
    *expected = cur;
    return T_FALSE;
}

t_u32 t_atomic_u32_fetch_add_acqrel(t_atomic_u32 *a, t_u32 delta)
{
    t_u32 old = a->v;

    a->v = t_wrap_add_u32(old, delta);
    return old;
}

t_u32 t_atomic_u32_fetch_sub_acqrel(t_atomic_u32 *a, t_u32 delta)
{
    t_u32 old = a->v;

    a->v = t_wrap_sub_u32(old, delta);
    return old;
}

t_u32 t_atomic_u32_fetch_or_acqrel(t_atomic_u32 *a, t_u32 mask)
{
    t_u32 old = a->v;

    a->v = old | mask;
    return old;
}

t_u32 t_atomic_u32_fetch_and_acqrel(t_atomic_u32 *a, t_u32 mask)
{
    t_u32 old = a->v;

    a->v = old & mask;
    return old;
}

void t_atomic_u32_fence_seqcst(void)
{
}
