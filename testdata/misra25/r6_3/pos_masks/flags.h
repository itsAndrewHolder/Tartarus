/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef FLAGS_H
#define FLAGS_H

#include "tartarus.h"

/* Limit the low four bits of a count to eight. */
t_u32 flags_clamp(t_u32 value);

#endif
