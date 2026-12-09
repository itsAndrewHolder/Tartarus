/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef HOT_ASSERT_H
#define HOT_ASSERT_H

#include "tartarus.h"

/* Clamps x to 100; the hot postcondition is proven at the API boundary. */
t_u32 hot_assert_clamp(t_u32 x);

/* Halves a; the hot precondition a < 1000 does not hold for every input. */
t_u32 hot_assert_limit(t_u32 a);

/* Sums the first n bytes of p (n <= 8); reachable only from a hand harness. */
t_u32 hot_assert_sum(const t_u8 *p, t_u32 n);

/* Clamps x; its hot site sits on a branch no input reaches. */
t_u32 hot_assert_odd(t_u32 x);

#endif
