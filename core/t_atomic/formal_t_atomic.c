/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_atomic.h"

/*
 * CBMC proof (CP 9.5): proves every t_atomic_u32 operation contract and exact
 * equivalence with the C89 reference model over arbitrary 32-bit inputs:
 *   - init, load_relaxed, load_acquire, store_relaxed, store_release
 *   - exchange_acqrel returns old value and stores desired
 *   - cas_acqrel succeeds iff current == expected (updating *expected on miss)
 *   - fetch_add_acqrel / fetch_sub_acqrel return old value and wrap mod 2^32
 *   - fetch_or_acqrel / fetch_and_acqrel return old value and apply mask
 *   - fence_seqcst preserves word value
 */

int main(void)
{
    t_atomic_u32 a;
    t_atomic_u32 m;
    t_u32 init_v = t_nondet_u32();
    t_u32 operand = t_nondet_u32();
    t_u32 desired = t_nondet_u32();
    t_u32 exp_a;
    t_u32 exp_m;
    t_u32 old_a;
    t_u32 old_m;
    t_bool ok_a;
    t_bool ok_m;

    t_atomic_u32_init(&a, init_v);
    t_atomic_u32_init(&m, init_v);
    t_assert((t_atomic_u32_load_relaxed(&a) == init_v) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_acquire(&a) == init_v) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_model_load_relaxed(&m) == init_v) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_model_load_acquire(&m) == init_v) ? T_TRUE : T_FALSE);

    /* store_relaxed / store_release */
    t_atomic_u32_store_relaxed(&a, operand);
    t_atomic_model_store_relaxed(&m, operand);
    t_assert((t_atomic_u32_load_relaxed(&a) == operand) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_relaxed(&a) == t_atomic_model_load_relaxed(&m))
             ? T_TRUE : T_FALSE);

    t_atomic_u32_store_release(&a, init_v);
    t_atomic_model_store_release(&m, init_v);
    t_assert((t_atomic_u32_load_acquire(&a) == init_v) ? T_TRUE : T_FALSE);

    /* exchange_acqrel */
    old_a = t_atomic_u32_exchange_acqrel(&a, operand);
    old_m = t_atomic_model_exchange_acqrel(&m, operand);
    t_assert((old_a == init_v) ? T_TRUE : T_FALSE);
    t_assert((old_a == old_m) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_acquire(&a) == operand) ? T_TRUE : T_FALSE);

    /* cas_acqrel: succeeds iff current == expected (both symbolic & explicit miss/hit) */
    t_atomic_u32_init(&a, init_v);
    t_atomic_u32_init(&m, init_v);
    exp_a = operand;
    exp_m = operand;
    ok_a = t_atomic_u32_cas_acqrel(&a, &exp_a, desired);
    ok_m = t_atomic_model_cas_acqrel(&m, &exp_m, desired);
    t_assert((ok_a == ok_m) ? T_TRUE : T_FALSE);
    t_assert((exp_a == exp_m) ? T_TRUE : T_FALSE);
    if (init_v == operand) {
        t_assert((ok_a == T_TRUE) ? T_TRUE : T_FALSE);
        t_assert((exp_a == operand) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_acquire(&a) == desired) ? T_TRUE : T_FALSE);
    } else {
        t_assert((ok_a == T_FALSE) ? T_TRUE : T_FALSE);
        t_assert((exp_a == init_v) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_acquire(&a) == init_v) ? T_TRUE : T_FALSE);
    }
    /* Explicit guaranteed-miss then guaranteed-hit sequence with distinct values. */
    t_atomic_u32_init(&a, init_v);
    exp_a = init_v ^ 1U;
    t_assert((t_atomic_u32_cas_acqrel(&a, &exp_a, desired) == T_FALSE)
             ? T_TRUE : T_FALSE);
    t_assert((exp_a == init_v) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_cas_acqrel(&a, &exp_a, desired) == T_TRUE)
             ? T_TRUE : T_FALSE);
    t_assert((exp_a == init_v) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_acquire(&a) == desired) ? T_TRUE : T_FALSE);

    /* fetch_add_acqrel (with mod-2^32 wrap-around) */
    t_atomic_u32_init(&a, init_v);
    t_atomic_u32_init(&m, init_v);
    old_a = t_atomic_u32_fetch_add_acqrel(&a, operand);
    old_m = t_atomic_model_fetch_add_acqrel(&m, operand);
    t_assert((old_a == init_v) ? T_TRUE : T_FALSE);
    t_assert((old_a == old_m) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_acquire(&a) == t_wrap_add_u32(init_v, operand))
             ? T_TRUE : T_FALSE);

    /* fetch_sub_acqrel (with mod-2^32 wrap-around) */
    t_atomic_u32_init(&a, init_v);
    t_atomic_u32_init(&m, init_v);
    old_a = t_atomic_u32_fetch_sub_acqrel(&a, operand);
    old_m = t_atomic_model_fetch_sub_acqrel(&m, operand);
    t_assert((old_a == init_v) ? T_TRUE : T_FALSE);
    t_assert((old_a == old_m) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_acquire(&a) == t_wrap_sub_u32(init_v, operand))
             ? T_TRUE : T_FALSE);

    /* fetch_or_acqrel */
    t_atomic_u32_init(&a, init_v);
    t_atomic_u32_init(&m, init_v);
    old_a = t_atomic_u32_fetch_or_acqrel(&a, operand);
    old_m = t_atomic_model_fetch_or_acqrel(&m, operand);
    t_assert((old_a == init_v) ? T_TRUE : T_FALSE);
    t_assert((old_a == old_m) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_acquire(&a) == (init_v | operand)) ? T_TRUE : T_FALSE);

    /* fetch_and_acqrel */
    t_atomic_u32_init(&a, init_v);
    t_atomic_u32_init(&m, init_v);
    old_a = t_atomic_u32_fetch_and_acqrel(&a, operand);
    old_m = t_atomic_model_fetch_and_acqrel(&m, operand);
    t_assert((old_a == init_v) ? T_TRUE : T_FALSE);
    t_assert((old_a == old_m) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_acquire(&a) == (init_v & operand)) ? T_TRUE : T_FALSE);

    /* fence_seqcst */
    t_atomic_u32_fence_seqcst();
    t_atomic_model_fence_seqcst();
    t_assert((t_atomic_u32_load_acquire(&a) == (init_v & operand)) ? T_TRUE : T_FALSE);

    return 0;
}
