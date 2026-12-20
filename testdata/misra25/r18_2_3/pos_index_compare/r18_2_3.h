/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R18_2_3_H
#define R18_2_3_H

#include "tartarus.h"

/* Order two element positions by integer index instead of pointer addresses. */
t_bool r18_2_3_before(t_u32 idx_a, t_u32 idx_b);

#endif
