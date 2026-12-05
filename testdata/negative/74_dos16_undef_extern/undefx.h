/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#ifndef UNDEFX_H
#define UNDEFX_H

#include "tartarus.h"

/* Declared external hook; this slice never defines it (CP 2.10a). */
extern t_i32 t_missing_symbol(t_i32 x);

/* Return t_missing_symbol(seed) + 1. */
t_i32 undefx_compute(t_i32 seed);

#endif /* UNDEFX_H */
