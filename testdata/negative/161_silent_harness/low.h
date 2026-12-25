/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef LOW_H
#define LOW_H

#include "tartarus.h"

/* The three lowest bits of v. */
t_u32 low_part(t_u32 v);

#endif /* LOW_H */
