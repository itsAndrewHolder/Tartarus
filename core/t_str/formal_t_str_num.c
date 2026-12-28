/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"

/*
 * CBMC proof of the 32-bit number parsers (CP 7.10).
 *
 * prove_digit_u32: for every accumulator, byte and base, t_str_digit_u32
 * agrees with a reference written apart from the implementation: the digit
 * value through case folding, and acc * base + d as two 16-bit columns with
 * an explicit carry, so the overflow boundary (4294967295) is exact for
 * every base 2 to 16 and every accumulator, not only the ones a short input
 * reaches. Each base is a separate concrete call. The bases 0, 1, 17 and
 * 0xFFFFFFFF are ERR_ARG (prove_parse_args covers every other base through
 * the parsers); no failure writes the out.
 *
 * prove_parse_u32 / prove_parse_i32: one parse call on a view of symbolic
 * length <= NUM_CAP at the end of its storage (a read past the view is a
 * read past the storage, reported by the bounds check) with symbolic bytes,
 * in bases 2, 10 and 16 (base enters a parse only through the step above
 * and the digit test, both proved for every base). The status follows from
 * the first byte that is not a digit (EMPTY, BAD_DIGIT, TRAILING, or OK
 * when there is none), and an OK value equals the reference value of the
 * digits. Every digit string of length n is one value below base^n and
 * every such value has one (leading zeros allowed, either letter case), so
 * this is the round trip against a formatting reference for every value
 * below base^NUM_CAP in those bases; prove_format also formats a symbolic
 * value below 10^NUM_CAP and parses it back.
 * Longer inputs reach the range limits only through the step proved above
 * (the unit tests and TestParseBoundaries cover them end to end).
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

/*
 * Reference acc * base + d (base <= 16, d < 16) by 16-bit columns: T_TRUE
 * and the value in *out when it fits 32 bits.
 */
static t_bool ref_mul_add(t_u32 acc, t_u32 base, t_u32 d, t_u32 *out)
{
    t_u32 p_lo = ((acc & 0xFFFFU) * base) + d;
    t_u32 p_hi = ((acc >> 16U) * base) + (p_lo >> 16U);

    *out = ((p_hi & 0xFFFFU) << 16U) | (p_lo & 0xFFFFU);
    return (p_hi <= 0xFFFFU) ? T_TRUE : T_FALSE;
}

/*
 * The step in one concrete base, against the reference, on its own
 * symbolic accumulator and byte (inputs shared across bases couple the
 * bases' multiplier circuits into one hard formula).
 */
static void check_digit_u32(t_u32 base)
{
    t_u32 acc = t_nondet_u32();
    t_u8 c = t_nondet_u8();
    t_u32 poison = t_nondet_u32();
    t_u32 out = poison;
    t_u32 d = 0U;
    t_u32 want = 0U;
    t_str_status_t st = t_str_digit_u32(acc, c, base, &out);

    if (ref_digit(c, base, &d) == T_FALSE) {
        t_assert((st == T_STR_BAD_DIGIT) ? T_TRUE : T_FALSE);
    } else if (ref_mul_add(acc, base, d, &want) == T_FALSE) {
        t_assert((st == T_STR_OVERFLOW) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_STR_OK) && (out == want)) ? T_TRUE : T_FALSE);
    }
    t_assert(((st == T_STR_OK) || (out == poison)) ? T_TRUE : T_FALSE);
}

/*
 * Every base 2 to 16, one concrete base per call (a symbolic base would ask
 * the solver to prove two multiplier circuits equal); the bases 0, 1, 17
 * and 0xFFFFFFFF and a NULL out are ERR_ARG and write nothing (concrete
 * too: even behind a false guard a symbolic base puts a multiplier and a
 * divider into the formula).
 */
static void prove_digit_u32(void)
{
    t_u32 acc = t_nondet_u32();
    t_u8 c = t_nondet_u8();
    t_u32 out = 0xA5A5A5A5U;

    check_digit_u32(2U);
    check_digit_u32(3U);
    check_digit_u32(4U);
    check_digit_u32(5U);
    check_digit_u32(6U);
    check_digit_u32(7U);
    check_digit_u32(8U);
    check_digit_u32(9U);
    check_digit_u32(10U);
    check_digit_u32(11U);
    check_digit_u32(12U);
    check_digit_u32(13U);
    check_digit_u32(14U);
    check_digit_u32(15U);
    check_digit_u32(16U);
    t_assert((t_str_digit_u32(acc, c, 0U, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_digit_u32(acc, c, 1U, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_digit_u32(acc, c, 17U, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_digit_u32(acc, c, 0xFFFFFFFFU, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((out == 0xA5A5A5A5U) ? T_TRUE : T_FALSE);
    t_assert((t_str_digit_u32(acc, c, 10U, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
}

/*
 * The reference outcome of parsing v[start ..] in base: the status from
 * the first non-digit, and in *val the value of the digits (no overflow:
 * at most NUM_CAP digits below 16).
 */
static t_str_status_t ref_parse(t_bytes_t v, t_u32 start, t_u32 base, t_u32 *val)
{
    t_str_status_t st = T_STR_OK;
    t_u32 acc = 0U;
    t_u32 d = 0U;
    t_u32 i;

    for (i = start; i < v.len; ++i) {
        if (st == T_STR_OK) {
            if (ref_digit(v.ptr[i], base, &d) == T_FALSE) {
                st = (i == start) ? T_STR_BAD_DIGIT : T_STR_TRAILING;
            } else {
                t_bool fits = ref_mul_add(acc, base, d, &acc);

                t_assert(fits);
            }
        }
    }
    if (start == v.len) {
        st = T_STR_BAD_DIGIT;
    }
    if (v.len == 0U) {
        st = T_STR_EMPTY;
    }
    *val = acc;
    return st;
}

/* A view of symbolic length <= NUM_CAP and bytes at the end of buf. */
static t_bytes_t sym_view(t_u8 *buf)
{
    t_bytes_t v;
    t_u32 len = t_nondet_u32();
    t_u32 k;

    t_assume((len <= (t_u32)NUM_CAP) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)NUM_CAP; ++k) {
        buf[k] = t_nondet_u8();
    }
    v.len = len;
    v.ptr = (len == 0U) ? NULL : &buf[(t_u32)NUM_CAP - len];
    return v;
}

static void check_parse_u32(t_u32 base)
{
    static t_u8 buf[NUM_CAP];
    t_bytes_t v = sym_view(buf);
    t_u32 poison = t_nondet_u32();
    t_u32 out = poison;
    t_u32 val = 0U;
    t_str_status_t want;
    t_str_status_t st;

    want = ref_parse(v, 0U, base, &val);
    st = t_str_parse_u32(v, base, &out);
    t_assert((st == want) ? T_TRUE : T_FALSE);
    t_assert(((st == T_STR_OK) ? (out == val) : (out == poison)) ? T_TRUE : T_FALSE);
}

static void check_parse_i32(t_u32 base)
{
    static t_u8 buf[NUM_CAP];
    t_bytes_t v = sym_view(buf);
    t_i32 poison = (t_i32)t_nondet_u32();
    t_i32 out = poison;
    t_u32 val = 0U;
    t_bool neg = T_FALSE;
    t_str_status_t want;
    t_str_status_t st;

    if ((v.len > 0U) && (v.ptr[0] == 0x2DU)) {
        neg = T_TRUE;
    }
    want = ref_parse(v, (neg == T_TRUE) ? 1U : 0U, base, &val);
    st = t_str_parse_i32(v, base, &out);
    t_assert((st == want) ? T_TRUE : T_FALSE);
    if (st == T_STR_OK) {
        t_i32 mag = (t_i32)val;

        t_assert((mag >= 0) ? T_TRUE : T_FALSE); /* NUM_CAP digits stay far below the limit */
        t_assert((out == ((neg == T_TRUE) ? -mag : mag)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((out == poison) ? T_TRUE : T_FALSE);
    }
}

/* parse_u32 in the bases with the most and the fewest digit bytes, and 10. */
static void prove_parse_u32(void)
{
    check_parse_u32(2U);
    check_parse_u32(10U);
    check_parse_u32(16U);
}

/* parse_i32 in the same bases. */
static void prove_parse_i32(void)
{
    check_parse_i32(2U);
    check_parse_i32(10U);
    check_parse_i32(16U);
}

/* Format a symbolic x < 10^NUM_CAP in decimal (reference) and parse it back. */
static void prove_format(void)
{
    static t_u8 buf[NUM_CAP];
    t_u32 x = t_nondet_u32();
    t_u32 rest = 0U;
    t_u32 n = 0U;
    t_u32 k;
    t_u32 out = 0U;
    t_i32 sout = 0;
    t_bytes_t v;

    t_assume((x <= 999999U) ? T_TRUE : T_FALSE);
    rest = x;
    for (k = 0U; k < (t_u32)NUM_CAP; ++k) {
        if ((rest != 0U) || (k == 0U)) {
            buf[(t_u32)NUM_CAP - 1U - k] = (t_u8)(0x30U + (rest % 10U));
            rest = rest / 10U;
            n = k + 1U;
        }
    }
    v.len = n;
    v.ptr = &buf[(t_u32)NUM_CAP - n];
    t_assert((t_str_parse_u32(v, 10U, &out) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((out == x) ? T_TRUE : T_FALSE);
    t_assert((t_str_parse_i32(v, 10U, &sout) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((sout == (t_i32)x) ? T_TRUE : T_FALSE);
}

/* Bad base, NULL out and an invalid view are ERR_ARG and write nothing. */
static void prove_parse_args(void)
{
    static t_u8 buf[NUM_CAP];
    t_bytes_t v = sym_view(buf);
    t_bytes_t bad;
    t_u32 base = t_nondet_u32();
    t_u32 out = 0xA5A5A5A5U;
    t_i32 sout = 7;

    t_assume(((base < 2U) || (base > 16U)) ? T_TRUE : T_FALSE);
    bad.ptr = NULL;
    bad.len = t_nondet_u32();
    t_assume((bad.len > 0U) ? T_TRUE : T_FALSE);
    t_assert((t_str_parse_u32(v, base, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_parse_i32(v, base, &sout) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_parse_u32(bad, 10U, &out) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_parse_i32(bad, 10U, &sout) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_parse_u32(v, 10U, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_parse_i32(v, 10U, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert(((out == 0xA5A5A5A5U) && (sout == 7)) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_digit_u32();
    prove_parse_u32();
    prove_parse_i32();
    prove_format();
    prove_parse_args();
    return 0;
}
