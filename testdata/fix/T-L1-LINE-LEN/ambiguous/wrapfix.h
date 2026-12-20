/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef WRAPFIX_H
#define WRAPFIX_H

#include "tartarus.h"

/* Return x limited to 100. */
t_u32 wrapfix_clamp(t_u32 x);

#endif
