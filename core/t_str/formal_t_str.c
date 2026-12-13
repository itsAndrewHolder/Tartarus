/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"

/*
 * CBMC proofs for the t_str views (CP 7.9). L5 runs them with bounds,
 * pointer and unsigned-overflow checks. Every view is placed at the END of
 * its buffer (ptr = &buf[CAP - len]), so a read at or past ptr[len] is a
 * read past the buffer, which the bounds check reports; an index below 0
 * can only come from a t_u32 wrap, which the overflow check reports. So
 * "no out-of-bounds read for any view" holds for every length up to CAP,
 * every byte value and, for a length of 0, a NULL or non-NULL ptr. The
 * properties, each against a specification written here independently:
 *   - eq and cmp agree with a byte-by-byte specification;
 *   - find_byte and find return the FIRST match, the found range lies
 *     inside the view and matches, and NOT_FOUND means no match anywhere;
 *   - starts_with and ends_with agree with the specification;
 *   - trim never grows a view: the result lies inside the input, its ends
 *     are not white space, and everything trimmed is white space;
 *   - slice is RANGE exactly when start + len passes the view (no wrap);
 *   - from_cstr never reads past s[max - 1] and finds the first NUL;
 *   - an invalid view (NULL ptr, len > 0) and NULL out pointers are
 *     ERR_ARG, and a failed call writes nothing.
 */

/* Capacity of a haystack view and of a needle view. */
enum { HAY_CAP = 6, NEEDLE_CAP = 3 };

/*
 * A view of symbolic length <= cap at the end of buf (symbolic bytes).
 * When the length is 0 the ptr is NULL or &buf[cap - 1], chosen
 * symbolically.
 */
static t_bytes_t sym_view(t_u8 *buf, t_u32 cap)
{
    t_bytes_t v;
    t_u32 len = t_nondet_u32();
    t_u32 i;

    for (i = 0U; i < cap; ++i) {
        buf[i] = t_nondet_u8();
    }
    t_assume((len <= cap) ? T_TRUE : T_FALSE);
    v.len = len;
    if (len == 0U) {
        v.ptr = (t_nondet_u8() == 0U) ? NULL : &buf[cap - 1U];
    } else {
        v.ptr = &buf[cap - len];
    }
    return v;
}

/* The specification: T_TRUE when hay[pos .. pos + n.len) equals n. */
static t_bool spec_match_at(t_bytes_t hay, t_u32 pos, t_bytes_t n)
{
    t_bool same = T_TRUE;
    t_u32 k;

    if ((pos > hay.len) || (n.len > (hay.len - pos))) {
        same = T_FALSE;
    } else {
        for (k = 0U; k < n.len; ++k) {
            if (hay.ptr[pos + k] != n.ptr[k]) {
                same = T_FALSE;
            }
        }
    }
    return same;
}

/* The specification of white space: space and \t \n \v \f \r. */
static t_bool spec_space(t_u8 b)
{
    return ((b == 32U) || (b == 9U) || (b == 10U) || (b == 11U) || (b == 12U) || (b == 13U))
        ? T_TRUE : T_FALSE;
}

/* eq and cmp agree with a byte-by-byte specification. */
static void prove_eq_cmp(void)
{
    static t_u8 abuf[HAY_CAP];
    static t_u8 bbuf[HAY_CAP];
    t_bytes_t a = sym_view(abuf, (t_u32)HAY_CAP);
    t_bytes_t b = sym_view(bbuf, (t_u32)HAY_CAP);
    t_bool eq = T_FALSE;
    t_i32 c = 7;
    t_u32 k;
    t_u32 n;
    t_i32 want = 0;
    t_bool same;

    n = (a.len < b.len) ? a.len : b.len;
    for (k = n; k > 0U; --k) {
        if (a.ptr[k - 1U] != b.ptr[k - 1U]) {
            want = (a.ptr[k - 1U] < b.ptr[k - 1U]) ? -1 : 1;
        }
    }
    if (want == 0) {
        want = (a.len < b.len) ? -1 : ((a.len > b.len) ? 1 : 0);
    }
    same = ((a.len == b.len) && (spec_match_at(a, 0U, b) == T_TRUE)) ? T_TRUE : T_FALSE;

    t_assert((t_str_eq(a, b, &eq) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((eq == same) ? T_TRUE : T_FALSE);
    t_assert((t_str_cmp(a, b, &c) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((c == want) ? T_TRUE : T_FALSE);
    t_assert(((c == 0) == (eq == T_TRUE)) ? T_TRUE : T_FALSE);
}

/* find_byte and find: first match, inside the view, NOT_FOUND exact. */
static void prove_find(void)
{
    static t_u8 hbuf[HAY_CAP];
    static t_u8 nbuf[NEEDLE_CAP];
    t_bytes_t hay = sym_view(hbuf, (t_u32)HAY_CAP);
    t_bytes_t nd = sym_view(nbuf, (t_u32)NEEDLE_CAP);
    t_u8 c = t_nondet_u8();
    t_u32 pos = 0xA5A5A5A5U;
    t_u32 bpos = 0xA5A5A5A5U;
    t_u32 j;
    t_str_status_t st;
    t_str_status_t bst;

    st = t_str_find(hay, nd, &pos);
    if (st == T_STR_OK) {
        t_assert(((pos <= hay.len) && (nd.len <= (hay.len - pos))) ? T_TRUE : T_FALSE);
        t_assert(spec_match_at(hay, pos, nd));
        for (j = 0U; j < pos; ++j) {
            t_assert((spec_match_at(hay, j, nd) == T_FALSE) ? T_TRUE : T_FALSE);
        }
    } else {
        t_assert((st == T_STR_NOT_FOUND) ? T_TRUE : T_FALSE);
        t_assert((pos == 0xA5A5A5A5U) ? T_TRUE : T_FALSE);
        for (j = 0U; j <= hay.len; ++j) {
            t_assert((spec_match_at(hay, j, nd) == T_FALSE) ? T_TRUE : T_FALSE);
        }
    }
    if (nd.len == 0U) {
        t_assert(((st == T_STR_OK) && (pos == 0U)) ? T_TRUE : T_FALSE);
    }

    bst = t_str_find_byte(hay, c, &bpos);
    if (bst == T_STR_OK) {
        t_assert(((bpos < hay.len) && (hay.ptr[bpos] == c)) ? T_TRUE : T_FALSE);
        for (j = 0U; j < bpos; ++j) {
            t_assert((hay.ptr[j] != c) ? T_TRUE : T_FALSE);
        }
    } else {
        t_assert(((bst == T_STR_NOT_FOUND) && (bpos == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
        for (j = 0U; j < hay.len; ++j) {
            t_assert((hay.ptr[j] != c) ? T_TRUE : T_FALSE);
        }
    }
}

/* starts_with and ends_with agree with the specification. */
static void prove_affix(void)
{
    static t_u8 hbuf[HAY_CAP];
    static t_u8 nbuf[NEEDLE_CAP];
    t_bytes_t v = sym_view(hbuf, (t_u32)HAY_CAP);
    t_bytes_t a = sym_view(nbuf, (t_u32)NEEDLE_CAP);
    t_bool sw = T_FALSE;
    t_bool ew = T_FALSE;
    t_bool want_e = T_FALSE;

    if (a.len <= v.len) {
        want_e = spec_match_at(v, v.len - a.len, a);
    }
    t_assert((t_str_starts_with(v, a, &sw) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((sw == spec_match_at(v, 0U, a)) ? T_TRUE : T_FALSE);
    t_assert((t_str_ends_with(v, a, &ew) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((ew == want_e) ? T_TRUE : T_FALSE);
}

/* trim never grows a view and removes exactly the outer white space. */
static void prove_trim(void)
{
    static t_u8 buf[HAY_CAP];
    t_bytes_t v = sym_view(buf, (t_u32)HAY_CAP);
    t_bytes_t r;
    t_u32 lo = 0xFFFFFFFFU;
    t_u32 k;

    t_assert((t_str_trim(v, &r) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((r.len <= v.len) ? T_TRUE : T_FALSE);
    if (r.len > 0U) {
        for (k = 0U; k < v.len; ++k) {
            if (r.ptr == &v.ptr[k]) {
                lo = k;
            }
        }
        t_assert(((lo < v.len) && (r.len <= (v.len - lo))) ? T_TRUE : T_FALSE);
        t_assert((spec_space(r.ptr[0]) == T_FALSE) ? T_TRUE : T_FALSE);
        t_assert((spec_space(r.ptr[r.len - 1U]) == T_FALSE) ? T_TRUE : T_FALSE);
        for (k = 0U; k < lo; ++k) {
            t_assert(spec_space(v.ptr[k]));
        }
        for (k = lo + r.len; k < v.len; ++k) {
            t_assert(spec_space(v.ptr[k]));
        }
    } else {
        for (k = 0U; k < v.len; ++k) {
            t_assert(spec_space(v.ptr[k]));
        }
    }
}

/* slice: RANGE exactly when start + len passes the view; never wraps. */
static void prove_slice(void)
{
    static t_u8 buf[HAY_CAP];
    t_bytes_t v = sym_view(buf, (t_u32)HAY_CAP);
    t_bytes_t r;
    t_u32 start = t_nondet_u32();
    t_u32 len = t_nondet_u32();
    t_bool fits;
    t_str_status_t st;

    r.ptr = NULL;
    r.len = 0xA5A5A5A5U;
    fits = ((start <= v.len) && (len <= (v.len - start))) ? T_TRUE : T_FALSE;
    st = t_str_slice(v, start, len, &r);
    if (fits == T_TRUE) {
        t_assert(((st == T_STR_OK) && (r.len == len)) ? T_TRUE : T_FALSE);
        if (len > 0U) {
            t_assert((r.ptr == &v.ptr[start]) ? T_TRUE : T_FALSE);
        }
    } else {
        t_assert(((st == T_STR_RANGE) && (r.ptr == NULL) && (r.len == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
    }
}

/* from_cstr never reads past s[max - 1] and stops at the first NUL. */
static void prove_from_cstr(void)
{
    static char buf[HAY_CAP];
    const char *s;
    t_bytes_t r;
    t_u32 max = t_nondet_u32();
    t_u32 k;
    t_str_status_t st;

    for (k = 0U; k < (t_u32)HAY_CAP; ++k) {
        buf[k] = (t_nondet_u8() == 0U) ? '\0' : 'x';
    }
    t_assume((max <= (t_u32)HAY_CAP) ? T_TRUE : T_FALSE);
    /* With max == 0 nothing may be read: s points at buf[0] (no one-past pointer). */
    s = (max == 0U) ? &buf[0] : &buf[(t_u32)HAY_CAP - max];
    r.ptr = NULL;
    r.len = 0xA5A5A5A5U;
    st = t_str_from_cstr(s, max, &r);
    if (st == T_STR_OK) {
        t_assert(((r.len < max) && (s[r.len] == '\0')) ? T_TRUE : T_FALSE);
        for (k = 0U; k < r.len; ++k) {
            t_assert((s[k] != '\0') ? T_TRUE : T_FALSE);
        }
    } else {
        t_assert(((st == T_STR_RANGE) && (r.ptr == NULL) && (r.len == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
        for (k = 0U; k < max; ++k) {
            t_assert((s[k] != '\0') ? T_TRUE : T_FALSE);
        }
    }
}

/* Invalid views and NULL out pointers are ERR_ARG and write nothing. */
static void prove_args(void)
{
    static t_u8 buf[HAY_CAP];
    t_bytes_t ok = sym_view(buf, (t_u32)HAY_CAP);
    t_bytes_t bad;
    t_bytes_t r;
    t_bool b = T_TRUE;
    t_u32 u = 0xA5A5A5A5U;

    bad.ptr = NULL;
    bad.len = t_nondet_u32();
    t_assume((bad.len > 0U) ? T_TRUE : T_FALSE);
    r.ptr = NULL;
    r.len = 0xA5A5A5A5U;
    t_assert((t_str_eq(bad, ok, &b) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_find(ok, bad, &u) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_trim(bad, &r) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_view(NULL, bad.len, &r) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_find_byte(ok, 0U, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_slice(ok, 0U, 0U, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_cmp(bad, ok, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_starts_with(ok, bad, &b) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_ends_with(bad, ok, &b) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_from_cstr(NULL, 1U, &r) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert(((b == T_TRUE) && (u == 0xA5A5A5A5U) && (r.ptr == NULL) && (r.len == 0xA5A5A5A5U))
             ? T_TRUE : T_FALSE);
    /* The empty view with a NULL ptr is valid. */
    t_assert((t_str_view(NULL, 0U, &r) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert(((r.ptr == NULL) && (r.len == 0U)) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_eq_cmp();
    prove_find();
    prove_affix();
    prove_trim();
    prove_slice();
    prove_from_cstr();
    prove_args();
    return 0;
}
