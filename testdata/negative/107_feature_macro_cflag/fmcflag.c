/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "fmcflag.h"

t_u32 fmcflag_inc(t_u32 x) {
    t_assert(x < 100U);
    return x + 1U;
}
