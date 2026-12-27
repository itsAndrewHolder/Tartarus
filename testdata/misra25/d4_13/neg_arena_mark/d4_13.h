/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_arena.h"

/* How full a is with a scratch block of n bytes, in *used. */
t_arena_status_t d4_13_peak(t_arena_t *a, t_u32 n, t_u32 *used);

#endif
