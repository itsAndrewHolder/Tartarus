/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"

/*
 * Unit tests for the bounded byte-string views and the cursor reader
 * (CP 7.9; Q30) and the number parsers (CP 7.10). Every view returned
 * through an out pointer is checked against &buf[k] for the expected k by
 * pointer comparison; no pointer is converted to an integer and no two
 * pointers are subtracted. All buffers are static locals of at most 64
 * bytes (string literals included) so the whole file stays inside the
 * DOS 16-bit budget, every loop has a fixed bound, and every checked value is
 * also traced so L4-diff-exec compares the lanes.
 */

/* Trace a status code and require it to equal want. */
static void status_is(const char *tag, t_str_status_t got, t_u32 want)
{
    t_emit_u32(tag, (t_u32)got);
    t_assert(((t_u32)got == want) ? T_TRUE : T_FALSE);
}

/* Trace a boolean result as 0 (T_FALSE), 1 (T_TRUE) or 2 (neither) and
 * require it to equal want. */
static void bool_is(const char *tag, t_bool got, t_u32 want)
{
    t_u32 v;

    if (got == T_FALSE) {
        v = 0U;
    } else if (got == T_TRUE) {
        v = 1U;
    } else {
        v = 2U;
    }
    t_emit_u32(tag, v);
    t_assert((v == want) ? T_TRUE : T_FALSE);
}

/* Trace an unsigned result and require it to equal want. */
static void u32_is(const char *tag, t_u32 got, t_u32 want)
{
    t_emit_u32(tag, got);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

/* Trace a signed result as its unsigned bit pattern and require want. */
static void i32_is(const char *tag, t_i32 got, t_i32 want)
{
    t_emit_u32(tag, (t_u32)got);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

/* T_TRUE when p is exactly &base[off]. */
static t_bool at_offset(const t_u8 *base, const t_u8 *p, t_u32 off)
{
    t_bool ok = T_FALSE;

    if (p == &base[off]) {
        ok = T_TRUE;
    }
    return ok;
}

/* The view {base, n} as a value; base is not NULL for a non-empty view. */
static t_bytes_t mk_view(const t_u8 *base, t_u32 n)
{
    t_bytes_t v;

    v.ptr = base;
    v.len = n;
    return v;
}

/* Copy the bytes of v into dst at *at and advance *at. */
static void put_bytes(t_u8 *dst, t_u32 *at, t_bytes_t v)
{
    t_u32 i = 0U;

    for (i = 0U; i < v.len; ++i) {
        dst[*at] = v.ptr[i];
        *at = *at + 1U;
    }
}

/* The view of the C string s (at most 63 bytes), checked. */
static t_bytes_t cv(const char *s)
{
    t_bytes_t v;

    v.ptr = NULL;
    v.len = 0U;
    t_assert((t_str_from_cstr(s, 64U, &v) == T_STR_OK) ? T_TRUE : T_FALSE);
    return v;
}

/* The t_u64 hi:lo. */
static t_u64 mk_u64(t_u32 hi, t_u32 lo)
{
    return t_u64_add(t_u64_shl(t_u64_from_u32(hi), 32U), t_u64_from_u32(lo));
}

/* Trace a t_u64 as two halves and require it to equal hi:lo. */
static void u64_is(const char *tag, t_u64 got, t_u32 hi, t_u32 lo)
{
    t_emit_u32(tag, t_u64_hi(got));
    t_emit_u32(tag, t_u64_lo(got));
    t_assert(t_u64_eq(got, mk_u64(hi, lo)));
}

/*
 * Parse s in base with t_str_parse_u32: the status must be st and the
 * value want on OK; on failure out keeps its poison 0xA5A5A5A5.
 */
static void u32_parse_is(const char *tag, const char *s, t_u32 base, t_str_status_t st, t_u32 want)
{
    t_u32 out = 0xA5A5A5A5UL;

    status_is(tag, t_str_parse_u32(cv(s), base, &out), (t_u32)st);
    u32_is(tag, out, (st == T_STR_OK) ? want : 0xA5A5A5A5UL);
}

/* As u32_parse_is for t_str_parse_i32 (poison -0x5A5A5A5B, the bits 0xA5A5A5A5). */
static void i32_parse_is(const char *tag, const char *s, t_u32 base, t_str_status_t st, t_i32 want)
{
    t_i32 out = (t_i32)-0x5A5A5A5BL;

    status_is(tag, t_str_parse_i32(cv(s), base, &out), (t_u32)st);
    i32_is(tag, out, (st == T_STR_OK) ? want : (t_i32)-0x5A5A5A5BL);
}

/* As u32_parse_is for t_str_parse_u64; want is hi:lo (poison in both halves). */
static void u64_parse_is(const char *tag, const char *s, t_u32 base, t_str_status_t st,
                         t_u32 hi, t_u32 lo)
{
    t_u64 out = mk_u64(0xA5A5A5A5UL, 0xA5A5A5A5UL);

    status_is(tag, t_str_parse_u64(cv(s), base, &out), (t_u32)st);
    u64_is(tag, out, hi, lo);
}

/* view: NULL with len > 0 is refused; a NULL pointer with len 0 is fine. */
static void test_view(void)
{
    static const t_u8 buf[5] = { 0x61U, 0x62U, 0x63U, 0x64U, 0x65U };
    t_bytes_t v;

    status_is("vw_ok", t_str_view(buf, 5U, &v), T_STR_OK);
    t_emit_u32("vw_olen", v.len);
    t_assert(at_offset(buf, v.ptr, 0U));
    t_assert((v.len == 5U) ? T_TRUE : T_FALSE);
    /* An empty view may have a NULL pointer. */
    status_is("vw_nul", t_str_view(NULL, 0U, &v), T_STR_OK);
    t_emit_u32("vw_nlen", v.len);
    t_assert((v.ptr == NULL) ? T_TRUE : T_FALSE);
    t_assert((v.len == 0U) ? T_TRUE : T_FALSE);
    /* NULL with a length is refused and writes nothing through out. */
    v.ptr = buf;
    v.len = 9U;
    status_is("vw_bad", t_str_view(NULL, 3U, &v), T_STR_ERR_ARG);
    t_emit_u32("vw_blen", v.len);
    t_assert(at_offset(buf, v.ptr, 0U));
    t_assert((v.len == 9U) ? T_TRUE : T_FALSE);
    /* A NULL out pointer is refused. */
    status_is("vw_on", t_str_view(buf, 5U, NULL), T_STR_ERR_ARG);
}

/* from_cstr: the NUL must be inside the first max bytes; failures write nothing. */
static void test_from_cstr(void)
{
    const char *s = "abc";
    t_bytes_t v;

    status_is("cs_fnd", t_str_from_cstr(s, 16U, &v), T_STR_OK);
    t_emit_u32("cs_flen", v.len);
    t_assert((v.ptr == (const t_u8 *)s) ? T_TRUE : T_FALSE);
    t_assert((v.len == 3U) ? T_TRUE : T_FALSE);
    /* max 3 never sees s[3], the NUL: exactly-max is RANGE. */
    v.ptr = NULL;
    v.len = 9U;
    status_is("cs_m3", t_str_from_cstr(s, 3U, &v), T_STR_RANGE);
    t_emit_u32("cs_l3", v.len);
    t_assert((v.ptr == NULL) ? T_TRUE : T_FALSE);
    t_assert((v.len == 9U) ? T_TRUE : T_FALSE);
    /* max 4 does see it. */
    status_is("cs_m4", t_str_from_cstr(s, 4U, &v), T_STR_OK);
    t_emit_u32("cs_l4", v.len);
    t_assert((v.len == 3U) ? T_TRUE : T_FALSE);
    /* max 0 reads nothing at all. */
    v.ptr = NULL;
    v.len = 9U;
    status_is("cs_m0", t_str_from_cstr(s, 0U, &v), T_STR_RANGE);
    t_emit_u32("cs_l0", v.len);
    t_assert((v.ptr == NULL) ? T_TRUE : T_FALSE);
    t_assert((v.len == 9U) ? T_TRUE : T_FALSE);
    /* The empty string is found with max 1 and missed with max 0. */
    status_is("cs_e1", t_str_from_cstr("", 1U, &v), T_STR_OK);
    t_emit_u32("cs_le1", v.len);
    t_assert((v.len == 0U) ? T_TRUE : T_FALSE);
    v.ptr = NULL;
    v.len = 9U;
    status_is("cs_e0", t_str_from_cstr("", 0U, &v), T_STR_RANGE);
    t_emit_u32("cs_le0", v.len);
    t_assert((v.len == 9U) ? T_TRUE : T_FALSE);
}

/* slice: inside, empty inside, empty at the end, past the end, overflow. */
static void test_slice(void)
{
    static const t_u8 buf[5] = { 0x01U, 0x02U, 0x03U, 0x04U, 0x05U };
    t_bytes_t v;
    t_bytes_t r;

    v = mk_view(buf, 5U);
    status_is("sl_in", t_str_slice(v, 1U, 3U, &r), T_STR_OK);
    t_emit_u32("sl_ilen", r.len);
    t_assert(at_offset(buf, r.ptr, 1U));
    t_assert((r.len == 3U) ? T_TRUE : T_FALSE);
    status_is("sl_all", t_str_slice(v, 0U, 5U, &r), T_STR_OK);
    t_assert(at_offset(buf, r.ptr, 0U));
    t_assert((r.len == 5U) ? T_TRUE : T_FALSE);
    /* An empty sub-view inside points at ptr[start]. */
    status_is("sl_emp", t_str_slice(v, 2U, 0U, &r), T_STR_OK);
    t_assert(at_offset(buf, r.ptr, 2U));
    t_assert((r.len == 0U) ? T_TRUE : T_FALSE);
    /* An empty sub-view at the very end points at the input's ptr. */
    status_is("sl_end", t_str_slice(v, 5U, 0U, &r), T_STR_OK);
    t_emit_u32("sl_elen", r.len);
    t_assert(at_offset(buf, r.ptr, 0U));
    t_assert((r.len == 0U) ? T_TRUE : T_FALSE);
    /* start past len is RANGE and writes nothing. */
    r.ptr = NULL;
    r.len = 77U;
    status_is("sl_past", t_str_slice(v, 6U, 0U, &r), T_STR_RANGE);
    t_emit_u32("sl_plen", r.len);
    t_assert((r.ptr == NULL) ? T_TRUE : T_FALSE);
    t_assert((r.len == 77U) ? T_TRUE : T_FALSE);
    /* start + len wrapping 32 bits is RANGE, not a wrapped fit. */
    status_is("sl_ovf", t_str_slice(v, 1U, 0xFFFFFFFFU, &r), T_STR_RANGE);
    t_emit_u32("sl_olen", r.len);
    t_assert((r.len == 77U) ? T_TRUE : T_FALSE);
    status_is("sl_ovf2", t_str_slice(v, 0xFFFFFFFFU, 1U, &r), T_STR_RANGE);
    t_emit_u32("sl_o2len", r.len);
    t_assert((r.len == 77U) ? T_TRUE : T_FALSE);
}

/* eq: same bytes, different bytes, different lengths, both empty. */
static void test_eq(void)
{
    static const t_u8 abc[3] = { 0x61U, 0x62U, 0x63U };
    static const t_u8 abd[3] = { 0x61U, 0x62U, 0x64U };
    static const t_u8 ab[2] = { 0x61U, 0x62U };
    t_bytes_t z;
    t_bool same = T_FALSE;

    z.ptr = NULL;
    z.len = 0U;
    status_is("eq_sm", t_str_eq(mk_view(abc, 3U), mk_view(abc, 3U), &same), T_STR_OK);
    bool_is("eq_v1", same, 1U);
    status_is("eq_df", t_str_eq(mk_view(abc, 3U), mk_view(abd, 3U), &same), T_STR_OK);
    bool_is("eq_v2", same, 0U);
    status_is("eq_ln", t_str_eq(mk_view(abc, 3U), mk_view(ab, 2U), &same), T_STR_OK);
    bool_is("eq_v3", same, 0U);
    status_is("eq_pr", t_str_eq(mk_view(ab, 2U), mk_view(abc, 3U), &same), T_STR_OK);
    bool_is("eq_v4", same, 0U);
    status_is("eq_zz", t_str_eq(z, z, &same), T_STR_OK);
    bool_is("eq_v5", same, 1U);
    status_is("eq_ze", t_str_eq(z, mk_view(abc, 3U), &same), T_STR_OK);
    bool_is("eq_v6", same, 0U);
}

/* cmp: -1/0/1, a prefix first, unsigned byte order, empty against empty. */
static void test_cmp(void)
{
    static const t_u8 abc[3] = { 0x61U, 0x62U, 0x63U };
    static const t_u8 abd[3] = { 0x61U, 0x62U, 0x64U };
    static const t_u8 ab[2] = { 0x61U, 0x62U };
    static const t_u8 hi[1] = { 0xFFU };
    static const t_u8 lo[1] = { 0x01U };
    t_bytes_t z;
    t_i32 r = 0;

    z.ptr = NULL;
    z.len = 0U;
    status_is("cm_eq", t_str_cmp(mk_view(abc, 3U), mk_view(abc, 3U), &r), T_STR_OK);
    i32_is("cm_eqv", r, 0);
    status_is("cm_lt", t_str_cmp(mk_view(abc, 3U), mk_view(abd, 3U), &r), T_STR_OK);
    i32_is("cm_ltv", r, -1);
    status_is("cm_gt", t_str_cmp(mk_view(abd, 3U), mk_view(abc, 3U), &r), T_STR_OK);
    i32_is("cm_gtv", r, 1);
    /* A proper prefix sorts before the longer view. */
    status_is("cm_pf", t_str_cmp(mk_view(ab, 2U), mk_view(abc, 3U), &r), T_STR_OK);
    i32_is("cm_pfv", r, -1);
    status_is("cm_pl", t_str_cmp(mk_view(abc, 3U), mk_view(ab, 2U), &r), T_STR_OK);
    i32_is("cm_plv", r, 1);
    /* 0xFF is after 0x01: bytes compare as unsigned. */
    status_is("cm_hi", t_str_cmp(mk_view(hi, 1U), mk_view(lo, 1U), &r), T_STR_OK);
    i32_is("cm_hiv", r, 1);
    status_is("cm_lo", t_str_cmp(mk_view(lo, 1U), mk_view(hi, 1U), &r), T_STR_OK);
    i32_is("cm_lov", r, -1);
    status_is("cm_zz", t_str_cmp(z, z, &r), T_STR_OK);
    i32_is("cm_zzv", r, 0);
    status_is("cm_zf", t_str_cmp(z, mk_view(abc, 3U), &r), T_STR_OK);
    i32_is("cm_zfv", r, -1);
    status_is("cm_zg", t_str_cmp(mk_view(abc, 3U), z, &r), T_STR_OK);
    i32_is("cm_zgv", r, 1);
}

/* find_byte: hit at 0, hit inside, a zero byte, and no hit. */
static void test_find_byte(void)
{
    static const t_u8 abc[3] = { 0x61U, 0x62U, 0x63U };
    static const t_u8 nul[3] = { 0x41U, 0x00U, 0x42U };
    t_u32 p = 0U;

    status_is("fb_b", t_str_find_byte(mk_view(abc, 3U), 0x62U, &p), T_STR_OK);
    u32_is("fb_bv", p, 1U);
    status_is("fb_a", t_str_find_byte(mk_view(abc, 3U), 0x61U, &p), T_STR_OK);
    u32_is("fb_av", p, 0U);
    p = 99U;
    status_is("fb_nf", t_str_find_byte(mk_view(abc, 3U), 0x7AU, &p), T_STR_NOT_FOUND);
    u32_is("fb_nfv", p, 99U);
    status_is("fb_ze", t_str_find_byte(mk_view(abc, 0U), 0x61U, &p), T_STR_NOT_FOUND);
    status_is("fb_0", t_str_find_byte(mk_view(nul, 3U), 0x00U, &p), T_STR_OK);
    u32_is("fb_0v", p, 1U);
}

/* find: empty needle, needle too long, match at the last offset, overlap. */
static void test_find(void)
{
    static const t_u8 xxab[4] = { 0x78U, 0x78U, 0x61U, 0x62U };
    static const t_u8 aaab[4] = { 0x61U, 0x61U, 0x61U, 0x62U };
    static const t_u8 aab[3] = { 0x61U, 0x61U, 0x62U };
    static const t_u8 abc[3] = { 0x61U, 0x62U, 0x63U };
    static const t_u8 ab[2] = { 0x61U, 0x62U };
    t_bytes_t z;
    t_u32 p = 0U;

    z.ptr = NULL;
    z.len = 0U;
    /* An empty needle is found at 0. */
    status_is("fd_e0", t_str_find(mk_view(aaab, 4U), z, &p), T_STR_OK);
    u32_is("fd_e0v", p, 0U);
    status_is("fd_ez", t_str_find(mk_view(abc, 0U), z, &p), T_STR_OK);
    u32_is("fd_ezv", p, 0U);
    /* A needle longer than the hay is not found. */
    p = 5U;
    status_is("fd_long", t_str_find(mk_view(ab, 2U), mk_view(abc, 3U), &p), T_STR_NOT_FOUND);
    u32_is("fd_lngv", p, 5U);
    /* A match at the last possible offset. */
    status_is("fd_last", t_str_find(mk_view(xxab, 4U), mk_view(ab, 2U), &p), T_STR_OK);
    u32_is("fd_lstv", p, 2U);
    /* "aab" in "aaab" is found at 1: occurrences may overlap. */
    status_is("fd_ovl", t_str_find(mk_view(aaab, 4U), mk_view(aab, 3U), &p), T_STR_OK);
    u32_is("fd_ovlv", p, 1U);
    /* The whole hay is the needle. */
    status_is("fd_same", t_str_find(mk_view(abc, 3U), mk_view(abc, 3U), &p), T_STR_OK);
    u32_is("fd_samv", p, 0U);
    p = 5U;
    status_is("fd_nf", t_str_find(mk_view(aaab, 4U), mk_view(abc, 3U), &p), T_STR_NOT_FOUND);
    u32_is("fd_nfv", p, 5U);
}

/* starts_with and ends_with: exact, shorter, empty and longer affixes. */
static void test_affix(void)
{
    static const t_u8 abc[3] = { 0x61U, 0x62U, 0x63U };
    static const t_u8 ab[2] = { 0x61U, 0x62U };
    static const t_u8 bc[2] = { 0x62U, 0x63U };
    static const t_u8 abcd[4] = { 0x61U, 0x62U, 0x63U, 0x64U };
    t_bytes_t z;
    t_bool yes = T_FALSE;

    z.ptr = NULL;
    z.len = 0U;
    status_is("af_sp", t_str_starts_with(mk_view(abc, 3U), mk_view(ab, 2U), &yes), T_STR_OK);
    bool_is("af_spv", yes, 1U);
    status_is("af_se", t_str_starts_with(mk_view(abc, 3U), mk_view(abc, 3U), &yes), T_STR_OK);
    bool_is("af_sev", yes, 1U);
    status_is("af_sz", t_str_starts_with(mk_view(abc, 3U), z, &yes), T_STR_OK);
    bool_is("af_szv", yes, 1U);
    status_is("af_sl", t_str_starts_with(mk_view(abc, 3U), mk_view(abcd, 4U), &yes), T_STR_OK);
    bool_is("af_slv", yes, 0U);
    status_is("af_sb", t_str_starts_with(mk_view(abc, 3U), mk_view(bc, 2U), &yes), T_STR_OK);
    bool_is("af_sbv", yes, 0U);
    status_is("af_ep", t_str_ends_with(mk_view(abc, 3U), mk_view(bc, 2U), &yes), T_STR_OK);
    bool_is("af_epv", yes, 1U);
    status_is("af_ee", t_str_ends_with(mk_view(abc, 3U), mk_view(abc, 3U), &yes), T_STR_OK);
    bool_is("af_eev", yes, 1U);
    status_is("af_ez", t_str_ends_with(mk_view(abc, 3U), z, &yes), T_STR_OK);
    bool_is("af_ezv", yes, 1U);
    status_is("af_el", t_str_ends_with(mk_view(abc, 3U), mk_view(abcd, 4U), &yes), T_STR_OK);
    bool_is("af_elv", yes, 0U);
    status_is("af_eb", t_str_ends_with(mk_view(abc, 3U), mk_view(ab, 2U), &yes), T_STR_OK);
    bool_is("af_ebv", yes, 0U);
}

/* trim: both ends, all space, no space, every white-space byte, 0x00/0xA0. */
static void test_trim(void)
{
    static const t_u8 pad[6] = { 0x20U, 0x20U, 0x61U, 0x62U, 0x20U, 0x20U };
    static const t_u8 allsp[5] = { 0x20U, 0x20U, 0x20U, 0x20U, 0x20U };
    static const t_u8 plain[3] = { 0x61U, 0x62U, 0x63U };
    static const t_u8 ws[7] = { 0x0BU, 0x0CU, 0x0DU, 0x09U, 0x0AU, 0x78U, 0x20U };
    static const t_u8 odd[3] = { 0x00U, 0x61U, 0xA0U };
    t_bytes_t r;

    status_is("tr_both", t_str_trim(mk_view(pad, 6U), &r), T_STR_OK);
    t_emit_u32("tr_blen", r.len);
    t_assert(at_offset(pad, r.ptr, 2U));
    t_assert((r.len == 2U) ? T_TRUE : T_FALSE);
    t_assert((r.ptr[0] == 0x61U) ? T_TRUE : T_FALSE);
    t_assert((r.ptr[1] == 0x62U) ? T_TRUE : T_FALSE);
    /* An all-space view trims to an empty view at the input's ptr. */
    status_is("tr_all", t_str_trim(mk_view(allsp, 5U), &r), T_STR_OK);
    t_emit_u32("tr_alen", r.len);
    t_assert(at_offset(allsp, r.ptr, 0U));
    t_assert((r.len == 0U) ? T_TRUE : T_FALSE);
    /* A view with no white space is unchanged, at the same address. */
    status_is("tr_none", t_str_trim(mk_view(plain, 3U), &r), T_STR_OK);
    t_emit_u32("tr_nlen", r.len);
    t_assert(at_offset(plain, r.ptr, 0U));
    t_assert((r.len == 3U) ? T_TRUE : T_FALSE);
    /* \v \f \r \t \n are all trimmed from the front, the trailing space too. */
    status_is("tr_ws", t_str_trim(mk_view(ws, 7U), &r), T_STR_OK);
    t_emit_u32("tr_wlen", r.len);
    t_assert(at_offset(ws, r.ptr, 5U));
    t_assert((r.len == 1U) ? T_TRUE : T_FALSE);
    t_assert((r.ptr[0] == 0x78U) ? T_TRUE : T_FALSE);
    /* 0x00 and 0xA0 are not white space. */
    status_is("tr_odd", t_str_trim(mk_view(odd, 3U), &r), T_STR_OK);
    t_emit_u32("tr_olen", r.len);
    t_assert(at_offset(odd, r.ptr, 0U));
    t_assert((r.len == 3U) ? T_TRUE : T_FALSE);
}

/* split: pieces, empty pieces, END twice, piece addresses, rejoined input. */
static void test_split(void)
{
    static const t_u8 ab_buf[4] = { 0x61U, 0x2CU, 0x2CU, 0x62U };
    static const t_u8 a_c[2] = { 0x61U, 0x2CU };
    static const t_u8 comma[1] = { 0x2CU };
    static t_u8 joined[16];
    t_str_split_t sp;
    t_bytes_t piece;
    t_bool same = T_FALSE;
    t_u32 at = 0U;

    /* "a,,b" gives "a", "" and "b"; the pieces rejoin to the input. */
    status_is("sp_ini", t_str_split_init(&sp, mk_view(ab_buf, 4U), 0x2CU), T_STR_OK);
    status_is("sp_p1", t_str_split_next(&sp, &piece), T_STR_OK);
    t_emit_u32("sp_l1", piece.len);
    t_assert(at_offset(ab_buf, piece.ptr, 0U));
    t_assert((piece.len == 1U) ? T_TRUE : T_FALSE);
    put_bytes(joined, &at, piece);
    joined[at] = 0x2CU;
    at = at + 1U;
    status_is("sp_p2", t_str_split_next(&sp, &piece), T_STR_OK);
    t_emit_u32("sp_l2", piece.len);
    t_assert(at_offset(ab_buf, piece.ptr, 2U));
    t_assert((piece.len == 0U) ? T_TRUE : T_FALSE);
    put_bytes(joined, &at, piece);
    joined[at] = 0x2CU;
    at = at + 1U;
    status_is("sp_p3", t_str_split_next(&sp, &piece), T_STR_OK);
    t_emit_u32("sp_l3", piece.len);
    t_assert(at_offset(ab_buf, piece.ptr, 3U));
    t_assert((piece.len == 1U) ? T_TRUE : T_FALSE);
    put_bytes(joined, &at, piece);
    u32_is("sp_jlen", at, 4U);
    status_is("sp_jst", t_str_eq(mk_view(joined, at), mk_view(ab_buf, 4U), &same), T_STR_OK);
    bool_is("sp_join", same, 1U);
    status_is("sp_e1", t_str_split_next(&sp, &piece), T_STR_END);
    status_is("sp_e2", t_str_split_next(&sp, &piece), T_STR_END);
    /* "" gives exactly one empty piece. */
    status_is("sp_i0", t_str_split_init(&sp, mk_view(ab_buf, 0U), 0x2CU), T_STR_OK);
    status_is("sp_z1", t_str_split_next(&sp, &piece), T_STR_OK);
    t_emit_u32("sp_zl", piece.len);
    t_assert(at_offset(ab_buf, piece.ptr, 0U));
    t_assert((piece.len == 0U) ? T_TRUE : T_FALSE);
    status_is("sp_z2", t_str_split_next(&sp, &piece), T_STR_END);
    /* "a," gives "a" and one empty piece at the end of the input. */
    status_is("sp_i2", t_str_split_init(&sp, mk_view(a_c, 2U), 0x2CU), T_STR_OK);
    status_is("sp_a1", t_str_split_next(&sp, &piece), T_STR_OK);
    t_emit_u32("sp_al1", piece.len);
    t_assert(at_offset(a_c, piece.ptr, 0U));
    t_assert((piece.len == 1U) ? T_TRUE : T_FALSE);
    status_is("sp_a2", t_str_split_next(&sp, &piece), T_STR_OK);
    t_emit_u32("sp_al2", piece.len);
    t_assert(at_offset(a_c, piece.ptr, 0U));
    t_assert((piece.len == 0U) ? T_TRUE : T_FALSE);
    status_is("sp_a3", t_str_split_next(&sp, &piece), T_STR_END);
    /* "," gives two empty pieces. */
    status_is("sp_i3", t_str_split_init(&sp, mk_view(comma, 1U), 0x2CU), T_STR_OK);
    status_is("sp_c1", t_str_split_next(&sp, &piece), T_STR_OK);
    t_emit_u32("sp_cl1", piece.len);
    t_assert(at_offset(comma, piece.ptr, 0U));
    t_assert((piece.len == 0U) ? T_TRUE : T_FALSE);
    status_is("sp_c2", t_str_split_next(&sp, &piece), T_STR_OK);
    t_emit_u32("sp_cl2", piece.len);
    t_assert(at_offset(comma, piece.ptr, 0U));
    t_assert((piece.len == 0U) ? T_TRUE : T_FALSE);
    status_is("sp_c3", t_str_split_next(&sp, &piece), T_STR_END);
}

/* cursor basics: init, remaining, pos, peek, skip, reads at the end. */
static void test_cur_basics(void)
{
    static const t_u8 buf[4] = { 0x10U, 0x20U, 0x30U, 0x40U };
    t_str_cursor_t c;
    t_u32 n = 0U;
    t_u8 b = 0U;

    status_is("cu_ini", t_str_cur_init(&c, mk_view(buf, 4U)), T_STR_OK);
    status_is("cu_rem", t_str_cur_remaining(&c, &n), T_STR_OK);
    u32_is("cu_remv", n, 4U);
    status_is("cu_pos0", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("cu_pos0v", n, 0U);
    status_is("cu_pk0", t_str_cur_peek_u8(&c, &b), T_STR_OK);
    t_emit_u32("cu_b0", (t_u32)b);
    t_assert((b == 0x10U) ? T_TRUE : T_FALSE);
    /* peek does not consume. */
    status_is("cu_pos1", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("cu_pos1v", n, 0U);
    status_is("cu_rd1", t_str_cur_read_u8(&c, &b), T_STR_OK);
    t_emit_u32("cu_b1", (t_u32)b);
    t_assert((b == 0x10U) ? T_TRUE : T_FALSE);
    status_is("cu_sk2", t_str_cur_skip(&c, 2U), T_STR_OK);
    status_is("cu_pos3", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("cu_pos3v", n, 3U);
    status_is("cu_rem1", t_str_cur_remaining(&c, &n), T_STR_OK);
    u32_is("cu_rem1v", n, 1U);
    /* Skipping past the end is RANGE and moves nothing. */
    status_is("cu_skb", t_str_cur_skip(&c, 2U), T_STR_RANGE);
    status_is("cu_pos4", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("cu_pos4v", n, 3U);
    status_is("cu_rd4", t_str_cur_read_u8(&c, &b), T_STR_OK);
    t_emit_u32("cu_b4", (t_u32)b);
    t_assert((b == 0x40U) ? T_TRUE : T_FALSE);
    /* At the end nothing can be read or peeked, but skip 0 still works. */
    status_is("cu_rdx", t_str_cur_read_u8(&c, &b), T_STR_RANGE);
    t_emit_u32("cu_bx", (t_u32)b);
    t_assert((b == 0x40U) ? T_TRUE : T_FALSE);
    status_is("cu_pkx", t_str_cur_peek_u8(&c, &b), T_STR_RANGE);
    t_emit_u32("cu_bpx", (t_u32)b);
    t_assert((b == 0x40U) ? T_TRUE : T_FALSE);
    status_is("cu_sk0", t_str_cur_skip(&c, 0U), T_STR_OK);
    status_is("cu_remz", t_str_cur_remaining(&c, &n), T_STR_OK);
    u32_is("cu_remzv", n, 0U);
}

/* cursor wire reads: endian-exact values and short reads that move nothing. */
static void test_cur_wire(void)
{
    static const t_u8 buf[4] = { 0x01U, 0x02U, 0x03U, 0x04U };
    t_str_cursor_t c;
    t_u16 w16 = 0U;
    t_u32 w32 = 0U;
    t_u32 n = 0U;

    status_is("wr_i16", t_str_cur_init(&c, mk_view(buf, 4U)), T_STR_OK);
    status_is("wr_le2", t_str_cur_read_le16(&c, &w16), T_STR_OK);
    u32_is("wr_le2v", (t_u32)w16, 0x0201U);
    status_is("wr_be2", t_str_cur_read_be16(&c, &w16), T_STR_OK);
    u32_is("wr_be2v", (t_u32)w16, 0x0304U);
    status_is("wr_i32", t_str_cur_init(&c, mk_view(buf, 4U)), T_STR_OK);
    status_is("wr_le4", t_str_cur_read_le32(&c, &w32), T_STR_OK);
    u32_is("wr_le4v", w32, 0x04030201U);
    status_is("wr_ib4", t_str_cur_init(&c, mk_view(buf, 4U)), T_STR_OK);
    status_is("wr_be4", t_str_cur_read_be32(&c, &w32), T_STR_OK);
    u32_is("wr_be4v", w32, 0x01020304U);
    /* A 4-byte read with 3 left is RANGE: pos and *out are untouched. */
    status_is("wr_ir", t_str_cur_init(&c, mk_view(buf, 4U)), T_STR_OK);
    status_is("wr_sk1", t_str_cur_skip(&c, 1U), T_STR_OK);
    w32 = 0xDEADBEEFU;
    status_is("wr_lr", t_str_cur_read_le32(&c, &w32), T_STR_RANGE);
    u32_is("wr_lrv", w32, 0xDEADBEEFU);
    status_is("wr_pos", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("wr_posv", n, 1U);
    /* A 2-byte read with 1 left is RANGE as well. */
    status_is("wr_i3", t_str_cur_init(&c, mk_view(buf, 3U)), T_STR_OK);
    status_is("wr_sk2", t_str_cur_skip(&c, 2U), T_STR_OK);
    w16 = 0xBEEFU;
    status_is("wr_br", t_str_cur_read_be16(&c, &w16), T_STR_RANGE);
    u32_is("wr_brv", (t_u32)w16, 0xBEEFU);
    status_is("wr_pos2", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("wr_pos2v", n, 2U);
}

/* cursor read_bytes: zero-copy views into the buffer, n == 0 and RANGE. */
static void test_cur_bytes(void)
{
    static const t_u8 buf[5] = { 0x11U, 0x22U, 0x33U, 0x44U, 0x55U };
    t_str_cursor_t c;
    t_bytes_t r;
    t_u32 n = 0U;

    status_is("rb_ini", t_str_cur_init(&c, mk_view(buf, 5U)), T_STR_OK);
    status_is("rb_sk1", t_str_cur_skip(&c, 1U), T_STR_OK);
    status_is("rb_g3", t_str_cur_read_bytes(&c, 3U, &r), T_STR_OK);
    t_emit_u32("rb_l3", r.len);
    /* No copy: the view points into the cursor's own buffer. */
    t_assert(at_offset(buf, r.ptr, 1U));
    t_assert((r.len == 3U) ? T_TRUE : T_FALSE);
    t_assert((r.ptr[0] == 0x22U) ? T_TRUE : T_FALSE);
    t_assert((r.ptr[2] == 0x44U) ? T_TRUE : T_FALSE);
    status_is("rb_ps4", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("rb_ps4v", n, 4U);
    /* n == 0 gives an empty view at the current offset and advances nothing. */
    status_is("rb_z0", t_str_cur_read_bytes(&c, 0U, &r), T_STR_OK);
    t_emit_u32("rb_l0", r.len);
    t_assert(at_offset(buf, r.ptr, 4U));
    t_assert((r.len == 0U) ? T_TRUE : T_FALSE);
    status_is("rb_pz0", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("rb_pz0v", n, 4U);
    /* More bytes than are left is RANGE: pos and *out are untouched. */
    r.ptr = NULL;
    r.len = 88U;
    status_is("rb_g9", t_str_cur_read_bytes(&c, 2U, &r), T_STR_RANGE);
    t_emit_u32("rb_l9", r.len);
    t_assert((r.ptr == NULL) ? T_TRUE : T_FALSE);
    t_assert((r.len == 88U) ? T_TRUE : T_FALSE);
    status_is("rb_p9", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("rb_p9v", n, 4U);
    /* Exactly the rest. */
    status_is("rb_g1", t_str_cur_read_bytes(&c, 1U, &r), T_STR_OK);
    t_assert(at_offset(buf, r.ptr, 4U));
    t_assert((r.len == 1U) ? T_TRUE : T_FALSE);
    /* n == 0 at the very end points at the input's ptr. */
    status_is("rb_z1", t_str_cur_read_bytes(&c, 0U, &r), T_STR_OK);
    t_emit_u32("rb_l1", r.len);
    t_assert(at_offset(buf, r.ptr, 0U));
    t_assert((r.len == 0U) ? T_TRUE : T_FALSE);
}

/* A binary record stream: u8 tag, le16 length, then length payload bytes. */
static void test_records(void)
{
    static t_u8 rec[16];
    static const t_u8 tag[3] = { 0x01U, 0x02U, 0x03U };
    static const t_u16 rlen[3] = { 2U, 0U, 3U };
    static const t_u32 roff[3] = { 3U, 8U, 11U };
    t_str_cursor_t c;
    t_bytes_t pl;
    t_u16 len = 0U;
    t_u8 t = 0U;
    t_u32 n = 0U;
    t_u32 i = 0U;

    /* Record 1: tag 1, length 2, payload AA BB. Record 2: tag 2, length 0. */
    rec[0] = 0x01U;
    t_le16_write(&rec[1], (t_u16)2U);
    rec[3] = 0xAAU;
    rec[4] = 0xBBU;
    rec[5] = 0x02U;
    t_le16_write(&rec[6], (t_u16)0U);
    /* Record 3: tag 3, length 3, payload 10 20 30 (rec[11 .. 13]). */
    rec[8] = 0x03U;
    t_le16_write(&rec[9], (t_u16)3U);
    rec[11] = 0x10U;
    rec[12] = 0x20U;
    rec[13] = 0x30U;
    status_is("rc_ini", t_str_cur_init(&c, mk_view(rec, 14U)), T_STR_OK);
    for (i = 0U; i < 3U; ++i) {
        status_is("rc_tag", t_str_cur_read_u8(&c, &t), T_STR_OK);
        u32_is("rc_tagv", (t_u32)t, (t_u32)tag[i]);
        status_is("rc_len", t_str_cur_read_le16(&c, &len), T_STR_OK);
        u32_is("rc_lenv", (t_u32)len, (t_u32)rlen[i]);
        status_is("rc_pay", t_str_cur_read_bytes(&c, (t_u32)len, &pl), T_STR_OK);
        t_emit_u32("rc_payl", pl.len);
        t_assert(at_offset(rec, pl.ptr, roff[i]));
        t_assert((pl.len == (t_u32)rlen[i]) ? T_TRUE : T_FALSE);
    }
    status_is("rc_rem", t_str_cur_remaining(&c, &n), T_STR_OK);
    u32_is("rc_remv", n, 0U);
    status_is("rc_end", t_str_cur_read_u8(&c, &t), T_STR_RANGE);
    /* A truncated last record: the payload read fails and moves nothing. */
    status_is("rc_tr", t_str_cur_init(&c, mk_view(rec, 13U)), T_STR_OK);
    status_is("rc_sk8", t_str_cur_skip(&c, 8U), T_STR_OK);
    status_is("rc_tg3", t_str_cur_read_u8(&c, &t), T_STR_OK);
    u32_is("rc_tg3v", (t_u32)t, 0x03U);
    status_is("rc_ln3", t_str_cur_read_le16(&c, &len), T_STR_OK);
    u32_is("rc_ln3v", (t_u32)len, 3U);
    status_is("rc_trr", t_str_cur_read_bytes(&c, (t_u32)len, &pl), T_STR_RANGE);
    status_is("rc_trp", t_str_cur_pos(&c, &n), T_STR_OK);
    u32_is("rc_trpv", n, 11U);
    status_is("rc_trm", t_str_cur_remaining(&c, &n), T_STR_OK);
    u32_is("rc_trmv", n, 2U);
}

/* Every entry point refuses a NULL out pointer and the invalid view {NULL, 3}. */
static void test_bad_args(void)
{
    static const t_u8 buf[3] = { 0x61U, 0x62U, 0x63U };
    t_bytes_t bad;
    t_bytes_t out;
    t_bytes_t good;
    t_str_split_t sp;
    t_str_cursor_t c;
    t_bool yes = T_FALSE;
    t_u8 b = 0U;
    t_u16 w16 = 0U;
    t_u32 w32 = 0U;
    t_u32 p = 0U;
    t_i32 r = 0;

    bad.ptr = NULL;
    bad.len = 3U;
    good = mk_view(buf, 3U);
    out.ptr = NULL;
    out.len = 0U;
    /* view and from_cstr. */
    status_is("er_vwo", t_str_view(buf, 3U, NULL), T_STR_ERR_ARG);
    status_is("er_csn", t_str_from_cstr(NULL, 3U, &out), T_STR_ERR_ARG);
    status_is("er_cs0", t_str_from_cstr(NULL, 0U, &out), T_STR_ERR_ARG);
    status_is("er_cso", t_str_from_cstr("abc", 3U, NULL), T_STR_ERR_ARG);
    status_is("er_csno", t_str_from_cstr(NULL, 3U, NULL), T_STR_ERR_ARG);
    t_emit_u32("er_csl", out.len);
    t_assert((out.len == 0U) ? T_TRUE : T_FALSE);
    /* slice, eq, cmp. */
    status_is("er_slb", t_str_slice(bad, 0U, 1U, &out), T_STR_ERR_ARG);
    status_is("er_slo", t_str_slice(good, 0U, 1U, NULL), T_STR_ERR_ARG);
    status_is("er_eqb", t_str_eq(bad, good, &yes), T_STR_ERR_ARG);
    status_is("er_eqn", t_str_eq(good, bad, &yes), T_STR_ERR_ARG);
    status_is("er_eqo", t_str_eq(good, good, NULL), T_STR_ERR_ARG);
    status_is("er_cmb", t_str_cmp(bad, good, &r), T_STR_ERR_ARG);
    status_is("er_cmn", t_str_cmp(good, bad, &r), T_STR_ERR_ARG);
    status_is("er_cmo", t_str_cmp(good, good, NULL), T_STR_ERR_ARG);
    /* find_byte and find. */
    status_is("er_fbb", t_str_find_byte(bad, 0x61U, &p), T_STR_ERR_ARG);
    status_is("er_fbo", t_str_find_byte(good, 0x61U, NULL), T_STR_ERR_ARG);
    status_is("er_fdb", t_str_find(bad, good, &p), T_STR_ERR_ARG);
    status_is("er_fdn", t_str_find(good, bad, &p), T_STR_ERR_ARG);
    status_is("er_fdo", t_str_find(good, good, NULL), T_STR_ERR_ARG);
    /* starts_with and ends_with. */
    status_is("er_swb", t_str_starts_with(bad, good, &yes), T_STR_ERR_ARG);
    status_is("er_swn", t_str_starts_with(good, bad, &yes), T_STR_ERR_ARG);
    status_is("er_swo", t_str_starts_with(good, good, NULL), T_STR_ERR_ARG);
    status_is("er_ewb", t_str_ends_with(bad, good, &yes), T_STR_ERR_ARG);
    status_is("er_ewn", t_str_ends_with(good, bad, &yes), T_STR_ERR_ARG);
    status_is("er_ewo", t_str_ends_with(good, good, NULL), T_STR_ERR_ARG);
    /* trim. */
    status_is("er_trb", t_str_trim(bad, &out), T_STR_ERR_ARG);
    status_is("er_tro", t_str_trim(good, NULL), T_STR_ERR_ARG);
    t_emit_u32("er_outl", out.len);
    t_assert((out.ptr == NULL) ? T_TRUE : T_FALSE);
    t_assert((out.len == 0U) ? T_TRUE : T_FALSE);
    /* splitter. */
    status_is("er_spn", t_str_split_init(NULL, good, 0x2CU), T_STR_ERR_ARG);
    status_is("er_spb", t_str_split_init(&sp, bad, 0x2CU), T_STR_ERR_ARG);
    status_is("er_ini", t_str_split_init(&sp, good, 0x2CU), T_STR_OK);
    status_is("er_sno", t_str_split_next(&sp, NULL), T_STR_ERR_ARG);
    status_is("er_sns", t_str_split_next(NULL, &out), T_STR_ERR_ARG);
    sp.src = bad;
    sp.pos = 0U;
    sp.delim = 0x2CU;
    sp.done = T_FALSE;
    status_is("er_snb", t_str_split_next(&sp, &out), T_STR_ERR_ARG);
    /* cursor. */
    status_is("er_cin", t_str_cur_init(NULL, good), T_STR_ERR_ARG);
    status_is("er_cib", t_str_cur_init(&c, bad), T_STR_ERR_ARG);
    status_is("er_cst", t_str_cur_init(&c, good), T_STR_OK);
    status_is("er_rmn", t_str_cur_remaining(NULL, &p), T_STR_ERR_ARG);
    status_is("er_rmo", t_str_cur_remaining(&c, NULL), T_STR_ERR_ARG);
    status_is("er_psn", t_str_cur_pos(NULL, &p), T_STR_ERR_ARG);
    status_is("er_pso", t_str_cur_pos(&c, NULL), T_STR_ERR_ARG);
    status_is("er_pkn", t_str_cur_peek_u8(NULL, &b), T_STR_ERR_ARG);
    status_is("er_pko", t_str_cur_peek_u8(&c, NULL), T_STR_ERR_ARG);
    status_is("er_skn", t_str_cur_skip(NULL, 1U), T_STR_ERR_ARG);
    status_is("er_rdn", t_str_cur_read_u8(NULL, &b), T_STR_ERR_ARG);
    status_is("er_rdo", t_str_cur_read_u8(&c, NULL), T_STR_ERR_ARG);
    status_is("er_l1n", t_str_cur_read_le16(NULL, &w16), T_STR_ERR_ARG);
    status_is("er_l1o", t_str_cur_read_le16(&c, NULL), T_STR_ERR_ARG);
    status_is("er_l2n", t_str_cur_read_le32(NULL, &w32), T_STR_ERR_ARG);
    status_is("er_l2o", t_str_cur_read_le32(&c, NULL), T_STR_ERR_ARG);
    status_is("er_b1n", t_str_cur_read_be16(NULL, &w16), T_STR_ERR_ARG);
    status_is("er_b1o", t_str_cur_read_be16(&c, NULL), T_STR_ERR_ARG);
    status_is("er_b2n", t_str_cur_read_be32(NULL, &w32), T_STR_ERR_ARG);
    status_is("er_b2o", t_str_cur_read_be32(&c, NULL), T_STR_ERR_ARG);
    status_is("er_rbn", t_str_cur_read_bytes(NULL, 1U, &out), T_STR_ERR_ARG);
    status_is("er_rbo", t_str_cur_read_bytes(&c, 1U, NULL), T_STR_ERR_ARG);
    /* A cursor whose source view is invalid, or whose pos is past len. */
    c.src = bad;
    c.pos = 0U;
    status_is("er_crs", t_str_cur_remaining(&c, &p), T_STR_ERR_ARG);
    c.src = good;
    c.pos = 4U;
    status_is("er_cps", t_str_cur_remaining(&c, &p), T_STR_ERR_ARG);
    status_is("er_crd", t_str_cur_read_u8(&c, &b), T_STR_ERR_ARG);
    /* Nothing above changed the good view or the surviving cursor state. */
    c.src = good;
    c.pos = 0U;
    status_is("er_pos", t_str_cur_pos(&c, &p), T_STR_OK);
    u32_is("er_posv", p, 0U);
    t_emit_u32("er_by", (t_u32)b);
    t_assert((b == 0U) ? T_TRUE : T_FALSE);
}

/* parse_u32: boundaries in bases 10, 16, 2 and 8; every failure status. */
static void test_parse_u32(void)
{
    u32_parse_is("p4_zero", "0", 10U, T_STR_OK, 0U);
    u32_parse_is("p4_lead", "00012", 10U, T_STR_OK, 12U);
    u32_parse_is("p4_max", "4294967295", 10U, T_STR_OK, 0xFFFFFFFFUL);
    u32_parse_is("p4_max1", "4294967296", 10U, T_STR_OVERFLOW, 0U);
    u32_parse_is("p4_dmx0", "4294967300", 10U, T_STR_OVERFLOW, 0U);
    u32_parse_is("p4_long", "42949672950", 10U, T_STR_OVERFLOW, 0U);
    u32_parse_is("p4_ovt", "99999999999x", 10U, T_STR_OVERFLOW, 0U);
    u32_parse_is("p4_hmax", "ffffffff", 16U, T_STR_OK, 0xFFFFFFFFUL);
    u32_parse_is("p4_hupr", "FFFFFFFF", 16U, T_STR_OK, 0xFFFFFFFFUL);
    u32_parse_is("p4_hmix", "DeadBeef", 16U, T_STR_OK, 0xDEADBEEFUL);
    u32_parse_is("p4_hmx1", "100000000", 16U, T_STR_OVERFLOW, 0U);
    u32_parse_is("p4_bmax", "11111111111111111111111111111111", 2U, T_STR_OK, 0xFFFFFFFFUL);
    u32_parse_is("p4_bmx1", "100000000000000000000000000000000", 2U, T_STR_OVERFLOW, 0U);
    u32_parse_is("p4_oct", "777", 8U, T_STR_OK, 511U);
    u32_parse_is("p4_o8", "8", 8U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_b2", "102", 2U, T_STR_TRAILING, 0U);
    u32_parse_is("p4_9b9", "9", 9U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_ab10", "a", 10U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_emp", "", 10U, T_STR_EMPTY, 0U);
    u32_parse_is("p4_neg0", "-0", 10U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_plus", "+1", 10U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_sp", " 1", 10U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_trl", "12x", 10U, T_STR_TRAILING, 0U);
    u32_parse_is("p4_trsp", "1 ", 10U, T_STR_TRAILING, 0U);
    u32_parse_is("p4_0x", "0x10", 16U, T_STR_TRAILING, 0U);
    /* The bytes just outside each digit range. */
    u32_parse_is("p4_slsh", "/", 16U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_coln", ":", 16U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_at", "@", 16U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_G", "G", 16U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_bq", "`", 16U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_g", "g", 16U, T_STR_BAD_DIGIT, 0U);
    u32_parse_is("p4_fF", "fF", 16U, T_STR_OK, 255U);
}

/* parse_i32: both ends of the range, -0, and a sign with no digits. */
static void test_parse_i32(void)
{
    i32_parse_is("p5_max", "2147483647", 10U, T_STR_OK, 0x7FFFFFFFL);
    i32_parse_is("p5_max1", "2147483648", 10U, T_STR_OVERFLOW, 0);
    i32_parse_is("p5_min", "-2147483648", 10U, T_STR_OK, (-0x7FFFFFFFL) - 1L);
    i32_parse_is("p5_min1", "-2147483649", 10U, T_STR_OVERFLOW, 0);
    i32_parse_is("p5_u32o", "-4294967296", 10U, T_STR_OVERFLOW, 0);
    i32_parse_is("p5_neg0", "-0", 10U, T_STR_OK, 0);
    i32_parse_is("p5_neg", "-00012", 10U, T_STR_OK, -12);
    i32_parse_is("p5_lead", "00012", 10U, T_STR_OK, 12);
    i32_parse_is("p5_hmax", "7fffffff", 16U, T_STR_OK, 0x7FFFFFFFL);
    i32_parse_is("p5_hmx1", "80000000", 16U, T_STR_OVERFLOW, 0);
    i32_parse_is("p5_hmin", "-80000000", 16U, T_STR_OK, (-0x7FFFFFFFL) - 1L);
    i32_parse_is("p5_hmn1", "-80000001", 16U, T_STR_OVERFLOW, 0);
    i32_parse_is("p5_hneg", "-7fffffff", 16U, T_STR_OK, -0x7FFFFFFFL);
    i32_parse_is("p5_dash", "-", 10U, T_STR_BAD_DIGIT, 0);
    i32_parse_is("p5_dd", "--1", 10U, T_STR_BAD_DIGIT, 0);
    i32_parse_is("p5_plus", "+1", 10U, T_STR_BAD_DIGIT, 0);
    i32_parse_is("p5_emp", "", 10U, T_STR_EMPTY, 0);
    i32_parse_is("p5_trl", "-12a", 10U, T_STR_TRAILING, 0);
    i32_parse_is("p5_ntrl", "-1-", 10U, T_STR_TRAILING, 0);
}

/* parse_u64: the t_u64 maximum in bases 10, 16, 3 and 7, and one past it. */
static void test_parse_u64(void)
{
    u64_parse_is("p6_max", "18446744073709551615", 10U, T_STR_OK, 0xFFFFFFFFUL, 0xFFFFFFFFUL);
    u64_parse_is("p6_max1", "18446744073709551616", 10U, T_STR_OVERFLOW, 0xA5A5A5A5UL,
                 0xA5A5A5A5UL);
    u64_parse_is("p6_dmx0", "18446744073709551620", 10U, T_STR_OVERFLOW, 0xA5A5A5A5UL,
                 0xA5A5A5A5UL);
    u64_parse_is("p6_hmax", "ffffffffffffffff", 16U, T_STR_OK, 0xFFFFFFFFUL, 0xFFFFFFFFUL);
    u64_parse_is("p6_hmx1", "10000000000000000", 16U, T_STR_OVERFLOW, 0xA5A5A5A5UL, 0xA5A5A5A5UL);
    u64_parse_is("p6_32", "4294967296", 10U, T_STR_OK, 0x00000001UL, 0x00000000UL);
    u64_parse_is("p6_mid", "12345678901234567890", 10U, T_STR_OK, 0xAB54A98CUL, 0xEB1F0AD2UL);
    u64_parse_is("p6_3max", "11112220022122120101211020120210210211220", 3U, T_STR_OK,
                 0xFFFFFFFFUL, 0xFFFFFFFFUL);
    u64_parse_is("p6_3mx1", "11112220022122120101211020120210210211221", 3U, T_STR_OVERFLOW,
                 0xA5A5A5A5UL, 0xA5A5A5A5UL);
    u64_parse_is("p6_7max", "45012021522523134134601", 7U, T_STR_OK, 0xFFFFFFFFUL, 0xFFFFFFFFUL);
    u64_parse_is("p6_zero", "00000", 10U, T_STR_OK, 0U, 0U);
    u64_parse_is("p6_lead", "00012", 10U, T_STR_OK, 0U, 12U);
    u64_parse_is("p6_trmx", "18446744073709551615x", 10U, T_STR_TRAILING, 0xA5A5A5A5UL,
                 0xA5A5A5A5UL);
    u64_parse_is("p6_ovt", "18446744073709551616x", 10U, T_STR_OVERFLOW, 0xA5A5A5A5UL,
                 0xA5A5A5A5UL);
    u64_parse_is("p6_trl", "123 ", 10U, T_STR_TRAILING, 0xA5A5A5A5UL, 0xA5A5A5A5UL);
    u64_parse_is("p6_bad", "x1", 10U, T_STR_BAD_DIGIT, 0xA5A5A5A5UL, 0xA5A5A5A5UL);
    u64_parse_is("p6_neg", "-1", 10U, T_STR_BAD_DIGIT, 0xA5A5A5A5UL, 0xA5A5A5A5UL);
    u64_parse_is("p6_emp", "", 10U, T_STR_EMPTY, 0xA5A5A5A5UL, 0xA5A5A5A5UL);
}

/* digit_u32 / digit_u64: one step each side of the limit; bad args write nothing. */
static void test_digit(void)
{
    t_u32 o = 0xA5A5A5A5UL;
    t_u64 w = mk_u64(0xA5A5A5A5UL, 0xA5A5A5A5UL);
    t_bytes_t bad;

    status_is("dg_m5", t_str_digit_u32(429496729UL, 0x35U, 10U, &o), T_STR_OK);
    u32_is("dg_m5v", o, 0xFFFFFFFFUL);
    o = 0xA5A5A5A5UL;
    status_is("dg_m6", t_str_digit_u32(429496729UL, 0x36U, 10U, &o), T_STR_OVERFLOW);
    status_is("dg_q1", t_str_digit_u32(429496730UL, 0x30U, 10U, &o), T_STR_OVERFLOW);
    status_is("dg_hf", t_str_digit_u32(0x0FFFFFFFUL, 0x46U, 16U, &o), T_STR_OK);
    u32_is("dg_hfv", o, 0xFFFFFFFFUL);
    o = 0xA5A5A5A5UL;
    status_is("dg_h0", t_str_digit_u32(0x10000000UL, 0x30U, 16U, &o), T_STR_OVERFLOW);
    status_is("dg_bd", t_str_digit_u32(1U, 0x32U, 2U, &o), T_STR_BAD_DIGIT);
    u32_is("dg_keep", o, 0xA5A5A5A5UL);
    status_is("dg_6m5", t_str_digit_u64(mk_u64(0x19999999UL, 0x99999999UL), 0x35U, 10U, &w),
              T_STR_OK);
    u64_is("dg_6m5v", w, 0xFFFFFFFFUL, 0xFFFFFFFFUL);
    w = mk_u64(0xA5A5A5A5UL, 0xA5A5A5A5UL);
    status_is("dg_6m6", t_str_digit_u64(mk_u64(0x19999999UL, 0x99999999UL), 0x36U, 10U, &w),
              T_STR_OVERFLOW);
    status_is("dg_6q1", t_str_digit_u64(mk_u64(0x19999999UL, 0x9999999AUL), 0x30U, 10U, &w),
              T_STR_OVERFLOW);
    status_is("dg_6hf", t_str_digit_u64(mk_u64(0x0FFFFFFFUL, 0xFFFFFFFFUL), 0x66U, 16U, &w),
              T_STR_OK);
    u64_is("dg_6hfv", w, 0xFFFFFFFFUL, 0xFFFFFFFFUL);
    w = mk_u64(0xA5A5A5A5UL, 0xA5A5A5A5UL);
    status_is("dg_6h0", t_str_digit_u64(mk_u64(0x10000000UL, 0U), 0x30U, 16U, &w), T_STR_OVERFLOW);
    status_is("dg_6bd", t_str_digit_u64(mk_u64(0U, 1U), 0x67U, 16U, &w), T_STR_BAD_DIGIT);
    u64_is("dg_6kp", w, 0xA5A5A5A5UL, 0xA5A5A5A5UL);
    /* A carry from the low half into the high half. */
    status_is("dg_6cy", t_str_digit_u64(mk_u64(0U, 0xFFFFFFFFUL), 0x39U, 10U, &w), T_STR_OK);
    u64_is("dg_6cyv", w, 9U, 0xFFFFFFFFUL);
    /* Bad base, NULL out and an invalid view are ERR_ARG and write nothing. */
    bad.ptr = NULL;
    bad.len = 2U;
    o = 0xA5A5A5A5UL;
    status_is("dg_b1", t_str_digit_u32(1U, 0x30U, 1U, &o), T_STR_ERR_ARG);
    status_is("dg_b17", t_str_digit_u32(1U, 0x30U, 17U, &o), T_STR_ERR_ARG);
    status_is("dg_bn", t_str_digit_u32(1U, 0x30U, 10U, NULL), T_STR_ERR_ARG);
    status_is("dg_6b0", t_str_digit_u64(w, 0x30U, 0U, &w), T_STR_ERR_ARG);
    status_is("dg_6bn", t_str_digit_u64(w, 0x30U, 10U, NULL), T_STR_ERR_ARG);
    status_is("pa_4b1", t_str_parse_u32(cv("1"), 1U, &o), T_STR_ERR_ARG);
    status_is("pa_4b17", t_str_parse_u32(cv("1"), 17U, &o), T_STR_ERR_ARG);
    status_is("pa_4n", t_str_parse_u32(cv("1"), 10U, NULL), T_STR_ERR_ARG);
    status_is("pa_4v", t_str_parse_u32(bad, 10U, &o), T_STR_ERR_ARG);
    u32_is("pa_4keep", o, 0xA5A5A5A5UL);
    i32_parse_is("pa_5b1", "1", 1U, T_STR_ERR_ARG, 0);
    status_is("pa_5n", t_str_parse_i32(cv("1"), 10U, NULL), T_STR_ERR_ARG);
    status_is("pa_5v", t_str_parse_i32(bad, 10U, NULL), T_STR_ERR_ARG);
    u64_parse_is("pa_6b17", "1", 17U, T_STR_ERR_ARG, 0xA5A5A5A5UL, 0xA5A5A5A5UL);
    status_is("pa_6n", t_str_parse_u64(cv("1"), 10U, NULL), T_STR_ERR_ARG);
    status_is("pa_6v", t_str_parse_u64(bad, 10U, &w), T_STR_ERR_ARG);
    u64_is("pa_6keep", w, 9U, 0xFFFFFFFFUL);
}

int main(void)
{
    test_view();
    test_from_cstr();
    test_slice();
    test_eq();
    test_cmp();
    test_find_byte();
    test_find();
    test_affix();
    test_trim();
    test_split();
    test_cur_basics();
    test_cur_wire();
    test_cur_bytes();
    test_records();
    test_bad_args();
    test_parse_u32();
    test_parse_i32();
    test_parse_u64();
    test_digit();
    return 0;
}
