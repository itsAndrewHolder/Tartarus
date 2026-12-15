/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"

/*
 * CBMC proof of the 64-bit number parser (CP 7.10), on each t_u64 backend
 * (L5 proves every backend variant).
 *
 * prove_digit_u64: for every 64-bit accumulator, byte and base,
 * t_str_digit_u64 agrees with a reference written apart from the
 * implementation: the digit value through case folding, and acc * base + d
 * as four 16-bit columns with an explicit carry, so the boundary 2^64 - 1
 * is exact for every base 2 to 16 (each a separate concrete call: a
 * symbolic base would ask the solver to prove two multiplier circuits
 * equal) and every accumulator. The bases 0, 1, 17 and 0xFFFFFFFF are
 * ERR_ARG; no failure writes the out.
 *
 * prove_parse_u64: one parse call on a view of symbolic length <= NUM_CAP
 * at the end of its storage with symbolic bytes, in bases 2, 10 and 16:
 * the status from the first non-digit and, on OK, the value of the digits
 * (the round trip for every value below base^NUM_CAP in those bases, as in
 * formal_t_str_num.c).
 */

/* Capacity of the parsed view. */
enum { NUM_CAP = 6 };

/* Reference digit value of c in base: T_FALSE when it is not a digit. */
static t_bool ref_digit(t_u8 c, t_u32 base, t_u32 *d)
{
    t_u32 x = (t_u32)c;
    t_u32 val = 99U;

    if ((x >= 0x41U) && (x <= 0x5AU)) {
        x = x + 0x20U;
    }
    if ((x >= 0x30U) && (x <= 0x39U)) {
        val = x - 0x30U;
    }
    if ((x >= 0x61U) && (x <= 0x66U)) {
        val = x - 0x57U;
    }
    *d = val;
    return (val < base) ? T_TRUE : T_FALSE;
}

/* One 16-bit column: (limb * base + *carry), low 16 bits returned. */
static t_u32 ref_col(t_u32 limb, t_u32 base, t_u32 *carry)
{
    t_u32 p = (limb * base) + *carry;

    *carry = p >> 16U;
    return p & 0xFFFFU;
}

/*
 * Reference (hi:lo) * base + d by 16-bit columns (base <= 16, d < 16):
 * T_TRUE and the halves in *oh, *ol when it fits 64 bits.
 */
static t_bool ref_mul_add64(t_u32 hi, t_u32 lo, t_u32 base, t_u32 d, t_u32 *oh, t_u32 *ol)
{
    t_u32 carry = d;
    t_u32 col0 = ref_col(lo & 0xFFFFU, base, &carry);
    t_u32 col1 = ref_col(lo >> 16U, base, &carry);
    t_u32 col2 = ref_col(hi & 0xFFFFU, base, &carry);
    t_u32 col3 = ref_col(hi >> 16U, base, &carry);

    *ol = (col1 << 16U) | col0;
    *oh = (col3 << 16U) | col2;
    return (carry == 0U) ? T_TRUE : T_FALSE;
}

/* The t_u64 hi:lo. */
static t_u64 mk_u64(t_u32 hi, t_u32 lo)
{
    return t_u64_add(t_u64_shl(t_u64_from_u32(hi), 32U), t_u64_from_u32(lo));
}

/*
 * The step in one concrete base, against the reference, on its own
 * symbolic accumulator and byte (shared inputs couple the bases' circuits).
 */
static void check_digit_u64(t_u32 base)
{
    t_u32 hi = t_nondet_u32();
    t_u32 lo = t_nondet_u32();
    t_u8 c = t_nondet_u8();
    t_u64 poison = mk_u64(t_nondet_u32(), t_nondet_u32());
    t_u64 out = poison;
    t_u32 d = 0U;
    t_u32 wh = 0U;
    t_u32 wl = 0U;
    t_str_status_t st = t_str_digit_u64(mk_u64(hi, lo), c, base, &out);

    if (ref_digit(c, base, &d) == T_FALSE) {
        t_assert((st == T_STR_BAD_DIGIT) ? T_TRUE : T_FALSE);
    } else if (ref_mul_add64(hi, lo, base, d, &wh, &wl) == T_FALSE) {
        t_assert((st == T_STR_OVERFLOW) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_STR_OK) && (t_u64_hi(out) == wh)
                  && (t_u64_lo(out) == wl)) ? T_TRUE : T_FALSE);
    }
    t_assert(((st == T_STR_OK) || (t_u64_eq(out, poison) == T_TRUE)) ? T_TRUE : T_FALSE);
}

/*
 * Every base 2 to 16, one concrete base per call; the bases 0, 1, 17 and
 * 0xFFFFFFFF are ERR_ARG (concrete: see formal_t_str_num.c).
 */
static void prove_digit_u64(void)
{
    t_u8 c = t_nondet_u8();
    t_u64 out = mk_u64(0xA5A5A5A5U, 0xA5A5A5A5U);

    check_digit_u64(2U);
    check_digit_u64(3U);
    check_digit_u64(4U);
    check_digit_u64(5U);
    check_digit_u64(6U);
    check_digit_u64(7U);
    check_digit_u64(8U);
    check_digit_u64(9U);
    check_digit_u64(10U);
    check_digit_u64(11U);
    check_digit_u64(12U);
    check_digit_u64(13U);
    check_digit_u64(14U);
    check_digit_u64(15U);
    check_digit_u64(16U);
    t_assert((t_str_digit_u64(out, c, 0U, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_digit_u64(out, c, 1U, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_digit_u64(out, c, 17U, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_digit_u64(out, c, 0xFFFFFFFFU, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert(((t_u64_hi(out) == 0xA5A5A5A5U) && (t_u64_lo(out) == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
    t_assert((t_str_digit_u64(out, c, 10U, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
}

static void check_parse_u64(t_u32 base)
{
    static t_u8 buf[NUM_CAP];
    t_bytes_t v;
    t_u32 len = t_nondet_u32();
    t_u64 poison = mk_u64(t_nondet_u32(), t_nondet_u32());
    t_u64 out = poison;
    t_str_status_t want = T_STR_OK;
    t_str_status_t st;
    t_u32 acc = 0U;
    t_u32 accl = 0U;
    t_u32 acch = 0U;
    t_u32 d = 0U;
    t_u32 k;

    t_assume((len <= (t_u32)NUM_CAP) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)NUM_CAP; ++k) {
        buf[k] = t_nondet_u8();
    }
    v.len = len;
    v.ptr = (len == 0U) ? NULL : &buf[(t_u32)NUM_CAP - len];
    for (k = 0U; k < len; ++k) {
        if (want == T_STR_OK) {
            if (ref_digit(v.ptr[k], base, &d) == T_FALSE) {
                want = (k == 0U) ? T_STR_BAD_DIGIT : T_STR_TRAILING;
            } else {
                t_bool fits = ref_mul_add64(0U, acc, base, d, &acch, &accl);

                t_assert(((fits == T_TRUE) && (acch == 0U)) ? T_TRUE : T_FALSE);
                acc = accl;
            }
        }
    }
    if (len == 0U) {
        want = T_STR_EMPTY;
    }
    st = t_str_parse_u64(v, base, &out);
    t_assert((st == want) ? T_TRUE : T_FALSE);
    if (st == T_STR_OK) {
        t_assert(((t_u64_hi(out) == 0U) && (t_u64_lo(out) == acc)) ? T_TRUE : T_FALSE);
    } else {
        t_assert(t_u64_eq(out, poison));
    }
    t_assert((t_str_parse_u64(v, 17U, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_parse_u64(v, base, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
}

/* parse_u64 in bases 2, 10 and 16. */
static void prove_parse_u64(void)
{
    check_parse_u64(2U);
    check_parse_u64(10U);
    check_parse_u64(16U);
}

int main(void)
{
    prove_digit_u64();
    prove_parse_u64();
    return 0;
}
