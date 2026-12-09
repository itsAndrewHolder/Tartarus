/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

int main(void)
{
    t_u32 a = t_nondet_u32();
    t_u32 b = t_nondet_u32();
    t_u32 x = t_nondet_u32();
    t_u32 n = t_nondet_u32();

    t_u32 sum = t_wrap_add_u32(a, b);
    t_u32 sum_comm = t_wrap_add_u32(b, a);
    t_u32 prod = t_wrap_mul_u32(a, b);
    (void)prod;
    t_assert(sum == sum_comm);
    t_assert(t_wrap_sub_u32(sum, b) == a);

    t_assert(t_wrap_mul_u32(a, (t_u32)1U) == a);
    t_assert(t_wrap_mul_u32(a, (t_u32)0U) == (t_u32)0U);
    t_assert(t_wrap_mul_u32(a, (t_u32)3U) == t_wrap_add_u32(t_wrap_add_u32(a, a), a));
    t_assert(t_wrap_mul_u32(a, (t_u32)0U) == (t_u32)0U);

    t_assert(t_rotl_u32(x, (t_u32)0U) == x);
    t_assert(t_rotr_u32(x, (t_u32)0U) == x);
    t_assert(t_rotr_u32(t_rotl_u32(x, n), n) == x);
    return 0;
}
