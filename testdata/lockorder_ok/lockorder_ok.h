/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#ifndef LOCKORDER_OK_H
#define LOCKORDER_OK_H

#include "tartarus_sync.h"

extern t_mutex_t m1;
extern t_mutex_t m2;

/* Acquire m1 then m2 in a.c and return input + 1. */
t_i32 lockorder_ok_step_a(t_i32 input);

/* Acquire m1 then m2 in b.c (consistent order) and return input + 1. */
t_i32 lockorder_ok_step_b(t_i32 input);

/* Initialize both mutexes, run both steps, and return 2 on success. */
t_i32 lockorder_ok_run(void);

#endif /* LOCKORDER_OK_H */
