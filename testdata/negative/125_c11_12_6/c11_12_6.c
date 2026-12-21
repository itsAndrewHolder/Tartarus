/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Direct access to atomic struct and union members" */
#include "c11_12_6.h"

typedef struct { t_u32 value; } sample;
typedef union { t_u32 value; t_u32 other; } choice;
typedef _Atomic(choice) shared_choice;

t_u32 c11_12_6_run(t_u32 v) {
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
