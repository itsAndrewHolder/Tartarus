/* CP 2.10 probe: floating-point representation (Dir 1.1). Kept apart from
 * probe.c so a lane without a floating-point library still probes every
 * integer item; that lane links probe_nofloat.c instead. */
#include "probe_ext.h"

struct probe_align_double { char c; double v; };
struct probe_align_ldouble { char c; long double v; };

/* 1 when the object's bytes, in memory order, equal want[] read in
 * big-endian order (big = 1) or reversed (big = 0). */
static int probe_bytes_are(const volatile void *obj, const unsigned char *want, unsigned n, int big)
{
    const volatile unsigned char *p = (const volatile unsigned char *)obj;
    unsigned i;
    int same = 1;
    for (i = 0U; i < n; i++) {
        unsigned char expect = big ? want[i] : want[(n - 1U) - i];
        if (p[i] != expect) {
            same = 0;
        }
    }
    return same;
}

/* 2^-n by repeated exact halving (every step is a normal binary64 value). */
static double probe_pow2_neg(unsigned n)
{
    volatile double v = 1.0;
    unsigned i;
    for (i = 0U; i < n; i++) {
        v = v * 0.5;
    }
    return v;
}

/* CP 6.10a: how the lane evaluates double operations, measured (Dir 1.1).
 * f64_add_single_round: 1 + (2^-53 + 2^-105) rounds once to 1 + 2^-52 in
 *   binary64 (1); a 64-bit-precision x87 lands on the tie 1 + 2^-53 first
 *   and rounds to even, giving 1 (0).
 * f64_mul_subnormal_single: (1+2^-30)*2^-1022 times (1-2^-30+2^-53)*2^-53
 *   is 2^-1075 (1 + d), 0 < d < 2^-53, which rounds once to 2^-1074 (1); an
 *   x87 with its 15-bit exponent rounds to 2^-1075 first, then to even, 0 (0).
 * f64_mul_add_unrounded: a*b + c with a = 1+2^-30, b = 1-2^-30, c = -1 is 0
 *   when the product is rounded to binary64 before the add (0), and -2^-60
 *   when it is not (1): a fused multiply-add, or x87 excess precision. */
static void probe_float_eval(void)
{
    volatile double one = 1.0;
    volatile double h30 = probe_pow2_neg(30U);
    volatile double h52 = probe_pow2_neg(52U);
    volatile double h53 = probe_pow2_neg(53U);
    volatile double sum;
    volatile double a;
    volatile double b;
    volatile double p;
    volatile double fa;
    volatile double fb;
    volatile double fc;
    volatile double r;
    sum = one + (h53 * (one + h52));
    t_emit_u32("f64_add_single_round", ((sum - one) > 0.0) ? 1UL : 0UL);
    a = (one + h30) * probe_pow2_neg(1022U);
    b = ((one - h30) + h53) * h53;
    p = a * b;
    t_emit_u32("f64_mul_subnormal_single", (p > 0.0) ? 1UL : 0UL);
    fa = one + h30;
    fb = one - h30;
    fc = -1.0;
    r = fa * fb + fc;
    t_emit_u32("f64_mul_add_unrounded", ((r > 0.0) || (r < 0.0)) ? 1UL : 0UL);
}

void probe_float(int big)
{
    static const unsigned char f_one[4] = { 0x3FU, 0x80U, 0x00U, 0x00U };
    static const unsigned char f_mtwo[4] = { 0xC0U, 0x00U, 0x00U, 0x00U };
    static const unsigned char d_one[8] = { 0x3FU, 0xF0U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U };
    static const unsigned char d_mtwo[8] = { 0xC0U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U };
    struct probe_align_double ad;
    struct probe_align_ldouble ald;
    volatile float f1 = 1.0F;
    volatile float fm2 = -2.0F;
    volatile double d1 = 1.0;
    volatile double dm2 = -2.0;

    t_emit_u32("float_available", 1UL);
    t_emit_u32("float_size", (t_u32)sizeof(float));
    t_emit_u32("double_size", (t_u32)sizeof(double));
    t_emit_u32("double_align", probe_offset(&ad, &ad.v));
    t_emit_u32("long_double_size", (t_u32)sizeof(long double));
    t_emit_u32("long_double_align", probe_offset(&ald, &ald.v));
    t_emit_u32("float_binary32",
        (sizeof(float) == 4U && probe_bytes_are(&f1, f_one, 4U, big)
            && probe_bytes_are(&fm2, f_mtwo, 4U, big)) ? 1UL : 0UL);
    t_emit_u32("double_binary64",
        (sizeof(double) == 8U && probe_bytes_are(&d1, d_one, 8U, big)
            && probe_bytes_are(&dm2, d_mtwo, 8U, big)) ? 1UL : 0UL);
    probe_float_eval();
}
