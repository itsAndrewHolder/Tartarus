/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_RTONLY_H
#define T_RTONLY_H

#include "tartarus.h"

/* Return T_TRUE when value is 1..1000 (the runtime-only size probe's one
 * call; CP 8.21c). */
t_bool t_rtonly_ready(t_u32 value);

#endif /* T_RTONLY_H */
