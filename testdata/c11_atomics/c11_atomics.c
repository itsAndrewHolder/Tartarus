/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Whole-record atomic load and atomic pointer to void" */
#include <stdatomic.h>
#include "c11_atomics.h"

typedef struct { t_u32 value; } sample;
t_u32 c11_atomics_run(t_u32 v) {
    sample original = { v };
    _Atomic(sample) shared;
    _Atomic(void *) address;
    sample snapshot;
    t_assert(v <= 100U);
    atomic_init(&shared, original);
    atomic_init(&address, &original);
    snapshot = atomic_load(&shared);
    t_assert(atomic_load(&address) == &original);
    return snapshot.value;
}
