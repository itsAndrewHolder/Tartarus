/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <stddef.h>
#include "t_f64.h"
#include "t_u64.h"

/*
 * The t_f64 reference (CP 6.10a, 6.10b): integer-only binary64
 * multiplication and division, written from IEEE 754 itself. A double is
 * 8 bytes on every lane (Dir 1.1
 * profile; the manifest's static_checks proves it per lane); its bytes are
 * read and written through an unsigned char view in the lane's byte order,
 * probed at run time from a known t_u32 pattern (x86 and SPARC store doubles
 * and integers in one order).
 */

enum { T_F64_NBYTES = 8 };
/* Exponent field of infinities and NaNs; bias of the significand's lsb. */
enum { T_F64_EXP_ALL = 0x7FF };
enum { T_F64_LSB_BIAS = 1075 };
/* 32-bit limbs of the exact 106-bit product, and the shift at which every
 * product bit lies below the guard bit (so the result rounds to zero). */
enum { T_F64_LIMBS = 4 };
enum { T_F64_SHIFT_CAP = 108 };
/* Division: quotient bits developed (bits 55..0 of ma * 2^55 / mb), the
 * shift that lines the quotient up as a 106-bit product, and the exponent
 * sum that hands it to the shared rounding tail (see t_f64_div_ref). */
enum { T_F64_QBITS = 56 };
enum { T_F64_QALIGN_IN_LIMB = 18 };
enum { T_F64_DIV_ESUM = 2045 };

/* T_TRUE when the lane stores the least significant byte first. */
static t_bool t_f64_little_endian(void)
{
    t_u32 probe = (t_u32)0x01020304UL;
    /* SAFETY: read-only byte view of probe; only order[0] is read. */
    const unsigned char *order = (const unsigned char *)&probe;
    t_assert((order[0] == 4U) || (order[0] == 1U));
    return (order[0] == 4U) ? T_TRUE : T_FALSE;
}

void t_f64_to_words(double v, t_u32 *hi, t_u32 *lo)
{
    /* SAFETY: read-only byte view of v's 8-byte object representation;
     * unsigned char may access any object (C90 6.3), no type punning. */
    const unsigned char *src = (const unsigned char *)&v;
    t_bool little = t_f64_little_endian();
    t_u32 high_word = (t_u32)0U;
    t_u32 low_word = (t_u32)0U;
    unsigned int i;
    t_assert((hi != NULL) && (lo != NULL));
    /* i counts bytes from the most significant one. */
    for (i = 0U; i < (unsigned int)T_F64_NBYTES; ++i) {
        unsigned int k = (little == T_TRUE) ? (((unsigned int)T_F64_NBYTES - 1U) - i) : i;
        t_u32 byte = (t_u32)src[k];
        if (i < 4U) {
            high_word = (high_word << 8) | byte;
        } else {
            low_word = (low_word << 8) | byte;
        }
    }
    *hi = high_word;
    *lo = low_word;
}

double t_f64_from_words(t_u32 hi, t_u32 lo)
{
    double v = 0.0;
    /* SAFETY: byte view of the local v, written byte by byte with a complete
     * binary64 pattern; unsigned char may access any object (C90 6.3). */
    unsigned char *dst = (unsigned char *)&v;
    t_bool little = t_f64_little_endian();
    unsigned int i;
    for (i = 0U; i < (unsigned int)T_F64_NBYTES; ++i) {
        unsigned int k = (little == T_TRUE) ? (((unsigned int)T_F64_NBYTES - 1U) - i) : i;
        t_u32 word = (i < 4U) ? hi : lo;
        t_u32 shift = (t_u32)24U - ((t_u32)8U * (t_u32)(i & 3U));
        t_assert(k < (unsigned int)T_F64_NBYTES);
        dst[k] = (unsigned char)((word >> shift) & (t_u32)0xFFU);
    }
    return v;
}

/* Builds the 53-bit significand of a finite nonzero operand from its
 * exponent field *e and fraction words, normalised so bit 52 is set; a
 * subnormal's exponent becomes 1 minus the normalising shift (may go below
 * 1). The value is then sig * 2^(*e - 1075). */
static t_u64 t_f64_significand(t_i32 *e, t_u32 frac_hi, t_u32 frac_lo)
{
    t_u64 sig = t_u64_add(t_u64_shl(t_u64_from_u32(frac_hi), (t_u32)32U), t_u64_from_u32(frac_lo));
    unsigned int n;
    t_assert(e != NULL);
    t_assert((frac_hi & (t_u32)0xFFF00000UL) == (t_u32)0U);
    if (*e != (t_i32)0) {
        return t_u64_add(sig, t_u64_shl(t_u64_from_u32((t_u32)1U), (t_u32)52U));
    }
    t_assert((frac_hi | frac_lo) != (t_u32)0U);
    *e = (t_i32)1;
    /* At most 52 shifts: the fraction is nonzero. */
    for (n = 0U; n < 52U; ++n) {
        if ((t_u64_hi(sig) & (t_u32)0x00100000UL) != (t_u32)0U) {
            break;
        }
        sig = t_u64_shl(sig, (t_u32)1U);
        *e = *e - (t_i32)1;
    }
    t_assert((t_u64_hi(sig) & (t_u32)0x00100000UL) != (t_u32)0U);
    return sig;
}

/* w[0..3] (least significant limb first) = ma * mb exactly; both are
 * below 2^53, so the product is below 2^106 and w[3] below 2^10. */
static void t_f64_mul_53(t_u32 *w, t_u64 ma, t_u64 mb)
{
    t_u32 a0 = t_u64_lo(ma);
    t_u32 a1 = t_u64_hi(ma);
    t_u32 b0 = t_u64_lo(mb);
    t_u32 b1 = t_u64_hi(mb);
    t_u64 p00 = t_u64_mul_32x32(a0, b0);
    t_u64 p01 = t_u64_mul_32x32(a0, b1);
    t_u64 p10 = t_u64_mul_32x32(a1, b0);
    t_u64 p11 = t_u64_mul_32x32(a1, b1);
    t_u64 acc;
    t_assert((a1 < (t_u32)0x00200000UL) && (b1 < (t_u32)0x00200000UL));
    w[0] = t_u64_lo(p00);
    acc = t_u64_add(t_u64_add(t_u64_from_u32(t_u64_hi(p00)), t_u64_from_u32(t_u64_lo(p01))),
                    t_u64_from_u32(t_u64_lo(p10)));
    w[1] = t_u64_lo(acc);
    acc = t_u64_add(t_u64_add(t_u64_from_u32(t_u64_hi(acc)), t_u64_from_u32(t_u64_hi(p01))),
                    t_u64_add(t_u64_from_u32(t_u64_hi(p10)), t_u64_from_u32(t_u64_lo(p11))));
    w[2] = t_u64_lo(acc);
    w[3] = t_u64_hi(p11) + t_u64_hi(acc);
    t_assert(w[3] < (t_u32)0x400U);
}

/* Limb i of w, zero past the top limb. */
static t_u32 t_f64_limb(const t_u32 *w, t_u32 i)
{
    return (i < (t_u32)T_F64_LIMBS) ? w[i] : (t_u32)0U;
}

/* The 32 bits of w starting at bit index bit. */
static t_u32 t_f64_bits_at(const t_u32 *w, t_u32 bit)
{
    t_u32 q = bit >> 5;
    t_u32 b = bit & (t_u32)31U;
    if (b == (t_u32)0U) {
        return t_f64_limb(w, q);
    }
    return (t_f64_limb(w, q) >> b) | (t_f64_limb(w, q + (t_u32)1U) << ((t_u32)32U - b));
}

/* T_TRUE when any of bits 0..n-1 of w is set. */
static t_bool t_f64_low_bits_set(const t_u32 *w, t_u32 n)
{
    t_u32 q = n >> 5;
    t_u32 b = n & (t_u32)31U;
    t_u32 any = (t_u32)0U;
    t_u32 i;
    t_assert(n <= (t_u32)T_F64_SHIFT_CAP);
    for (i = (t_u32)0U; (i < q) && (i < (t_u32)T_F64_LIMBS); ++i) {
        any |= w[i];
    }
    if ((b != (t_u32)0U) && (q < (t_u32)T_F64_LIMBS)) {
        any |= w[q] & (((t_u32)1U << b) - (t_u32)1U);
    }
    return (any != (t_u32)0U) ? T_TRUE : T_FALSE;
}

/* Rounds sign * w * 2^(esum - 2 * 1075) to binary64, where w has its top
 * bit at 104 or 105 and every bit below the dropped 52 or 53 counts only
 * toward the sticky bit. For a product, w is ma * mb and esum = ea + eb;
 * for a quotient see t_f64_div_ref. */
static double t_f64_round_product(t_u32 sign, const t_u32 *w, t_i32 esum)
{
    /* The product has 105 or 106 significant bits; drop s low bits to keep 53. */
    t_u32 s = ((w[3] & (t_u32)0x200U) != (t_u32)0U) ? (t_u32)53U : (t_u32)52U;
    t_i32 er = (esum + (t_i32)s) - (t_i32)T_F64_LSB_BIAS;
    t_i32 er_eff = (er < (t_i32)1) ? (t_i32)1 : er;
    t_i32 shift = (t_i32)s + (er_eff - er);
    t_i32 field;
    t_u32 sh;
    t_u32 rlo;
    t_u32 rhi;
    t_u32 hi;
    t_bool guard;
    t_bool sticky;
    t_assert((w[3] & (t_u32)0x300U) != (t_u32)0U);
    if (er >= (t_i32)T_F64_EXP_ALL) {
        return t_f64_from_words(sign | (t_u32)0x7FF00000UL, (t_u32)0U);
    }
    t_assert(shift >= (t_i32)52);
    sh = (shift > (t_i32)T_F64_SHIFT_CAP) ? (t_u32)T_F64_SHIFT_CAP : (t_u32)shift;
    rlo = t_f64_bits_at(w, sh);
    rhi = t_f64_bits_at(w, sh + (t_u32)32U) & (t_u32)0x001FFFFFUL;
    guard = ((t_f64_bits_at(w, sh - (t_u32)1U) & (t_u32)1U) != (t_u32)0U) ? T_TRUE : T_FALSE;
    sticky = t_f64_low_bits_set(w, sh - (t_u32)1U);
    /* Round to nearest, ties to even. */
    if ((guard == T_TRUE) && ((sticky == T_TRUE) || ((rlo & (t_u32)1U) != (t_u32)0U))) {
        if (rlo == (t_u32)0xFFFFFFFFUL) {
            rlo = (t_u32)0U;
            rhi = rhi + (t_u32)1U;
        } else {
            rlo = rlo + (t_u32)1U;
        }
    }
    /* The significand's bit 52 (or a rounding carry into bit 53) adds into
     * the exponent field, so a normal result gets field er (or er + 1) and a
     * subnormal one rounding up to 2^52 becomes DBL_MIN. */
    field = er_eff - (t_i32)1;
    t_assert((field >= (t_i32)0) && (field < (t_i32)T_F64_EXP_ALL));
    hi = ((t_u32)field << 20) + rhi;
    if ((hi >> 20) >= (t_u32)T_F64_EXP_ALL) {
        return t_f64_from_words(sign | (t_u32)0x7FF00000UL, (t_u32)0U);
    }
    return t_f64_from_words(sign | hi, rlo);
}

double t_f64_mul_ref(double a, double b)
{
    t_u32 ah;
    t_u32 al;
    t_u32 bh;
    t_u32 bl;
    t_u32 sign;
    t_u32 fa;
    t_u32 fb;
    t_u32 field_a;
    t_u32 field_b;
    t_i32 ea;
    t_i32 eb;
    t_bool a_zero;
    t_bool b_zero;
    t_u32 w[T_F64_LIMBS];
    t_f64_to_words(a, &ah, &al);
    t_f64_to_words(b, &bh, &bl);
    sign = (ah ^ bh) & (t_u32)0x80000000UL;
    field_a = (ah >> 20) & (t_u32)T_F64_EXP_ALL;
    field_b = (bh >> 20) & (t_u32)T_F64_EXP_ALL;
    ea = (t_i32)field_a;
    eb = (t_i32)field_b;
    fa = ah & (t_u32)0x000FFFFFUL;
    fb = bh & (t_u32)0x000FFFFFUL;
    a_zero = ((ea == (t_i32)0) && ((fa | al) == (t_u32)0U)) ? T_TRUE : T_FALSE;
    b_zero = ((eb == (t_i32)0) && ((fb | bl) == (t_u32)0U)) ? T_TRUE : T_FALSE;
    /* NaN operand, or infinity times zero: NaN. */
    if (((ea == (t_i32)T_F64_EXP_ALL) && ((fa | al) != (t_u32)0U)) ||
        ((eb == (t_i32)T_F64_EXP_ALL) && ((fb | bl) != (t_u32)0U)) ||
        ((ea == (t_i32)T_F64_EXP_ALL) && (b_zero == T_TRUE)) ||
        ((eb == (t_i32)T_F64_EXP_ALL) && (a_zero == T_TRUE))) {
        return t_f64_from_words((t_u32)0x7FF80000UL, (t_u32)0U);
    }
    if ((ea == (t_i32)T_F64_EXP_ALL) || (eb == (t_i32)T_F64_EXP_ALL)) {
        return t_f64_from_words(sign | (t_u32)0x7FF00000UL, (t_u32)0U);
    }
    if ((a_zero == T_TRUE) || (b_zero == T_TRUE)) {
        return t_f64_from_words(sign, (t_u32)0U);
    }
    /* Both operands are finite and nonzero from here on. */
    t_assert((ea < (t_i32)T_F64_EXP_ALL) && (eb < (t_i32)T_F64_EXP_ALL));
    t_f64_mul_53(w, t_f64_significand(&ea, fa, al), t_f64_significand(&eb, fb, bl));
    return t_f64_round_product(sign, w, ea + eb);
}

/* w = (ma * 2^55 / mb) * 2^50 by restoring long division, with the sticky
 * remainder ORed into the quotient's bit 0. ma and mb are normalised
 * (2^52 <= m < 2^53), so ma / mb lies in (1/2, 2) and the quotient q in
 * (2^54, 2^56): its top bit is 54 or 55, which the shift puts at w's bit
 * 104 or 105, as t_f64_round_product expects. At least 2 quotient bits are
 * always dropped, so bit 0 is below the guard bit. */
static void t_f64_div_53(t_u32 *w, t_u64 ma, t_u64 mb)
{
    t_u64 rem = ma;
    t_u32 qhi = (t_u32)0U;
    t_u32 qlo = (t_u32)0U;
    t_u32 i;
    t_assert(t_u64_cmp(rem, t_u64_add(mb, mb)) < (t_i32)0);
    /* 56 steps; rem < 2 * mb < 2^54 throughout. */
    for (i = (t_u32)0U; i < (t_u32)T_F64_QBITS; ++i) {
        qhi = (qhi << 1) | (qlo >> 31);
        qlo = qlo << 1;
        if (t_u64_cmp(rem, mb) >= (t_i32)0) {
            rem = t_u64_sub(rem, mb);
            qlo = qlo | (t_u32)1U;
        }
        t_assert(t_u64_cmp(rem, mb) < (t_i32)0);
        rem = t_u64_shl(rem, (t_u32)1U);
    }
    /* Sticky: OR the nonzero remainder into bit 0, never add it (an add
     * could carry through a run of ones into the guard bit). */
    if (t_u64_eq(rem, t_u64_from_u32((t_u32)0U)) == T_FALSE) {
        qlo = qlo | (t_u32)1U;
    }
    t_assert((qhi >= (t_u32)0x00400000UL) && (qhi < (t_u32)0x01000000UL));
    /* w = q * 2^50: quotient bit k lands at w bit k + 50, so limb 0 is
     * zero and the 56 bits spread over limbs 1..3 (18 = 50 - 32). */
    w[0] = (t_u32)0U;
    w[1] = qlo << (t_u32)T_F64_QALIGN_IN_LIMB;
    w[2] = (qlo >> ((t_u32)32U - (t_u32)T_F64_QALIGN_IN_LIMB)) |
           (qhi << (t_u32)T_F64_QALIGN_IN_LIMB);
    w[3] = qhi >> ((t_u32)32U - (t_u32)T_F64_QALIGN_IN_LIMB);
}

/* Operand classes for the division special cases. */
enum { T_F64_CLASS_FINITE = 0, T_F64_CLASS_ZERO = 1, T_F64_CLASS_INF = 2, T_F64_CLASS_NAN = 3 };

/* The class of the binary64 value hi:lo: finite nonzero, zero, infinite or
 * NaN. */
static t_u32 t_f64_class(t_u32 hi, t_u32 lo)
{
    t_u32 mag = hi & (t_u32)0x7FFFFFFFUL;
    if (mag < (t_u32)0x7FF00000UL) {
        return ((mag | lo) == (t_u32)0U) ? (t_u32)T_F64_CLASS_ZERO : (t_u32)T_F64_CLASS_FINITE;
    }
    return ((mag == (t_u32)0x7FF00000UL) && (lo == (t_u32)0U)) ? (t_u32)T_F64_CLASS_INF
                                                                 : (t_u32)T_F64_CLASS_NAN;
}

/* Division special cases: T_TRUE with *r set when an operand is NaN,
 * infinite or zero (a NaN for NaN operands, 0 / 0 and inf / inf; a signed
 * infinity for inf / finite and nonzero / zero; a signed zero for zero /
 * nonzero and finite / inf), else T_FALSE. */
static t_bool t_f64_div_special_words(t_u32 ah, t_u32 al, t_u32 bh, t_u32 bl, double *r)
{
    t_u32 sign = (ah ^ bh) & (t_u32)0x80000000UL;
    t_u32 ca = t_f64_class(ah, al);
    t_u32 cb = t_f64_class(bh, bl);
    t_assert(r != NULL);
    if ((ca == (t_u32)T_F64_CLASS_FINITE) && (cb == (t_u32)T_F64_CLASS_FINITE)) {
        return T_FALSE;
    }
    if ((ca == (t_u32)T_F64_CLASS_NAN) || (cb == (t_u32)T_F64_CLASS_NAN) || (ca == cb)) {
        /* NaN operand, 0 / 0 or inf / inf. */
        *r = t_f64_from_words((t_u32)0x7FF80000UL, (t_u32)0U);
    } else if ((ca == (t_u32)T_F64_CLASS_INF) || (cb == (t_u32)T_F64_CLASS_ZERO)) {
        *r = t_f64_from_words(sign | (t_u32)0x7FF00000UL, (t_u32)0U);
    } else {
        /* Zero / nonzero, or finite / inf. */
        *r = t_f64_from_words(sign, (t_u32)0U);
    }
    return T_TRUE;
}

double t_f64_div_ref(double a, double b)
{
    t_u32 ah;
    t_u32 al;
    t_u32 bh;
    t_u32 bl;
    t_u32 field_a;
    t_u32 field_b;
    t_i32 ea;
    t_i32 eb;
    double special = 0.0;
    t_u32 w[T_F64_LIMBS];
    t_f64_to_words(a, &ah, &al);
    t_f64_to_words(b, &bh, &bl);
    if (t_f64_div_special_words(ah, al, bh, bl, &special) == T_TRUE) {
        return special;
    }
    field_a = (ah >> 20) & (t_u32)T_F64_EXP_ALL;
    field_b = (bh >> 20) & (t_u32)T_F64_EXP_ALL;
    ea = (t_i32)field_a;
    eb = (t_i32)field_b;
    /* Both operands are finite and nonzero from here on. */
    t_assert((ea < (t_i32)T_F64_EXP_ALL) && (eb < (t_i32)T_F64_EXP_ALL));
    t_f64_div_53(w, t_f64_significand(&ea, ah & (t_u32)0x000FFFFFUL, al),
                 t_f64_significand(&eb, bh & (t_u32)0x000FFFFFUL, bl));
    /* a / b = (ma / mb) * 2^(ea - eb) = w * 2^(ea - eb - 55 - 50), and the
     * tail scales by 2^(esum - 2150), so esum = ea - eb + 2045. */
    return t_f64_round_product((ah ^ bh) & (t_u32)0x80000000UL, w,
                               (ea - eb) + (t_i32)T_F64_DIV_ESUM);
}

t_f64_status_t t_f64_div_checked(double a, double b, double *out)
{
    double q = 0.0;
    t_u32 ah;
    t_u32 al;
    t_u32 bh;
    t_u32 bl;
    t_u32 hi;
    t_u32 lo;
    t_u32 c;
    t_f64_status_t st = T_F64_OK;
    if (out == NULL) {
        return T_F64_ERR_ARG;
    }
    t_f64_to_words(a, &ah, &al);
    t_f64_to_words(b, &bh, &bl);
    if (t_f64_div_special_words(ah, al, bh, bl, &q) == T_FALSE) {
        /* Both operands are finite and nonzero: t_f64_div's precondition
         * holds, and the lane target divides (the sign test states the
         * nonzero divisor, T-M25-D4-15). */
        if (b > 0.0) {
            q = t_f64_div(a, b);
        } else {
            t_assert(b < 0.0);
            q = t_f64_div(a, b);
        }
    }
    t_f64_to_words(q, &hi, &lo);
    c = t_f64_class(hi, lo);
    if (c == (t_u32)T_F64_CLASS_INF) {
        st = T_F64_INF;
    } else if (c == (t_u32)T_F64_CLASS_NAN) {
        st = T_F64_NAN;
    } else {
        st = T_F64_OK;
    }
    *out = q;
    return st;
}
