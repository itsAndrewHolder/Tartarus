/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tu.h"

typedef struct {
    t_u32 kind_wide;
    union {
        t_u32 as_u32;
        t_i32 as_i32;
    } u;
} tu_bad_t;

t_u32 tu_run(t_u32 x)
{
    tu_bad_t v;
    t_assert(x <= 1000U);
    v.kind_wide = 0U;
    v.u.as_u32 = x;
    return v.u.as_u32;
}
