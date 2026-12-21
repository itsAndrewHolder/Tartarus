/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomic_hosted.h"

int main(void)
{
    t_u32 seed = (t_u32)0xFFFFFFF0UL;
    t_u32 got = atomic_hosted_roundtrip(seed, 0x20U);
    t_atomic_u32 ref;
    t_u32 exp;

    t_atomic_u32_init(&ref, 0U);
    t_atomic_model_store_relaxed(&ref, seed ^ 1U);
    t_atomic_model_store_release(&ref, seed);
    (void)t_atomic_model_exchange_acqrel(&ref, seed);
    (void)t_atomic_model_fetch_add_acqrel(&ref, 0x20U);
    exp = t_atomic_model_load_acquire(&ref) ^ 1U;
    (void)t_atomic_model_cas_acqrel(&ref, &exp, 0U);
    (void)t_atomic_model_cas_acqrel(&ref, &exp, exp ^ (t_u32)0x5A5AU);
    (void)t_atomic_model_fetch_or_acqrel(&ref, 3U);
    (void)t_atomic_model_fetch_and_acqrel(&ref, (t_u32)0xFFFFFFFEUL);
    (void)t_atomic_model_fetch_sub_acqrel(&ref, 1U);
    t_atomic_model_fence_seqcst();

    t_assert((got == t_atomic_model_load_relaxed(&ref)) ? T_TRUE : T_FALSE);
    if (got != t_atomic_model_load_relaxed(&ref)) {
        return 1;
    }
    t_emit_u32("atomic_hosted_got", got);
    return 0;
}
