/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Operations of <stdatomic.h> without a lock (CP 9.13l)" */
#include <stdatomic.h>
#include "c11free.h"

static _Atomic(t_u32) g_word = 0U;
static atomic_flag g_flag = ATOMIC_FLAG_INIT;

t_u32 c11free_run(t_u32 v)
{
    static _Atomic(t_u32) g_words[2] = { 0U, 0U };
    t_u32 e = 0U;
    t_assert(v <= 1U);
    atomic_store(&g_word, v);
    atomic_store_explicit(&(g_words[0]), v, memory_order_seq_cst);
    (void)atomic_exchange(&g_words[v & 1U], 1U);
    (void)atomic_compare_exchange_weak(&g_word, &e, atomic_load(&g_word) + 1U);
    (void)atomic_compare_exchange_strong_explicit(&g_word, &e, 1U, memory_order_seq_cst,
                                                  memory_order_seq_cst);
    (void)atomic_fetch_add(&g_word, 1U);
    (void)atomic_fetch_sub(&g_word, 1U);
    (void)atomic_fetch_or(&g_word, 1U);
    (void)atomic_fetch_and(&g_word, 3U);
    (void)atomic_fetch_xor(&g_word, 0U);
    atomic_flag_clear(&g_flag);
    atomic_thread_fence(memory_order_seq_cst);
    return ((atomic_load(&g_word) & 1U) != 0U) ? 1U : 0U;
}

t_u32 c11free_flag(void)
{
    t_u32 free_before = atomic_flag_test_and_set(&g_flag) ? 0U : 1U;
    atomic_flag_clear(&g_flag);
    return free_before;
}

t_u32 c11free_word(void)
{
    return atomic_load(&g_word) & 1U;
}
