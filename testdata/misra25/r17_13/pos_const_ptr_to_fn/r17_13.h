/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R17_13_H
#define R17_13_H

#include "tartarus.h"
#include <stddef.h>

/* One step of a calculation on n, which is below 1000: a function type. */
typedef t_u32 r17_13_step_fn(t_u32 n);

/* A pointer to such a step. */
typedef r17_13_step_fn *r17_13_step_t;

/* Apply step k (even: double, odd: triple) to n, which is below 1000. */
t_u32 r17_13_apply(t_u32 k, t_u32 n);

#endif
