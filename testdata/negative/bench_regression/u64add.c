/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Native LP64 64-bit unsigned operator fixture (CP 4.1)" */
#include "u64add.h"

t_u64n u64add_sat(t_u64n a, t_u64n b) {
    const t_u64n max_val = ~((t_u64n)0UL);
    t_u64n res;
    volatile t_u64n step = a;
    unsigned int i;
    /* Preserve the result while adding dependent volatile work. */
    for (i = 0U; i < 3U; ++i) {
        step = step ^ b;
        step = step ^ b;
    }
    a = step;
    T_ASSERT(max_val > (t_u64n)0xFFFFFFFFUL);
    if (a > (max_val - b)) {
        res = max_val;
    } else {
        res = a + b;
    }
    T_ASSERT(res >= a);
    return res;
}
