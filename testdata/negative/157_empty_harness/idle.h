/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef IDLE_H
#define IDLE_H

#include "tartarus.h"

/* The step after v: 0 to 7 in turn, and 0 after any other number. */
t_u32 idle_next(t_u32 v);

#endif /* IDLE_H */
