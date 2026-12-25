/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Orders of C11 atomic operations (CP 9.13l)" */
#include <stdatomic.h>
#include "c11word.h"

static _Atomic(t_u32) g_word = 0U;
static _Atomic(t_u32) g_words[2] = { 0U, 0U };
static _Atomic(t_u32) g_read = 0U;
static _Atomic(t_u32) g_set = 0U;
static _Atomic(t_u32) g_step = 0U;
static _Atomic(t_u32) g_init = 0U;
static _Atomic(t_u32) g_relaxed = 0U;
static _Atomic(t_u32) g_consume = 0U;
static _Atomic(t_u32) g_order = 0U;
static _Atomic(t_u32) g_failure = 0U;
static _Atomic(t_u32) g_handed = 0U;
static _Atomic(t_u32) *g_held = &g_word;
static t_u32 g_at = 0U;
static t_u32 g_plain = 0U;

/* An ordered operation on an _Atomic object needs no lock: no finding. */
t_u32 c11word_ordered(t_u32 next)
{
    t_u32 expected = 0U;
    atomic_store(&g_words[1], next);
    atomic_store_explicit(&g_words[0], next, memory_order_release);
    (void)atomic_load_explicit(&g_words[0], memory_order_acquire);
    (void)atomic_fetch_add_explicit(&g_words[1], 0U, memory_order_acq_rel);
    (void)atomic_exchange(&g_word, 0U);
    (void)atomic_compare_exchange_strong(&g_word, &expected, next);
    return expected;
}

/* A function that only has the name of an operation. */
static t_u32 atomic_load_mine(_Atomic(t_u32) *word, memory_order order)
{
    return (order == memory_order_seq_cst) ? *word : 0U;
}

/* Every way around the ordered operations is shared state without a lock. */
t_u32 c11word_plain(memory_order order)
{
    t_u32 expected = 0U;
    t_u32 sum = g_read;
    g_set = 3U;
    g_step++;
    atomic_init(&g_init, 5U); /* the value of seq_cst */
    sum += atomic_load_explicit(&g_relaxed, memory_order_relaxed);
    sum += atomic_load_explicit(&g_consume, memory_order_consume);
    sum += atomic_load_explicit(&g_order, order);
    (void)atomic_compare_exchange_strong_explicit(&g_failure, &expected, 1U,
                                                  memory_order_acq_rel, memory_order_relaxed);
    sum += atomic_load_mine(&g_handed, memory_order_seq_cst);
    sum += atomic_load(g_held);
    sum += atomic_load(&g_words[g_at]);
    sum += __atomic_load_n(&g_plain, __ATOMIC_SEQ_CST);
    atomic_store(&g_word, atomic_load(&g_word) + 1U);
    t_assert(expected <= 1U);
    return sum;
}
