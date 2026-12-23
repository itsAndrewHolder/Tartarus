/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "plainatomic.h"

void plainatomic_init(plainatomic_t *box)
{
    t_assert(box != NULL);
    t_atomic_u32_init(&box->word, 0U);
    t_atomic_u32_init(&box->done, 0U);
}

void plainatomic_write(plainatomic_t *box)
{
    t_assert(box != NULL);
    t_atomic_u32_store_relaxed(&box->word, 7U);
    t_atomic_u32_store_relaxed(&box->done, 1U);
}

t_u32 plainatomic_read(plainatomic_t *box)
{
    t_assert(box != NULL);
    /* The word is shared already: this plain store races with the writer's. */
    t_atomic_u32_init(&box->word, 7U);
    return t_atomic_u32_load_relaxed(&box->word);
}
