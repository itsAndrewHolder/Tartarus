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

/* Known vectors for the wire primitives (CP 6.2): 0xA5 guard bytes. */
static void wire_guard(t_u8 *buf)
{
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)6U; ++i) {
        buf[i] = (t_u8)0xA5U;
    }
}

static void wire_expect(const t_u8 *buf, t_u8 b1, t_u8 b2, t_u8 b3, t_u8 b4)
{
    t_assert(buf[0] == (t_u8)0xA5U);
    t_assert(buf[1] == b1);
    t_assert(buf[2] == b2);
    t_assert(buf[3] == b3);
    t_assert(buf[4] == b4);
    t_assert(buf[5] == (t_u8)0xA5U);
}

static void test_wire_ops(void)
{
    static const t_u8 src[4] = {
        (t_u8)0x01U, (t_u8)0x02U, (t_u8)0x03U, (t_u8)0x04U
    };
    static const t_u8 high[4] = {
        (t_u8)0xFFU, (t_u8)0xFEU, (t_u8)0xFDU, (t_u8)0x80U
    };
    t_u8 buf[6];

    t_assert(t_le32_read(src) == (t_u32)0x04030201UL);
    t_assert(t_be32_read(src) == (t_u32)0x01020304UL);
    t_assert(t_le16_read(src) == (t_u16)0x0201U);
    t_assert(t_be16_read(src) == (t_u16)0x0102U);
    t_assert(t_le32_read(high) == (t_u32)0x80FDFEFFUL);
    t_assert(t_be32_read(high) == (t_u32)0xFFFEFD80UL);
    t_assert(t_le16_read(&high[2]) == (t_u16)0x80FDU);
    t_assert(t_be16_read(&high[2]) == (t_u16)0xFD80U);

    wire_guard(buf);
    t_le32_write(&buf[1], (t_u32)0x01020304UL);
    wire_expect(buf, (t_u8)0x04U, (t_u8)0x03U, (t_u8)0x02U, (t_u8)0x01U);
    t_emit_u32("wire_le32", t_le32_read(&buf[1]));

    wire_guard(buf);
    t_be32_write(&buf[1], (t_u32)0x01020304UL);
    wire_expect(buf, (t_u8)0x01U, (t_u8)0x02U, (t_u8)0x03U, (t_u8)0x04U);
    t_emit_u32("wire_be32", t_be32_read(&buf[1]));

    wire_guard(buf);
    t_le16_write(&buf[1], (t_u16)0x0102U);
    wire_expect(buf, (t_u8)0x02U, (t_u8)0x01U, (t_u8)0xA5U, (t_u8)0xA5U);
    t_emit_u32("wire_le16", (t_u32)t_le16_read(&buf[1]));

    wire_guard(buf);
    t_be16_write(&buf[1], (t_u16)0x0102U);
    wire_expect(buf, (t_u8)0x01U, (t_u8)0x02U, (t_u8)0xA5U, (t_u8)0xA5U);
    t_emit_u32("wire_be16", (t_u32)t_be16_read(&buf[1]));
}

/* Edge vectors for the bit primitives (CP 6.3). */
static void test_bit_ops(void)
{
    t_assert(t_clz_u32((t_u32)0U) == (t_u32)32U);
    t_assert(t_clz_u32((t_u32)1U) == (t_u32)31U);
    t_assert(t_clz_u32((t_u32)0x80000000UL) == (t_u32)0U);
    t_assert(t_clz_u32((t_u32)0xFFFFFFFFUL) == (t_u32)0U);

    t_assert(t_ctz_u32((t_u32)0U) == (t_u32)32U);
    t_assert(t_ctz_u32((t_u32)1U) == (t_u32)0U);
    t_assert(t_ctz_u32((t_u32)0x80000000UL) == (t_u32)31U);
    t_assert(t_ctz_u32((t_u32)0xFFFFFFFFUL) == (t_u32)0U);

    t_assert(t_popcnt_u32((t_u32)0U) == (t_u32)0U);
    t_assert(t_popcnt_u32((t_u32)1U) == (t_u32)1U);
    t_assert(t_popcnt_u32((t_u32)0x80000000UL) == (t_u32)1U);
    t_assert(t_popcnt_u32((t_u32)0xFFFFFFFFUL) == (t_u32)32U);

    t_assert(t_bits_get_u32((t_u32)0U, (t_u32)0U, (t_u32)32U) == (t_u32)0U);
    t_assert(t_bits_get_u32((t_u32)1U, (t_u32)0U, (t_u32)1U) == (t_u32)1U);
    t_assert(t_bits_get_u32((t_u32)0x80000000UL, (t_u32)31U, (t_u32)1U) == (t_u32)1U);
    t_assert(t_bits_get_u32((t_u32)0xFFFFFFFFUL, (t_u32)0U, (t_u32)32U) == (t_u32)0xFFFFFFFFUL);
    t_assert(t_bits_get_u32((t_u32)0xFFFFFFFFUL, (t_u32)20U, (t_u32)12U) == (t_u32)0xFFFU);

    t_assert(t_bits_set_u32((t_u32)0U, (t_u32)0U, (t_u32)32U, (t_u32)0xFFFFFFFFUL) ==
             (t_u32)0xFFFFFFFFUL);
    t_assert(t_bits_set_u32((t_u32)0U, (t_u32)31U, (t_u32)1U, (t_u32)1U) == (t_u32)0x80000000UL);
    t_assert(t_bits_set_u32((t_u32)0xFFFFFFFFUL, (t_u32)0U, (t_u32)1U, (t_u32)0U) ==
             (t_u32)0xFFFFFFFEUL);
    t_assert(t_bits_set_u32((t_u32)1U, (t_u32)0U, (t_u32)20U, (t_u32)0xFFFFFFFFUL) ==
             (t_u32)0x000FFFFFUL);
    t_assert(t_bits_set_u32((t_u32)0x80000000UL, (t_u32)20U, (t_u32)12U, (t_u32)0x123U) ==
             (t_u32)0x12300000UL);

    t_emit_u32("bits_clz", t_clz_u32((t_u32)0x00012345UL));
    t_emit_u32("bits_ctz", t_ctz_u32((t_u32)0x00012340UL));
    t_emit_u32("bits_pop", t_popcnt_u32((t_u32)0xA55A1234UL));
    t_emit_u32("bits_set",
               t_bits_set_u32((t_u32)0xA55A1234UL, (t_u32)20U, (t_u32)12U, (t_u32)0x0C3U));
}

/* Non-aliasing primitives (CP 6.7): edges of t_ranges_disjoint, then the demo. */
static void test_vec_ops(void)
{
    t_u32 buf[6] = {1U, 2U, 3U, 0xFFFFFFFFUL, 5U, 6U};
    t_u32 a[2] = {10U, 0xFFFFFFFEUL};
    t_u32 b[2] = {7U, 3U};

    t_assert(t_ranges_disjoint((t_u32)0U, (t_u32)0U, (t_u32)0U, (t_u32)4U) == T_TRUE);
    t_assert(t_ranges_disjoint((t_u32)2U, (t_u32)4U, (t_u32)0U, (t_u32)0U) == T_TRUE);
    t_assert(t_ranges_disjoint((t_u32)0U, (t_u32)3U, (t_u32)3U, (t_u32)3U) == T_TRUE);
    t_assert(t_ranges_disjoint((t_u32)3U, (t_u32)3U, (t_u32)0U, (t_u32)3U) == T_TRUE);
    t_assert(t_ranges_disjoint((t_u32)0U, (t_u32)4U, (t_u32)3U, (t_u32)3U) == T_FALSE);
    t_assert(t_ranges_disjoint((t_u32)3U, (t_u32)3U, (t_u32)0U, (t_u32)4U) == T_FALSE);
    t_assert(t_ranges_disjoint((t_u32)5U, (t_u32)1U, (t_u32)5U, (t_u32)1U) == T_FALSE);
    t_assert(t_ranges_disjoint((t_u32)0xFFFFFFFFUL, (t_u32)1U, (t_u32)0U,
                               (t_u32)0xFFFFFFFFUL) == T_TRUE);
    t_assert(t_ranges_disjoint((t_u32)1U, (t_u32)0xFFFFFFFFUL, (t_u32)0U,
                               (t_u32)2U) == T_FALSE);

    t_rtmath_vec_add_u32(&buf[3], &buf[0], (t_u32)3U, (t_u32)0U, (t_u32)3U);
    t_rtmath_vec_add_u32(a, b, (t_u32)0U, (t_u32)2U, (t_u32)2U);
    t_assert(buf[3] == (t_u32)0U);
    t_assert(buf[5] == (t_u32)9U);
    t_assert(a[1] == (t_u32)1U);

    t_emit_u32("vec_b3", buf[3]);
    t_emit_u32("vec_b4", buf[4]);
    t_emit_u32("vec_b5", buf[5]);
    t_emit_u32("vec_a0", a[0]);
    t_emit_u32("vec_a1", a[1]);
}

/* T_TRUE when a and b have the same binary64 bit pattern (no float ==). */
static t_bool sum_same_bits(double a, double b)
{
    const unsigned char *pa = (const unsigned char *)&a;
    const unsigned char *pb = (const unsigned char *)&b;
    t_u32 i;
    t_bool same = T_TRUE;
    for (i = (t_u32)0U; i < (t_u32)sizeof(double); ++i) {
        if (pa[i] != pb[i]) {
            same = T_FALSE;
        }
    }
    return same;
}

/* t_f64_sum_lanes over every lane width returns want's exact bits. */
static void sum_expect_all_lanes(const double *x, t_u32 n, double want)
{
    t_assert(sum_same_bits(t_f64_sum_lanes(x, n, (t_u32)1U), want));
    t_assert(sum_same_bits(t_f64_sum_lanes(x, n, (t_u32)2U), want));
    t_assert(sum_same_bits(t_f64_sum_lanes(x, n, (t_u32)4U), want));
    t_assert(sum_same_bits(t_f64_sum_lanes(x, n, (t_u32)8U), want));
    t_assert(sum_same_bits(t_f64_sum(x, n), want));
}

/*
 * Compensated summation (CP 6.11). Cancellation: 1e16 + 1 rounds back to
 * 1e16 (the spacing there is 2), so the plain left-to-right sum of
 * (1e16, 1, -1e16) is 0 while every lane width returns exactly 1;
 * (1, 1e100, 1, -1e100) returns exactly 2. The mixed vector's sums are
 * traced bit for bit for L4-diff-exec on every lane.
 */
static void test_sum_ops(void)
{
    static const double cancel[3] = {1.0e16, 1.0, -1.0e16};
    static const double big[4] = {1.0, 1.0e100, 1.0, -1.0e100};
    static const double mixed[13] = {0.1, 0.2, 0.3, 1.0e-3, -0.7, 3.14159, 2.5e-17,
                                     1.0e10, -1.0e10, 0.125, 7.0e-5, 0.33, -1.0e-300};
    double naive = (cancel[0] + cancel[1]) + cancel[2];

    t_assert(sum_same_bits(naive, 0.0));
    sum_expect_all_lanes(cancel, (t_u32)3U, 1.0);
    sum_expect_all_lanes(big, (t_u32)4U, 2.0);
    sum_expect_all_lanes(NULL, (t_u32)0U, 0.0);
    sum_expect_all_lanes(mixed, (t_u32)1U, 0.1);

    t_emit_f64_bits("sum_cancel", t_f64_sum(cancel, (t_u32)3U));
    t_emit_f64_bits("sum_big", t_f64_sum(big, (t_u32)4U));
    t_emit_f64_bits("sum_mixed_l1", t_f64_sum_lanes(mixed, (t_u32)13U, (t_u32)1U));
    t_emit_f64_bits("sum_mixed_l2", t_f64_sum_lanes(mixed, (t_u32)13U, (t_u32)2U));
    t_emit_f64_bits("sum_mixed_l4", t_f64_sum_lanes(mixed, (t_u32)13U, (t_u32)4U));
    t_emit_f64_bits("sum_mixed_l8", t_f64_sum_lanes(mixed, (t_u32)13U, (t_u32)8U));
}

int main(void)
{
    test_wrap_ops();
    test_rotate_ops();
    test_wire_ops();
    test_bit_ops();
    test_vec_ops();
    test_sum_ops();
    return 0;
}
