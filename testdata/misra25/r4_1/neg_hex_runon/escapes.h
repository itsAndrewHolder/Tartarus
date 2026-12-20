/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef ESCAPES_H
#define ESCAPES_H

#include "tartarus.h"

/* Limit a count to eight. */
t_u32 escapes_clamp(t_u32 value);

#endif
