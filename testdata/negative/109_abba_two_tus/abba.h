/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#ifndef ABBA_H
#define ABBA_H

#include "tartarus_sync.h"

extern t_mutex_t m1;
extern t_mutex_t m2;

/* Acquire m1 then m2 in a.c and return input + 1. */
t_i32 abba_step_a(t_i32 input);

/* Acquire m2 then m1 in b.c (opposite order) and return input + 1. */
t_i32 abba_step_b(t_i32 input);

/* Initialize both mutexes, run both steps, and return 2 on success. */
t_i32 abba_run(void);

#endif /* ABBA_H */
