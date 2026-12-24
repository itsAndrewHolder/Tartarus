/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef HDRCODE_H
#define HDRCODE_H

#include "tartarus.h"

/* Returns the larger of two values; one above 1000 counts as 1000. */
t_u32 hdrcode_max(t_u32 a, t_u32 b);

#endif /* HDRCODE_H */
