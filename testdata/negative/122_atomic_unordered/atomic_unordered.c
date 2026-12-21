/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomic_unordered.h"

/* Defect: forwards to an acquire load under a name with no memory order. */
static t_u32 atomic_unordered_get(const t_atomic_u32 *a)
{
    return t_atomic_u32_load_acquire(a);
}

t_u32 atomic_unordered_run(t_u32 v)
{
    /* Defect: the pointer hides the relaxed order at its call below. */
    t_u32 (*const load)(const t_atomic_u32 *a) = &t_atomic_u32_load_relaxed;
    t_atomic_u32 word;
    t_u32 got;

    t_atomic_u32_init(&word, v);
    got = atomic_unordered_get(&word);
    return t_wrap_add_u32(got, load(&word));
}
