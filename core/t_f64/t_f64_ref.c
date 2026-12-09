/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <stddef.h>
#include "t_f64.h"
#include "t_u64.h"

/*
 * The t_f64 reference (CP 6.10a): integer-only binary64 multiplication,
 * written from IEEE 754 itself. A double is 8 bytes on every lane (Dir 1.1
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
    t_u32 h = (t_u32)0U;
    t_u32 l = (t_u32)0U;
    unsigned int i;
    t_assert((hi != NULL) && (lo != NULL));
    /* i counts bytes from the most significant one. */
    for (i = 0U; i < (unsigned int)T_F64_NBYTES; ++i) {
        unsigned int k = (little == T_TRUE) ? (((unsigned int)T_F64_NBYTES - 1U) - i) : i;
        t_u32 byte = (t_u32)src[k];
        if (i < 4U) {
            h = (h << 8) | byte;
        } else {
            l = (l << 8) | byte;
        }
    }
    *hi = h;
    *lo = l;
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

/* Rounds sign * w * 2^(scale) to binary64, where w is the exact product of
 * two normalised significands and scale = ea + eb - 2 * 1075. */
static double t_f64_round_product(t_u32 sign, const t_u32 *w, t_i32 ea, t_i32 eb)
{
    /* The product has 105 or 106 significant bits; drop s low bits to keep 53. */
    t_u32 s = ((w[3] & (t_u32)0x200U) != (t_u32)0U) ? (t_u32)53U : (t_u32)52U;
    t_i32 er = (ea + eb + (t_i32)s) - (t_i32)T_F64_LSB_BIAS;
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
    return t_f64_round_product(sign, w, ea, eb);
}
