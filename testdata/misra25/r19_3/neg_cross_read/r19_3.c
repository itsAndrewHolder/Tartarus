/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r19_3.h"

union r19_3_val {
    t_u32 as_u32;
    t_i32 as_i32;
};

t_i32 r19_3_run(t_u32 x)
{
    union r19_3_val u;
    t_assert(x <= 1000U);
    u.as_u32 = x;
    return u.as_i32;
}
