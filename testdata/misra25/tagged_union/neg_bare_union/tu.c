/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tu.h"

union tu_bare {
    t_u32 as_u32;
    t_i32 as_i32;
};

t_u32 tu_run(t_u32 x)
{
    union tu_bare u;
    t_assert(x <= 1000U);
    u.as_u32 = x;
    return u.as_u32;
}
