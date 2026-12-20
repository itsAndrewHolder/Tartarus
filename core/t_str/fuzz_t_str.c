/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"

/*
 * Reference-model comparison harness for the bounded byte-string views and
 * the cursor reader (CP 7.9; Q30) and the number parsers (CP 7.10). Every check has a plain reference
 * function (ref_*) that never calls t_str_*, so a bug in the slice cannot
 * hide in the model. One step builds a random hay in a static buffer, runs
 * the whole view API against the reference and counts mismatches; a cursor
 * op stream does the same for the reader, including the RANGE-when-too-short
 * rule and the "pos unchanged on RANGE" rule. Result views are compared by
 * the rule in t_str.h lines 18-23: a result at offset k points at &hay[k],
 * except an empty result at the very end of the input, which points at the
 * input's ptr. Mismatch counts saturate, they never wrap.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_str_fuzz_model(t_u32 seed, t_u32 steps);

/* Longest hay the model builds, and the longest needle in t_str_find. */
enum { FZ_HAY_MAX = 48, FZ_NEEDLE_MAX = 6 };

/* Cursor operations per step. */
enum { FZ_CUR_OPS = 16 };

/* Add n to the mismatch count, saturating at 0xFFFFFFFF (no wrap). */
static t_u32 fz_bad_add(t_u32 bad, t_u32 n)
{
    if (n > (0xFFFFFFFFU - bad)) {
        bad = 0xFFFFFFFFU;
    } else {
        bad = bad + n;
    }
    return bad;
}

/* The next LCG value from x (the one recurrence every step shares). */
static t_u32 fz_next(t_u32 x)
{
    return t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
}

/* Map the high byte of x onto the biased hay alphabet. */
static t_u8 fz_byte(t_u32 x)
{
    t_u8 b;
    t_u32 r = (x >> 24) & 0xFFU;

    if (r < 64U) {
        b = (t_u8)'a';
    } else if (r < 128U) {
        b = (t_u8)'b';
    } else if (r < 152U) {
        b = (t_u8)',';
    } else if (r < 176U) {
        b = (t_u8)0x20U;
    } else if (r < 196U) {
        b = (t_u8)0x09U;
    } else if (r < 214U) {
        b = (t_u8)0x00U;
    } else if (r < 232U) {
        b = (t_u8)0xFFU;
    } else if (r < 240U) {
        b = (t_u8)(0x0AU + (r & 3U));
    } else {
        b = (t_u8)r;
    }
    return b;
}

/* T_TRUE for the ASCII white space the reference trim strips. */
static t_bool ref_is_space(t_u8 b)
{
    t_bool sp = T_FALSE;

    if ((b == 0x20U) || ((b >= 0x09U) && (b <= 0x0DU))) {
        sp = T_TRUE;
    }
    return sp;
}

/* Reference eq: same length and same bytes. */
static t_bool ref_eq(t_bytes_t a, t_bytes_t b)
{
    t_bool same = T_TRUE;
    t_u32 i = 0U;

    if (a.len != b.len) {
        same = T_FALSE;
    }
    while ((i < a.len) && (same == T_TRUE)) {
        if (a.ptr[i] != b.ptr[i]) {
            same = T_FALSE;
        }
        i++;
    }
    return same;
}

/* Reference cmp sign: -1, 0 or 1, unsigned bytes, prefix sorts first. */
static t_i32 ref_cmp(t_bytes_t a, t_bytes_t b)
{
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
        }
    }
    return r;
}

/* Reference find_byte status/offset: OK and the first offset, or NOT_FOUND. */
static t_str_status_t ref_find_byte(t_bytes_t v, t_u8 c, t_u32 *off)
{
    t_str_status_t st = T_STR_NOT_FOUND;
    t_u32 i = 0U;

    while ((i < v.len) && (st == T_STR_NOT_FOUND)) {
        if (v.ptr[i] == c) {
            *off = i;
            st = T_STR_OK;
        } else {
            i++;
        }
    }
    return st;
}

/* Reference find: first offset where needle occurs, an empty one at 0. */
static t_str_status_t ref_find(t_bytes_t hay, t_bytes_t needle, t_u32 *off)
{
    t_str_status_t st = T_STR_NOT_FOUND;
    t_u32 last;
    t_u32 i = 0U;
    t_u32 k;
    t_bool same;

    if (needle.len <= hay.len) {
        last = hay.len - needle.len;
        while ((i <= last) && (st == T_STR_NOT_FOUND)) {
            same = T_TRUE;
            k = 0U;
            while ((k < needle.len) && (same == T_TRUE)) {
                if (hay.ptr[i + k] != needle.ptr[k]) {
                    same = T_FALSE;
                }
                k++;
            }
            if (same == T_TRUE) {
                *off = i;
                st = T_STR_OK;
            } else {
                i++;
            }
        }
    }
    return st;
}

/* Reference starts_with: prefix.len <= v.len and the bytes agree. */
static t_bool ref_starts_with(t_bytes_t v, t_bytes_t prefix)
{
    t_bool yes = T_TRUE;
    t_u32 i = 0U;

    if (prefix.len > v.len) {
        yes = T_FALSE;
    }
    while ((i < prefix.len) && (yes == T_TRUE)) {
        if (v.ptr[i] != prefix.ptr[i]) {
            yes = T_FALSE;
        }
        i++;
    }
    return yes;
}

/* Reference ends_with: suffix.len <= v.len and the tail agrees. */
static t_bool ref_ends_with(t_bytes_t v, t_bytes_t suffix)
{
    t_bool yes = T_TRUE;
    t_u32 base = 0U;
    t_u32 i = 0U;

    if (suffix.len > v.len) {
        yes = T_FALSE;
    } else {
        base = v.len - suffix.len;
    }
    while ((base < v.len) && (yes == T_TRUE)) {
        if (v.ptr[base] != suffix.ptr[i]) {
            yes = T_FALSE;
        }
        base++;
        i++;
    }
    return yes;
}

/* Reference trim: write the lo and hi offsets whose sub-range is the trim. */
static void ref_trim(t_bytes_t v, t_u32 *lo_out, t_u32 *hi_out)
{
    t_u32 lo = 0U;
    t_u32 hi = v.len;

    while ((lo < hi) && (ref_is_space(v.ptr[lo]) == T_TRUE)) {
        lo++;
    }
    while ((hi > lo) && (ref_is_space(v.ptr[hi - 1U]) == T_TRUE)) {
        hi--;
    }
    *lo_out = lo;
    *hi_out = hi;
}

/*
 * The reference split count: an empty view is one empty piece, and a view
 * with k delimiters is k + 1 pieces (a trailing delimiter makes an empty
 * last piece).
 */
static t_u32 ref_split_count(t_bytes_t v, t_u8 delim)
{
    t_u32 count = 1U;
    t_u32 i = 0U;

    while (i < v.len) {
        if (v.ptr[i] == delim) {
            count++;
        }
        i++;
    }
    return count;
}

/*
 * T_TRUE when the result view r starts at offset k of base: &base.ptr[k]
 * for k inside base, base.ptr for an empty result at the very end.
 */
static t_bool fz_at(t_bytes_t base, t_bytes_t r, t_u32 k)
{
    t_bool ok = T_FALSE;

    if (k < base.len) {
        ok = (r.ptr == &base.ptr[k]) ? T_TRUE : T_FALSE;
    } else {
        ok = ((k == base.len) && (r.len == 0U) && (r.ptr == base.ptr)) ? T_TRUE : T_FALSE;
    }
    return ok;
}

/* 1 when ok is T_FALSE, else 0 (one mismatch). */
static t_u32 fz_miss(t_bool ok)
{
    return (ok == T_TRUE) ? 0U : 1U;
}

/* eq, cmp, find_byte, find, starts_with and ends_with against the references. */
static t_u32 fz_check_search(t_bytes_t hay, t_bytes_t nd, t_u8 c)
{
    t_u32 bad = 0U;
    t_bool b = T_FALSE;
    t_i32 s = 9;
    t_u32 got = 0xA5A5A5A5U;
    t_u32 want = 0xA5A5A5A5U;
    t_str_status_t st;
    t_str_status_t rs;

    bad += fz_miss(((t_str_eq(hay, nd, &b) == T_STR_OK) && (b == ref_eq(hay, nd))) ? T_TRUE : T_FALSE);
    bad += fz_miss(((t_str_cmp(hay, nd, &s) == T_STR_OK) && (s == ref_cmp(hay, nd))) ? T_TRUE : T_FALSE);
    bad += fz_miss(((t_str_cmp(nd, hay, &s) == T_STR_OK) && (s == ref_cmp(nd, hay))) ? T_TRUE : T_FALSE);
    st = t_str_find_byte(hay, c, &got);
    rs = ref_find_byte(hay, c, &want);
    bad += fz_miss(((st == rs) && ((st != T_STR_OK) || (got == want))) ? T_TRUE : T_FALSE);
    got = 0xA5A5A5A5U;
    want = 0xA5A5A5A5U;
    st = t_str_find(hay, nd, &got);
    rs = ref_find(hay, nd, &want);
    bad += fz_miss(((st == rs) && (got == want)) ? T_TRUE : T_FALSE);
    bad += fz_miss(((t_str_starts_with(hay, nd, &b) == T_STR_OK) && (b == ref_starts_with(hay, nd)))
                   ? T_TRUE : T_FALSE);
    bad += fz_miss(((t_str_ends_with(hay, nd, &b) == T_STR_OK) && (b == ref_ends_with(hay, nd)))
                   ? T_TRUE : T_FALSE);
    return bad;
}

/* trim and slice against the references (start/len may be near 0xFFFFFFFF). */
static t_u32 fz_check_trim_slice(t_bytes_t hay, t_u32 start, t_u32 len)
{
    t_u32 bad = 0U;
    t_bytes_t r;
    t_u32 lo = 0U;
    t_u32 hi = 0U;
    t_bool fits;
    t_str_status_t st;

    ref_trim(hay, &lo, &hi);
    st = t_str_trim(hay, &r);
    bad += fz_miss(((st == T_STR_OK) && (r.len == (hi - lo)) && (fz_at(hay, r, lo) == T_TRUE)) ? T_TRUE : T_FALSE);
    r.ptr = NULL;
    r.len = 0xA5A5A5A5U;
    fits = ((start <= hay.len) && (len <= (hay.len - start))) ? T_TRUE : T_FALSE;
    st = t_str_slice(hay, start, len, &r);
    if (fits == T_TRUE) {
        bad += fz_miss(((st == T_STR_OK) && (r.len == len) && (fz_at(hay, r, start) == T_TRUE)) ? T_TRUE : T_FALSE);
    } else {
        bad += fz_miss(((st == T_STR_RANGE) && (r.ptr == NULL) && (r.len == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
    }
    return bad;
}

/* Split hay at delim: pieces tile the input, count = delimiters + 1, then END twice. */
static t_u32 fz_check_split(t_bytes_t hay, t_u8 delim)
{
    t_u32 bad = 0U;
    t_str_split_t sp;
    t_bytes_t piece;
    t_u32 at = 0U;
    t_u32 pieces = 0U;
    t_u32 call;
    t_u32 k;
    t_str_status_t st = T_STR_OK;

    bad += fz_miss((t_str_split_init(&sp, hay, delim) == T_STR_OK) ? T_TRUE : T_FALSE);
    for (call = 0U; (call < ((t_u32)FZ_HAY_MAX + 2U)) && (st == T_STR_OK); ++call) {
        st = t_str_split_next(&sp, &piece);
        if (st == T_STR_OK) {
            pieces++;
            if ((at > hay.len) || (piece.len > (hay.len - at)) || (fz_at(hay, piece, at) == T_FALSE)) {
                bad++;
                st = T_STR_ERR_ARG;
            } else {
                for (k = 0U; k < piece.len; ++k) {
                    bad += fz_miss((piece.ptr[k] != delim) ? T_TRUE : T_FALSE);
                }
                at += piece.len;
                if (at < hay.len) {
                    bad += fz_miss((hay.ptr[at] == delim) ? T_TRUE : T_FALSE);
                    at++;
                }
            }
        }
    }
    bad += fz_miss(((st == T_STR_END) && (at == hay.len) && (pieces == ref_split_count(hay, delim)))
                   ? T_TRUE : T_FALSE);
    bad += fz_miss((t_str_split_next(&sp, &piece) == T_STR_END) ? T_TRUE : T_FALSE);
    return bad;
}

/* The value of w bytes at hay[p], little-endian (le) or big-endian. */
static t_u32 fz_compose(t_bytes_t hay, t_u32 p, t_u32 w, t_bool le)
{
    t_u32 v = 0U;
    t_u32 k;

    for (k = 0U; k < w; ++k) {
        if (le == T_TRUE) {
            v |= (t_u32)hay.ptr[p + k] << (8U * k);
        } else {
            v = (v << 8) | (t_u32)hay.ptr[p + k];
        }
    }
    return v;
}

/* One cursor op of kind op (0..7) with count n; *ref is the reference position. */
static t_u32 fz_cursor_op(t_str_cursor_t *c, t_bytes_t hay, t_u32 *ref, t_u32 op, t_u32 n)
{
    static const t_u32 widths[8] = { 1U, 2U, 4U, 2U, 4U, 1U, 0U, 0U };
    t_u32 w = ((op == 6U) || (op == 7U)) ? n : widths[op];
    t_bool fits = (w <= (hay.len - *ref)) ? T_TRUE : T_FALSE;
    t_u8 b = 0xA5U;
    t_u16 h = 0xA5A5U;
    t_u32 x = 0xA5A5A5A5U;
    t_bytes_t r;
    t_u32 want = 0U;
    t_u32 got = 0U;
    t_str_status_t st;

    r.ptr = NULL;
    r.len = 0xA5A5A5A5U;
    if (fits == T_TRUE) {
        want = fz_compose(hay, *ref, (op <= 5U) ? w : 0U, ((op == 1U) || (op == 2U)) ? T_TRUE : T_FALSE);
    }
    if ((op == 0U) || (op == 5U)) {
        st = (op == 0U) ? t_str_cur_read_u8(c, &b) : t_str_cur_peek_u8(c, &b);
        got = (t_u32)b;
    } else if ((op == 1U) || (op == 3U)) {
        st = (op == 1U) ? t_str_cur_read_le16(c, &h) : t_str_cur_read_be16(c, &h);
        got = (t_u32)h;
    } else if ((op == 2U) || (op == 4U)) {
        st = (op == 2U) ? t_str_cur_read_le32(c, &x) : t_str_cur_read_be32(c, &x);
        got = x;
    } else if (op == 6U) {
        st = t_str_cur_skip(c, n);
    } else {
        st = t_str_cur_read_bytes(c, n, &r);
        got = ((fits == T_FALSE) || (fz_at(hay, r, *ref) == T_TRUE)) ? 0U : 1U;
    }
    if (fits == T_FALSE) {
        want = (op == 7U) ? 0U : (((op == 0U) || (op == 5U)) ? 0xA5U : ((op == 1U) || (op == 3U)) ? 0xA5A5U : 0U);
        if ((op == 2U) || (op == 4U)) {
            want = 0xA5A5A5A5U;
        }
        if (op == 7U) {
            got = ((r.ptr == NULL) && (r.len == 0xA5A5A5A5U)) ? 0U : 1U;
        }
    }
    if (fits == T_TRUE) {
        *ref += (op == 5U) ? 0U : w;
    }
    return fz_miss((((st == T_STR_OK) == (fits == T_TRUE)) && ((st == T_STR_OK) || (st == T_STR_RANGE))
                    && (got == want)) ? T_TRUE : T_FALSE);
}

/* FZ_CUR_OPS random cursor ops over hay from LCG state *x; pos and remaining tracked. */
static t_u32 fz_check_cursor(t_bytes_t hay, t_u32 *x)
{
    t_u32 bad = 0U;
    t_str_cursor_t c;
    t_u32 ref = 0U;
    t_u32 pos = 0U;
    t_u32 rem = 0U;
    t_u32 i;
    t_u32 op;
    t_u32 n;

    bad += fz_miss((t_str_cur_init(&c, hay) == T_STR_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)FZ_CUR_OPS; ++i) {
        *x = fz_next(*x);
        op = (*x >> 24) & 7U;
        *x = fz_next(*x);
        n = (*x >> 24) & 15U;
        if ((n == 15U) && (op == 6U)) {
            n = 0xFFFFFFFFU;
        }
        bad += fz_cursor_op(&c, hay, &ref, op, n);
        bad += fz_miss(((t_str_cur_pos(&c, &pos) == T_STR_OK) && (pos == ref)
                        && (t_str_cur_remaining(&c, &rem) == T_STR_OK) && (rem == (hay.len - ref)))
                       ? T_TRUE : T_FALSE);
    }
    return bad;
}

/* Longest number text the model builds (past the 20 digits of 2^64 - 1). */
enum { FZ_NUM_MAX = 26 };

/* Reference digit value of b in base (case folded): T_FALSE for a non-digit. */
static t_bool ref_digit(t_u8 b, t_u32 base, t_u32 *d)
{
    t_u32 c = (t_u32)b;
    t_u32 val = 99U;

    if ((c >= 0x41U) && (c <= 0x5AU)) {
        c = c + 0x20U;
    }
    if ((c >= 0x30U) && (c <= 0x39U)) {
        val = c - 0x30U;
    } else if ((c >= 0x61U) && (c <= 0x66U)) {
        val = c - 0x57U;
    } else {
        val = 99U;
    }
    *d = val;
    return (val < base) ? T_TRUE : T_FALSE;
}

/* T_TRUE when the 16-bit limbs m (lowest first) exceed the limbs lim. */
static t_bool ref_above(const t_u32 *m, const t_u32 *lim)
{
    t_bool above = T_FALSE;
    t_bool decided = T_FALSE;
    t_u32 k = 4U;

    while ((k > 0U) && (decided == T_FALSE)) {
        --k;
        if (m[k] != lim[k]) {
            above = (m[k] > lim[k]) ? T_TRUE : T_FALSE;
            decided = T_TRUE;
        }
    }
    return above;
}

/*
 * Reference parse of v[start ..] in base (2..16) against the limit lim:
 * the magnitude in 16-bit limbs m, multiplied column by column, and the
 * status of the first problem met (t_str.h). An empty v is EMPTY.
 */
static t_str_status_t ref_parse(t_bytes_t v, t_u32 start, t_u32 base, const t_u32 *lim, t_u32 *m)
{
    t_str_status_t st = T_STR_OK;
    t_u32 i = start;
    t_u32 k;

    for (k = 0U; k < 4U; ++k) {
        m[k] = 0U;
    }
    if (v.len == 0U) {
        st = T_STR_EMPTY;
    } else if (start >= v.len) {
        st = T_STR_BAD_DIGIT;
    } else {
        st = T_STR_OK;
    }
    while ((st == T_STR_OK) && (i < v.len)) {
        t_u32 carry = 0U;

        if (ref_digit(v.ptr[i], base, &carry) == T_FALSE) {
            st = (i == start) ? T_STR_BAD_DIGIT : T_STR_TRAILING;
        } else {
            for (k = 0U; k < 4U; ++k) {
                t_u32 p = (m[k] * base) + carry;

                m[k] = p & 0xFFFFU;
                carry = p >> 16;
            }
            if ((carry != 0U) || (ref_above(m, lim) == T_TRUE)) {
                st = T_STR_OVERFLOW;
            }
        }
        ++i;
    }
    return st;
}

/* Compare the three parsers with the reference on v in base. */
static t_u32 fz_check_parse_view(t_bytes_t v, t_u32 base)
{
    static const t_u32 lim_u32[4] = { 0xFFFFU, 0xFFFFU, 0U, 0U };
    static const t_u32 lim_pos[4] = { 0xFFFFU, 0x7FFFU, 0U, 0U };
    static const t_u32 lim_neg[4] = { 0U, 0x8000U, 0U, 0U };
    static const t_u32 lim_u64[4] = { 0xFFFFU, 0xFFFFU, 0xFFFFU, 0xFFFFU };
    t_u32 m[4];
    t_u32 bad = 0U;
    t_u32 u = 0xA5A5A5A5U;
    t_i32 si = 7;
    t_u64 w = t_u64_from_u32(0xA5A5A5A5U);
    t_bool neg = ((v.len > 0U) && (v.ptr[0] == 0x2DU)) ? T_TRUE : T_FALSE;
    t_bool base_ok = ((base >= 2U) && (base <= 16U)) ? T_TRUE : T_FALSE;
    t_str_status_t want;
    t_str_status_t st;

    /* u32. */
    st = t_str_parse_u32(v, base, &u);
    want = (base_ok == T_TRUE) ? ref_parse(v, 0U, base, lim_u32, m) : T_STR_ERR_ARG;
    bad = fz_bad_add(bad, fz_miss((st == want) ? T_TRUE : T_FALSE));
    if (st == T_STR_OK) {
        bad = fz_bad_add(bad, fz_miss((u == ((m[1] << 16) | m[0])) ? T_TRUE : T_FALSE));
    } else {
        bad = fz_bad_add(bad, fz_miss((u == 0xA5A5A5A5U) ? T_TRUE : T_FALSE));
    }
    /* i32: '-' moves the start and the limit. */
    st = t_str_parse_i32(v, base, &si);
    if (base_ok == T_FALSE) {
        want = T_STR_ERR_ARG;
    } else if (neg == T_TRUE) {
        want = ref_parse(v, 1U, base, lim_neg, m);
    } else {
        want = ref_parse(v, 0U, base, lim_pos, m);
    }
    bad = fz_bad_add(bad, fz_miss((st == want) ? T_TRUE : T_FALSE));
    if (st == T_STR_OK) {
        t_u32 mag = (m[1] << 16) | m[0];
        t_u32 bits = (neg == T_TRUE) ? ((0xFFFFFFFFU - mag) + 1U) & 0xFFFFFFFFU : mag;

        bad = fz_bad_add(bad, fz_miss(((t_u32)si == bits) ? T_TRUE : T_FALSE));
    } else {
        bad = fz_bad_add(bad, fz_miss((si == 7) ? T_TRUE : T_FALSE));
    }
    /* u64. */
    st = t_str_parse_u64(v, base, &w);
    want = (base_ok == T_TRUE) ? ref_parse(v, 0U, base, lim_u64, m) : T_STR_ERR_ARG;
    bad = fz_bad_add(bad, fz_miss((st == want) ? T_TRUE : T_FALSE));
    if (st == T_STR_OK) {
        bad = fz_bad_add(bad, fz_miss(((t_u64_lo(w) == ((m[1] << 16) | m[0]))
                                       && (t_u64_hi(w) == ((m[3] << 16) | m[2]))) ? T_TRUE : T_FALSE));
    } else {
        bad = fz_bad_add(bad, fz_miss(((t_u64_lo(w) == 0xA5A5A5A5U) && (t_u64_hi(w) == 0U)) ? T_TRUE : T_FALSE));
    }
    return bad;
}

/*
 * Write into buf one of the range-limit texts (the u32, i32 and t_u64
 * limits in base 10 or 16, '-' for the i32 minimum), its base into *base,
 * and return its length; one time in two the last digit is moved by -1 or
 * +1 (staying a digit), so both sides of every limit are reached. Random
 * digits almost never land on a limit exactly.
 */
static t_u32 fz_seed_limit(t_u8 *buf, t_u32 r, t_u32 *base, t_u32 *x)
{
    static const char *const lim[8] = {
        "4294967295", "2147483647", "-2147483648", "18446744073709551615",
        "ffffffff", "7FFFFFFF", "-80000000", "ffffffffffffffff"
    };
    const char *t = lim[r & 7U];
    t_u32 n = 0U;
    t_u32 last;

    *base = ((r & 7U) < 4U) ? 10U : 16U;
    while ((n < (t_u32)FZ_NUM_MAX) && (t[n] != '\0')) {
        buf[n] = (t_u8)t[n];
        ++n;
    }
    *x = fz_next(*x);
    last = (t_u32)buf[n - 1U];
    if ((((*x >> 24) & 1U) == 1U) && (last != 0x30U) && (last != 0x39U) && (last != 0x66U) && (last != 0x46U)) {
        buf[n - 1U] = (t_u8)((((*x >> 23) & 1U) == 1U) ? (last + 1U) : (last - 1U));
    } else if (((*x >> 24) & 1U) == 1U) {
        /* An edge digit (0, 9, f, F): step inward only. */
        buf[n - 1U] = (t_u8)(((last == 0x30U)) ? (last + 1U) : (last - 1U));
    } else {
        /* The limit itself. */
    }
    return n;
}

/*
 * One number text from LCG state *x: up to FZ_NUM_MAX digits of a mostly
 * common base (either letter case), sometimes after a '-' and sometimes with
 * one byte replaced by a byte from the edges of the digit ranges ('/', ':',
 * '@', 'G', '`', 'g'), a sign, white space, 0x00 or 0xFF, and sometimes a
 * range-limit text (fz_seed_limit); the base is sometimes 0, 1, 17 or
 * 0xFFFFFFFF.
 */
static t_u32 fz_check_parse(t_u32 *x)
{
    static const t_u8 odd[12] = { 0x2FU, 0x3AU, 0x40U, 0x47U, 0x60U, 0x67U,
                                  0x2DU, 0x2BU, 0x20U, 0x00U, 0xFFU, 0x09U };
    static const t_u32 bases[8] = { 10U, 16U, 2U, 8U, 10U, 16U, 3U, 7U };
    static const t_u32 wild[4] = { 0U, 1U, 17U, 0xFFFFFFFFU };
    static const t_u8 hexd[16] = { 0x30U, 0x31U, 0x32U, 0x33U, 0x34U, 0x35U, 0x36U, 0x37U,
                                   0x38U, 0x39U, 0x61U, 0x62U, 0x63U, 0x64U, 0x65U, 0x66U };
    static t_u8 buf[FZ_NUM_MAX];
    t_u32 r;
    t_u32 base;
    t_u32 len;
    t_u32 i;
    t_bytes_t v;

    *x = fz_next(*x);
    r = (*x >> 24) & 0xFFU;
    if (r < 16U) {
        base = wild[r & 3U];
    } else if (r < 64U) {
        base = 2U + (r % 15U);
    } else {
        base = bases[r & 7U];
    }
    *x = fz_next(*x);
    len = ((*x >> 24) & 0xFFU) % ((t_u32)FZ_NUM_MAX + 1U);
    for (i = 0U; i < len; ++i) {
        t_u32 d;

        *x = fz_next(*x);
        d = ((*x >> 24) & 0xFFU) % (((base >= 2U) && (base <= 16U)) ? base : 16U);
        buf[i] = hexd[d];
        if ((d >= 10U) && (((*x >> 16) & 1U) == 1U)) {
            buf[i] = (t_u8)(buf[i] - 0x20U);
        }
    }
    *x = fz_next(*x);
    r = (*x >> 24) & 0xFFU;
    if (r < 48U) {
        len = fz_seed_limit(buf, r, &base, x);
    } else if ((len > 0U) && (r < 96U)) {
        buf[0] = 0x2DU;
    } else if ((len > 0U) && (r < 176U)) {
        buf[((*x >> 16) & 0xFFU) % len] = odd[((*x >> 8) & 0xFFU) % 12U];
    } else {
        /* All digits. */
    }
    v.ptr = (len == 0U) ? NULL : buf;
    v.len = len;
    return fz_check_parse_view(v, base);
}

/* Every check on one hay, needle, delimiter and slice range. */
static t_u32 fz_check_all(t_bytes_t hay, t_bytes_t nd, t_u8 delim, t_u32 start, t_u32 len, t_u32 *x)
{
    t_u32 bad = 0U;

    bad = fz_bad_add(bad, fz_check_search(hay, nd, delim));
    bad = fz_bad_add(bad, fz_check_trim_slice(hay, start, len));
    bad = fz_bad_add(bad, fz_check_split(hay, delim));
    bad = fz_bad_add(bad, fz_check_cursor(hay, x));
    bad = fz_bad_add(bad, fz_check_parse_view(hay, 2U + (start % 15U)));
    bad = fz_bad_add(bad, fz_check_parse(x));
    return bad;
}

/* A slice bound from LCG state x: small, near the length, or near 0xFFFFFFFF. */
static t_u32 fz_bound(t_u32 x)
{
    t_u32 r = (x >> 24) & 0xFFU;
    t_u32 v = (x >> 16) & 63U;

    if (r >= 224U) {
        v = 0xFFFFFFFFU - ((x >> 8) & 3U);
    }
    return v;
}

t_u32 t_str_fuzz_model(t_u32 seed, t_u32 steps)
{
    static t_u8 hay_buf[FZ_HAY_MAX];
    static t_u8 nd_buf[FZ_NEEDLE_MAX];
    t_u32 x = seed;
    t_u32 bad = 0U;
    t_u32 step;
    t_u32 i;
    t_u32 len;
    t_u32 nlen;
    t_u32 start;
    t_u32 slen;
    t_u8 delim;
    t_bytes_t hay;
    t_bytes_t nd;

    for (step = 0U; step < steps; ++step) {
        x = fz_next(x);
        len = ((x >> 24) & 0xFFU) % ((t_u32)FZ_HAY_MAX + 1U);
        for (i = 0U; i < len; ++i) {
            x = fz_next(x);
            hay_buf[i] = fz_byte(x);
        }
        x = fz_next(x);
        nlen = ((x >> 24) & 0xFFU) % ((t_u32)FZ_NEEDLE_MAX + 1U);
        x = fz_next(x);
        if ((((x >> 24) & 1U) == 1U) && (nlen <= len)) {
            start = ((x >> 16) & 0xFFU) % ((len - nlen) + 1U);
            for (i = 0U; i < nlen; ++i) {
                nd_buf[i] = hay_buf[start + i];
            }
        } else {
            for (i = 0U; i < nlen; ++i) {
                x = fz_next(x);
                nd_buf[i] = fz_byte(x);
            }
        }
        x = fz_next(x);
        delim = fz_byte(x);
        x = fz_next(x);
        start = fz_bound(x);
        x = fz_next(x);
        slen = fz_bound(x);
        hay.ptr = (len == 0U) ? (((x & 1U) == 0U) ? NULL : hay_buf) : hay_buf;
        hay.len = len;
        nd.ptr = (nlen == 0U) ? NULL : nd_buf;
        nd.len = nlen;
        bad = fz_bad_add(bad, fz_check_all(hay, nd, delim, start, slen, &x));
    }
    return bad;
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    static t_u8 hay_buf[FZ_HAY_MAX];
    t_u32 n;
    t_u32 nlen;
    t_u32 i;
    t_u32 x;
    t_bytes_t hay;
    t_bytes_t nd;

    if (size >= 2U) {
        n = (size - 2U > (size_t)FZ_HAY_MAX) ? (t_u32)FZ_HAY_MAX : (t_u32)(size - 2U);
        for (i = 0U; i < n; ++i) {
            hay_buf[i] = data[i + 2U];
        }
        nlen = (t_u32)data[1] % ((t_u32)FZ_NEEDLE_MAX + 1U);
        if (nlen > n) {
            nlen = n;
        }
        hay.ptr = (n == 0U) ? NULL : hay_buf;
        hay.len = n;
        nd.ptr = (nlen == 0U) ? NULL : hay_buf;
        nd.len = nlen;
        x = ((t_u32)data[0] << 8) | (t_u32)data[1];
        t_assert((fz_check_all(hay, nd, data[0], (t_u32)data[1] & 63U, (t_u32)data[0] & 63U, &x) == 0U)
                 ? T_TRUE : T_FALSE);
    }
    return 0;
}
