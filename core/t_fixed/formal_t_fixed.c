/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_fixed.h"

/*
 * CBMC saturation proofs (CP 6.12): each function's result equals the
 * exact mathematical result clamped to the type range, for symbolic inputs.
 * Q15 references compute in t_i32, where every exact Q15 result fits.
 * Q31 references hold a value as a sign and a magnitude of four 16-bit
 * limbs (each a t_u32 below 2^16, least significant first), computed with
 * schoolbook carries, so no reference step wraps. Shift counts are every
 * t_u32: counts past the width are checked against the saturated value
 * stated directly (MAX, MIN, 0 or -1), not against the implementation's
 * own clamp.
 */

/* Magnitude bits of the small symbolic multiply operand. */
enum { SMALL_BITS = 4 };

static t_i32 sym_i32(void)
{
    t_u32 u = t_nondet_u32();
    t_i32 v;
    if (u < (t_u32)0x80000000UL) {
        v = (t_i32)u;
    } else {
        v = -(t_i32)(~u) - (t_i32)1;
    }
    return v;
}

static t_q15 sym_q15(void)
{
    t_u32 u = t_nondet_u32() & (t_u32)0xFFFFU;
    return (t_q15)((t_i32)u - (t_i32)32768L);
}

static t_i32 clamp15(t_i32 v)
{
    t_i32 r = v;
    if (v > (t_i32)32767) {
        r = (t_i32)32767;
    }
    if (v < (t_i32)-32768L) {
        r = (t_i32)-32768L;
    }
    return r;
}

/* ---- Q31 reference: sign and 16-bit-limb magnitude ---- */

typedef struct rv_s {
    t_bool neg;
    t_u32 l[4];
} rv;

static rv rv_from(t_q31 a)
{
    rv r;
    t_u32 m = (a < (t_q31)0) ? ((t_u32)(-(a + (t_q31)1)) + (t_u32)1U) : (t_u32)a;
    r.neg = (a < (t_q31)0) ? T_TRUE : T_FALSE;
    r.l[0] = m & (t_u32)0xFFFFU;
    r.l[1] = m >> (t_u32)16U;
    r.l[2] = (t_u32)0U;
    r.l[3] = (t_u32)0U;
    return r;
}

/* -1, 0, 1 as magnitude x < = > y. */
static t_i32 mag_cmp(const rv *x, const rv *y)
{
    t_i32 c = (t_i32)0;
    t_u32 i;
    for (i = (t_u32)4U; i > (t_u32)0U; --i) {
        if (c == (t_i32)0) {
            if (x->l[i - (t_u32)1U] > y->l[i - (t_u32)1U]) {
                c = (t_i32)1;
            } else if (x->l[i - (t_u32)1U] < y->l[i - (t_u32)1U]) {
                c = (t_i32)-1;
            } else {
                c = (t_i32)0;
            }
        }
    }
    return c;
}

static rv mag_add(rv x, const rv *y)
{
    t_u32 carry = (t_u32)0U;
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        t_u32 s = x.l[i] + y->l[i] + carry;
        x.l[i] = s & (t_u32)0xFFFFU;
        carry = s >> (t_u32)16U;
    }
    return x;
}

/* x - y for magnitudes with x >= y. */
static rv mag_sub(rv x, const rv *y)
{
    t_u32 borrow = (t_u32)0U;
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        t_u32 need = y->l[i] + borrow;
        if (x.l[i] >= need) {
            x.l[i] = x.l[i] - need;
            borrow = (t_u32)0U;
        } else {
            x.l[i] = (x.l[i] + (t_u32)0x10000UL) - need;
            borrow = (t_u32)1U;
        }
    }
    return x;
}

static rv rv_add(rv x, rv y)
{
    rv r;
    if (x.neg == y.neg) {
        r = mag_add(x, &y);
        r.neg = x.neg;
    } else if (mag_cmp(&x, &y) >= (t_i32)0) {
        r = mag_sub(x, &y);
        r.neg = x.neg;
    } else {
        r = mag_sub(y, &x);
        r.neg = y.neg;
    }
    return r;
}

static t_q31 rv_clamp(rv x)
{
    t_bool big = ((x.l[2] | x.l[3]) != (t_u32)0U) ? T_TRUE : T_FALSE;
    t_u32 m = x.l[0] | (x.l[1] << (t_u32)16U);
    t_q31 r;
    if (x.neg == T_FALSE) {
        if ((big == T_TRUE) || (m > (t_u32)0x7FFFFFFFUL)) {
            r = (t_q31)2147483647L;
        } else {
            r = (t_q31)m;
        }
    } else {
        if ((big == T_TRUE) || (m >= (t_u32)0x80000000UL)) {
            r = (t_q31)(-2147483647L - 1L);
        } else {
            r = -(t_q31)m;
        }
    }
    return r;
}

/* Magnitude times 2, k times (k <= 31: fits 4 limbs). */
static rv mag_shl(rv x, t_u32 k)
{
    t_u32 n;
    for (n = (t_u32)0U; n < k; ++n) {
        x = mag_add(x, &x);
    }
    return x;
}

/* Magnitude halved k times; *lost gets 1 if any 1 bit was shifted out. */
static rv mag_shr(rv x, t_u32 k, t_u32 *lost)
{
    t_u32 n;
    t_u32 i;
    *lost = (t_u32)0U;
    for (n = (t_u32)0U; n < k; ++n) {
        *lost |= x.l[0] & (t_u32)1U;
        for (i = (t_u32)0U; i < (t_u32)3U; ++i) {
            x.l[i] = (x.l[i] >> (t_u32)1U) | ((x.l[i + (t_u32)1U] & (t_u32)1U) << (t_u32)15U);
        }
        x.l[3] = x.l[3] >> (t_u32)1U;
    }
    return x;
}

/* |x| * |y| by schoolbook over 16-bit limbs; both inputs must be below
 * 2^32 (limbs 2 and 3 zero), which the asserts below enforce. */
static rv mag_mul(const rv *x, const rv *y)
{
    rv r;
    t_u32 i;
    t_u32 j;

    t_assert(((x->l[2] | x->l[3] | y->l[2] | y->l[3]) == (t_u32)0U) ? T_TRUE : T_FALSE);
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        r.l[i] = (t_u32)0U;
    }
    r.neg = T_FALSE;
    for (i = (t_u32)0U; i < (t_u32)2U; ++i) {
        t_u32 carry = (t_u32)0U;
        for (j = (t_u32)0U; j < (t_u32)2U; ++j) {
            t_u32 p = x->l[i] * y->l[j];
            t_u32 lo = (p & (t_u32)0xFFFFU) + r.l[i + j] + carry;
            r.l[i + j] = lo & (t_u32)0xFFFFU;
            carry = (p >> (t_u32)16U) + (lo >> (t_u32)16U);
        }
        r.l[i + (t_u32)2U] += carry;
    }
    return r;
}

/* ---- proofs ---- */

static void prove_q15(void)
{
    t_q15 a = sym_q15();
    t_q15 b = sym_q15();
    t_u32 n = t_nondet_u32();
    t_i32 ea;
    t_i32 sh;

    t_assert(((t_i32)t_q15_add(a, b) == clamp15((t_i32)a + (t_i32)b)) ? T_TRUE : T_FALSE);
    t_assert(((t_i32)t_q15_sub(a, b) == clamp15((t_i32)a - (t_i32)b)) ? T_TRUE : T_FALSE);

    if (n <= (t_u32)15U) {
        sh = (t_i32)((t_u32)1U << n);
        ea = clamp15((t_i32)a * sh);
        t_assert(((t_i32)t_q15_shl(a, n) == ea) ? T_TRUE : T_FALSE);
        if (a >= (t_q15)0) {
            ea = (t_i32)a / sh;
        } else {
            ea = -(((-(t_i32)a) + sh - (t_i32)1) / sh);
        }
        t_assert(((t_i32)t_q15_shr(a, n) == ea) ? T_TRUE : T_FALSE);
    } else {
        ea = (a > (t_q15)0) ? (t_i32)32767 : ((a < (t_q15)0) ? (t_i32)-32768L : (t_i32)0);
        t_assert(((t_i32)t_q15_shl(a, n) == ea) ? T_TRUE : T_FALSE);
        ea = (a < (t_q15)0) ? (t_i32)-1 : (t_i32)0;
        t_assert(((t_i32)t_q15_shr(a, n) == ea) ? T_TRUE : T_FALSE);
    }
}

/*
 * A SAT proof that two different multiplier circuits agree does not finish
 * in the formal budget for 16 x 16 symbolic bits (measured: over 400 s), so
 * the multiplies are proved on three input sets, as t_u64_mul_32x32 is
 * (CP 6.4): every a times every b whose magnitude fits SMALL_BITS = 4 bits
 * (both orders), every pair whose magnitudes fit 8 bits, every a times
 * every power of two, and MIN * MIN. Widening the small operand to 8 bits
 * does not finish in 300 s. The full
 * Q15 input space is enumerated on the host (TestFixedBoundaries), and Q31
 * products are checked there against exact 64-bit arithmetic.
 */
static t_i32 ref_q15_mul(t_q15 a, t_q15 b)
{
    t_i32 p = (t_i32)a * (t_i32)b;
    t_i32 e;

    if (p >= (t_i32)0) {
        e = (p + (t_i32)16384) / (t_i32)32768L;
    } else {
        e = -(((-p) + (t_i32)16384) / (t_i32)32768L);
    }
    return clamp15(e);
}

/* A symbolic Q15 value with magnitude below 2^bits (bits <= 15). */
static t_q15 sym_q15_small(t_u32 bits)
{
    t_u32 m = t_nondet_u32() & (((t_u32)1U << bits) - (t_u32)1U);
    t_q15 v = (t_q15)m;
    if (t_nondet_u32() >= (t_u32)0x80000000UL) {
        v = (t_q15)(-(t_i32)m);
    }
    return v;
}

static void prove_q15_mul(void)
{
    t_q15 a = sym_q15();
    t_q15 b = sym_q15_small((t_u32)SMALL_BITS);
    t_q15 x = sym_q15_small((t_u32)8U);
    t_q15 y = sym_q15_small((t_u32)8U);
    t_u32 k = t_nondet_u32() & (t_u32)15U;
    t_q15 pw = (t_q15)((t_i32)((t_u32)1U << k) - (t_i32)((k == (t_u32)15U) ? 65536L : 0L));

    t_assert(((t_i32)t_q15_mul(a, b) == ref_q15_mul(a, b)) ? T_TRUE : T_FALSE);
    t_assert(((t_i32)t_q15_mul(b, a) == ref_q15_mul(b, a)) ? T_TRUE : T_FALSE);
    t_assert(((t_i32)t_q15_mul(x, y) == ref_q15_mul(x, y)) ? T_TRUE : T_FALSE);
    t_assert(((t_i32)t_q15_mul(a, pw) == ref_q15_mul(a, pw)) ? T_TRUE : T_FALSE);
    t_assert(((t_i32)t_q15_mul(T_Q15_MIN, T_Q15_MIN) == (t_i32)32767) ? T_TRUE : T_FALSE);
}

static void prove_q31(void)
{
    t_q31 a = sym_i32();
    t_q31 b = sym_i32();
    t_u32 n = t_nondet_u32();
    rv ra = rv_from(a);
    rv rb = rv_from(b);
    rv nb = rb;
    rv x;
    t_u32 lost = (t_u32)0U;
    t_q31 e;

    nb.neg = (b == (t_q31)0) ? T_FALSE : ((rb.neg == T_TRUE) ? T_FALSE : T_TRUE);
    t_assert((t_q31_add(a, b) == rv_clamp(rv_add(ra, rb))) ? T_TRUE : T_FALSE);
    t_assert((t_q31_sub(a, b) == rv_clamp(rv_add(ra, nb))) ? T_TRUE : T_FALSE);

    if (n <= (t_u32)31U) {
        x = mag_shl(ra, n);
        x.neg = ra.neg;
        t_assert((t_q31_shl(a, n) == rv_clamp(x)) ? T_TRUE : T_FALSE);
        x = mag_shr(ra, n, &lost);
        x.neg = ra.neg;
        if ((ra.neg == T_TRUE) && (lost != (t_u32)0U)) {
            rv one = rv_from((t_q31)1);
            x = mag_add(x, &one);
        }
        t_assert((t_q31_shr(a, n) == rv_clamp(x)) ? T_TRUE : T_FALSE);
    } else {
        e = (t_q31)0;
        if (a > (t_q31)0) {
            e = (t_q31)2147483647L;
        }
        if (a < (t_q31)0) {
            e = (t_q31)(-2147483647L - 1L);
        }
        t_assert((t_q31_shl(a, n) == e) ? T_TRUE : T_FALSE);
        e = (a < (t_q31)0) ? (t_q31)-1 : (t_q31)0;
        t_assert((t_q31_shr(a, n) == e) ? T_TRUE : T_FALSE);
    }
}

/* Exact Q31 product a * b / 2^31, rounded half away from zero, clamped. */
static t_q31 ref_q31_mul(t_q31 a, t_q31 b)
{
    rv ra = rv_from(a);
    rv rb = rv_from(b);
    rv half = rv_from((t_q31)1073741824L);
    t_u32 lost = (t_u32)0U;
    rv x = mag_mul(&ra, &rb);
    x = mag_add(x, &half);
    x = mag_shr(x, (t_u32)31U, &lost);
    x.neg = T_FALSE;
    if ((ra.neg != rb.neg) && ((x.l[0] | x.l[1] | x.l[2] | x.l[3]) != (t_u32)0U)) {
        x.neg = T_TRUE;
    }
    return rv_clamp(x);
}

/* A symbolic Q31 value with magnitude below 2^bits (bits <= 31). */
static t_q31 sym_q31_small(t_u32 bits)
{
    t_u32 m = t_nondet_u32() & (((t_u32)1U << bits) - (t_u32)1U);
    t_q31 v = (t_q31)m;
    if (t_nondet_u32() >= (t_u32)0x80000000UL) {
        v = -(t_q31)m;
    }
    return v;
}

static void prove_q31_mul(void)
{
    t_q31 a = sym_i32();
    t_q31 b = sym_q31_small((t_u32)SMALL_BITS);
    t_q31 x = sym_q31_small((t_u32)8U);
    t_q31 y = sym_q31_small((t_u32)8U);
    t_u32 k = t_nondet_u32() & (t_u32)31U;
    t_q31 pw = (k == (t_u32)31U) ? (t_q31)(-2147483647L - 1L) : (t_q31)((t_u32)1U << k);

    t_assert((t_q31_mul(a, b) == ref_q31_mul(a, b)) ? T_TRUE : T_FALSE);
    t_assert((t_q31_mul(b, a) == ref_q31_mul(b, a)) ? T_TRUE : T_FALSE);
    t_assert((t_q31_mul(x, y) == ref_q31_mul(x, y)) ? T_TRUE : T_FALSE);
    t_assert((t_q31_mul(a, pw) == ref_q31_mul(a, pw)) ? T_TRUE : T_FALSE);
    t_assert((t_q31_mul(T_Q31_MIN, T_Q31_MIN) == (t_q31)2147483647L) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_q15();
    prove_q31();
    prove_q15_mul();
    prove_q31_mul();
    return 0;
}
