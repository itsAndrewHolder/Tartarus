/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef TOTAL_H
#define TOTAL_H

#include "tartarus.h"

/* Add count values, 1 to 4, each below 1000. */
t_u32 total_of(const t_u32 *values, t_u32 count);

#endif
