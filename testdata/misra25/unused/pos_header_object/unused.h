/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef UNUSED_H
#define UNUSED_H

#include "tartarus.h"

/* The largest count unused_clamp returns. */
extern const t_u32 unused_most;

/* Limit a count to eight. */
t_u32 unused_clamp(t_u32 value);

#endif
