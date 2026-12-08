/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

static void test_wrap_ops(void)
{
    t_u32 a = t_wrap_add_u32((t_u32)0xFFFFFFFFUL, (t_u32)1U);
    t_u32 b = t_wrap_add_u32((t_u32)0x80000000UL, (t_u32)0x80000005UL);
    t_u32 s1 = t_wrap_sub_u32((t_u32)0U, (t_u32)1U);
    t_u32 s2 = t_wrap_sub_u32((t_u32)3U, (t_u32)10U);
    t_u32 m1 = t_wrap_mul_u32((t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL);
    t_u32 m2 = t_wrap_mul_u32((t_u32)0x10000UL, (t_u32)0x10000UL);
    t_u32 m3 = t_wrap_mul_u32((t_u32)0x12345678UL, (t_u32)0x9ABCDEF1UL);

    t_assert(a == (t_u32)0U);
    t_assert(b == (t_u32)5U);
    t_assert(s1 == (t_u32)0xFFFFFFFFUL);
    t_assert(s2 == (t_u32)0xFFFFFFF9UL);
    t_assert(m1 == (t_u32)1U);
    t_assert(m2 == (t_u32)0U);
    t_assert(m3 == (t_u32)0x366176F8UL);

    t_emit_u32("rtm_add", b);
    t_emit_u32("rtm_sub", s2);
    t_emit_u32("rtm_mul", m3);
}

static void test_rotate_ops(void)
{
    static const t_u32 shifts[9] = {
        (t_u32)0U, (t_u32)1U, (t_u32)7U, (t_u32)13U, (t_u32)16U,
        (t_u32)31U, (t_u32)32U, (t_u32)33U, (t_u32)63U
    };
    t_u32 val = (t_u32)0x80000001UL;
    t_u32 i;

    t_assert(t_rotl_u32(val, (t_u32)1U) == (t_u32)0x00000003UL);
    t_assert(t_rotr_u32((t_u32)0x00000003UL, (t_u32)1U) == val);
    t_assert(t_rotl_u32(val, (t_u32)0U) == val);
    t_assert(t_rotr_u32(val, (t_u32)32U) == val);

    for (i = (t_u32)0U; i < (t_u32)9U; ++i) {
        t_u32 n = shifts[i];
        t_u32 rl = t_rotl_u32((t_u32)0xA55A1234UL, n);
        t_u32 rr = t_rotr_u32(rl, n);
        t_assert(rr == (t_u32)0xA55A1234UL);
    }

    t_emit_u32("rtm_rotl", t_rotl_u32((t_u32)0xA55A1234UL, (t_u32)13U));
    t_emit_u32("rtm_rotr", t_rotr_u32((t_u32)0xA55A1234UL, (t_u32)13U));
}

int main(void)
{
    test_wrap_ops();
    test_rotate_ops();
    return 0;
}
