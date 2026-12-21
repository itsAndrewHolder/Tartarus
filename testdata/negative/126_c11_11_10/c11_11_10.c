/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Atomic void declarations and typedefs" */
#include "c11_11_10.h"

typedef void empty_type;
typedef _Atomic(empty_type) invalid_type;
_Atomic void *invalid_pointer;
_Atomic(void) *another_pointer;

t_u32 c11_11_10_run(t_u32 v) {
    t_assert(v <= 100U);
    return v;
}
