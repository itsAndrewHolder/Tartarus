/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "urok.h"

int main(void)
{
    t_u64 acc = t_u64_from_u32(0xFFFFFFFFU);
    t_u64 m;
    t_u32 lo = 0U;
    urok_acc(&acc, 1U);
    t_assert(t_u64_hi(acc) == 1U);
    t_assert(t_u64_lo(acc) == 0U);
    m = urok_max(acc, t_u64_from_u32(7U));
    t_assert(t_u64_eq(m, acc));
    t_assert(urok_mul_hi(0x10000U, 0x10000U, &lo) == 1U);
    t_assert(lo == 0U);
    return 0;
}
