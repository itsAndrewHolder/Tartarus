/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef TICK_H
#define TICK_H

#include "tartarus.h"

/* Set the count to zero. Returns 0 when the lock is ready. */
t_i32 tick_start(void);

/* Take the next two ticks and pack them as first * 1000 + second. */
t_u32 tick_pair(void);

#endif
