/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R9_1_H
#define R9_1_H

#include "tartarus.h"

/* Return 1 when slot idx (0 or 1) of a two-slot table exceeds 10, else 0. */
t_i32 r9_1_pick(t_u32 idx);

#endif
