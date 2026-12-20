/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R15_6_H
#define R15_6_H

#include "tartarus.h"

/* Return x limited to 100. */
t_u32 r15_6_clamp(t_u32 x);

/* Return the sum of the numbers below n (at most 1000), reduced to 0..99. */
t_u32 r15_6_sum(t_u32 n);

/* Return x limited to 9. */
t_u32 r15_6_digit(t_u32 x);

#endif
