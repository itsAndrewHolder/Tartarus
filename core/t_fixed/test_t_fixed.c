/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_fixed.h"

/*
 * Boundary tests (CP 6.12): min, max, +-1 and min x min for all ten
 * functions, run on every lane; expected values worked by hand from the
 * exact rational result, clamped (and rounded half away from zero for mul).
 * Every result is also traced, so L4-diff-exec compares the lanes.
 */

static void q15_is(const char *tag, t_q15 got, t_i32 want)
{
    t_emit_i32(tag, (t_i32)got);
    t_assert(((t_i32)got == want) ? T_TRUE : T_FALSE);
}

static void q31_is(const char *tag, t_q31 got, t_q31 want)
{
    t_emit_i32(tag, (t_i32)got);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

static void test_q15(void)
{
    t_q15 mn = T_Q15_MIN;
    t_q15 mx = T_Q15_MAX;

    t_assert(((t_i32)mn == (t_i32)-32768L) ? T_TRUE : T_FALSE);
    t_assert(((t_i32)mx == (t_i32)32767) ? T_TRUE : T_FALSE);

    q15_is("q15_add_max_1", t_q15_add(mx, (t_q15)1), (t_i32)32767);
    q15_is("q15_add_min_m1", t_q15_add(mn, (t_q15)-1), (t_i32)-32768L);
    q15_is("q15_add_max_min", t_q15_add(mx, mn), (t_i32)-1);
    q15_is("q15_add_max_max", t_q15_add(mx, mx), (t_i32)32767);
    q15_is("q15_add_min_min", t_q15_add(mn, mn), (t_i32)-32768L);
    q15_is("q15_add_1_m1", t_q15_add((t_q15)1, (t_q15)-1), (t_i32)0);
    q15_is("q15_add_maxm1_1", t_q15_add((t_q15)32766, (t_q15)1), (t_i32)32767);

    q15_is("q15_sub_min_1", t_q15_sub(mn, (t_q15)1), (t_i32)-32768L);
    q15_is("q15_sub_max_m1", t_q15_sub(mx, (t_q15)-1), (t_i32)32767);
    q15_is("q15_sub_0_min", t_q15_sub((t_q15)0, mn), (t_i32)32767);
    q15_is("q15_sub_m1_max", t_q15_sub((t_q15)-1, mx), (t_i32)-32768L);
    q15_is("q15_sub_0_max", t_q15_sub((t_q15)0, mx), (t_i32)-32767);
    q15_is("q15_sub_m1_min", t_q15_sub((t_q15)-1, mn), (t_i32)32767);

    q15_is("q15_mul_min_min", t_q15_mul(mn, mn), (t_i32)32767);
    q15_is("q15_mul_min_max", t_q15_mul(mn, mx), (t_i32)-32767);
    q15_is("q15_mul_max_max", t_q15_mul(mx, mx), (t_i32)32766);
    q15_is("q15_mul_min_1", t_q15_mul(mn, (t_q15)1), (t_i32)-1);
    q15_is("q15_mul_min_m1", t_q15_mul(mn, (t_q15)-1), (t_i32)1);
    q15_is("q15_mul_1_1", t_q15_mul((t_q15)1, (t_q15)1), (t_i32)0);
    q15_is("q15_mul_m1_1", t_q15_mul((t_q15)-1, (t_q15)1), (t_i32)0);
    q15_is("q15_mul_half_tie", t_q15_mul((t_q15)128, (t_q15)128), (t_i32)1);
    q15_is("q15_mul_neg_tie", t_q15_mul((t_q15)-128, (t_q15)128), (t_i32)-1);
    q15_is("q15_mul_181", t_q15_mul((t_q15)181, (t_q15)181), (t_i32)1);
    q15_is("q15_mul_half_half", t_q15_mul((t_q15)16384, (t_q15)16384), (t_i32)8192);

    q15_is("q15_shl_1_15", t_q15_shl((t_q15)1, (t_u32)15U), (t_i32)32767);
    q15_is("q15_shl_m1_15", t_q15_shl((t_q15)-1, (t_u32)15U), (t_i32)-32768L);
    q15_is("q15_shl_m1_16", t_q15_shl((t_q15)-1, (t_u32)16U), (t_i32)-32768L);
    q15_is("q15_shl_1_14", t_q15_shl((t_q15)1, (t_u32)14U), (t_i32)16384);
    q15_is("q15_shl_m2_14", t_q15_shl((t_q15)-2, (t_u32)14U), (t_i32)-32768L);
    q15_is("q15_shl_m3_14", t_q15_shl((t_q15)-3, (t_u32)14U), (t_i32)-32768L);
    q15_is("q15_shl_max_0", t_q15_shl(mx, (t_u32)0U), (t_i32)32767);
    q15_is("q15_shl_max_1", t_q15_shl(mx, (t_u32)1U), (t_i32)32767);
    q15_is("q15_shl_min_1", t_q15_shl(mn, (t_u32)1U), (t_i32)-32768L);
    q15_is("q15_shl_0_big", t_q15_shl((t_q15)0, (t_u32)0xFFFFFFFFUL), (t_i32)0);
    q15_is("q15_shl_1_big", t_q15_shl((t_q15)1, (t_u32)0xFFFFFFFFUL), (t_i32)32767);

    q15_is("q15_shr_m1_1", t_q15_shr((t_q15)-1, (t_u32)1U), (t_i32)-1);
    q15_is("q15_shr_m1_big", t_q15_shr((t_q15)-1, (t_u32)100U), (t_i32)-1);
    q15_is("q15_shr_min_15", t_q15_shr(mn, (t_u32)15U), (t_i32)-1);
    q15_is("q15_shr_min_1", t_q15_shr(mn, (t_u32)1U), (t_i32)-16384);
    q15_is("q15_shr_min_0", t_q15_shr(mn, (t_u32)0U), (t_i32)-32768L);
    q15_is("q15_shr_max_15", t_q15_shr(mx, (t_u32)15U), (t_i32)0);
    q15_is("q15_shr_max_1", t_q15_shr(mx, (t_u32)1U), (t_i32)16383);
    q15_is("q15_shr_m3_1", t_q15_shr((t_q15)-3, (t_u32)1U), (t_i32)-2);
    q15_is("q15_shr_3_1", t_q15_shr((t_q15)3, (t_u32)1U), (t_i32)1);
}

static void test_q31(void)
{
    t_q31 mn = T_Q31_MIN;
    t_q31 mx = T_Q31_MAX;

    t_assert((mn == (t_q31)(-2147483647L - 1L)) ? T_TRUE : T_FALSE);
    t_assert((mx == (t_q31)2147483647L) ? T_TRUE : T_FALSE);

    q31_is("q31_add_max_1", t_q31_add(mx, (t_q31)1), mx);
    q31_is("q31_add_min_m1", t_q31_add(mn, (t_q31)-1), mn);
    q31_is("q31_add_max_min", t_q31_add(mx, mn), (t_q31)-1);
    q31_is("q31_add_max_max", t_q31_add(mx, mx), mx);
    q31_is("q31_add_min_min", t_q31_add(mn, mn), mn);
    q31_is("q31_add_1_m1", t_q31_add((t_q31)1, (t_q31)-1), (t_q31)0);
    q31_is("q31_add_maxm1_1", t_q31_add((t_q31)2147483646L, (t_q31)1), mx);

    q31_is("q31_sub_min_1", t_q31_sub(mn, (t_q31)1), mn);
    q31_is("q31_sub_max_m1", t_q31_sub(mx, (t_q31)-1), mx);
    q31_is("q31_sub_0_min", t_q31_sub((t_q31)0, mn), mx);
    q31_is("q31_sub_m1_max", t_q31_sub((t_q31)-1, mx), mn);
    q31_is("q31_sub_0_max", t_q31_sub((t_q31)0, mx), (t_q31)-2147483647L);
    q31_is("q31_sub_m1_min", t_q31_sub((t_q31)-1, mn), mx);

    q31_is("q31_mul_min_min", t_q31_mul(mn, mn), mx);
    q31_is("q31_mul_min_max", t_q31_mul(mn, mx), (t_q31)-2147483647L);
    q31_is("q31_mul_max_max", t_q31_mul(mx, mx), (t_q31)2147483646L);
    q31_is("q31_mul_min_1", t_q31_mul(mn, (t_q31)1), (t_q31)-1);
    q31_is("q31_mul_min_m1", t_q31_mul(mn, (t_q31)-1), (t_q31)1);
    q31_is("q31_mul_1_1", t_q31_mul((t_q31)1, (t_q31)1), (t_q31)0);
    q31_is("q31_mul_m1_1", t_q31_mul((t_q31)-1, (t_q31)1), (t_q31)0);
    q31_is("q31_mul_half_tie", t_q31_mul((t_q31)32768L, (t_q31)32768L), (t_q31)1);
    q31_is("q31_mul_neg_tie", t_q31_mul((t_q31)-32768L, (t_q31)32768L), (t_q31)-1);
    q31_is("q31_mul_half_half", t_q31_mul((t_q31)1073741824L, (t_q31)1073741824L),
           (t_q31)536870912L);
    q31_is("q31_mul_min_half", t_q31_mul(mn, (t_q31)1073741824L), (t_q31)-1073741824L);

    q31_is("q31_shl_1_31", t_q31_shl((t_q31)1, (t_u32)31U), mx);
    q31_is("q31_shl_m1_31", t_q31_shl((t_q31)-1, (t_u32)31U), mn);
    q31_is("q31_shl_m1_32", t_q31_shl((t_q31)-1, (t_u32)32U), mn);
    q31_is("q31_shl_1_30", t_q31_shl((t_q31)1, (t_u32)30U), (t_q31)1073741824L);
    q31_is("q31_shl_m2_30", t_q31_shl((t_q31)-2, (t_u32)30U), mn);
    q31_is("q31_shl_m3_30", t_q31_shl((t_q31)-3, (t_u32)30U), mn);
    q31_is("q31_shl_max_0", t_q31_shl(mx, (t_u32)0U), mx);
    q31_is("q31_shl_max_1", t_q31_shl(mx, (t_u32)1U), mx);
    q31_is("q31_shl_min_0", t_q31_shl(mn, (t_u32)0U), mn);
    q31_is("q31_shl_min_1", t_q31_shl(mn, (t_u32)1U), mn);
    q31_is("q31_shl_0_big", t_q31_shl((t_q31)0, (t_u32)0xFFFFFFFFUL), (t_q31)0);
    q31_is("q31_shl_m1_big", t_q31_shl((t_q31)-1, (t_u32)0xFFFFFFFFUL), mn);

    q31_is("q31_shr_m1_31", t_q31_shr((t_q31)-1, (t_u32)31U), (t_q31)-1);
    q31_is("q31_shr_min_31", t_q31_shr(mn, (t_u32)31U), (t_q31)-1);
    q31_is("q31_shr_min_0", t_q31_shr(mn, (t_u32)0U), mn);
    q31_is("q31_shr_min_1", t_q31_shr(mn, (t_u32)1U), (t_q31)-1073741824L);
    q31_is("q31_shr_max_31", t_q31_shr(mx, (t_u32)31U), (t_q31)0);
    q31_is("q31_shr_max_big", t_q31_shr(mx, (t_u32)0xFFFFFFFFUL), (t_q31)0);
    q31_is("q31_shr_m3_1", t_q31_shr((t_q31)-3, (t_u32)1U), (t_q31)-2);
    q31_is("q31_shr_3_1", t_q31_shr((t_q31)3, (t_u32)1U), (t_q31)1);
}

int main(void)
{
    test_q15();
    test_q31();
    return 0;
}
