/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef BANNED_H
#define BANNED_H

#include "tartarus.h"

/* Sum count trailing t_u32 arguments. */
t_u32 banned_sum(t_u32 count, ...);

#endif
