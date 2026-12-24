/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool_wide.h"
#include "t_arch_mock.c"

/*
 * Unit tests for t_pool_wide, the instance with handles of two words
 * (CP 9.13k; 2 pages of 16 t_u32 records). The tests of test_t_pool.c with
 * the wide form, and what is its own: every word of a handle counts, all 32
 * bits of it; release refuses the handle of a freed record and leaves the
 * pin that a newer record on the page holds; a slot goes past the 4,095 uses
 * of the packed form and retires at generation 4,294,967,295 (reached
 * through the private field). Pools are automatic, for the reason given in
 * test_t_pool.c. Every checked value is also traced for L4-diff-exec.
 */

/* Trace a status code and require it to equal want. */
static void status_is(const char *tag, t_pool_wide_status_t got, t_u32 want)
{
    t_emit_u32(tag, (t_u32)got);
    t_assert(((t_u32)got == want) ? T_TRUE : T_FALSE);
}

/* Trace a page-space status code and require it to equal want. */
static void page_is(const char *tag, t_page_status_t got, t_u32 want)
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

/* Trace a boolean and require it to equal want. */
static void bool_is(const char *tag, t_bool got, t_bool want)
{
    t_emit_u32(tag, (got == T_TRUE) ? 1U : 0U);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

/* The handle of slot with generation gen. */
static t_pool_wide_handle_t at(t_u32 slot, t_u32 gen)
{
    return t_pool_wide_handle_pack(slot, gen);
}

/* Trace both words of a handle and require them to equal slot and gen. */
static void h_is(const char *tag, t_pool_wide_handle_t got, t_u32 slot, t_u32 gen)
{
    t_emit_u32(tag, got.slot);
    t_emit_u32(tag, got.gen);
    t_assert(((got.slot == slot) && (got.gen == gen)) ? T_TRUE : T_FALSE);
}

/* The number of slots in the reference instance. */
static t_u32 slots(void)
{
    return (t_u32)T_POOL_WIDE_PAGES * (t_u32)T_POOL_WIDE_PER_PAGE;
}

/* Set sp up over table, one frame per page, and start p on it. */
static t_pool_wide_status_t start(t_pool_wide_t *p, t_page_space_t *sp, t_page_entry_t *table)
{
    t_u32 n = (t_u32)T_POOL_WIDE_PAGES;
    t_page_status_t ps = t_page_space_init(sp, n, table, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    return t_pool_wide_init(p, sp);
}

/* Packing, unpacking and the generation sequence over all 32 bits. */
static void test_handles(void)
{
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_pool_wide_handle_t h = at(5U, 3U);

    h_is("h_pk", h, 5U, 3U);
    u32_is("h_sl", t_pool_wide_handle_slot(h), 5U);
    u32_is("h_gn", t_pool_wide_handle_gen(h), 3U);
    h = at(top, top);
    u32_is("h_mxs", t_pool_wide_handle_slot(h), top);
    u32_is("h_mxg", t_pool_wide_handle_gen(h), top);
    h_is("h_g0", at(1U, 0U), 0U, 0U);
    u32_is("g_1", t_pool_wide_gen_next(1U), 2U);
    u32_is("g_95", t_pool_wide_gen_next(4095U), 4096U);
    u32_is("g_bl", t_pool_wide_gen_next(top - 1U), top);
    u32_is("g_top", t_pool_wide_gen_next(top), 0U);
    u32_is("g_0", t_pool_wide_gen_next(0U), 0U);
}

/* NULL arguments and a pool that was never initialised. */
static void test_bad_args(void)
{
    t_pool_wide_t zero;
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_iter_t it;
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 v = 0U;

    zero.space = NULL;
    zero.free_head = 0U;
    zero.high = 0U;
    zero.live = 0U;
    p.space = NULL;
    status_is("a_ip", t_pool_wide_init(NULL, &sp), 7U);
    status_is("a_is", t_pool_wide_init(&p, NULL), 7U);
    status_is("a_za", t_pool_wide_alloc(&zero, &h), 7U);
    status_is("a_zf", t_pool_wide_free(&zero, at(0U, 1U)), 7U);
    status_is("a_zr", t_pool_wide_get_read(&zero, at(0U, 1U), &rp), 7U);
    status_is("a_zw", t_pool_wide_get_write(&zero, at(0U, 1U), &wp), 7U);
    status_is("a_zl", t_pool_wide_release(&zero, at(0U, 1U)), 7U);
    status_is("a_zc", t_pool_wide_get_copy(&zero, at(0U, 1U), &v), 7U);
    status_is("a_zp", t_pool_wide_put(&zero, at(0U, 1U), &v), 7U);
    bool_is("a_zv", t_pool_wide_is_live(&zero, at(0U, 1U)), T_FALSE);
    u32_is("a_zn", t_pool_wide_live_count(&zero), 0U);
    status_is("a_zb", t_pool_wide_iter_begin(&zero, &it), 7U);
    status_is("a_zx", t_pool_wide_iter_next(&zero, &it, &h), 7U);
    u32_is("a_nn", t_pool_wide_live_count(NULL), 0U);
    bool_is("a_nv", t_pool_wide_is_live(NULL, at(0U, 1U)), T_FALSE);
    status_is("a_un", t_pool_wide_init(&p, &sp), 7U);
    status_is("a_ok", start(&p, &sp, table), 0U);
    status_is("a_al", t_pool_wide_alloc(&p, &h), 0U);
    status_is("a_nh", t_pool_wide_alloc(&p, NULL), 7U);
    status_is("a_nr", t_pool_wide_get_read(&p, h, NULL), 7U);
    status_is("a_nw", t_pool_wide_get_write(&p, h, NULL), 7U);
    status_is("a_nc", t_pool_wide_get_copy(&p, h, NULL), 7U);
    status_is("a_np", t_pool_wide_put(&p, h, NULL), 7U);
    status_is("a_nb", t_pool_wide_iter_begin(&p, NULL), 7U);
    status_is("a_ib", t_pool_wide_iter_begin(&p, &it), 0U);
    status_is("a_nx", t_pool_wide_iter_next(&p, NULL, &h), 7U);
    status_is("a_nx2", t_pool_wide_iter_next(&p, &it, NULL), 7U);
    u32_is("a_cnt", t_pool_wide_live_count(&p), 1U);
}

/* Inconsistent pool fields are refused as an uninitialised pool. */
static void test_corrupt(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 save;

    status_is("k_ok", start(&p, &sp, table), 0U);
    status_is("k_al", t_pool_wide_alloc(&p, &h), 0U);
    save = p.high;
    p.high = slots() + 1U;
    status_is("k_hi", t_pool_wide_alloc(&p, &h), 7U);
    p.high = save;
    p.live = save + 1U;
    status_is("k_lv", t_pool_wide_free(&p, h), 7U);
    p.live = 1U;
    p.free_head = save;
    status_is("k_fh", t_pool_wide_alloc(&p, &h), 7U);
    p.free_head = (t_u32)0xFFFFFFFFUL;
    status_is("k_back", t_pool_wide_free(&p, h), 0U);
    u32_is("k_cnt", t_pool_wide_live_count(&p), 0U);
}

/* Fill every slot: no handle is null, slots in order, then FULL. */
static void test_fill(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 i;
    t_u32 nonnull = 0U;
    t_u32 inorder = 0U;

    status_is("f_ok", start(&p, &sp, table), 0U);
    u32_is("f_c0", t_pool_wide_live_count(&p), 0U);
    for (i = 0U; i < slots(); ++i) {
        status_is("f_al", t_pool_wide_alloc(&p, &h), 0U);
        nonnull += (h.gen != 0U) ? 1U : 0U;
        inorder += ((h.slot == i) && (h.gen == 1U)) ? 1U : 0U;
    }
    u32_is("f_nn", nonnull, slots());
    u32_is("f_io", inorder, slots());
    h = at(77U, 78U);
    status_is("f_full", t_pool_wide_alloc(&p, &h), 2U);
    h_is("f_hk", h, 77U, 78U);
    u32_is("f_cf", t_pool_wide_live_count(&p), slots());
    status_is("f_fr", t_pool_wide_free(&p, at(9U, 1U)), 0U);
    status_is("f_re", t_pool_wide_alloc(&p, &h), 0U);
    h_is("f_rh", h, 9U, 2U);
    status_is("f_full2", t_pool_wide_alloc(&p, &h), 2U);
}

/*
 * A freed handle is stale everywhere, and a failed call changes no record,
 * handle or count of the pool. It may still pin and release the page (one
 * hit in the space's counters).
 */
static void test_stale(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_pool_wide_handle_t h2 = { 0U, 0U };
    t_pool_wide_handle_t h3 = { 0U, 0U };
    t_u32 v = 5U;
    t_page_stats_t before;
    t_page_stats_t after;

    status_is("s_ok", start(&p, &sp, table), 0U);
    status_is("s_a1", t_pool_wide_alloc(&p, &h), 0U);
    status_is("s_a2", t_pool_wide_alloc(&p, &h2), 0U);
    bool_is("s_lv", t_pool_wide_is_live(&p, h), T_TRUE);
    status_is("s_f1", t_pool_wide_free(&p, h), 0U);
    status_is("s_f2", t_pool_wide_free(&p, h), 1U);
    bool_is("s_dv", t_pool_wide_is_live(&p, h), T_FALSE);
    page_is("s_st0", t_page_stats(&sp, &before), 0U);
    status_is("s_gc", t_pool_wide_get_copy(&p, h, &v), 1U);
    u32_is("s_v", v, 5U);
    page_is("s_st1", t_page_stats(&sp, &after), 0U);
    u32_is("s_hit", after.hits - before.hits, 1U);
    u32_is("s_hi", p.high, 2U);
    u32_is("s_fh", p.free_head, 0U);
    u32_is("s_pin", table[0].pins, 0U);
    status_is("s_gr", t_pool_wide_get_read(&p, h, &rp), 1U);
    bool_is("s_rpn", (rp == NULL) ? T_TRUE : T_FALSE, T_TRUE);
    status_is("s_gw", t_pool_wide_get_write(&p, h, &wp), 1U);
    bool_is("s_wpn", (wp == NULL) ? T_TRUE : T_FALSE, T_TRUE);
    status_is("s_pt", t_pool_wide_put(&p, h, &v), 1U);
    status_is("s_n", t_pool_wide_free(&p, at(0U, 0U)), 1U);
    status_is("s_far", t_pool_wide_free(&p, at(30U, 1U)), 1U);
    status_is("s_g0", t_pool_wide_free(&p, at(h2.slot, 0U)), 1U);
    u32_is("s_cnt", t_pool_wide_live_count(&p), 1U);
    /* The double free did not corrupt the free list: one reuse, then fresh. */
    status_is("s_r1", t_pool_wide_alloc(&p, &h3), 0U);
    h_is("s_r1h", h3, 0U, 2U);
    bool_is("s_old", t_pool_wide_is_live(&p, h), T_FALSE);
    bool_is("s_new", t_pool_wide_is_live(&p, h3), T_TRUE);
    status_is("s_r2", t_pool_wide_alloc(&p, &h3), 0U);
    h_is("s_r2h", h3, 2U, 1U);
    status_is("s_f3", t_pool_wide_free(&p, h2), 0U);
    status_is("s_f4", t_pool_wide_free(&p, h2), 1U);
    u32_is("s_cnt2", t_pool_wide_live_count(&p), 2U);
}

/* Freed slots are reused last-freed first, with the next generation. */
static void test_lifo(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_handle_t h[4];
    t_pool_wide_handle_t g = { 0U, 0U };
    t_u32 i;

    status_is("l_ok", start(&p, &sp, table), 0U);
    for (i = 0U; i < 4U; ++i) {
        status_is("l_al", t_pool_wide_alloc(&p, &h[i]), 0U);
    }
    status_is("l_f1", t_pool_wide_free(&p, h[1]), 0U);
    status_is("l_f3", t_pool_wide_free(&p, h[3]), 0U);
    status_is("l_a1", t_pool_wide_alloc(&p, &g), 0U);
    h_is("l_g1", g, 3U, 2U);
    status_is("l_a2", t_pool_wide_alloc(&p, &g), 0U);
    h_is("l_g2", g, 1U, 2U);
    status_is("l_a3", t_pool_wide_alloc(&p, &g), 0U);
    h_is("l_g3", g, 4U, 1U);
    /* Slot 17 is on the second page. */
    for (i = 5U; i < 18U; ++i) {
        status_is("l_ax", t_pool_wide_alloc(&p, &g), 0U);
    }
    u32_is("l_p2", t_pool_wide_handle_slot(g), 17U);
    status_is("l_fp", t_pool_wide_free(&p, g), 0U);
    status_is("l_ap", t_pool_wide_alloc(&p, &g), 0U);
    h_is("l_gp", g, 17U, 2U);
}

/* Records start zeroed, copy in and out, and change through write pins. */
static void test_records(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_pool_wide_handle_t h2 = { 0U, 0U };
    t_u32 v = 99U;
    t_u32 in = (t_u32)0xA5A5A5A5UL;

    status_is("r_ok", start(&p, &sp, table), 0U);
    status_is("r_al", t_pool_wide_alloc(&p, &h), 0U);
    status_is("r_al2", t_pool_wide_alloc(&p, &h2), 0U);
    status_is("r_g0", t_pool_wide_get_copy(&p, h, &v), 0U);
    u32_is("r_z", v, 0U);
    status_is("r_pt", t_pool_wide_put(&p, h, &in), 0U);
    status_is("r_g1", t_pool_wide_get_copy(&p, h, &v), 0U);
    u32_is("r_v1", v, (t_u32)0xA5A5A5A5UL);
    status_is("r_g2", t_pool_wide_get_copy(&p, h2, &v), 0U);
    u32_is("r_v2", v, 0U);
    status_is("r_gw", t_pool_wide_get_write(&p, h2, &wp), 0U);
    *wp = 1234U;
    status_is("r_rw", t_pool_wide_release(&p, h2), 0U);
    status_is("r_gr", t_pool_wide_get_read(&p, h2, &rp), 0U);
    u32_is("r_rv", *rp, 1234U);
    status_is("r_rr", t_pool_wide_release(&p, h2), 0U);
    /* A reused slot starts zeroed again. */
    status_is("r_f", t_pool_wide_free(&p, h), 0U);
    status_is("r_re", t_pool_wide_alloc(&p, &h), 0U);
    status_is("r_g3", t_pool_wide_get_copy(&p, h, &v), 0U);
    u32_is("r_v3", v, 0U);
}

/* h does not name the pool's one live record: every call says so and changes nothing. */
static void refused(t_pool_wide_t *p, const t_page_entry_t *table, t_pool_wide_handle_t h)
{
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_u32 v = 5U;

    status_is("d_gr", t_pool_wide_get_read(p, h, &rp), 1U);
    status_is("d_gw", t_pool_wide_get_write(p, h, &wp), 1U);
    status_is("d_gc", t_pool_wide_get_copy(p, h, &v), 1U);
    status_is("d_pt", t_pool_wide_put(p, h, &v), 1U);
    status_is("d_rl", t_pool_wide_release(p, h), 1U);
    status_is("d_fr", t_pool_wide_free(p, h), 1U);
    bool_is("d_lv", t_pool_wide_is_live(p, h), T_FALSE);
    bool_is("d_np", ((rp == NULL) && (wp == NULL)) ? T_TRUE : T_FALSE, T_TRUE);
    u32_is("d_v", v, 5U);
    u32_is("d_cnt", t_pool_wide_live_count(p), 1U);
    u32_is("d_pin", table[0].pins, 0U);
}

/* Both words count, all 32 bits of each: a handle one bit away names nothing. */
static void test_whole_words(void)
{
    const t_u32 gen = 70000U;
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 v = 0U;

    status_is("b_ok", start(&p, &sp, table), 0U);
    status_is("b_al", t_pool_wide_alloc(&p, &h), 0U);
    status_is("b_fr", t_pool_wide_free(&p, h), 0U);
    /* Test-only reach: the free slot 0 has seen 69,999 uses. */
    p.frames[table[0].frame][0].gen = gen;
    status_is("b_al2", t_pool_wide_alloc(&p, &h), 0U);
    h_is("b_h", h, 0U, gen);
    refused(&p, table, at(0U, 0U));
    refused(&p, table, at(0U, gen - 1U));
    refused(&p, table, at(0U, gen + 1U));
    /* The same low 12 bits, 20 bits and 31 bits. */
    refused(&p, table, at(0U, gen - 4096U));
    refused(&p, table, at(0U, gen + (t_u32)0x100000UL));
    refused(&p, table, at(0U, gen + (t_u32)0x80000000UL));
    refused(&p, table, at(1U, gen));
    refused(&p, table, at(32U, gen));
    refused(&p, table, at((t_u32)0x100000UL, gen));
    refused(&p, table, at((t_u32)0x80000000UL, gen));
    refused(&p, table, at((t_u32)0xFFFFFFFFUL, 1U));
    status_is("b_gc", t_pool_wide_get_copy(&p, h, &v), 0U);
}

/*
 * release compares the generation: the handle of a freed record is STALE
 * and leaves the pin a newer record holds, also at the pin limit, where no
 * second pin fits.
 */
static void test_release(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_u32 *wp = NULL;
    t_pool_wide_handle_t old = { 0U, 0U };
    t_pool_wide_handle_t h = { 0U, 0U };

    status_is("e_ok", start(&p, &sp, table), 0U);
    status_is("e_al", t_pool_wide_alloc(&p, &old), 0U);
    status_is("e_np", t_pool_wide_release(&p, old), 5U);
    status_is("e_nul", t_pool_wide_release(&p, at(0U, 0U)), 1U);
    status_is("e_hi", t_pool_wide_release(&p, at(1U, 1U)), 1U);
    status_is("e_gw", t_pool_wide_get_write(&p, old, &wp), 0U);
    status_is("e_rl", t_pool_wide_release(&p, old), 0U);
    u32_is("e_p0", table[0].pins, 0U);
    status_is("e_fr", t_pool_wide_free(&p, old), 0U);
    status_is("e_al2", t_pool_wide_alloc(&p, &h), 0U);
    h_is("e_h", h, 0U, 2U);
    status_is("e_gw2", t_pool_wide_get_write(&p, h, &wp), 0U);
    *wp = 4U;
    status_is("e_old", t_pool_wide_release(&p, old), 1U);
    u32_is("e_p1", table[0].pins, 1U);
    table[0].pins = (t_u32)T_PAGE_PIN_MAX;
    status_is("e_old2", t_pool_wide_release(&p, old), 1U);
    u32_is("e_pm", table[0].pins, (t_u32)T_PAGE_PIN_MAX);
    status_is("e_rm", t_pool_wide_release(&p, h), 0U);
    u32_is("e_pm1", table[0].pins, (t_u32)T_PAGE_PIN_MAX - 1U);
    table[0].pins = 1U;
    status_is("e_rl2", t_pool_wide_release(&p, h), 0U);
    status_is("e_rl3", t_pool_wide_release(&p, h), 5U);
    status_is("e_old3", t_pool_wide_release(&p, old), 1U);
    /* A record freed before its release keeps its page pinned. */
    status_is("e_gw3", t_pool_wide_get_write(&p, h, &wp), 0U);
    status_is("e_fr2", t_pool_wide_free(&p, h), 0U);
    status_is("e_rl4", t_pool_wide_release(&p, h), 1U);
    u32_is("e_p2", table[0].pins, 1U);
}

/* Iteration visits live records in slot order and sees structural changes. */
static void test_iter(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_iter_t it;
    t_pool_wide_handle_t h[20];
    t_pool_wide_handle_t got = { 0U, 0U };
    t_u32 v = 7U;
    t_u32 i;
    t_u32 n = 0U;

    status_is("t_ok", start(&p, &sp, table), 0U);
    status_is("t_b0", t_pool_wide_iter_begin(&p, &it), 0U);
    status_is("t_e0", t_pool_wide_iter_next(&p, &it, &got), 3U);
    for (i = 0U; i < 20U; ++i) {
        status_is("t_al", t_pool_wide_alloc(&p, &h[i]), 0U);
    }
    status_is("t_f1", t_pool_wide_free(&p, h[1]), 0U);
    status_is("t_f3", t_pool_wide_free(&p, h[3]), 0U);
    status_is("t_f19", t_pool_wide_free(&p, h[19]), 0U);
    status_is("t_b1", t_pool_wide_iter_begin(&p, &it), 0U);
    status_is("t_n0", t_pool_wide_iter_next(&p, &it, &got), 0U);
    h_is("t_h0", got, h[0].slot, h[0].gen);
    status_is("t_n2", t_pool_wide_iter_next(&p, &it, &got), 0U);
    h_is("t_h2", got, h[2].slot, h[2].gen);
    /* put is not structural. */
    status_is("t_pt", t_pool_wide_put(&p, h[0], &v), 0U);
    status_is("t_n4", t_pool_wide_iter_next(&p, &it, &got), 0U);
    h_is("t_h4", got, h[4].slot, h[4].gen);
    n = 3U;
    while (t_pool_wide_iter_next(&p, &it, &got) == T_POOL_WIDE_OK) {
        n = n + 1U;
    }
    u32_is("t_n", n, 17U);
    h_is("t_last", got, h[18].slot, h[18].gen);
    got = at(55U, 56U);
    status_is("t_end", t_pool_wide_iter_next(&p, &it, &got), 3U);
    h_is("t_eh", got, 55U, 56U);
    status_is("t_b2", t_pool_wide_iter_begin(&p, &it), 0U);
    status_is("t_x0", t_pool_wide_iter_next(&p, &it, &got), 0U);
    status_is("t_a", t_pool_wide_alloc(&p, &h[1]), 0U);
    status_is("t_inv", t_pool_wide_iter_next(&p, &it, &got), 4U);
    status_is("t_b3", t_pool_wide_iter_begin(&p, &it), 0U);
    status_is("t_fr", t_pool_wide_free(&p, h[2]), 0U);
    status_is("t_inv2", t_pool_wide_iter_next(&p, &it, &got), 4U);
}

/*
 * A slot goes on after 4,095 uses, and the last generation is 4,294,967,295.
 * The slot's generation is moved close to each border behind the pool's back
 * (test-only reach); the free at the last one retires the slot, the next
 * alloc takes another, and no handle to it is ever live again.
 */
static void test_retire(void)
{
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 i;
    t_u32 bad = 0U;
    t_u32 f;

    status_is("w_ok", start(&p, &sp, table), 0U);
    status_is("w_a0", t_pool_wide_alloc(&p, &h), 0U);
    status_is("w_f0", t_pool_wide_free(&p, h), 0U);
    f = table[0].frame;
    p.frames[f][0].gen = 4094U;
    for (i = 4094U; i <= 4098U; ++i) {
        bad += (t_pool_wide_alloc(&p, &h) == T_POOL_WIDE_OK) ? 0U : 1U;
        bad += ((h.slot == 0U) && (h.gen == i)) ? 0U : 1U;
        bad += (t_pool_wide_free(&p, h) == T_POOL_WIDE_OK) ? 0U : 1U;
        bad += (t_pool_wide_free(&p, h) == T_POOL_WIDE_STALE) ? 0U : 1U;
    }
    u32_is("w_bad", bad, 0U);
    p.frames[f][0].gen = top - 1U;
    status_is("w_a1", t_pool_wide_alloc(&p, &h), 0U);
    h_is("w_h1", h, 0U, top - 1U);
    status_is("w_f1", t_pool_wide_free(&p, h), 0U);
    status_is("w_a2", t_pool_wide_alloc(&p, &h), 0U);
    h_is("w_h2", h, 0U, top);
    bool_is("w_l2", t_pool_wide_is_live(&p, h), T_TRUE);
    status_is("w_f2", t_pool_wide_free(&p, h), 0U);
    status_is("w_old", t_pool_wide_free(&p, h), 1U);
    u32_is("w_gen", p.frames[f][0].gen, 0U);
    u32_is("w_fh", p.free_head, top);
    status_is("w_a3", t_pool_wide_alloc(&p, &h), 0U);
    h_is("w_h3", h, 1U, 1U);
    refused(&p, table, at(0U, 0U));
    refused(&p, table, at(0U, 1U));
    refused(&p, table, at(0U, top - 1U));
    refused(&p, table, at(0U, top));
}

/*
 * Every slot freed at its last generation: the pool is used up. alloc is
 * FULL with no record live, iteration is empty, and init starts anew.
 */
static void test_used_up(void)
{
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_iter_t it;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 i;
    t_u32 bad = 0U;

    status_is("u_ok", start(&p, &sp, table), 0U);
    for (i = 0U; i < slots(); ++i) {
        bad += (t_pool_wide_alloc(&p, &h) == T_POOL_WIDE_OK) ? 0U : 1U;
    }
    for (i = 0U; i < slots(); ++i) {
        t_u32 f = table[i / (t_u32)T_POOL_WIDE_PER_PAGE].frame;

        /* Test-only reach: the live slot is at its last generation. */
        p.frames[f][i % (t_u32)T_POOL_WIDE_PER_PAGE].gen = top;
        bad += (t_pool_wide_free(&p, at(i, top)) == T_POOL_WIDE_OK) ? 0U : 1U;
    }
    u32_is("u_bad", bad, 0U);
    u32_is("u_live", t_pool_wide_live_count(&p), 0U);
    h = at(77U, 78U);
    status_is("u_full", t_pool_wide_alloc(&p, &h), 2U);
    h_is("u_h", h, 77U, 78U);
    status_is("u_ib", t_pool_wide_iter_begin(&p, &it), 0U);
    status_is("u_in", t_pool_wide_iter_next(&p, &it, &h), 3U);
    status_is("u_re", start(&p, &sp, table), 0U);
    status_is("u_a", t_pool_wide_alloc(&p, &h), 0U);
    h_is("u_h1", h, 0U, 1U);
}

/* One thread uses the shared owner: each locked call, then the bracket for a pinned write. */
static void test_shared_use(void)
{
    t_pool_wide_shared_t q;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_u32 n = (t_u32)T_POOL_WIDE_PAGES;
    t_pool_wide_t *inner;
    t_pool_wide_iter_t it;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_pool_wide_handle_t got = { 0U, 0U };
    t_u32 *wp = NULL;
    t_u32 x = 9U;

    page_is("q_sp", t_page_space_init(&sp, n, table, n, &T_PAGE_OPS_NONE), 0U);
    status_is("q_in", t_pool_wide_shared_init(&q, &sp), 0U);
    status_is("q_al", t_pool_wide_shared_alloc(&q, &h), 0U);
    status_is("q_pt", t_pool_wide_shared_put(&q, h, &x), 0U);
    status_is("q_ib", t_pool_wide_shared_iter_begin(&q, &it), 0U);
    status_is("q_ix", t_pool_wide_shared_iter_next(&q, &it, &got), 0U);
    h_is("q_got", got, h.slot, h.gen);
    inner = t_pool_wide_shared_enter(&q);
    status_is("q_gw", t_pool_wide_get_write(inner, h, &wp), 0U);
    *wp = 10U;
    u32_is("q_pin", (t_u32)t_pool_wide_shared_leave(&q), (t_u32)T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
    status_is("q_rl", t_pool_wide_release(inner, h), 0U);
    u32_is("q_lv", (t_u32)t_pool_wide_shared_leave(&q), (t_u32)T_PAGE_SHARED_OK);
    status_is("q_gc", t_pool_wide_shared_get_copy(&q, h, &x), 0U);
    u32_is("q_x", x, 10U);
    bool_is("q_li", t_pool_wide_shared_is_live(&q, h), T_TRUE);
    status_is("q_fr", t_pool_wide_shared_free(&q, h), 0U);
    status_is("q_fr2", t_pool_wide_shared_free(&q, h), 1U);
    u32_is("q_ct", t_pool_wide_shared_live_count(&q), 0U);
}

/* The shared calls give a NULL container the plain calls' answers. */
static void test_shared_null(void)
{
    static t_page_space_t sp;
    t_pool_wide_iter_t it;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 x = 7U;

    it.slot = 0U;
    it.epoch.hi = 0U;
    it.epoch.lo = 0U;
    status_is("n_in", t_pool_wide_shared_init(NULL, &sp), 7U);
    status_is("n_al", t_pool_wide_shared_alloc(NULL, &h), 7U);
    status_is("n_fr", t_pool_wide_shared_free(NULL, at(0U, 1U)), 7U);
    status_is("n_gc", t_pool_wide_shared_get_copy(NULL, at(0U, 1U), &x), 7U);
    status_is("n_pt", t_pool_wide_shared_put(NULL, at(0U, 1U), &x), 7U);
    bool_is("n_lv", t_pool_wide_shared_is_live(NULL, at(0U, 1U)), T_FALSE);
    u32_is("n_ct", t_pool_wide_shared_live_count(NULL), 0U);
    status_is("n_ib", t_pool_wide_shared_iter_begin(NULL, &it), 7U);
    status_is("n_ix", t_pool_wide_shared_iter_next(NULL, &it, &h), 7U);
    bool_is("n_en", (t_pool_wide_shared_enter(NULL) == NULL) ? T_TRUE : T_FALSE, T_TRUE);
    u32_is("n_le", (t_u32)t_pool_wide_shared_leave(NULL), 1U);
    u32_is("n_x", x, 7U);
    h_is("n_h", h, 0U, 0U);
}

/*
 * With the page at its pin limit (set behind the pool's back after one
 * real pin), pool calls on that page fail and change nothing.
 */
static void test_pin_limit(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    const t_u32 *rp = NULL;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_pool_wide_handle_t h2 = { 0U, 0U };
    t_u32 v = 0U;
    t_u32 page;

    status_is("m_ok", start(&p, &sp, table), 0U);
    status_is("m_al", t_pool_wide_alloc(&p, &h), 0U);
    status_is("m_gr0", t_pool_wide_get_read(&p, h, &rp), 0U);
    page = t_pool_wide_handle_slot(h) / (t_u32)T_POOL_WIDE_PER_PAGE;
    u32_is("m_pin1", table[page].pins, 1U);
    table[page].pins = (t_u32)T_PAGE_PIN_MAX;
    status_is("m_gr", t_pool_wide_get_read(&p, h, &rp), 5U);
    status_is("m_al2", t_pool_wide_alloc(&p, &h2), 5U);
    h_is("m_h2", h2, 0U, 0U);
    status_is("m_fr", t_pool_wide_free(&p, h), 5U);
    status_is("m_gc", t_pool_wide_get_copy(&p, h, &v), 5U);
    status_is("m_pt", t_pool_wide_put(&p, h, &v), 5U);
    bool_is("m_lv", t_pool_wide_is_live(&p, h), T_FALSE);
    u32_is("m_cnt", t_pool_wide_live_count(&p), 1U);
    u32_is("m_hi", p.high, 1U);
    u32_is("m_pins", table[page].pins, (t_u32)T_PAGE_PIN_MAX);
    table[page].pins = 1U;
    status_is("m_rel", t_pool_wide_release(&p, h), 0U);
    status_is("m_rel2", t_pool_wide_release(&p, h), 5U);
    bool_is("m_lv2", t_pool_wide_is_live(&p, h), T_TRUE);
    status_is("m_al3", t_pool_wide_alloc(&p, &h2), 0U);
    h_is("m_h3", h2, 1U, 1U);
}

/* At the epoch limit alloc and free refuse and change nothing. */
static void test_epoch_limit(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_iter_t it;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_pool_wide_handle_t h2 = { 0U, 0U };
    t_pool_wide_handle_t got = { 0U, 0U };

    status_is("x_ok", start(&p, &sp, table), 0U);
    status_is("x_al", t_pool_wide_alloc(&p, &h), 0U);
    sp.epoch.hi = (t_u32)0xFFFFFFFFUL;
    sp.epoch.lo = (t_u32)0xFFFFFFFFUL;
    status_is("x_al2", t_pool_wide_alloc(&p, &h2), 6U);
    h_is("x_h2", h2, 0U, 0U);
    status_is("x_fr", t_pool_wide_free(&p, h), 6U);
    bool_is("x_lv", t_pool_wide_is_live(&p, h), T_TRUE);
    u32_is("x_cnt", t_pool_wide_live_count(&p), 1U);
    u32_is("x_hi", p.high, 1U);
    status_is("x_b", t_pool_wide_iter_begin(&p, &it), 0U);
    status_is("x_n", t_pool_wide_iter_next(&p, &it, &got), 0U);
    h_is("x_got", got, h.slot, h.gen);
    /* One step before the last value there is still one change to count. */
    sp.epoch.lo = (t_u32)0xFFFFFFFEUL;
    status_is("x_fr1", t_pool_wide_free(&p, h), 0U);
    status_is("x_al3", t_pool_wide_alloc(&p, &h), 6U);
    u32_is("x_cn0", t_pool_wide_live_count(&p), 0U);
}

/*
 * A space whose epoch and access counter pass 2^32 goes on: records are
 * allocated, read and freed on both sides, and an iterator from before the
 * border is refused after it, also one whose low word is the same again.
 */
static void test_epoch_carry(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    t_pool_wide_iter_t old;
    t_pool_wide_iter_t it;
    t_pool_wide_handle_t a = { 0U, 0U };
    t_pool_wide_handle_t b = { 0U, 0U };
    t_u32 x = 41U;
    t_pool_wide_handle_t got = { 0U, 0U };

    status_is("y_ok", start(&p, &sp, table), 0U);
    sp.epoch.lo = (t_u32)0xFFFFFFFEUL;
    sp.tick.lo = (t_u32)0xFFFFFFFEUL;
    status_is("y_a", t_pool_wide_alloc(&p, &a), 0U);
    status_is("y_pa", t_pool_wide_put(&p, a, &x), 0U);
    status_is("y_ob", t_pool_wide_iter_begin(&p, &old), 0U);
    u32_is("y_olo", old.epoch.lo, (t_u32)0xFFFFFFFFUL);
    status_is("y_b", t_pool_wide_alloc(&p, &b), 0U);
    status_is("y_on", t_pool_wide_iter_next(&p, &old, &got), 4U);
    status_is("y_ib", t_pool_wide_iter_begin(&p, &it), 0U);
    u32_is("y_hi", it.epoch.hi, 1U);
    u32_is("y_lo", it.epoch.lo, 0U);
    status_is("y_n1", t_pool_wide_iter_next(&p, &it, &got), 0U);
    h_is("y_g1", got, a.slot, a.gen);
    status_is("y_n2", t_pool_wide_iter_next(&p, &it, &got), 0U);
    h_is("y_g2", got, b.slot, b.gen);
    status_is("y_n3", t_pool_wide_iter_next(&p, &it, &got), 3U);
    status_is("y_gc", t_pool_wide_get_copy(&p, a, &x), 0U);
    u32_is("y_x", x, 41U);
    status_is("y_fb", t_pool_wide_free(&p, b), 0U);
    old.epoch.lo = sp.epoch.lo;
    status_is("y_ol", t_pool_wide_iter_next(&p, &old, &got), 4U);
    u32_is("y_cnt", t_pool_wide_live_count(&p), 1U);
    u32_is("y_tk", sp.tick.hi, 1U);
}

/*
 * The space decides the capacity: with one page the pool is FULL after
 * PER_PAGE records; a frame past the pool's frames (a space with more
 * frames, used behind the pool's back) is PAGE_FAULT with the pin
 * released and nothing changed.
 */
static void test_space_shapes(void)
{
    t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[3];
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 frame = 0U;
    t_u32 i;
    t_u32 ok = 0U;

    page_is("y_sp1", t_page_space_init(&sp, 2U, table, 1U, &T_PAGE_OPS_NONE), 0U);
    status_is("y_in1", t_pool_wide_init(&p, &sp), 0U);
    for (i = 0U; i < (t_u32)T_POOL_WIDE_PER_PAGE; ++i) {
        ok += (t_pool_wide_alloc(&p, &h) == T_POOL_WIDE_OK) ? 1U : 0U;
    }
    u32_is("y_ok1", ok, (t_u32)T_POOL_WIDE_PER_PAGE);
    status_is("y_full", t_pool_wide_alloc(&p, &h), 2U);
    u32_is("y_hi1", p.high, (t_u32)T_POOL_WIDE_PER_PAGE);
    status_is("y_fr", t_pool_wide_free(&p, h), 0U);
    status_is("y_re", t_pool_wide_alloc(&p, &h), 0U);
    h_is("y_rh", h, (t_u32)T_POOL_WIDE_PER_PAGE - 1U, 2U);
    page_is("y_sp3", t_page_space_init(&sp, 3U, table, 3U, &T_PAGE_OPS_NONE), 0U);
    page_is("y_pin", t_page_pin(&sp, 2U, T_FALSE, &frame), 0U);
    u32_is("y_f0", frame, 0U);
    status_is("y_in3", t_pool_wide_init(&p, &sp), 0U);
    ok = 0U;
    for (i = 0U; i < (t_u32)T_POOL_WIDE_PER_PAGE; ++i) {
        ok += (t_pool_wide_alloc(&p, &h) == T_POOL_WIDE_OK) ? 1U : 0U;
    }
    u32_is("y_ok3", ok, (t_u32)T_POOL_WIDE_PER_PAGE);
    u32_is("y_fp0", table[0].frame, 1U);
    status_is("y_pf", t_pool_wide_alloc(&p, &h), 5U);
    u32_is("y_pins", table[1].pins, 0U);
    u32_is("y_hi3", p.high, (t_u32)T_POOL_WIDE_PER_PAGE);
    u32_is("y_cnt", t_pool_wide_live_count(&p), (t_u32)T_POOL_WIDE_PER_PAGE);
}

int main(void)
{
    test_handles();
    test_bad_args();
    test_corrupt();
    test_fill();
    test_stale();
    test_lifo();
    test_records();
    test_whole_words();
    test_release();
    test_iter();
    test_retire();
    test_used_up();
    test_pin_limit();
    test_epoch_limit();
    test_epoch_carry();
    test_space_shapes();
    test_shared_null();
    test_shared_use();
    return 0;
}
