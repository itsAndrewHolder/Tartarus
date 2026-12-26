/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef STEP_H
#define STEP_H

#include "tartarus.h"

/* Returns a + 1 modulo 2^32. */
t_u32 step_up(t_u32 a);

/* Returns a - 1 modulo 2^32. */
t_u32 step_down(t_u32 a);

/* Returns a, through both. */
t_u32 step_both(t_u32 a);

#endif /* STEP_H */
