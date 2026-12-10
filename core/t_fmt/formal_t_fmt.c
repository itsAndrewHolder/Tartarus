/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_fmt.h"

/*
 * CBMC proof of the number formatters (CP 7.11). Each property is one call
 * with its own fresh symbolic inputs (the CP 7.10 lesson: shared inputs
 * couple the circuits). The reference reads the digits back with a column
 * check written apart from the implementation: a digit's value comes from
 * a search of the digit table, and acc * base + d is refused when it would
 * pass 2^32 - 1, so a read-back equal to v means the text is exactly v.
 *
 * prove_u32_dec: the text is 1 to 10 decimal digits with no leading zero
 * (except "0") and reads back as v, for every v below 2^16 and for every v
 * in 65536-value windows across 10^7, 10^8, 10^9 and the top of the range
 * (a fully symbolic v makes the read-back an equivalence of two 32-bit
 * circuits, which did not finish in 200 s; each place is a fixed sequence
 * of four compare-and-subtract steps, so the windows reach every place).
 * prove_i32_dec: a '-' exactly when v < 0, then the magnitude as above,
 * for |v| below 2^16 and the 65536 values at each end of the range.
 * prove_u32_hex: for every t_u32 v and width 0..11, the text is
 * max(width, significant digits) lower-case hex digits, zeros only in the
 * padding or for v = 0, and reads back as v; width 33 is ERR_ARG with
 * *out untouched, and a NULL out is ERR_ARG for every formatter.
 * prove_u64_hex: for every t_u64 and width 0..3, the text is the high
 * half's significant digits then the low half in 8 digits (or the low
 * half alone when the high half is 0) and reads back as both halves.
 * Widths up to 3 pad only a value below 0x1000, so zeros before a
 * non-zero high half (width > 9) are covered by the unit tests only.
 * u64 decimal divides through t_u64 (64 loop iterations on the pair
 * backend, past the unwind bound): the unit tests and core/t_sb's fuzz model cover
 * it, as unverified_boundary records.
 */

/* The digit table of the reference, in value order. */
static const char ref_digits[16] = {
    '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'a', 'b', 'c', 'd', 'e', 'f'
};

/* The value of c in base (10 or 16), or 99 when c is not such a digit. */
static t_u32 ref_value(char c, t_u32 base)
{
    t_u32 j;
    t_u32 val = 99U;

    /* Two loops of 8 keep every loop within the unwind bound. */
    for (j = 0U; j < 8U; ++j) {
        if (c == ref_digits[j]) {
            val = j;
        }
        if ((c == ref_digits[j + 8U]) && ((j + 8U) < base)) {
            val = j + 8U;
        }
    }
    return val;
}

/*
 * Read d[from .. to-1] back in base into *acc, starting from *acc. T_FALSE
 * when a char is not a digit or the value passes 2^32 - 1.
 */
static t_bool ref_read(const t_fmt_digits_t *dg, t_u32 from, t_u32 to, t_u32 base, t_u32 *acc)
{
    t_bool ok = T_TRUE;
    t_u32 k;
    t_u32 a = *acc;
    const t_u32 top = (base == 10U) ? 429496729U : 0x0FFFFFFFU;
    const t_u32 last = (base == 10U) ? 5U : 15U;

    t_assert((to <= (t_u32)T_FMT_WIDTH_MAX) ? T_TRUE : T_FALSE);
    for (k = from; k < to; ++k) {
        t_u32 d = ref_value(dg->d[k], base);

        if ((d >= base) || (a > top) || ((a == top) && (d > last))) {
            ok = T_FALSE;
        } else {
            a = (base == 10U) ? ((a * 10U) + d) : ((a << 4U) | d);
        }
    }
    *acc = a;
    return ok;
}

/* The number of significant hex digits of v (1 for 0), by comparisons. */
static t_u32 ref_hex_len(t_u32 v)
{
    t_u32 n = 1U;

    n = (v > 0xFU) ? 2U : n;
    n = (v > 0xFFU) ? 3U : n;
    n = (v > 0xFFFU) ? 4U : n;
    n = (v > 0xFFFFU) ? 5U : n;
    n = (v > 0xFFFFFU) ? 6U : n;
    n = (v > 0xFFFFFFU) ? 7U : n;
    n = (v > 0xFFFFFFFU) ? 8U : n;
    return n;
}

/* t_fmt_u32_dec of a fresh v in lo..hi is minimal decimal that reads back as v. */
static void check_u32_dec(t_u32 lo, t_u32 hi)
{
    t_u32 v = t_nondet_u32();
    t_u32 back = 0U;
    t_fmt_digits_t dg;

    t_assume(((v >= lo) && (v <= hi)) ? T_TRUE : T_FALSE);
    t_assert((t_fmt_u32_dec(v, &dg) == T_FMT_OK) ? T_TRUE : T_FALSE);
    t_assert(((dg.len >= 1U) && (dg.len <= (t_u32)T_FMT_U32_DEC_MAX)) ? T_TRUE : T_FALSE);
    t_assert(((dg.d[0] != '0') || (dg.len == 1U)) ? T_TRUE : T_FALSE);
    t_assert(ref_read(&dg, 0U, dg.len, 10U, &back));
    t_assert((back == v) ? T_TRUE : T_FALSE);
}

/* As check_u32_dec for t_fmt_i32_dec of a fresh v in lo..hi, with its sign. */
static void check_i32_dec(t_i32 lo, t_i32 hi)
{
    t_i32 v = (t_i32)t_nondet_u32();
    t_u32 back = 0U;
    t_u32 first;
    t_u32 mag;
    t_fmt_digits_t dg;

    t_assume(((v >= lo) && (v <= hi)) ? T_TRUE : T_FALSE);
    first = (v < 0) ? 1U : 0U;
    mag = (v < 0) ? ((t_u32)(-(v + 1)) + 1U) : (t_u32)v;
    t_assert((t_fmt_i32_dec(v, &dg) == T_FMT_OK) ? T_TRUE : T_FALSE);
    t_assert(((dg.len > first) && (dg.len <= (t_u32)T_FMT_I32_DEC_MAX)) ? T_TRUE : T_FALSE);
    t_assert(((first == 0U) || (dg.d[0] == '-')) ? T_TRUE : T_FALSE);
    t_assert(((dg.d[first] != '0') || (dg.len == (first + 1U))) ? T_TRUE : T_FALSE);
    t_assert(ref_read(&dg, first, dg.len, 10U, &back));
    t_assert((back == mag) ? T_TRUE : T_FALSE);
}

/*
 * Every value below 2^16 (all places up to 10^4), and 65536-value
 * windows across 10^7, 10^8 and 10^9 and at the top of the range.
 */
static void prove_u32_dec(void)
{
    check_u32_dec(0U, 0xFFFFUL);
    check_u32_dec(9967232UL, 10032767UL);
    check_u32_dec(99967232UL, 100032767UL);
    check_u32_dec(999967232UL, 1000032767UL);
    check_u32_dec(0xFFFF0000UL, 0xFFFFFFFFUL);
}

/* Every magnitude below 2^16 of either sign, and both range ends. */
static void prove_i32_dec(void)
{
    check_i32_dec(-65535L, 65535L);
    check_i32_dec(-2147483647L - 1L, -2147418113L);
    check_i32_dec(2147418112L, 2147483647L);
}

static void prove_u32_hex(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 width = t_nondet_u32();
    t_u32 n = ref_hex_len(v);
    t_u32 want;
    t_u32 back = 0U;
    t_u32 k;
    t_fmt_digits_t dg;

    t_assume((width <= 11U) ? T_TRUE : T_FALSE);
    want = (width > n) ? width : n;
    t_assert((t_fmt_u32_hex(v, width, &dg) == T_FMT_OK) ? T_TRUE : T_FALSE);
    t_assert((dg.len == want) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (want - n); ++k) {
        t_assert((dg.d[k] == '0') ? T_TRUE : T_FALSE);
    }
    t_assert(((dg.d[want - n] != '0') || (n == 1U)) ? T_TRUE : T_FALSE);
    t_assert(ref_read(&dg, want - n, want, 16U, &back));
    t_assert((back == v) ? T_TRUE : T_FALSE);
}

static void prove_u64_hex(void)
{
    t_u32 hi = t_nondet_u32();
    t_u32 lo = t_nondet_u32();
    t_u32 width = t_nondet_u32();
    t_u64 v = t_u64_add(t_u64_shl(t_u64_from_u32(hi), 32U), t_u64_from_u32(lo));
    t_u32 nh = ref_hex_len(hi);
    t_u32 n = (hi != 0U) ? (nh + 8U) : ref_hex_len(lo);
    t_u32 pad;
    t_u32 back_hi = 0U;
    t_u32 back_lo = 0U;
    t_fmt_digits_t dg;

    t_assume((width <= 3U) ? T_TRUE : T_FALSE);
    pad = (width > n) ? (width - n) : 0U;
    t_assert((t_fmt_u64_hex(v, width, &dg) == T_FMT_OK) ? T_TRUE : T_FALSE);
    t_assert((dg.len == (pad + n)) ? T_TRUE : T_FALSE);
    if (hi != 0U) {
        t_assert((dg.d[pad] != '0') ? T_TRUE : T_FALSE);
        t_assert(ref_read(&dg, pad, pad + nh, 16U, &back_hi));
        t_assert(ref_read(&dg, pad + nh, dg.len, 16U, &back_lo));
    } else {
        t_assert(((dg.d[pad] != '0') || (n == 1U)) ? T_TRUE : T_FALSE);
        t_assert(ref_read(&dg, pad, dg.len, 16U, &back_lo));
    }
    t_assert(((back_hi == hi) && (back_lo == lo)) ? T_TRUE : T_FALSE);
}

/* Refusals: width 33 and NULL outs; *out untouched. */
static void prove_args(void)
{
    t_u32 v = t_nondet_u32();
    t_fmt_digits_t dg;

    dg.len = 77U;
    t_assert((t_fmt_u32_hex(v, 33U, &dg) == T_FMT_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_fmt_u64_hex(t_u64_from_u32(v), 33U, &dg) == T_FMT_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((dg.len == 77U) ? T_TRUE : T_FALSE);
    t_assert((t_fmt_u32_dec(v, NULL) == T_FMT_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_fmt_i32_dec((t_i32)v, NULL) == T_FMT_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_fmt_u32_hex(v, 0U, NULL) == T_FMT_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_fmt_u64_dec(t_u64_from_u32(v), NULL) == T_FMT_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_fmt_u64_hex(t_u64_from_u32(v), 0U, NULL) == T_FMT_ERR_ARG) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_u32_dec();
    prove_i32_dec();
    prove_u32_hex();
    prove_u64_hex();
    prove_args();
    return 0;
}
