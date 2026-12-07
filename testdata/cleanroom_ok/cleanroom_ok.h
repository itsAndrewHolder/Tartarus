/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef CLEANROOM_OK_H
#define CLEANROOM_OK_H
#include "tartarus.h"
/* Add two bounded unsigned values with saturation. */
t_u32 cleanroom_ok_sat_add(t_u32 a, t_u32 b);
#endif
