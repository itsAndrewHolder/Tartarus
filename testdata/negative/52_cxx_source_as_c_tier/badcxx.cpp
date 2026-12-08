/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=c17_strict */
#include "badcxx.h"

t_u32 badcxx_inc(t_u32 x) {
    t_assert(x < 100U);
    return x + 1U;
}
