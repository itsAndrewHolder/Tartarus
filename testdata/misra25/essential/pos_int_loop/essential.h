/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ESSENTIAL_H
#define ESSENTIAL_H

#include "tartarus.h"

/* Add a quarter per step while limit is positive; T_TRUE when the sum reaches limit. */
t_bool essential_reaches(t_u32 steps, double limit);

#endif
