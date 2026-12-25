/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb.h"

/*
 * Unit tests for the generated t_sb reference instance (CP 7.11; 2 pages
 * of 16 chars): fixed mode (the NUL after the content, a full buffer,
 * view, corrupt builders); the sticky status (the test_fmt_overflow_sticky.c
 * scenario, repeated here so every lane runs it, and a recorded ERR_ARG
 * that every append kind returns); append_str bounds; copy_out ranges;
 * a source or target inside the builder's own buffer;
 * paged mode across the page boundary and equal to fixed mode; PAGE_FAULT
 * from a foreign frame and from the pin limit; and the strbuilder pattern
 * t_sb replaces. Number formatting itself is tested in core/t_fmt.
 * Builders are automatic, as in test_t_vec.c. Every checked value is also
 * traced so L4-diff-exec compares the lanes.
 */

/* Trace a builder status and require it to equal want. */
static void status_is(const char *tag, t_sb_status_t got, t_u32 want)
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
/*
 * Store v in the object at obj (size bytes, the lane's byte order): no cast
 * may give an enum a value outside its named constants (Rule 10.5), so an
 * out-of-range status is written byte by byte (CP 8.22).
 */
static void raw_store(t_u8 *obj, t_u32 size, t_u32 v)
{
    t_u32 probe = 1U;
    const t_u8 *first = (const t_u8 *)&probe;
    const t_bool little = (first[0] == 1U) ? T_TRUE : T_FALSE;
    t_u32 k;

    t_assert((size > 0U) && (size <= 4U));
    for (k = 0U; k < size; ++k) {
        const t_u32 at = (little == T_TRUE) ? k : ((size - 1U) - k);
        obj[at] = (t_u8)((v >> (8U * k)) & 0xFFU);
    }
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
static void test_fixed_basics(void)
{
    char buf[8];
    t_sb_t sb;
    t_sb_t bad;
    const char *ptr = NULL;
    t_u32 len = 99U;
    char dst[4];

    status_is("b_in0", t_sb_init_fixed(NULL, buf, 8U), 4U);
    status_is("b_in1", t_sb_init_fixed(&sb, NULL, 8U), 4U);
    status_is("b_in2", t_sb_init_fixed(&sb, buf, 0U), 4U);
    status_is("b_in", t_sb_init_fixed(&sb, buf, 8U), 0U);
    u32_is("b_nul0", (buf[0] == '\0') ? 1U : 0U, 1U);
    u32_is("b_cap", t_sb_cap(&sb), 8U);
    status_is("b_s", t_sb_append_str(&sb, "abc"), 0U);
    status_is("b_c", t_sb_append_char(&sb, 'd'), 0U);
    status_is("b_b", t_sb_append_bytes(&sb, "ef", 2U), 0U);
    status_is("b_v", t_sb_view(&sb, &ptr, &len), 0U);
    text_is("b_vt", ptr, len, "abcdef");
    u32_is("b_nul6", (buf[6] == '\0') ? 1U : 0U, 1U);
    status_is("b_b0", t_sb_append_bytes(&sb, NULL, 0U), 0U);
    status_is("b_b2", t_sb_append_bytes(&sb, "gh", 2U), 0U);
    u32_is("b_full", t_sb_len(&sb), 8U);
    status_is("b_v8", t_sb_view(&sb, &ptr, &len), 0U);
    text_is("b_v8t", ptr, len, "abcdefgh");
    status_is("b_ov", t_sb_append_char(&sb, 'i'), 1U);
    status_is("b_st", t_sb_status(&sb), 1U);
    ptr = NULL;
    len = 99U;
    status_is("b_vov", t_sb_view(&sb, &ptr, &len), 1U);
    u32_is("b_vout", ((ptr == NULL) && (len == 99U)) ? 1U : 0U, 1U);
    status_is("b_vnp", t_sb_view(&sb, NULL, &len), 4U);
    status_is("b_vnl", t_sb_view(&sb, &ptr, NULL), 4U);
    u32_is("b_nlen", t_sb_len(NULL), 0U);
    u32_is("b_ncap", t_sb_cap(NULL), 0U);
    status_is("b_nst", t_sb_status(NULL), 4U);
    bad = sb;
    bad.len = bad.cap + 1U;
    u32_is("b_clen", t_sb_len(&bad), 0U);
    status_is("b_cst", t_sb_status(&bad), 4U);
    status_is("b_cap2", t_sb_append_char(&bad, 'x'), 4U);
    status_is("b_ccl", t_sb_clear(&bad), 4U);
    status_is("b_cco", t_sb_copy_out(&bad, 0U, dst, 1U), 4U);
    status_is("b_cvw", t_sb_view(&bad, &ptr, &len), 4U);
    bad = sb;
    raw_store((t_u8 *)&bad.status, (t_u32)sizeof(bad.status), 7U);
    status_is("b_cbs", t_sb_status(&bad), 4U);
    bad = sb;
    bad.buf = NULL;
    status_is("b_cnb", t_sb_status(&bad), 4U);
}
/* Every append kind on a builder whose recorded status is ERR_ARG. */
static void sticky_all_kinds(t_sb_t *sb)
{
    status_is("k_b", t_sb_append_bytes(sb, "x", 1U), 4U);
    status_is("k_s", t_sb_append_str(sb, "x"), 4U);
    status_is("k_s0", t_sb_append_str(sb, NULL), 4U);
    status_is("k_c", t_sb_append_char(sb, 'x'), 4U);
    status_is("k_d", t_sb_append_u32_dec(sb, 1U), 4U);
    status_is("k_h", t_sb_append_u32_hex(sb, 1U, 2U), 4U);
    status_is("k_hw", t_sb_append_u32_hex(sb, 1U, 33U), 4U);
    status_is("k_i", t_sb_append_i32_dec(sb, -1), 4U);
    status_is("k_q", t_sb_append_u64_dec(sb, u64_of(0U, 1U)), 4U);
    status_is("k_x", t_sb_append_u64_hex(sb, u64_of(0U, 1U), 2U), 4U);
    u32_is("k_len", t_sb_len(sb), 0U);
}
static void test_sticky(void)
{
    char store[12];
    char buf[8];
    t_sb_t sb;
    t_u32 k;
    t_u32 guard = 1U;

    for (k = 0U; k < 12U; ++k) {
        store[k] = 'G';
    }
    status_is("y_in", t_sb_init_fixed(&sb, store, 8U), 0U);
    status_is("y_1", t_sb_append_bytes(&sb, "hello", 5U), 0U);
    status_is("y_2", t_sb_append_bytes(&sb, "world", 5U), 1U);
    u32_is("y_len", t_sb_len(&sb), 5U);
    status_is("y_3", t_sb_append_char(&sb, '!'), 1U);
    status_is("y_st", t_sb_status(&sb), 1U);
    u32_is("y_len2", t_sb_len(&sb), 5U);
    text_is("y_txt", store, 5U, "hello");
    u32_is("y_nul", (store[5] == '\0') ? 1U : 0U, 1U);
    for (k = 8U; k < 12U; ++k) {
        guard = (store[k] == 'G') ? guard : 0U;
    }
    u32_is("y_guard", guard, 1U);
    status_is("z_in", t_sb_init_fixed(&sb, buf, 8U), 0U);
    status_is("z_s0", t_sb_append_str(&sb, NULL), 4U);
    sticky_all_kinds(&sb);
    status_is("z_cl", t_sb_clear(&sb), 0U);
    status_is("z_hw", t_sb_append_u32_hex(&sb, 1U, 33U), 4U);
    status_is("z_st", t_sb_status(&sb), 4U);
    status_is("z_b0", t_sb_append_bytes(&sb, NULL, 1U), 4U);
    status_is("z_cl2", t_sb_clear(&sb), 0U);
    status_is("z_st2", t_sb_status(&sb), 0U);
    u32_is("z_len", t_sb_len(&sb), 0U);
    u32_is("z_nul", (buf[0] == '\0') ? 1U : 0U, 1U);
    status_is("z_bn", t_sb_append_bytes(&sb, NULL, 2U), 4U);
    status_is("z_cl3", t_sb_clear(&sb), 0U);
    status_is("z_w33", t_sb_append_u64_hex(&sb, u64_of(0U, 1U), 33U), 4U);
}
static void test_str_bounds(void)
{
    char buf[5];
    t_sb_t sb;

    status_is("t_in", t_sb_init_fixed(&sb, buf, 5U), 0U);
    status_is("t_fit", t_sb_append_str(&sb, "abcde"), 0U);
    u32_is("t_len", t_sb_len(&sb), 5U);
    status_is("t_cl", t_sb_clear(&sb), 0U);
    status_is("t_long", t_sb_append_str(&sb, "abcdef"), 1U);
    u32_is("t_len2", t_sb_len(&sb), 0U);
    status_is("t_cl2", t_sb_clear(&sb), 0U);
    status_is("t_emp", t_sb_append_str(&sb, ""), 0U);
    u32_is("t_len3", t_sb_len(&sb), 0U);
    status_is("t_num", t_sb_append_u32_dec(&sb, 123456U), 1U);
    status_is("t_cl3", t_sb_clear(&sb), 0U);
    status_is("t_neg", t_sb_append_i32_dec(&sb, -1234), 0U);
    status_is("t_v64", t_sb_append_u64_dec(&sb, u64_of(0U, 7U)), 1U);
}
/* CP 9.13m: a 64-bit decimal that fits; until now only refusals ran. */
static void test_u64_text(void)
{
    char buf[24];
    t_sb_t sb;

    status_is("v_in", t_sb_init_fixed(&sb, buf, 24U), 0U);
    status_is("v_dec", t_sb_append_u64_dec(&sb, u64_of(1U, 7U)), 0U);
    text_is("v_txt", buf, t_sb_len(&sb), "4294967303");
}
static void test_copy_out(void)
{
    char buf[8];
    char dst[8];
    t_sb_t sb;

    status_is("o_in", t_sb_init_fixed(&sb, buf, 8U), 0U);
    status_is("o_s", t_sb_append_str(&sb, "hello"), 0U);
    status_is("o_all", t_sb_copy_out(&sb, 0U, dst, 5U), 0U);
    text_is("o_allt", dst, 5U, "hello");
    status_is("o_mid", t_sb_copy_out(&sb, 2U, dst, 3U), 0U);
    text_is("o_midt", dst, 3U, "llo");
    status_is("o_end0", t_sb_copy_out(&sb, 5U, dst, 0U), 0U);
    status_is("o_past", t_sb_copy_out(&sb, 6U, dst, 0U), 3U);
    status_is("o_long", t_sb_copy_out(&sb, 3U, dst, 3U), 3U);
    status_is("o_null", t_sb_copy_out(&sb, 0U, NULL, 1U), 4U);
    status_is("o_null0", t_sb_copy_out(&sb, 0U, NULL, 0U), 0U);
    status_is("o_nsb", t_sb_copy_out(NULL, 0U, dst, 1U), 4U);
}
/*
 * Overlap inside the caller's buffer (size chars, the builder's cap is 8):
 * no text is promised, but nothing past cap or outside dst changes.
 */
static void overlap_on(char *store, t_u32 size)
{
    t_sb_t sb;
    t_u32 k;
    t_u32 same = 1U;

    for (k = 0U; k < size; ++k) {
        store[k] = 'G';
    }
    status_is("l_in", t_sb_init_fixed(&sb, store, 8U), 0U);
    status_is("l_s", t_sb_append_str(&sb, "abcd"), 0U);
    status_is("l_co", t_sb_copy_out(&sb, 0U, &store[1], 4U), 0U);
    for (k = 5U; k < size; ++k) {
        same = (store[k] == 'G') ? same : 0U;
    }
    u32_is("l_cog", ((store[0] == 'a') && (same == 1U)) ? 1U : 0U, 1U);
    u32_is("l_len", t_sb_len(&sb), 4U);
    status_is("l_ap", t_sb_append_bytes(&sb, &store[2], 4U), 0U);
    u32_is("l_len8", t_sb_len(&sb), 8U);
    for (k = 8U; k < size; ++k) {
        same = (store[k] == 'G') ? same : 0U;
    }
    u32_is("l_apg", same, 1U);
}
/* A buffer of exactly cap chars (for the sanitizers) and one with a guard. */
static void test_overlap(void)
{
    char tight[8];
    char wide[12];

    overlap_on(tight, 8U);
    overlap_on(wide, 12U);
}
/* The same appends on any builder: 30 digits, then 42 (32 chars). */
static void fill_32(t_sb_t *sb)
{
    t_u32 k;

    for (k = 0U; k < 3U; ++k) {
        status_is("f_b", t_sb_append_bytes(sb, "0123456789", 10U), 0U);
    }
    status_is("f_d", t_sb_append_u32_dec(sb, 42U), 0U);
    u32_is("f_len", t_sb_len(sb), 32U);
}
static void test_paged(void)
{
    t_page_space_t sp;
    t_page_entry_t table[T_SB_PAGES];
    t_sb_t sb;
    t_sb_t fx;
    char fb[40];
    char a[32];
    char b[32];
    const char *ptr = NULL;
    t_u32 len = 0U;
    t_u32 k;
    t_u32 same = 1U;

    status_is("p_nsp", t_sb_init_paged(&sb, NULL), 4U);
    status_is("p_n", t_sb_init_paged(NULL, NULL), 4U);
    u32_is("p_sp", (t_u32)t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE), 0U);
    status_is("p_in", t_sb_init_paged(&sb, &sp), 0U);
    u32_is("p_cap", t_sb_cap(&sb), 32U);
    status_is("p_fx", t_sb_init_fixed(&fx, fb, 40U), 0U);
    fill_32(&sb);
    fill_32(&fx);
    status_is("p_cross", t_sb_copy_out(&sb, 12U, a, 8U), 0U);
    text_is("p_crosst", a, 8U, "23456789");
    status_is("p_ov", t_sb_append_char(&sb, 'x'), 1U);
    status_is("p_all", t_sb_copy_out(&sb, 0U, a, 32U), 0U);
    status_is("p_fall", t_sb_copy_out(&fx, 0U, b, 32U), 0U);
    for (k = 0U; k < 32U; ++k) {
        same = (a[k] == b[k]) ? same : 0U;
    }
    u32_is("p_same", same, 1U);
    status_is("p_view", t_sb_view(&sb, &ptr, &len), 4U);
    u32_is("p_pins", table[0].pins + table[1].pins, 0U);
    status_is("p_cl", t_sb_clear(&sb), 0U);
    u32_is("p_len", t_sb_len(&sb), 0U);
    status_is("p_st", t_sb_status(&sb), 0U);
    status_is("p_u64", t_sb_append_u64_hex(&sb, u64_of(1U, 2U), 0U), 0U);
    status_is("p_u64r", t_sb_copy_out(&sb, 0U, a, 9U), 0U);
    text_is("p_u64t", a, 9U, "100000002");
}
static void test_page_fault(void)
{
    t_page_space_t sp;
    t_page_entry_t table[T_SB_PAGES + 1];
    t_sb_t sb;
    char dst[16];
    t_u32 frame = 9U;

    u32_is("g_sp", (t_u32)t_page_space_init(&sp, 3U, table, 3U, &T_PAGE_OPS_NONE), 0U);
    u32_is("g_pin", (t_u32)t_page_pin(&sp, 2U, T_FALSE, &frame), 0U);
    u32_is("g_f0", frame, 0U);
    status_is("g_in", t_sb_init_paged(&sb, &sp), 0U);
    u32_is("g_cap", t_sb_cap(&sb), 32U);
    status_is("g_16", t_sb_append_bytes(&sb, "abcdefghijklmnop", 16U), 0U);
    status_is("g_pf", t_sb_append_char(&sb, 'q'), 2U);
    status_is("g_st", t_sb_status(&sb), 2U);
    u32_is("g_len", t_sb_len(&sb), 16U);
    status_is("g_pf2", t_sb_append_char(&sb, 'q'), 2U);
    u32_is("g_pins", table[1].pins, 0U);
    status_is("g_co", t_sb_copy_out(&sb, 0U, dst, 16U), 0U);
    text_is("g_cot", dst, 16U, "abcdefghijklmnop");
    u32_is("g_sp2", (t_u32)t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE), 0U);
    status_is("g_in2", t_sb_init_paged(&sb, &sp), 0U);
    status_is("g_a", t_sb_append_char(&sb, 'a'), 0U);
    table[0].pins = (t_u32)T_PAGE_PIN_MAX;
    status_is("g_lim", t_sb_append_char(&sb, 'b'), 2U);
    status_is("g_colim", t_sb_copy_out(&sb, 0U, dst, 1U), 2U);
    table[0].pins = 0U;
    u32_is("g_len2", t_sb_len(&sb), 1U);
}
static void test_strbuilder_pattern(void)
{
    static const char *const names[3] = { "alpha", "beta", "gamma" };
    const t_u32 ids[3] = { 7U, (t_u32)0xFFFFFFFFUL, 0U };
    const t_i32 deltas[3] = { -3, (t_i32)2147483647L, (t_i32)(-2147483647L - 1L) };
    const t_u32 masks[3] = { 0xBEEFU, 0U, (t_u32)0xFFFFFFFFUL };
    char line[160];
    t_sb_t sb;
    const char *ptr = NULL;
    t_u32 len = 0U;
    t_u32 k;

    status_is("r_in", t_sb_init_fixed(&sb, line, 160U), 0U);
    for (k = 0U; k < 3U; ++k) {
        (void)t_sb_append_str(&sb, "name=");
        (void)t_sb_append_str(&sb, names[k]);
        (void)t_sb_append_str(&sb, ", id=");
        (void)t_sb_append_u32_dec(&sb, ids[k]);
        (void)t_sb_append_str(&sb, ", delta=");
        (void)t_sb_append_i32_dec(&sb, deltas[k]);
        (void)t_sb_append_str(&sb, ", mask=0x");
        (void)t_sb_append_u32_hex(&sb, masks[k], 8U);
        (void)t_sb_append_char(&sb, '\n');
    }
    status_is("r_st", t_sb_status(&sb), 0U);
    status_is("r_v", t_sb_view(&sb, &ptr, &len), 0U);
    text_is("r_txt", ptr, len,
            "name=alpha, id=7, delta=-3, mask=0x0000beef\n"
            "name=beta, id=4294967295, delta=2147483647, mask=0x00000000\n"
            "name=gamma, id=0, delta=-2147483648, mask=0xffffffff\n");
}
int main(void)
{
    test_fixed_basics();
    test_sticky();
    test_str_bounds();
    test_u64_text();
    test_copy_out();
    test_overlap();
    test_paged();
    test_page_fault();
    test_strbuilder_pattern();
    return 0;
}
