/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_fmt.h"

/*
 * Unit tests for t_fmt (CP 7.11): formatting vectors at every decimal
 * digit-count boundary, both i32 range ends, u64 at 10^9, 10^18 and the
 * top, hex at widths 0, 1, 4, 8, 20 and 32, and refused arguments (NULL
 * out, width 33) leaving the output untouched. Every checked value is also
 * traced so L4-diff-exec compares the lanes.
 */

/* Trace a formatter status and require it to equal want. */
static void fmt_is(const char *tag, t_fmt_status_t got, t_u32 want)
{
    t_emit_u32(tag, (t_u32)got);
    t_assert(((t_u32)got == want) ? T_TRUE : T_FALSE);
}
/* Trace a value and require it to equal want. */
static void u32_is(const char *tag, t_u32 got, t_u32 want)
{
    t_emit_u32(tag, got);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}
/* Require got[0 .. n-1] to equal the C string want, which has n chars. */
static void text_is(const char *tag, const char *got, t_u32 n, const char *want)
{
    t_u32 k = 0U;
    t_u32 same = 1U;

    while ((k < n) && (want[k] != '\0')) {
        if (got[k] != want[k]) {
            same = 0U;
        }
        k = k + 1U;
    }
    if ((k != n) || (want[k] != '\0')) {
        same = 0U;
    }
    u32_is(tag, same, 1U);
}
/* The t_u64 with halves hi and lo. */
static t_u64 u64_of(t_u32 hi, t_u32 lo)
{
    return t_u64_add(t_u64_shl(t_u64_from_u32(hi), 32U), t_u64_from_u32(lo));
}
/* Format v with t_fmt_u32_dec and compare with want. */
static void u32_dec_is(const char *tag, t_u32 v, const char *want)
{
    t_fmt_digits_t dg;

    fmt_is(tag, t_fmt_u32_dec(v, &dg), 0U);
    text_is(tag, dg.d, dg.len, want);
}
/* Format v with t_fmt_i32_dec and compare with want. */
static void i32_dec_is(const char *tag, t_i32 v, const char *want)
{
    t_fmt_digits_t dg;

    fmt_is(tag, t_fmt_i32_dec(v, &dg), 0U);
    text_is(tag, dg.d, dg.len, want);
}
/* Format v with t_fmt_u32_hex at width and compare with want. */
static void u32_hex_is(const char *tag, t_u32 v, t_u32 width, const char *want)
{
    t_fmt_digits_t dg;

    fmt_is(tag, t_fmt_u32_hex(v, width, &dg), 0U);
    text_is(tag, dg.d, dg.len, want);
}
/* Format v with t_fmt_u64_dec and compare with want. */
static void u64_dec_is(const char *tag, t_u64 v, const char *want)
{
    t_fmt_digits_t dg;

    fmt_is(tag, t_fmt_u64_dec(v, &dg), 0U);
    text_is(tag, dg.d, dg.len, want);
}
/* Format v with t_fmt_u64_hex at width and compare with want. */
static void u64_hex_is(const char *tag, t_u64 v, t_u32 width, const char *want)
{
    t_fmt_digits_t dg;

    fmt_is(tag, t_fmt_u64_hex(v, width, &dg), 0U);
    text_is(tag, dg.d, dg.len, want);
}
static void test_fmt_vectors(void)
{
    t_fmt_digits_t dg;

    u32_dec_is("d0", 0U, "0");
    u32_dec_is("d7", 7U, "7");
    u32_dec_is("d10", 10U, "10");
    u32_dec_is("d99", 99U, "99");
    u32_dec_is("d100", 100U, "100");
    u32_dec_is("d1e9", (t_u32)1000000000UL, "1000000000");
    u32_dec_is("dmax", (t_u32)0xFFFFFFFFUL, "4294967295");
    i32_dec_is("i0", 0, "0");
    i32_dec_is("im1", -1, "-1");
    i32_dec_is("imax", (t_i32)2147483647L, "2147483647");
    i32_dec_is("imin", (t_i32)(-2147483647L - 1L), "-2147483648");
    u32_hex_is("h0", 0U, 0U, "0");
    u32_hex_is("hdb", (t_u32)0xDEADBEEFUL, 0U, "deadbeef");
    u32_hex_is("h1f", 0x1FU, 8U, "0000001f");
    u32_hex_is("hw1", 0xABU, 1U, "ab");
    fmt_is("h32", t_fmt_u32_hex(5U, 32U, &dg), 0U);
    u32_is("h32_len", dg.len, 32U);
    u32_is("h32_ends", ((dg.d[0] == '0') && (dg.d[31] == '5')) ? 1U : 0U, 1U);
    u64_dec_is("q0", u64_of(0U, 0U), "0");
    u64_dec_is("q9", u64_of(0U, (t_u32)999999999UL), "999999999");
    u64_dec_is("q1e9", u64_of(0U, (t_u32)1000000000UL), "1000000000");
    u64_dec_is("q1e18", u64_of((t_u32)0x0DE0B6B3UL, (t_u32)0xA7640000UL), "1000000000000000000");
    u64_dec_is("qmax", u64_of((t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL), "18446744073709551615");
    u64_hex_is("x0", u64_of(0U, 0U), 0U, "0");
    u64_hex_is("x32", u64_of(1U, 0U), 0U, "100000000");
    u64_hex_is("xmax", u64_of((t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL), 0U, "ffffffffffffffff");
    u64_hex_is("xw20", u64_of(0U, 0xABU), 20U, "000000000000000000ab");
    u64_hex_is("xw4", u64_of(2U, 1U), 4U, "200000001");
    u64_hex_is("xw12", u64_of(1U, 0xABU), 12U, "0001000000ab");
}
static void test_fmt_args(void)
{
    t_fmt_digits_t dg;

    fmt_is("a_d", t_fmt_u32_dec(1U, NULL), 1U);
    fmt_is("a_i", t_fmt_i32_dec(1, NULL), 1U);
    fmt_is("a_h", t_fmt_u32_hex(1U, 0U, NULL), 1U);
    fmt_is("a_q", t_fmt_u64_dec(u64_of(0U, 1U), NULL), 1U);
    fmt_is("a_x", t_fmt_u64_hex(u64_of(0U, 1U), 0U, NULL), 1U);
    dg.len = 77U;
    fmt_is("a_hw", t_fmt_u32_hex(1U, 33U, &dg), 1U);
    fmt_is("a_xw", t_fmt_u64_hex(u64_of(0U, 1U), 33U, &dg), 1U);
    u32_is("a_len", dg.len, 77U);
}
int main(void)
{
    test_fmt_vectors();
    test_fmt_args();
    return 0;
}
