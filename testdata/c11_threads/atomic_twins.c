/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Static C11 atomic order twins" */
#include <stdatomic.h>
#include "tartarus.h"

// Native lint probe for Rule 21.25 (CP 9.6), separate from the executable slice:
// the seq_cst twin of testdata/negative/124_c11_21_25.
static t_u32 atomic_twins(t_u32 v) {
    atomic_uint word;
    t_u32 expected = v;
    t_u32 got;
    t_assert(v <= 100U);
    atomic_init(&word, v);
    got = atomic_load_explicit(&word, memory_order_seq_cst);
    atomic_thread_fence(memory_order_seq_cst);
    (void)atomic_compare_exchange_strong_explicit(&word, &expected, got + 1U,
                                                  memory_order_seq_cst, memory_order_seq_cst);
    atomic_store(&word, atomic_fetch_add(&word, 1U));
    return atomic_load(&word);
}

int main(void) {
    return (atomic_twins(1U) == 2U) ? 0 : 1;
}
