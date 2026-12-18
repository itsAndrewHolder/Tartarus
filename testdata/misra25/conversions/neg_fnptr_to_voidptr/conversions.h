/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef CONVERSIONS_H
#define CONVERSIONS_H

#include "tartarus.h"

/* One step of a calculation on n, which is below 1000. */
typedef t_u32 (*conversions_step_t)(t_u32 n);

/* Apply step k (even: double, odd: triple) to n, which is below 1000. */
t_u32 conversions_apply(t_u32 k, t_u32 n);

#endif
