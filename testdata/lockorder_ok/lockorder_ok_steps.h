/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
/* What a.c and b.c share. Both mutexes exist only while lockorder_ok_run runs,
 * so the steps are no part of the public header (CP 9.13l). */
#ifndef LOCKORDER_OK_STEPS_H
#define LOCKORDER_OK_STEPS_H

#include "lockorder_ok.h"

extern t_mutex_t m1;
extern t_mutex_t m2;

/* Acquire m1 then m2 in a.c and return input + 1. */
t_i32 lockorder_ok_step_a(t_i32 input);

/* Acquire m1 then m2 in b.c (consistent order) and return input + 1. */
t_i32 lockorder_ok_step_b(t_i32 input);

#endif /* LOCKORDER_OK_STEPS_H */
