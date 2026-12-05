/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#ifndef CLAMP_H
#define CLAMP_H

#include "tartarus.h"

/* Return v limited to at most hi. */
t_u32 clamp_max(t_u32 v, t_u32 hi);

#endif /* CLAMP_H */
