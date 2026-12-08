/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "u64bad.h"
#include "tartarus_u64opt.h"

t_u32 u64bad_one(t_u32 x) {
    t_assert(x < 100U);
    t_assert(x != 100U);
    return x + 1U;
}
