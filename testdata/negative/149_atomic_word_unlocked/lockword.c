/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "lockword.h"
static t_atomic_u32 g_word = { 0U };
static t_atomic_u32 g_words[2] = { { 0U }, { 0U } };
static t_mutex_t *g_held = NULL;
static t_u32 g_at = 0U;
/* An ordered operation on an atomic word needs no lock: no finding. */
t_u32 lockword_ordered(t_u32 next)
{
    t_atomic_u32_store_release(&g_words[1], next);
    return t_atomic_u32_exchange_acqrel(&g_word, next);
}
/* A look-alike name is a function like any other. */
static t_u32 t_atomic_u32_load_plain_relaxed(const t_atomic_u32 *word)
{
    return word->v;
}
/* Every way around the ordered operations is shared state without a lock. */
t_u32 lockword_plain(void)
{
    t_atomic_u32 copy = g_word;
    t_u32 sum = g_word.v;
    t_atomic_u32_init(&g_word, 0U);
    sum += t_atomic_u32_load_acquire(&g_words[g_at]);
    sum += t_atomic_u32_fetch_add_acqrel(&copy, g_at);
    sum += t_atomic_u32_load_plain_relaxed(&g_word);
    t_atomic_u32_store_release(&g_word, t_atomic_u32_load_acquire(&g_word) + 0U);
    return (g_held == NULL) ? sum : 0U;
}
