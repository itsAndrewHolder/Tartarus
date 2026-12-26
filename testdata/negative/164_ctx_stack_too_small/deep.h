/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef DEEP_H
#define DEEP_H

#include "tartarus.h"
#include "t_ctx.h"

/* Add up the numbers below 1900 modulo 251 in a coroutine on the given stack. */
t_u32 deep_sum(t_u8 *stack, t_u32 stack_bytes);

#endif /* DEEP_H */
