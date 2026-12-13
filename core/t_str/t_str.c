/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"

/*
 * Bounded byte-string views and the cursor reader (CP 7.9) and number
 * parsing (CP 7.10); the contract is in t_str.h. Every index formed is
 * below the length of the view it reads, and every length test compares
 * before it adds, so nothing can wrap: a range start .. start + n is in a
 * view of length len exactly when start <= len and n <= len - start.
 */

/* T_TRUE when v is a valid view: ptr not NULL, or len 0. */
static t_bool str_view_ok(t_bytes_t v)
{
    t_bool ok = T_FALSE;

    if ((v.ptr != NULL) || (v.len == 0U)) {
        ok = T_TRUE;
    }
    return ok;
}

/* T_TRUE when start .. start + n lies in a view of length len. */
static t_bool str_range_ok(t_u32 len, t_u32 start, t_u32 n)
{
    t_bool ok = T_FALSE;

    if ((start <= len) && (n <= (len - start))) {
        ok = T_TRUE;
    }
    return ok;
}

/*
 * T_TRUE when the n bytes of a at a_off equal the n bytes of b at b_off.
 * Both ranges are inside their (valid) views; n == 0 is equal.
 */
static t_bool str_same(t_bytes_t a, t_u32 a_off, t_bytes_t b, t_u32 b_off, t_u32 n)
{
    t_bool same = T_TRUE;
    t_u32 i = 0U;

    t_assert(str_range_ok(a.len, a_off, n));
    t_assert(str_range_ok(b.len, b_off, n));
    while ((i < n) && (same == T_TRUE)) {
        if (a.ptr[a_off + i] != b.ptr[b_off + i]) {
            same = T_FALSE;
        }
        i++;
    }
    return same;
}

/*
 * Write the sub-view start .. start + n of the valid view *v (range
 * checked) to *out. It points at v.ptr[start]; an empty sub-view at the end of v (start == len)
 * points at v.ptr instead, so no pointer past the view is ever formed.
 */
static void str_sub(const t_bytes_t *v, t_u32 start, t_u32 n, t_bytes_t *out)
{
    t_assert(str_range_ok(v->len, start, n));
    out->ptr = v->ptr;
    out->len = n;
    if (start < v->len) {
        out->ptr = &v->ptr[start];
    }
}

/* T_TRUE for the ASCII white-space bytes space, \t, \n, \v, \f and \r. */
static t_bool str_is_space(t_u8 b)
{
    t_bool sp = T_FALSE;

    if ((b == 0x20U) || ((b >= 0x09U) && (b <= 0x0DU))) {
        sp = T_TRUE;
    }
    return sp;
}

t_str_status_t t_str_view(const t_u8 *ptr, t_u32 len, t_bytes_t *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && ((ptr != NULL) || (len == 0U))) {
        out->ptr = ptr;
        out->len = len;
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_from_cstr(const char *s, t_u32 max, t_bytes_t *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((s != NULL) && (out != NULL)) {
        /* SAFETY: char and t_u8 (unsigned char) have the same size and
         * representation; only s[0 .. max-1] is read through p. */
        const t_u8 *p = (const t_u8 *)s;
        t_u32 n = 0U;
        t_bool found = T_FALSE;

        while ((n < max) && (found == T_FALSE)) {
            if (p[n] == 0U) {
                found = T_TRUE;
            } else {
                n++;
            }
        }
        t_assert((n <= max) ? T_TRUE : T_FALSE);
        if (found == T_TRUE) {
            out->ptr = p;
            out->len = n;
            st = T_STR_OK;
        } else {
            st = T_STR_RANGE;
        }
    }
    return st;
}

t_str_status_t t_str_slice(t_bytes_t v, t_u32 start, t_u32 len, t_bytes_t *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_view_ok(v) == T_TRUE)) {
        if (str_range_ok(v.len, start, len) == T_TRUE) {
            str_sub(&v, start, len, out);
            t_assert((out->len == len) ? T_TRUE : T_FALSE);
            st = T_STR_OK;
        } else {
            st = T_STR_RANGE;
        }
    }
    return st;
}

t_str_status_t t_str_eq(t_bytes_t a, t_bytes_t b, t_bool *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_view_ok(a) == T_TRUE) && (str_view_ok(b) == T_TRUE)) {
        if (a.len == b.len) {
            t_assert(str_range_ok(b.len, 0U, a.len));
            *out = str_same(a, 0U, b, 0U, a.len);
        } else {
            *out = T_FALSE;
        }
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_cmp(t_bytes_t a, t_bytes_t b, t_i32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_view_ok(a) == T_TRUE) && (str_view_ok(b) == T_TRUE)) {
        t_u32 n = (a.len < b.len) ? a.len : b.len;
        t_u32 i = 0U;
        t_i32 r = 0;

        while ((i < n) && (r == 0)) {
            if (a.ptr[i] < b.ptr[i]) {
                r = -1;
            } else if (a.ptr[i] > b.ptr[i]) {
                r = 1;
            } else {
                i++;
            }
        }
        if (r == 0) {
            if (a.len < b.len) {
                r = -1;
            } else if (a.len > b.len) {
                r = 1;
            } else {
                r = 0;
            }
        }
        t_assert(((r >= -1) && (r <= 1)) ? T_TRUE : T_FALSE);
        *out = r;
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_find_byte(t_bytes_t v, t_u8 c, t_u32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_view_ok(v) == T_TRUE)) {
        t_u32 i = 0U;

        st = T_STR_NOT_FOUND;
        while ((i < v.len) && (st == T_STR_NOT_FOUND)) {
            t_assert(str_range_ok(v.len, i, 1U));
            if (v.ptr[i] == c) {
                *out = i;
                st = T_STR_OK;
            } else {
                i++;
            }
        }
    }
    return st;
}

t_str_status_t t_str_find(t_bytes_t hay, t_bytes_t needle, t_u32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_view_ok(hay) == T_TRUE) && (str_view_ok(needle) == T_TRUE)) {
        st = T_STR_NOT_FOUND;
        if (needle.len <= hay.len) {
            t_u32 last = hay.len - needle.len;
            t_u32 i = 0U;
            t_bool more = T_TRUE;

            while (more == T_TRUE) {
                t_assert((i <= last) ? T_TRUE : T_FALSE);
                if (str_same(hay, i, needle, 0U, needle.len) == T_TRUE) {
                    *out = i;
                    st = T_STR_OK;
                    more = T_FALSE;
                } else if (i == last) {
                    more = T_FALSE;
                } else {
                    i++;
                }
            }
        }
    }
    return st;
}

t_str_status_t t_str_starts_with(t_bytes_t v, t_bytes_t prefix, t_bool *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_view_ok(v) == T_TRUE) && (str_view_ok(prefix) == T_TRUE)) {
        *out = T_FALSE;
        if (prefix.len <= v.len) {
            t_assert(str_range_ok(v.len, 0U, prefix.len));
            *out = str_same(v, 0U, prefix, 0U, prefix.len);
        }
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_ends_with(t_bytes_t v, t_bytes_t suffix, t_bool *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_view_ok(v) == T_TRUE) && (str_view_ok(suffix) == T_TRUE)) {
        *out = T_FALSE;
        if (suffix.len <= v.len) {
            t_assert(str_range_ok(v.len, v.len - suffix.len, suffix.len));
            *out = str_same(v, v.len - suffix.len, suffix, 0U, suffix.len);
        }
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_trim(t_bytes_t v, t_bytes_t *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_view_ok(v) == T_TRUE)) {
        t_u32 lo = 0U;
        t_u32 hi = v.len;

        while ((lo < hi) && (str_is_space(v.ptr[lo]) == T_TRUE)) {
            lo++;
        }
        while ((hi > lo) && (str_is_space(v.ptr[hi - 1U]) == T_TRUE)) {
            hi--;
        }
        t_assert(((lo <= hi) && (hi <= v.len)) ? T_TRUE : T_FALSE);
        str_sub(&v, lo, hi - lo, out);
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_split_init(t_str_split_t *sp, t_bytes_t v, t_u8 delim)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((sp != NULL) && (str_view_ok(v) == T_TRUE)) {
        sp->src = v;
        sp->pos = 0U;
        sp->delim = delim;
        sp->done = T_FALSE;
        t_assert(str_view_ok(sp->src));
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_split_next(t_str_split_t *sp, t_bytes_t *piece)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((sp != NULL) && (piece != NULL) && (str_view_ok(sp->src) == T_TRUE)
        && (sp->pos <= sp->src.len)) {
        if (sp->done == T_TRUE) {
            st = T_STR_END;
        } else {
            t_u32 end = sp->pos;

            while ((end < sp->src.len) && (sp->src.ptr[end] != sp->delim)) {
                end++;
            }
            t_assert(((end >= sp->pos) && (end <= sp->src.len)) ? T_TRUE : T_FALSE);
            str_sub(&sp->src, sp->pos, end - sp->pos, piece);
            if (end < sp->src.len) {
                sp->pos = end + 1U;
            } else {
                sp->pos = end;
                sp->done = T_TRUE;
            }
            st = T_STR_OK;
        }
    }
    return st;
}

/* T_TRUE when c is a usable cursor: not NULL, valid view, pos inside. */
static t_bool str_cur_ok(const t_str_cursor_t *c)
{
    t_bool ok = T_FALSE;

    if (c != NULL) {
        if ((str_view_ok(c->src) == T_TRUE) && (c->pos <= c->src.len)) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/*
 * T_STR_OK when n more bytes can be read from the valid cursor c, else
 * T_STR_RANGE.
 */
static t_str_status_t str_cur_has(const t_str_cursor_t *c, t_u32 n)
{
    t_str_status_t st = T_STR_RANGE;

    if (n <= (c->src.len - c->pos)) {
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_cur_init(t_str_cursor_t *c, t_bytes_t v)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((c != NULL) && (str_view_ok(v) == T_TRUE)) {
        c->src = v;
        c->pos = 0U;
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_cur_remaining(const t_str_cursor_t *c, t_u32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        *out = c->src.len - c->pos;
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_cur_pos(const t_str_cursor_t *c, t_u32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        *out = c->pos;
        st = T_STR_OK;
    }
    return st;
}

t_str_status_t t_str_cur_peek_u8(const t_str_cursor_t *c, t_u8 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        st = str_cur_has(c, 1U);
        if (st == T_STR_OK) {
            *out = c->src.ptr[c->pos];
        }
    }
    return st;
}

t_str_status_t t_str_cur_skip(t_str_cursor_t *c, t_u32 n)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if (str_cur_ok(c) == T_TRUE) {
        st = str_cur_has(c, n);
        if (st == T_STR_OK) {
            c->pos += n;
        }
    }
    return st;
}

t_str_status_t t_str_cur_read_u8(t_str_cursor_t *c, t_u8 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        st = str_cur_has(c, 1U);
        if (st == T_STR_OK) {
            *out = c->src.ptr[c->pos];
            c->pos += 1U;
            t_assert((c->pos <= c->src.len) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

t_str_status_t t_str_cur_read_le16(t_str_cursor_t *c, t_u16 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        st = str_cur_has(c, 2U);
        if (st == T_STR_OK) {
            *out = t_le16_read(&c->src.ptr[c->pos]);
            c->pos += 2U;
            t_assert((c->pos <= c->src.len) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

t_str_status_t t_str_cur_read_le32(t_str_cursor_t *c, t_u32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        st = str_cur_has(c, 4U);
        if (st == T_STR_OK) {
            *out = t_le32_read(&c->src.ptr[c->pos]);
            c->pos += 4U;
            t_assert((c->pos <= c->src.len) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

t_str_status_t t_str_cur_read_be16(t_str_cursor_t *c, t_u16 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        st = str_cur_has(c, 2U);
        if (st == T_STR_OK) {
            *out = t_be16_read(&c->src.ptr[c->pos]);
            c->pos += 2U;
            t_assert((c->pos <= c->src.len) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

t_str_status_t t_str_cur_read_be32(t_str_cursor_t *c, t_u32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        st = str_cur_has(c, 4U);
        if (st == T_STR_OK) {
            *out = t_be32_read(&c->src.ptr[c->pos]);
            c->pos += 4U;
            t_assert((c->pos <= c->src.len) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

t_str_status_t t_str_cur_read_bytes(t_str_cursor_t *c, t_u32 n, t_bytes_t *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_cur_ok(c) == T_TRUE)) {
        st = str_cur_has(c, n);
        if (st == T_STR_OK) {
            str_sub(&c->src, c->pos, n, out);
            c->pos += n;
            t_assert((c->pos <= c->src.len) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

/*
 * Number parsing (CP 7.10). Every step compares the accumulator with
 * limit / base before it multiplies, so no value wraps. The 64-bit step
 * uses only the loop-free t_u64 operations (from_u32, add, shl, cmp, lo,
 * hi): t_u64_mul_32x32 and t_u64_divmod_u32 loop up to 64 times on the pair
 * backend, which would not fit t_str's CBMC unwind. Instead limit / base is
 * a long division of the constant 2^64 - 1 in 32- and 16-bit pieces, and
 * acc * base is formed from 16-bit pieces of acc, each product of which
 * fits a t_u32 because base <= 16.
 */

/* T_TRUE when base is 2 to 16. */
static t_bool str_base_ok(t_u32 base)
{
    t_bool ok = T_FALSE;

    if ((base >= 2U) && (base <= 16U)) {
        ok = T_TRUE;
    }
    return ok;
}

/*
 * *d = the value of digit c in base (base checked). T_FALSE when c is not
 * 0-9, a-f or A-F, or its value is not below base.
 */
static t_bool str_digit_value(t_u8 c, t_u32 base, t_u32 *d)
{
    t_u32 val = 16U;
    t_bool ok = T_FALSE;

    t_assert(str_base_ok(base));
    if ((c >= 0x30U) && (c <= 0x39U)) {
        val = (t_u32)c - 0x30U;
    } else if ((c >= 0x61U) && (c <= 0x66U)) {
        val = ((t_u32)c - 0x61U) + 10U;
    } else if ((c >= 0x41U) && (c <= 0x46U)) {
        val = ((t_u32)c - 0x41U) + 10U;
    } else {
        val = 16U;
    }
    if (val < base) {
        *d = val;
        ok = T_TRUE;
    }
    return ok;
}

/*
 * *out = acc * base + the value of c, given q = 0xFFFFFFFF / base and
 * r = 0xFFFFFFFF % base (base checked). BAD_DIGIT or OVERFLOW as in t_str.h.
 */
static t_str_status_t str_step_u32(t_u32 acc, t_u8 c, t_u32 base, t_u32 q, t_u32 r, t_u32 *out)
{
    t_str_status_t st = T_STR_BAD_DIGIT;
    t_u32 d = 0U;

    if (str_digit_value(c, base, &d) == T_TRUE) {
        if ((acc > q) || ((acc == q) && (d > r))) {
            st = T_STR_OVERFLOW;
        } else {
            /* acc <= q, so acc * base <= 2^32 - 1 - r and d fits above it. */
            t_assert(d < base);
            *out = (acc * base) + d;
            st = T_STR_OK;
        }
    }
    return st;
}

t_str_status_t t_str_digit_u32(t_u32 acc, t_u8 c, t_u32 base, t_u32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;

    if ((out != NULL) && (str_base_ok(base) == T_TRUE)) {
        st = str_step_u32(acc, c, base, 0xFFFFFFFFU / base, 0xFFFFFFFFU % base, out);
    }
    return st;
}

/*
 * *q = (2^64 - 1) / base and *r = (2^64 - 1) % base (base checked), by long
 * division of the words 0xFFFFFFFF, 0xFFFF and 0xFFFF: every partial
 * dividend is below base * 2^16, so it fits a t_u32 and its quotient fits
 * 16 bits.
 */
static void str_u64_limit(t_u32 base, t_u64 *q, t_u32 *r)
{
    t_u32 q_hi = 0xFFFFFFFFU / base;
    t_u32 rem = 0xFFFFFFFFU % base;
    t_u32 part = (rem << 16U) | 0xFFFFU;
    t_u32 q_mid = part / base;
    t_u32 q_low = 0U;

    t_assert(str_base_ok(base));
    rem = part % base;
    part = (rem << 16U) | 0xFFFFU;
    q_low = part / base;
    rem = part % base;
    t_assert((q_mid <= 0xFFFFU) && (q_low <= 0xFFFFU));
    *q = t_u64_add(t_u64_shl(t_u64_from_u32(q_hi), 32U), t_u64_from_u32((q_mid << 16U) | q_low));
    *r = rem;
}

/* As str_step_u32 for t_u64, given q and r from str_u64_limit. */
static t_str_status_t str_step_u64(t_u64 acc, t_u8 c, t_u32 base, t_u64 q, t_u32 r, t_u64 *out)
{
    t_str_status_t st = T_STR_BAD_DIGIT;
    t_u32 d = 0U;

    if (str_digit_value(c, base, &d) == T_TRUE) {
        t_i32 order = t_u64_cmp(acc, q);

        if ((order > 0) || ((order == 0) && (d > r))) {
            st = T_STR_OVERFLOW;
        } else {
            /* acc <= q: hi * base fits 32 bits, and the sum fits 64. */
            t_u32 hi = t_u64_hi(acc);
            t_u32 lo = t_u64_lo(acc);
            t_u64 sum = t_u64_shl(t_u64_from_u32(hi * base), 32U);

            t_assert(hi <= t_u64_hi(q));
            sum = t_u64_add(sum, t_u64_shl(t_u64_from_u32((lo >> 16U) * base), 16U));
            sum = t_u64_add(sum, t_u64_from_u32((lo & 0xFFFFU) * base));
            *out = t_u64_add(sum, t_u64_from_u32(d));
            st = T_STR_OK;
        }
    }
    return st;
}

t_str_status_t t_str_digit_u64(t_u64 acc, t_u8 c, t_u32 base, t_u64 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;
    t_u64 q;
    t_u32 r = 0U;

    if ((out != NULL) && (str_base_ok(base) == T_TRUE)) {
        str_u64_limit(base, &q, &r);
        st = str_step_u64(acc, c, base, q, r, out);
    }
    return st;
}

/*
 * Accumulate the digits of v from offset start into *mag (a 32-bit value
 * no greater than limit). EMPTY/BAD_DIGIT/OVERFLOW/TRAILING as in t_str.h;
 * *mag is written only on OK. v is valid and base checked.
 */
static t_str_status_t str_parse_mag32(t_bytes_t v, t_u32 start, t_u32 base, t_u32 limit, t_u32 *mag)
{
    t_str_status_t st = T_STR_OK;
    t_u32 acc = 0U;
    t_u32 i = start;
    t_u32 q = 0xFFFFFFFFU / base;
    t_u32 r = 0xFFFFFFFFU % base;

    t_assert(start <= v.len);
    if (start == v.len) {
        st = T_STR_BAD_DIGIT;
    }
    while ((st == T_STR_OK) && (i < v.len)) {
        t_u32 next = 0U;
        t_str_status_t ds = str_step_u32(acc, v.ptr[i], base, q, r, &next);

        if (ds == T_STR_BAD_DIGIT) {
            st = (i == start) ? T_STR_BAD_DIGIT : T_STR_TRAILING;
        } else if ((ds != T_STR_OK) || (next > limit)) {
            st = T_STR_OVERFLOW;
        } else {
            acc = next;
        }
        i++;
    }
    if (st == T_STR_OK) {
        *mag = acc;
    }
    return st;
}

t_str_status_t t_str_parse_u32(t_bytes_t v, t_u32 base, t_u32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;
    t_u32 mag = 0U;

    if ((out != NULL) && (str_view_ok(v) == T_TRUE) && (str_base_ok(base) == T_TRUE)) {
        if (v.len == 0U) {
            st = T_STR_EMPTY;
        } else {
            /* A valid view with bytes has a pointer. */
            t_assert((v.ptr != NULL) ? T_TRUE : T_FALSE);
            st = str_parse_mag32(v, 0U, base, 0xFFFFFFFFU, &mag);
            if (st == T_STR_OK) {
                *out = mag;
            }
        }
    }
    return st;
}

t_str_status_t t_str_parse_i32(t_bytes_t v, t_u32 base, t_i32 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;
    t_u32 mag = 0U;

    if ((out != NULL) && (str_view_ok(v) == T_TRUE) && (str_base_ok(base) == T_TRUE)) {
        if (v.len == 0U) {
            st = T_STR_EMPTY;
        } else if (v.ptr[0] == 0x2DU) {
            /* After '-' the magnitude may reach 2^31. */
            st = str_parse_mag32(v, 1U, base, 0x80000000U, &mag);
            if (st == T_STR_OK) {
                if (mag == 0x80000000U) {
                    *out = (-(t_i32)0x7FFFFFFFL) - (t_i32)1;
                } else {
                    t_i32 pos = (t_i32)mag;

                    t_assert((mag < 0x80000000U) ? T_TRUE : T_FALSE);
                    *out = -pos;
                }
            }
        } else {
            st = str_parse_mag32(v, 0U, base, 0x7FFFFFFFU, &mag);
            if (st == T_STR_OK) {
                *out = (t_i32)mag;
            }
        }
    }
    return st;
}

t_str_status_t t_str_parse_u64(t_bytes_t v, t_u32 base, t_u64 *out)
{
    t_str_status_t st = T_STR_ERR_ARG;
    t_u64 acc = t_u64_from_u32(0U);
    t_u64 q = acc;
    t_u32 r = 0U;

    if ((out != NULL) && (str_view_ok(v) == T_TRUE) && (str_base_ok(base) == T_TRUE)) {
        t_u32 i = 0U;

        str_u64_limit(base, &q, &r);
        st = T_STR_OK;
        if (v.len == 0U) {
            st = T_STR_EMPTY;
        } else {
            /* A valid view with bytes has a pointer. */
            t_assert((v.ptr != NULL) ? T_TRUE : T_FALSE);
        }
        while ((st == T_STR_OK) && (i < v.len)) {
            t_u64 next = acc;
            t_str_status_t ds = str_step_u64(acc, v.ptr[i], base, q, r, &next);

            if (ds == T_STR_BAD_DIGIT) {
                st = (i == 0U) ? T_STR_BAD_DIGIT : T_STR_TRAILING;
            } else if (ds != T_STR_OK) {
                st = T_STR_OVERFLOW;
            } else {
                acc = next;
            }
            i++;
        }
        if (st == T_STR_OK) {
            *out = acc;
        }
    }
    return st;
}
