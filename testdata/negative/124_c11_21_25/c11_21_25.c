/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 21.25 negative fixture" */
#include <stdatomic.h>
#include "c11_21_25.h"

t_u32 c11_21_25_run(t_u32 v) {
    atomic_uint word;
    t_u32 expected = v;
    t_u32 got;
    t_assert(v <= 100U);
    atomic_init(&word, v);
    got = atomic_load_explicit(&word, memory_order_acquire);
    atomic_thread_fence(memory_order_release);
    (void)atomic_compare_exchange_strong_explicit(&word, &expected, got + 1U,
                                                  memory_order_seq_cst, memory_order_relaxed);
    return atomic_load(&word);
}
