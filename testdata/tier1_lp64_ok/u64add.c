/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Native LP64 64-bit unsigned operator fixture (CP 4.1)" */
#include "u64add.h"

t_u64n u64add_sat(t_u64n a, t_u64n b) {
    const t_u64n max_val = ~((t_u64n)0UL);
    t_u64n res;
    t_assert(max_val > (t_u64n)0xFFFFFFFFUL);
    if (a > (max_val - b)) {
        res = max_val;
    } else {
        res = a + b;
    }
    t_assert(res >= a);
    return res;
}
