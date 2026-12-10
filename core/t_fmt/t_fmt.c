/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_fmt.h"

/*
 * Number formatting (CP 7.11); the contract is in t_fmt.h. Every write
 * goes through fmt_put, which checks the index against T_FMT_WIDTH_MAX;
 * the longest output (a u64 padded to T_FMT_WIDTH_MAX) never reaches it.
 * A decimal digit is found by at most four compare-and-subtract steps (8p,
 * 4p, 2p, p for its power of ten p), so the code has no division, no
 * multiplication and no loop whose trip count depends on the value.
 */

/* The hex digits, in value order. */
static const char fmt_hex[16] = {
    '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'a', 'b', 'c', 'd', 'e', 'f'
};

/* Append c to out. */
static void fmt_put(t_fmt_digits_t *out, char c)
{
    t_assert((out->len < (t_u32)T_FMT_WIDTH_MAX) ? T_TRUE : T_FALSE);
    out->d[out->len] = c;
    out->len = out->len + 1U;
}

/* Append n zeros to out. */
static void fmt_zeros(t_fmt_digits_t *out, t_u32 n)
{
    t_u32 k;

    t_assert((n <= ((t_u32)T_FMT_WIDTH_MAX - out->len)) ? T_TRUE : T_FALSE);
    for (k = 0U; k < n; ++k) {
        fmt_put(out, '0');
    }
}

/*
 * Take step from *rest when step is not 0 and *rest >= step: return
 * weight, or 0 when nothing was taken.
 */
static t_u32 fmt_take(t_u32 *rest, t_u32 step, t_u32 weight)
{
    t_u32 got = 0U;

    if ((step != 0U) && (*rest >= step)) {
        *rest = *rest - step;
        got = weight;
    }
    return got;
}

/*
 * Append v in decimal with at least min_digits digits (1 to
 * T_FMT_U32_DEC_MAX), zero-padded on the left.
 */
static void fmt_put_dec(t_fmt_digits_t *out, t_u32 v, t_u32 min_digits)
{
    /*
     * The decimal places of a t_u32, from 10^9 down to 10^0: each power p and
     * its multiples 2p, 4p and 8p (0 where the multiple passes 2^32 - 1, which
     * only happens for 10^9, where the place holds at most 4).
     */
    static const t_u32 fmt_p1[T_FMT_U32_DEC_MAX] = {
        (t_u32)1000000000UL, (t_u32)100000000UL, (t_u32)10000000UL, (t_u32)1000000UL,
        (t_u32)100000UL, (t_u32)10000UL, (t_u32)1000UL, (t_u32)100UL, (t_u32)10UL, (t_u32)1UL
    };
    static const t_u32 fmt_p2[T_FMT_U32_DEC_MAX] = {
        (t_u32)2000000000UL, (t_u32)200000000UL, (t_u32)20000000UL, (t_u32)2000000UL,
        (t_u32)200000UL, (t_u32)20000UL, (t_u32)2000UL, (t_u32)200UL, (t_u32)20UL, (t_u32)2UL
    };
    static const t_u32 fmt_p4[T_FMT_U32_DEC_MAX] = {
        (t_u32)4000000000UL, (t_u32)400000000UL, (t_u32)40000000UL, (t_u32)4000000UL,
        (t_u32)400000UL, (t_u32)40000UL, (t_u32)4000UL, (t_u32)400UL, (t_u32)40UL, (t_u32)4UL
    };
    static const t_u32 fmt_p8[T_FMT_U32_DEC_MAX] = {
        (t_u32)0UL, (t_u32)800000000UL, (t_u32)80000000UL, (t_u32)8000000UL,
        (t_u32)800000UL, (t_u32)80000UL, (t_u32)8000UL, (t_u32)800UL, (t_u32)80UL, (t_u32)8UL
    };
    t_u32 rest = v;
    t_u32 k;
    t_bool started = T_FALSE;

    t_assert(((min_digits >= 1U) && (min_digits <= (t_u32)T_FMT_U32_DEC_MAX)) ? T_TRUE
                                                                                : T_FALSE);
    for (k = 0U; k < (t_u32)T_FMT_U32_DEC_MAX; ++k) {
        t_u32 d = fmt_take(&rest, fmt_p8[k], 8U);

        d = d + fmt_take(&rest, fmt_p4[k], 4U);
        d = d + fmt_take(&rest, fmt_p2[k], 2U);
        d = d + fmt_take(&rest, fmt_p1[k], 1U);
        /* rest < p: every higher place already took its share. */
        t_assert(((rest < fmt_p1[k]) && (d <= 9U)) ? T_TRUE : T_FALSE);
        if ((d != 0U) || (((t_u32)T_FMT_U32_DEC_MAX - k) <= min_digits)) {
            started = T_TRUE;
        }
        if (started == T_TRUE) {
            fmt_put(out, fmt_hex[d]);
        }
    }
}

/* The number of hex digits of v without leading zeros (1 for 0). */
static t_u32 fmt_hex_len(t_u32 v)
{
    t_u32 n = 1U;
    t_u32 rest = v >> 4U;

    while ((rest != 0U) && (n < (t_u32)T_FMT_U32_HEX_MAX)) {
        rest = rest >> 4U;
        n = n + 1U;
    }
    t_assert((rest == 0U) ? T_TRUE : T_FALSE);
    return n;
}

/* Append the low n hex digits of v (n in 1..8), most significant first. */
static void fmt_put_hex(t_fmt_digits_t *out, t_u32 v, t_u32 n)
{
    t_u32 k;

    t_assert(((n >= 1U) && (n <= (t_u32)T_FMT_U32_HEX_MAX)) ? T_TRUE : T_FALSE);
    for (k = n; k > 0U; --k) {
        t_u32 nib = (v >> ((k - 1U) * 4U)) & 0xFU;

        fmt_put(out, fmt_hex[nib]);
    }
}

t_fmt_status_t t_fmt_u32_dec(t_u32 v, t_fmt_digits_t *out)
{
    t_fmt_status_t st = T_FMT_ERR_ARG;

    if (out != NULL) {
        out->len = 0U;
        fmt_put_dec(out, v, 1U);
        st = T_FMT_OK;
    }
    return st;
}

t_fmt_status_t t_fmt_i32_dec(t_i32 v, t_fmt_digits_t *out)
{
    t_fmt_status_t st = T_FMT_ERR_ARG;

    if (out != NULL) {
        t_u32 mag = 0U;

        out->len = 0U;
        if (v < 0) {
            /* -(v + 1) cannot overflow, so the minimum's magnitude is exact. */
            mag = (t_u32)(-(v + 1)) + 1U;
            fmt_put(out, '-');
        } else {
            mag = (t_u32)v;
        }
        fmt_put_dec(out, mag, 1U);
        t_assert((out->len <= (t_u32)T_FMT_I32_DEC_MAX) ? T_TRUE : T_FALSE);
        st = T_FMT_OK;
    }
    return st;
}

t_fmt_status_t t_fmt_u32_hex(t_u32 v, t_u32 width, t_fmt_digits_t *out)
{
    t_fmt_status_t st = T_FMT_ERR_ARG;

    if ((out != NULL) && (width <= (t_u32)T_FMT_WIDTH_MAX)) {
        t_u32 n = fmt_hex_len(v);

        out->len = 0U;
        if (width > n) {
            fmt_zeros(out, width - n);
        }
        fmt_put_hex(out, v, n);
        t_assert((out->len == ((width > n) ? width : n)) ? T_TRUE : T_FALSE);
        st = T_FMT_OK;
    }
    return st;
}

t_fmt_status_t t_fmt_u64_dec(t_u64 v, t_fmt_digits_t *out)
{
    /* One billion: u64 decimal is formatted in chunks of nine digits. */
    static const t_u32 fmt_billion = (t_u32)1000000000UL;
    t_fmt_status_t st = T_FMT_ERR_ARG;

    if (out != NULL) {
        t_u32 low = 0U;
        t_u32 mid = 0U;
        t_u64 q = t_u64_divmod_u32(v, fmt_billion, &low);
        t_u64 top = t_u64_divmod_u32(q, fmt_billion, &mid);
        /* v < 2^64 < 19 * 10^18, so top fits in a t_u32 (at most 18). */
        t_u32 high = t_u64_lo(top);

        t_assert(((t_u64_hi(top) == 0U) && (high < 19U)) ? T_TRUE : T_FALSE);
        out->len = 0U;
        if (high != 0U) {
            fmt_put_dec(out, high, 1U);
            fmt_put_dec(out, mid, 9U);
            fmt_put_dec(out, low, 9U);
        } else if (mid != 0U) {
            fmt_put_dec(out, mid, 1U);
            fmt_put_dec(out, low, 9U);
        } else {
            fmt_put_dec(out, low, 1U);
        }
        st = T_FMT_OK;
    }
    return st;
}

t_fmt_status_t t_fmt_u64_hex(t_u64 v, t_u32 width, t_fmt_digits_t *out)
{
    t_fmt_status_t st = T_FMT_ERR_ARG;

    if ((out != NULL) && (width <= (t_u32)T_FMT_WIDTH_MAX)) {
        t_u32 hi = t_u64_hi(v);
        t_u32 lo = t_u64_lo(v);
        t_u32 n = (hi != 0U) ? (fmt_hex_len(hi) + (t_u32)T_FMT_U32_HEX_MAX) : fmt_hex_len(lo);

        out->len = 0U;
        if (width > n) {
            fmt_zeros(out, width - n);
        }
        if (hi != 0U) {
            fmt_put_hex(out, hi, n - (t_u32)T_FMT_U32_HEX_MAX);
            fmt_put_hex(out, lo, (t_u32)T_FMT_U32_HEX_MAX);
        } else {
            fmt_put_hex(out, lo, n);
        }
        t_assert((out->len == ((width > n) ? width : n)) ? T_TRUE : T_FALSE);
        st = T_FMT_OK;
    }
    return st;
}
