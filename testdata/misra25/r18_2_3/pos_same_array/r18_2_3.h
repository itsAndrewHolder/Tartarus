/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R18_2_3_H
#define R18_2_3_H

#include "tartarus.h"
#include <stddef.h>

/* Check whether two pointers into the same array are strictly ordered. */
t_bool r18_2_3_ordered(t_u32 lo, t_u32 hi);

#endif
