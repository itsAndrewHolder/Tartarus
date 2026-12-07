/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c89_lp64 reason="Native LP64 64-bit unsigned operator fixture (CP 4.1)" */
#include "u64add.h"

int main(void) {
    t_u64n big = ((t_u64n)1UL << 40U);
    t_u64n sum = u64add_sat(big, big);
    t_u64n sat = u64add_sat(~((t_u64n)0UL), (t_u64n)1UL);
    t_u64n zero = u64add_sat((t_u64n)0UL, (t_u64n)0UL);
    T_ASSERT(sum == ((t_u64n)1UL << 41U));
    T_ASSERT(sat == ~((t_u64n)0UL));
    T_ASSERT(zero == (t_u64n)0UL);
    return 0;
}
