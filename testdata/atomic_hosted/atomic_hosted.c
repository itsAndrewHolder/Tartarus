/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomic_hosted.h"

t_u32 atomic_hosted_roundtrip(t_u32 seed, t_u32 delta)
{
    t_atomic_u32 w;
    t_u32 exp;
    t_u32 old;
    t_bool hit;

    t_atomic_u32_init(&w, 0U);
    t_atomic_u32_store_relaxed(&w, seed ^ 1U);
    t_atomic_u32_store_release(&w, seed);
    old = t_atomic_u32_exchange_acqrel(&w, seed);
    t_assert((old == seed) ? T_TRUE : T_FALSE);
    old = t_atomic_u32_fetch_add_acqrel(&w, delta);
    t_assert((old == seed) ? T_TRUE : T_FALSE);
    exp = t_atomic_u32_load_acquire(&w) ^ 1U;
    hit = t_atomic_u32_cas_acqrel(&w, &exp, 0U);
    t_assert((hit == T_FALSE) ? T_TRUE : T_FALSE);
    hit = t_atomic_u32_cas_acqrel(&w, &exp, exp ^ (t_u32)0x5A5AU);
    t_assert((hit == T_TRUE) ? T_TRUE : T_FALSE);
    (void)t_atomic_u32_fetch_or_acqrel(&w, 3U);
    (void)t_atomic_u32_fetch_and_acqrel(&w, (t_u32)0xFFFFFFFEUL);
    (void)t_atomic_u32_fetch_sub_acqrel(&w, 1U);
    t_atomic_u32_fence_seqcst();
    return t_atomic_u32_load_relaxed(&w);
}
