/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "c11_atomics_on_tier0.h"

typedef void empty_type;
typedef _Atomic(empty_type) invalid_type;
_Atomic void *invalid_pointer;
_Atomic(void) *another_pointer;

typedef struct { t_u32 value; } sample;
typedef union { t_u32 value; t_u32 other; } choice;
typedef _Atomic(choice) shared_choice;

t_u32 c11_atomics_on_tier0_run(t_u32 v) {
    t_assert(v <= 100U);
    _Atomic(sample) first;
    shared_choice second;
    shared_choice *ptr = &second;
    first.value = v;
    ptr->value = v;
    _Atomic(sample) array[1];
    array->value = first.value;
    return first.value;
}
