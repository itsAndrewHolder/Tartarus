/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_fixed.h"

/*
 * Saturating Q15/Q31 fixed point (CP 6.12); the contract is in t_fixed.h.
 * Signed values are never allowed to overflow: Q15 sums are formed in
 * t_i32, Q31 sums only after a range check, and products, shifts and
 * rounding work on unsigned magnitudes (|T_Q31_MIN| = 2^31 fits a t_u32).
 * No step wraps, signed or unsigned: |a| of a negative t_q31 is
 * (t_u32)(-(a + 1)) + 1, and the rounding add carries explicitly.
 */

const t_q15 T_Q15_MIN = (t_q15)(-32767 - 1);
const t_q15 T_Q15_MAX = (t_q15)32767;
const t_q31 T_Q31_MIN = (t_q31)(-2147483647L - 1L);
const t_q31 T_Q31_MAX = (t_q31)2147483647L;

/* @tartarus-hot */
t_q15 t_q15_add(t_q15 a, t_q15 b)
{
    t_i32 s = (t_i32)a + (t_i32)b;
    t_q15 r;

    t_assert(((s >= (t_i32)-65536L) && (s <= (t_i32)65534L)) ? T_TRUE : T_FALSE);
    if (s > (t_i32)32767) {
        r = T_Q15_MAX;
    } else if (s < (t_i32)-32768L) {
        r = T_Q15_MIN;
    } else {
        r = (t_q15)s;
    }
    return r;
}

/* @tartarus-hot */
t_q15 t_q15_sub(t_q15 a, t_q15 b)
{
    t_i32 s = (t_i32)a - (t_i32)b;
    t_q15 r;

    t_assert(((s >= (t_i32)-65535L) && (s <= (t_i32)65535L)) ? T_TRUE : T_FALSE);
    if (s > (t_i32)32767) {
        r = T_Q15_MAX;
    } else if (s < (t_i32)-32768L) {
        r = T_Q15_MIN;
    } else {
        r = (t_q15)s;
    }
    return r;
}

/*
 * |a| * |b| from two 8-bit limbs each (|a|, |b| <= 2^15): every limb
 * product fits 16 bits, so no lane needs a 32-bit multiply. The magnitude
 * product p <= 2^30; q = (p + 2^14) >> 15 rounds half away from zero.
 */
/* @tartarus-hot */
t_q15 t_q15_mul(t_q15 a, t_q15 b)
{
    t_i32 wa = (t_i32)a;
    t_i32 wb = (t_i32)b;
    t_i32 na = -wa;
    t_i32 nb = -wb;
    t_u32 ma = (wa < (t_i32)0) ? (t_u32)na : (t_u32)wa;
    t_u32 mb = (wb < (t_i32)0) ? (t_u32)nb : (t_u32)wb;
    t_u16 a0 = (t_u16)(ma & (t_u32)0xFFU);
    t_u16 a1 = (t_u16)(ma >> (t_u32)8U);
    t_u16 b0 = (t_u16)(mb & (t_u32)0xFFU);
    t_u16 b1 = (t_u16)(mb >> (t_u32)8U);
    t_u16 p00 = (t_u16)(a0 * b0);
    t_u16 p01 = (t_u16)(a0 * b1);
    t_u16 p10 = (t_u16)(a1 * b0);
    t_u16 p11 = (t_u16)(a1 * b1);
    t_u32 p = (t_u32)p00 + (((t_u32)p01 + (t_u32)p10) << (t_u32)8U) + ((t_u32)p11 << (t_u32)16U);
    t_u32 q = (p + (t_u32)0x4000U) >> (t_u32)15U;
    t_i32 wq = (t_i32)q;
    t_q15 r;

    t_assert((p <= (t_u32)0x40000000UL) ? T_TRUE : T_FALSE);
    if ((wa < (t_i32)0) == (wb < (t_i32)0)) {
        if (q > (t_u32)0x7FFFU) {
            r = T_Q15_MAX;
        } else {
            r = (t_q15)wq;
        }
    } else {
        /* Signs differ, so |a| * |b| <= 2^15 * (2^15 - 1) and q <= 32767. */
        t_assert((q <= (t_u32)0x7FFFU) ? T_TRUE : T_FALSE);
        wq = -wq;
        r = (t_q15)wq;
    }
    return r;
}

/* @tartarus-hot */
t_q15 t_q15_shl(t_q15 a, t_u32 n)
{
    t_u32 k = (n > (t_u32)15U) ? (t_u32)15U : n;
    t_i32 wa = (t_i32)a;
    t_q15 r;

    t_assert((k <= (t_u32)15U) ? T_TRUE : T_FALSE);
    if (wa >= (t_i32)0) {
        t_u32 m = (t_u32)wa;
        if (m > ((t_u32)0x7FFFU >> k)) {
            r = T_Q15_MAX;
        } else {
            t_u32 v = m << k;
            r = (t_q15)v;
        }
    } else {
        t_i32 nw = -wa;
        t_u32 m = (t_u32)nw;
        if (m > ((t_u32)0x8000U >> k)) {
            r = T_Q15_MIN;
        } else {
            t_u32 v = m << k;
            t_i32 w = (t_i32)v;
            w = -w;
            r = (t_q15)w;
        }
    }
    return r;
}

/* @tartarus-hot */
t_q15 t_q15_shr(t_q15 a, t_u32 n)
{
    t_u32 k = (n > (t_u32)15U) ? (t_u32)15U : n;
    t_i32 wa = (t_i32)a;
    t_q15 r;

    t_assert((k <= (t_u32)15U) ? T_TRUE : T_FALSE);
    if (wa >= (t_i32)0) {
        t_u32 v = (t_u32)wa >> k;
        r = (t_q15)v;
    } else {
        t_i32 nw = -wa;
        t_u32 m = (t_u32)nw;
        t_u32 mask = ((t_u32)1U << k) - (t_u32)1U;
        t_u32 up = ((m & mask) != (t_u32)0U) ? (t_u32)1U : (t_u32)0U;
        t_u32 v = (m >> k) + up;
        t_i32 w = (t_i32)v;
        w = -w;
        r = (t_q15)w;
    }
    return r;
}

/* @tartarus-hot */
t_q31 t_q31_add(t_q31 a, t_q31 b)
{
    t_q31 r;

    if ((b > (t_q31)0) && (a > (T_Q31_MAX - b))) {
        r = T_Q31_MAX;
    } else if ((b < (t_q31)0) && (a < (T_Q31_MIN - b))) {
        r = T_Q31_MIN;
    } else {
        r = a + b;
    }
    t_assert((((b >= (t_q31)0) && (r >= a)) || ((b <= (t_q31)0) && (r <= a))) ? T_TRUE : T_FALSE);
    return r;
}

/* @tartarus-hot */
t_q31 t_q31_sub(t_q31 a, t_q31 b)
{
    t_q31 r;

    if ((b < (t_q31)0) && (a > (T_Q31_MAX + b))) {
        r = T_Q31_MAX;
    } else if ((b > (t_q31)0) && (a < (T_Q31_MIN + b))) {
        r = T_Q31_MIN;
    } else {
        r = a - b;
    }
    t_assert((((b >= (t_q31)0) && (r <= a)) || ((b <= (t_q31)0) && (r >= a))) ? T_TRUE : T_FALSE);
    return r;
}

/*
 * |a| * |b| (each <= 2^31) as a 64-bit hi:lo pair from four 8-bit limbs
 * each (sixteen 16-bit limb products summed per column, then one carry
 * pass), plus 2^30 for rounding half away from zero, shifted right 31.
 * The magnitude product is at most 2^62, so q = hi:lo >> 31 <= 2^31.
 */
/* @tartarus-hot */
t_q31 t_q31_mul(t_q31 a, t_q31 b)
{
    t_q31 na1 = (a < (t_q31)0) ? -(a + (t_q31)1) : (t_q31)0;
    t_q31 nb1 = (b < (t_q31)0) ? -(b + (t_q31)1) : (t_q31)0;
    t_u32 ma = (a < (t_q31)0) ? ((t_u32)na1 + (t_u32)1U) : (t_u32)a;
    t_u32 mb = (b < (t_q31)0) ? ((t_u32)nb1 + (t_u32)1U) : (t_u32)b;
    t_u16 al[4];
    t_u16 bl[4];
    t_u32 col[8];
    t_u32 carry = (t_u32)0U;
    t_u32 sh = (t_u32)0U;
    t_u32 lo = (t_u32)0U;
    t_u32 hi = (t_u32)0U;
    t_u32 lo_r;
    t_u32 q;
    t_u32 i;
    t_u32 j;
    t_q31 r;

    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        al[i] = (t_u16)((ma >> sh) & (t_u32)0xFFU);
        bl[i] = (t_u16)((mb >> sh) & (t_u32)0xFFU);
        sh += (t_u32)8U;
    }
    for (i = (t_u32)0U; i < (t_u32)8U; ++i) {
        col[i] = (t_u32)0U;
    }
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        for (j = (t_u32)0U; j < (t_u32)4U; ++j) {
            t_u16 p = (t_u16)(al[i] * bl[j]);
            col[i + j] += (t_u32)p;
        }
    }
    sh = (t_u32)0U;
    for (i = (t_u32)0U; i < (t_u32)8U; ++i) {
        t_u32 s = col[i] + carry;
        t_u32 byte = s & (t_u32)0xFFU;
        carry = s >> (t_u32)8U;
        if (i < (t_u32)4U) {
            lo |= byte << sh;
        } else {
            hi |= byte << sh;
        }
        sh += (t_u32)8U;
        if (sh == (t_u32)32U) {
            sh = (t_u32)0U;
        }
    }
    t_assert(((carry == (t_u32)0U) && (hi <= (t_u32)0x40000000UL)) ? T_TRUE : T_FALSE);
    if (lo >= (t_u32)0xC0000000UL) {
        lo_r = lo - (t_u32)0xC0000000UL;
        hi += (t_u32)1U;
    } else {
        lo_r = lo + (t_u32)0x40000000UL;
    }
    q = (hi << (t_u32)1U) | (lo_r >> (t_u32)31U);
    if ((a < (t_q31)0) == (b < (t_q31)0)) {
        r = (q > (t_u32)0x7FFFFFFFUL) ? T_Q31_MAX : (t_q31)q;
    } else {
        /* Signs differ, so |a| * |b| <= 2^31 * (2^31 - 1) and q <= 2^31 - 1. */
        t_assert((q <= (t_u32)0x7FFFFFFFUL) ? T_TRUE : T_FALSE);
        r = -(t_q31)q;
    }
    return r;
}

/* @tartarus-hot */
t_q31 t_q31_shl(t_q31 a, t_u32 n)
{
    t_u32 k = (n > (t_u32)31U) ? (t_u32)31U : n;
    t_q31 r;

    t_assert((k <= (t_u32)31U) ? T_TRUE : T_FALSE);
    if (a >= (t_q31)0) {
        t_u32 m = (t_u32)a;
        if (m > ((t_u32)0x7FFFFFFFUL >> k)) {
            r = T_Q31_MAX;
        } else {
            t_u32 v = m << k;
            r = (t_q31)v;
        }
    } else {
        t_q31 n1 = -(a + (t_q31)1);
        t_u32 m = (t_u32)n1 + (t_u32)1U;
        if (m >= ((t_u32)0x80000000UL >> k)) {
            r = T_Q31_MIN;
        } else {
            t_u32 v = m << k;
            r = -(t_q31)v;
        }
    }
    return r;
}

/* @tartarus-hot */
t_q31 t_q31_shr(t_q31 a, t_u32 n)
{
    t_u32 k = (n > (t_u32)31U) ? (t_u32)31U : n;
    t_q31 r;

    t_assert((k <= (t_u32)31U) ? T_TRUE : T_FALSE);
    if (a >= (t_q31)0) {
        t_u32 v = (t_u32)a >> k;
        r = (t_q31)v;
    } else {
        t_q31 n1 = -(a + (t_q31)1);
        t_u32 m = (t_u32)n1 + (t_u32)1U;
        t_u32 mask = ((t_u32)1U << k) - (t_u32)1U;
        t_u32 up = ((m & mask) != (t_u32)0U) ? (t_u32)1U : (t_u32)0U;
        t_u32 v = (m >> k) + up;
        r = (v == (t_u32)0x80000000UL) ? T_Q31_MIN : -(t_q31)v;
    }
    return r;
}
