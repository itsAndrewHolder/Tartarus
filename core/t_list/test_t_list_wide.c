/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list_wide.h"

/*
 * Unit tests for t_list_wide_wide, the instance with handles of two words
 * (CP 9.13k). The tests of test_t_list.c with the wide form, and what is its
 * own: both words of every link and handle count, all 32 bits of them;
 * release refuses the handle of a removed node and leaves the pin that a
 * newer node on the page holds; a slot goes past the 4,095 uses of the
 * packed form and retires at generation 4,294,967,295 (reached through the
 * private field). Lists are automatic, for the reason given in test_t_list.c.
 */

static void status_is(const char *tag, t_list_wide_status_t got, t_list_wide_status_t want)
{
    t_emit_u32(tag, (t_u32)got);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

static void u32_is(const char *tag, t_u32 got, t_u32 want)
{
    t_emit_u32(tag, got);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

static void bool_is(const char *tag, t_bool got, t_bool want)
{
    t_emit_u32(tag, (got == T_TRUE) ? 1U : 0U);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

/* Require a call that has to work here to have worked. */
static void ok(t_list_wide_status_t got)
{
    t_assert((got == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
}

/* The handle of slot with generation gen. */
static t_list_wide_handle_t at(t_u32 slot, t_u32 gen)
{
    return t_list_wide_handle_pack(slot, gen);
}

/* T_TRUE when a and b are the same handle, both words. */
static t_bool same(t_list_wide_handle_t a, t_list_wide_handle_t b)
{
    return ((a.slot == b.slot) && (a.gen == b.gen)) ? T_TRUE : T_FALSE;
}

/* Trace both words of a handle and require it to be want. */
static void h_is(const char *tag, t_list_wide_handle_t got, t_list_wide_handle_t want)
{
    t_emit_u32(tag, got.slot);
    t_emit_u32(tag, got.gen);
    t_assert(same(got, want));
}

static t_u32 total_slots(void)
{
    return (t_u32)T_LIST_WIDE_PAGES * (t_u32)T_LIST_WIDE_PER_PAGE;
}

static t_list_wide_status_t start_list(t_list_wide_t *l, t_page_space_t *sp, t_page_entry_t *tbl)
{
    t_u32 n = (t_u32)T_LIST_WIDE_PAGES;
    t_page_status_t ps = t_page_space_init(sp, n, tbl, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    return t_list_wide_init(l, sp);
}

static void test_handles(void)
{
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_list_wide_handle_t h = at(17U, 3U);

    u32_is("h_slot", t_list_wide_handle_slot(h), 17U);
    u32_is("h_gen", t_list_wide_handle_gen(h), 3U);
    h = at(top, top);
    u32_is("h_mxs", t_list_wide_handle_slot(h), top);
    u32_is("h_mxg", t_list_wide_handle_gen(h), top);
    h = at(1U, 0U);
    u32_is("h_nus", h.slot, 0U);
    u32_is("h_nug", h.gen, 0U);
    u32_is("h_gn_0", t_list_wide_gen_next(0U), 0U);
    u32_is("h_gn_1", t_list_wide_gen_next(1U), 2U);
    u32_is("h_gn_4k", t_list_wide_gen_next(4095U), 4096U);
    u32_is("h_gn_b", t_list_wide_gen_next(top - 1U), top);
    u32_is("h_gn_max", t_list_wide_gen_next(top), 0U);
}

static void test_bad_args(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    t_list_wide_t l;
    t_list_wide_t bad;
    t_list_wide_iter_t it;
    t_u32 v = 1U;
    t_u32 out = 0U;
    t_list_wide_handle_t oh = { 0U, 0U };
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;

    bad.space = NULL;
    status_is("a_init_nl", t_list_wide_init(NULL, &sp), T_LIST_WIDE_ERR_ARG);
    status_is("a_init_ns", t_list_wide_init(&l, NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_init_us", t_list_wide_init(&l, &sp), T_LIST_WIDE_ERR_ARG);
    status_is("a_init_ok", start_list(&l, &sp, tbl), T_LIST_WIDE_OK);

    h_is("a_first_bad", t_list_wide_first(&bad), at(0U, 0U));
    h_is("a_last_bad", t_list_wide_last(&bad), at(0U, 0U));
    u32_is("a_len_bad", t_list_wide_len(&bad), 0U);
    bool_is("a_live_bad", t_list_wide_is_live(&bad, at(0U, 0U)), T_FALSE);

    status_is("a_pf_nv", t_list_wide_push_front(&l, NULL, &oh), T_LIST_WIDE_ERR_ARG);
    status_is("a_pf_nh", t_list_wide_push_front(&l, &v, NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_pb_nv", t_list_wide_push_back(&l, NULL, &oh), T_LIST_WIDE_ERR_ARG);
    status_is("a_pof_no", t_list_wide_pop_front(&l, NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_pob_no", t_list_wide_pop_back(&l, NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_ins_nv", t_list_wide_insert_after(&l, at(0U, 0U), NULL, &oh), T_LIST_WIDE_ERR_ARG);
    status_is("a_rem_nl", t_list_wide_remove(NULL, at(0U, 0U)), T_LIST_WIDE_ERR_ARG);
    status_is("a_mtf_nl", t_list_wide_move_to_front(NULL, at(0U, 0U)), T_LIST_WIDE_ERR_ARG);
    status_is("a_nxt_no", t_list_wide_next(&l, at(0U, 0U), NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_prv_no", t_list_wide_prev(&l, at(0U, 0U), NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_gc_no", t_list_wide_get_copy(&l, at(0U, 0U), NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_put_ni", t_list_wide_put(&l, at(0U, 0U), NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_gr_no", t_list_wide_get_read(&l, at(0U, 0U), NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_gw_no", t_list_wide_get_write(&l, at(0U, 0U), NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_rel_nl", t_list_wide_release(NULL, at(0U, 0U)), T_LIST_WIDE_ERR_ARG);
    status_is("a_ib_ni", t_list_wide_iter_begin(&l, NULL), T_LIST_WIDE_ERR_ARG);
    status_is("a_in_no", t_list_wide_iter_next(&l, &it, NULL), T_LIST_WIDE_ERR_ARG);

    /* Empty pop checks. */
    status_is("a_pof_em", t_list_wide_pop_front(&l, &out), T_LIST_WIDE_EMPTY);
    status_is("a_pob_em", t_list_wide_pop_back(&l, &out), T_LIST_WIDE_EMPTY);

    /* Corrupt struct fields fail list_valid. */
    l.high = total_slots() + 1U;
    status_is("a_corrupt", t_list_wide_get_read(&l, at(1U, 1U), &rp), T_LIST_WIDE_ERR_ARG);
    status_is("a_corrupt2", t_list_wide_get_write(&l, at(1U, 1U), &wp), T_LIST_WIDE_ERR_ARG);
}

static void test_ops_and_records(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    t_list_wide_t l;
    t_list_wide_handle_t h1 = { 0U, 0U };
    t_list_wide_handle_t h2 = { 0U, 0U };
    t_list_wide_handle_t h3 = { 0U, 0U };
    t_list_wide_handle_t h4 = { 0U, 0U };
    t_u32 v = 0U;
    t_list_wide_handle_t nxt = { 0U, 0U };
    t_list_wide_handle_t prv = { 0U, 0U };
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;

    ok(start_list(&l, &sp, tbl));
    v = 10U;
    status_is("o_pf1", t_list_wide_push_front(&l, &v, &h1), T_LIST_WIDE_OK);
    v = 30U;
    status_is("o_pb3", t_list_wide_push_back(&l, &v, &h3), T_LIST_WIDE_OK);
    v = 20U;
    status_is("o_ins2", t_list_wide_insert_after(&l, h1, &v, &h2), T_LIST_WIDE_OK);
    v = 40U;
    status_is("o_ins4", t_list_wide_insert_after(&l, h3, &v, &h4), T_LIST_WIDE_OK);
    u32_is("o_len4", t_list_wide_len(&l), 4U);
    h_is("o_first", t_list_wide_first(&l), h1);
    h_is("o_last", t_list_wide_last(&l), h4);

    /* Forward and backward links: [10, 20, 30, 40]. */
    status_is("o_n1", t_list_wide_next(&l, h1, &nxt), T_LIST_WIDE_OK);
    h_is("o_n1v", nxt, h2);
    status_is("o_p4", t_list_wide_prev(&l, h4, &prv), T_LIST_WIDE_OK);
    h_is("o_p4v", prv, h3);

    /* Payload accessors: get_copy, put, get_read, get_write, release. */
    status_is("o_gc", t_list_wide_get_copy(&l, h2, &v), T_LIST_WIDE_OK);
    u32_is("o_gcv", v, 20U);
    v = 25U;
    status_is("o_put", t_list_wide_put(&l, h2, &v), T_LIST_WIDE_OK);
    status_is("o_gr", t_list_wide_get_read(&l, h2, &rp), T_LIST_WIDE_OK);
    u32_is("o_grv", *rp, 25U);
    status_is("o_rel1", t_list_wide_release(&l, h2), T_LIST_WIDE_OK);
    status_is("o_gw", t_list_wide_get_write(&l, h2, &wp), T_LIST_WIDE_OK);
    *wp = 22U;
    status_is("o_rel2", t_list_wide_release(&l, h2), T_LIST_WIDE_OK);
    status_is("o_rel_ex", t_list_wide_release(&l, h2), T_LIST_WIDE_PAGE_FAULT);
    status_is("o_rel_st", t_list_wide_release(&l, at(0U, 0U)), T_LIST_WIDE_STALE);

    /* move_to_front (head no-op, middle, tail) and remove/pop. */
    status_is("o_mtf_h", t_list_wide_move_to_front(&l, h1), T_LIST_WIDE_OK);
    status_is("o_mtf_m", t_list_wide_move_to_front(&l, h2), T_LIST_WIDE_OK);
    h_is("o_first2", t_list_wide_first(&l), h2);
    status_is("o_mtf_t", t_list_wide_move_to_front(&l, h4), T_LIST_WIDE_OK);
    h_is("o_first4", t_list_wide_first(&l), h4);
    h_is("o_last3", t_list_wide_last(&l), h3);

    /* Order is now [h4(40), h2(22), h1(10), h3(30)]. */
    status_is("o_rem2", t_list_wide_remove(&l, h2), T_LIST_WIDE_OK);
    status_is("o_pof", t_list_wide_pop_front(&l, &v), T_LIST_WIDE_OK);
    u32_is("o_pofv", v, 40U);
    status_is("o_pob", t_list_wide_pop_back(&l, &v), T_LIST_WIDE_OK);
    u32_is("o_pobv", v, 30U);
    status_is("o_pob2", t_list_wide_pop_back(&l, &v), T_LIST_WIDE_OK);
    u32_is("o_pob2v", v, 10U);
    u32_is("o_len0", t_list_wide_len(&l), 0U);
}

static void test_fill_stale_and_lru(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    static t_list_wide_handle_t handles[16];
    static t_list_wide_handle_t lru_h[8];
    static t_u32 lru_k[8];
    t_list_wide_t list;
    t_u32 cap = total_slots();
    t_u32 i;
    t_list_wide_handle_t h = { 0U, 0U };
    t_u32 out = 0U;
    t_u32 hits = 0U;
    t_u32 misses = 0U;

    ok(start_list(&list, &sp, tbl));
    for (i = 0U; i < cap; ++i) {
        t_u32 val = (i + 1U) & 0xFFU;

        ok(t_list_wide_push_back(&list, &val, &handles[i]));
    }
    status_is("f_full", t_list_wide_push_front(&list, &cap, &h), T_LIST_WIDE_FULL);
    h = at(0U, 0U);
    status_is("f_st_full", t_list_wide_insert_after(&list, h, &cap, &h), T_LIST_WIDE_STALE);

    /* Free and verify stale rejections across all handle operations. */
    status_is("f_rem", t_list_wide_remove(&list, handles[5]), T_LIST_WIDE_OK);
    status_is("f_drem", t_list_wide_remove(&list, handles[5]), T_LIST_WIDE_STALE);
    status_is("f_smtf", t_list_wide_move_to_front(&list, handles[5]), T_LIST_WIDE_STALE);
    status_is("f_sins", t_list_wide_insert_after(&list, handles[5], &cap, &h), T_LIST_WIDE_STALE);
    status_is("f_snxt", t_list_wide_next(&list, handles[5], &h), T_LIST_WIDE_STALE);
    status_is("f_sprv", t_list_wide_prev(&list, handles[5], &h), T_LIST_WIDE_STALE);
    status_is("f_sgc", t_list_wide_get_copy(&list, handles[5], &out), T_LIST_WIDE_STALE);
    status_is("f_sput", t_list_wide_put(&list, handles[5], &cap), T_LIST_WIDE_STALE);
    bool_is("f_slive", t_list_wide_is_live(&list, handles[5]), T_FALSE);

    /* Capacity-8 LRU over 100 deterministic accesses (mix of hits and evictions). */
    ok(start_list(&list, &sp, tbl));
    for (i = 0U; i < 8U; ++i) {
        lru_h[i] = at(0U, 0U);
        lru_k[i] = 0U;
    }
    for (i = 0U; i < 100U; ++i) {
        t_u32 key = ((i % 3U) == 0U) ? (i % 5U) : (((i * 7U) + 3U) % 12U);
        t_u32 found = 8U;
        t_u32 j;

        for (j = 0U; j < t_list_wide_len(&list); ++j) {
            if (lru_k[j] == key) {
                found = j;
            }
        }
        if (found < 8U) {
            t_list_wide_handle_t fh = lru_h[found];
            t_u32 fk = lru_k[found];

            hits = hits + 1U;
            ok(t_list_wide_move_to_front(&list, fh));
            for (j = found; j > 0U; --j) {
                lru_h[j] = lru_h[j - 1U];
                lru_k[j] = lru_k[j - 1U];
            }
            lru_h[0] = fh;
            lru_k[0] = fk;
        } else {
            t_u32 evicted = 0U;
            t_list_wide_handle_t nh = { 0U, 0U };
            t_u32 nlen = t_list_wide_len(&list);

            misses = misses + 1U;
            if (nlen == 8U) {
                ok(t_list_wide_pop_back(&list, &evicted));
                t_assert((evicted == lru_k[7]) ? T_TRUE : T_FALSE);
                nlen = 7U;
            }
            ok(t_list_wide_push_front(&list, &key, &nh));
            for (j = nlen; j > 0U; --j) {
                lru_h[j] = lru_h[j - 1U];
                lru_k[j] = lru_k[j - 1U];
            }
            lru_h[0] = nh;
            lru_k[0] = key;
        }
    }
    t_assert(((hits > 0U) && (misses > 0U) && ((hits + misses) == 100U)) ? T_TRUE : T_FALSE);
    {
        t_list_wide_handle_t cur = t_list_wide_first(&list);
        t_u32 ov = 0U;
        t_u32 k;

        for (k = 0U; k < 8U; ++k) {
            t_assert(same(cur, lru_h[k]));
            ok(t_list_wide_get_copy(&list, cur, &ov));
            t_assert((ov == lru_k[k]) ? T_TRUE : T_FALSE);
            ok(t_list_wide_next(&list, cur, &cur));
        }
        t_assert((cur.gen == 0U) ? T_TRUE : T_FALSE);
        cur = t_list_wide_last(&list);
        for (k = 0U; k < 8U; ++k) {
            t_assert(same(cur, lru_h[7U - k]));
            ok(t_list_wide_prev(&list, cur, &cur));
        }
        t_assert((cur.gen == 0U) ? T_TRUE : T_FALSE);
    }
    t_emit_u32("lru_hits", hits);
    t_emit_u32("lru_miss", misses);
    u32_is("lru_len", t_list_wide_len(&list), 8U);
}

static void test_iter_and_faults(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[3];
    t_list_wide_t l;
    t_list_wide_iter_t it;
    t_list_wide_handle_t h0 = { 0U, 0U };
    t_list_wide_handle_t h1 = { 0U, 0U };
    t_list_wide_handle_t got = { 0U, 0U };
    t_u32 k;
    t_u32 out = 0U;
    t_u32 v = 7U;
    t_u32 frame = 0U;

    ok(start_list(&l, &sp, tbl));
    ok(t_list_wide_push_back(&l, &v, &h0));
    v = 8U;
    ok(t_list_wide_push_back(&l, &v, &h1));

    /* Iterator order + put survives + structural invalidation. */
    status_is("i_beg", t_list_wide_iter_begin(&l, &it), T_LIST_WIDE_OK);
    v = 9U;
    status_is("i_put", t_list_wide_put(&l, h0, &v), T_LIST_WIDE_OK);
    status_is("i_n0", t_list_wide_iter_next(&l, &it, &got), T_LIST_WIDE_OK);
    h_is("i_h0", got, h0);
    status_is("i_n1", t_list_wide_iter_next(&l, &it, &got), T_LIST_WIDE_OK);
    h_is("i_h1", got, h1);
    status_is("i_end", t_list_wide_iter_next(&l, &it, &got), T_LIST_WIDE_END);
    status_is("i_beg2", t_list_wide_iter_begin(&l, &it), T_LIST_WIDE_OK);
    status_is("i_mtf", t_list_wide_move_to_front(&l, h1), T_LIST_WIDE_OK);
    status_is("i_inv", t_list_wide_iter_next(&l, &it, &got), T_LIST_WIDE_ITER_INVALIDATED);

    /* EPOCH_LIMIT on push/pop/remove/move_to_front. */
    ok(t_list_wide_push_back(&l, &v, &h1));
    sp.epoch.hi = (t_u32)0xFFFFFFFFUL;
    sp.epoch.lo = (t_u32)0xFFFFFFFFUL;
    status_is("e_pf", t_list_wide_push_front(&l, &v, &h0), T_LIST_WIDE_EPOCH_LIMIT);
    status_is("e_pof", t_list_wide_pop_front(&l, &out), T_LIST_WIDE_EPOCH_LIMIT);
    status_is("e_pob", t_list_wide_pop_back(&l, &out), T_LIST_WIDE_EPOCH_LIMIT);
    status_is("e_rem", t_list_wide_remove(&l, h1), T_LIST_WIDE_EPOCH_LIMIT);
    status_is("e_mtf", t_list_wide_move_to_front(&l, h1), T_LIST_WIDE_EPOCH_LIMIT);
    status_is("e_ins", t_list_wide_insert_after(&l, h1, &v, &h0), T_LIST_WIDE_EPOCH_LIMIT);
    u32_is("e_len", t_list_wide_len(&l), 3U);
    /* One step before the last value there is still one change to count. */
    sp.epoch.lo = (t_u32)0xFFFFFFFEUL;
    status_is("e_rem1", t_list_wide_remove(&l, h1), T_LIST_WIDE_OK);
    status_is("e_pf1", t_list_wide_push_front(&l, &v, &h0), T_LIST_WIDE_EPOCH_LIMIT);

    /* Pin limit -> PAGE_FAULT and mid-op undo rollback when page 1 is saturated. */
    ok(start_list(&l, &sp, tbl));
    for (k = 0U; k < (t_u32)T_LIST_WIDE_PER_PAGE; ++k) {
        ok(t_list_wide_push_back(&l, &k, &h0));
    }
    /* Slot T_LIST_WIDE_PER_PAGE lives on page 1; saturate page 1 pins so push_back rolls back. */
    t_assert((t_page_pin(&sp, 1U, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    tbl[1].pins = (t_u32)T_PAGE_PIN_MAX;
    {
        t_u32 fh0 = l.free_head;
        t_u32 hi0 = l.high;
        t_list_wide_handle_t hd0 = l.head;
        t_list_wide_handle_t tl0 = l.tail;

        status_is("u_pf", t_list_wide_push_back(&l, &v, &h1), T_LIST_WIDE_PAGE_FAULT);
        u32_is("u_len", l.undo_len, 0U);
        u32_is("u_cnt", t_list_wide_len(&l), (t_u32)T_LIST_WIDE_PER_PAGE);
        t_assert(((l.free_head == fh0) && (l.high == hi0)) ? T_TRUE : T_FALSE);
        t_assert(same(l.head, hd0));
        t_assert(same(l.tail, tl0));
    }
    status_is("u_tailn", t_list_wide_next(&l, h0, &got), T_LIST_WIDE_OK);
    h_is("u_tail0", got, at(0U, 0U));
    tbl[1].pins = 1U;
    t_assert((t_page_unpin(&sp, 1U) == T_PAGE_OK) ? T_TRUE : T_FALSE);

    /* Short space (1 page -> FULL after T_LIST_WIDE_PER_PAGE) and foreign frame -> PAGE_FAULT. */
    t_assert((t_page_space_init(&sp, 2U, tbl, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK)
                 ? T_TRUE
                 : T_FALSE);
    ok(t_list_wide_init(&l, &sp));
    for (k = 0U; k < (t_u32)T_LIST_WIDE_PER_PAGE; ++k) {
        ok(t_list_wide_push_back(&l, &k, &h0));
    }
    status_is("s_full", t_list_wide_push_back(&l, &v, &h1), T_LIST_WIDE_FULL);

    t_assert((t_page_space_init(&sp, 3U, tbl, 3U, &T_PAGE_OPS_NONE) == T_PAGE_OK)
                 ? T_TRUE
                 : T_FALSE);
    t_assert((t_page_pin(&sp, 1U, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_pin(&sp, 2U, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    ok(t_list_wide_init(&l, &sp));
    status_is("s_ff", t_list_wide_push_front(&l, &v, &h0), T_LIST_WIDE_PAGE_FAULT);
    u32_is("s_ff_p0", tbl[0].pins, 0U);
}

/* h names no node of l: every call says so, and the list is as before. */
static void refused(t_list_wide_t *l, const t_page_entry_t *tbl, t_list_wide_handle_t h)
{
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_list_wide_handle_t out = { 55U, 56U };
    t_list_wide_handle_t head = l->head;
    t_list_wide_handle_t tail = l->tail;
    t_u32 len = t_list_wide_len(l);
    t_u32 v = 5U;

    status_is("d_rem", t_list_wide_remove(l, h), T_LIST_WIDE_STALE);
    status_is("d_mtf", t_list_wide_move_to_front(l, h), T_LIST_WIDE_STALE);
    status_is("d_ins", t_list_wide_insert_after(l, h, &v, &out), T_LIST_WIDE_STALE);
    status_is("d_nxt", t_list_wide_next(l, h, &out), T_LIST_WIDE_STALE);
    status_is("d_prv", t_list_wide_prev(l, h, &out), T_LIST_WIDE_STALE);
    status_is("d_gc", t_list_wide_get_copy(l, h, &v), T_LIST_WIDE_STALE);
    status_is("d_put", t_list_wide_put(l, h, &v), T_LIST_WIDE_STALE);
    status_is("d_gr", t_list_wide_get_read(l, h, &rp), T_LIST_WIDE_STALE);
    status_is("d_gw", t_list_wide_get_write(l, h, &wp), T_LIST_WIDE_STALE);
    status_is("d_rel", t_list_wide_release(l, h), T_LIST_WIDE_STALE);
    bool_is("d_lv", t_list_wide_is_live(l, h), T_FALSE);
    bool_is("d_np", ((rp == NULL) && (wp == NULL)) ? T_TRUE : T_FALSE, T_TRUE);
    h_is("d_out", out, at(55U, 56U));
    u32_is("d_v", v, 5U);
    u32_is("d_len", t_list_wide_len(l), len);
    u32_is("d_pin", tbl[0].pins, 0U);
    h_is("d_hd", l->head, head);
    h_is("d_tl", l->tail, tail);
}

/* Both words count, all 32 bits of each, in handles and in the links between nodes. */
static void test_whole_words(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    const t_u32 gen = 70000U;
    t_list_wide_t l;
    t_list_wide_handle_t a = { 0U, 0U };
    t_list_wide_handle_t b = { 0U, 0U };
    t_list_wide_handle_t c = { 0U, 0U };
    t_list_wide_handle_t h = { 0U, 0U };
    t_u32 v = 1U;

    ok(start_list(&l, &sp, tbl));
    ok(t_list_wide_push_back(&l, &v, &a));
    ok(t_list_wide_push_back(&l, &v, &b));
    ok(t_list_wide_push_back(&l, &v, &c));
    ok(t_list_wide_remove(&l, b));
    /* Test-only reach: the free slot 1 has seen 69,999 uses. */
    l.frames[tbl[0].frame][1].gen = gen;
    status_is("b_ins", t_list_wide_insert_after(&l, a, &v, &b), T_LIST_WIDE_OK);
    h_is("b_h", b, at(1U, gen));
    status_is("b_nxt", t_list_wide_next(&l, a, &h), T_LIST_WIDE_OK);
    h_is("b_nh", h, b);
    status_is("b_prv", t_list_wide_prev(&l, c, &h), T_LIST_WIDE_OK);
    h_is("b_ph", h, b);
    refused(&l, tbl, at(0U, 0U));
    refused(&l, tbl, at(1U, gen - 1U));
    refused(&l, tbl, at(1U, gen + 1U));
    /* The same low 12 bits, 20 bits and 31 bits. */
    refused(&l, tbl, at(1U, gen - 4096U));
    refused(&l, tbl, at(1U, gen + (t_u32)0x100000UL));
    refused(&l, tbl, at(1U, gen + (t_u32)0x80000000UL));
    refused(&l, tbl, at(0U, gen));
    refused(&l, tbl, at(17U, gen));
    refused(&l, tbl, at((t_u32)0x100001UL, gen));
    refused(&l, tbl, at((t_u32)0x80000001UL, gen));
    refused(&l, tbl, at((t_u32)0xFFFFFFFFUL, 1U));
    status_is("b_mtf", t_list_wide_move_to_front(&l, b), T_LIST_WIDE_OK);
    h_is("b_fst", t_list_wide_first(&l), b);
    status_is("b_rem", t_list_wide_remove(&l, b), T_LIST_WIDE_OK);
    h_is("b_fst2", t_list_wide_first(&l), a);
    u32_is("b_len", t_list_wide_len(&l), 2U);
}

/*
 * release compares the generation: the handle of a removed node is STALE
 * and leaves the pin a newer node holds, also at the pin limit, where no
 * second pin fits.
 */
static void test_release(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    t_list_wide_t l;
    t_list_wide_handle_t old = { 0U, 0U };
    t_list_wide_handle_t h = { 0U, 0U };
    t_u32 *wp = NULL;
    t_u32 v = 1U;

    ok(start_list(&l, &sp, tbl));
    status_is("r_pb", t_list_wide_push_back(&l, &v, &old), T_LIST_WIDE_OK);
    status_is("r_gw", t_list_wide_get_write(&l, old, &wp), T_LIST_WIDE_OK);
    status_is("r_rl", t_list_wide_release(&l, old), T_LIST_WIDE_OK);
    status_is("r_rl2", t_list_wide_release(&l, old), T_LIST_WIDE_PAGE_FAULT);
    status_is("r_rem", t_list_wide_remove(&l, old), T_LIST_WIDE_OK);
    status_is("r_pb2", t_list_wide_push_back(&l, &v, &h), T_LIST_WIDE_OK);
    h_is("r_h", h, at(0U, 2U));
    status_is("r_gw2", t_list_wide_get_write(&l, h, &wp), T_LIST_WIDE_OK);
    *wp = 4U;
    status_is("r_old", t_list_wide_release(&l, old), T_LIST_WIDE_STALE);
    u32_is("r_p1", tbl[0].pins, 1U);
    tbl[0].pins = (t_u32)T_PAGE_PIN_MAX;
    status_is("r_old2", t_list_wide_release(&l, old), T_LIST_WIDE_STALE);
    u32_is("r_pm", tbl[0].pins, (t_u32)T_PAGE_PIN_MAX);
    status_is("r_rm", t_list_wide_release(&l, h), T_LIST_WIDE_OK);
    u32_is("r_pm1", tbl[0].pins, (t_u32)T_PAGE_PIN_MAX - 1U);
    tbl[0].pins = 1U;
    status_is("r_rl3", t_list_wide_release(&l, h), T_LIST_WIDE_OK);
    status_is("r_rl4", t_list_wide_release(&l, h), T_LIST_WIDE_PAGE_FAULT);
    status_is("r_old3", t_list_wide_release(&l, old), T_LIST_WIDE_STALE);
    u32_is("r_p0", tbl[0].pins, 0U);
}

/*
 * A slot goes on after 4,095 nodes, and the last generation is
 * 4,294,967,295. The slot's generation is moved close to each border behind
 * the list's back (test-only reach); the remove at the last one retires the
 * slot, the next node takes another, and no handle to it is live again.
 */
static void test_retire(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_list_wide_t l;
    t_list_wide_handle_t h = { 0U, 0U };
    t_u32 v = 7U;
    t_u32 f;
    t_u32 g;
    t_u32 bad = 0U;

    ok(start_list(&l, &sp, tbl));
    ok(t_list_wide_push_back(&l, &v, &h));
    ok(t_list_wide_remove(&l, h));
    f = tbl[0].frame;
    l.frames[f][0].gen = 4094U;
    for (g = 4094U; g <= 4098U; ++g) {
        bad += (t_list_wide_push_back(&l, &v, &h) == T_LIST_WIDE_OK) ? 0U : 1U;
        bad += (same(h, at(0U, g)) == T_TRUE) ? 0U : 1U;
        bad += (t_list_wide_remove(&l, h) == T_LIST_WIDE_OK) ? 0U : 1U;
        bad += (t_list_wide_remove(&l, h) == T_LIST_WIDE_STALE) ? 0U : 1U;
    }
    u32_is("w_bad", bad, 0U);
    l.frames[f][0].gen = top - 1U;
    status_is("w_a1", t_list_wide_push_back(&l, &v, &h), T_LIST_WIDE_OK);
    h_is("w_h1", h, at(0U, top - 1U));
    status_is("w_r1", t_list_wide_remove(&l, h), T_LIST_WIDE_OK);
    status_is("w_a2", t_list_wide_push_back(&l, &v, &h), T_LIST_WIDE_OK);
    h_is("w_h2", h, at(0U, top));
    bool_is("w_l2", t_list_wide_is_live(&l, h), T_TRUE);
    status_is("w_r2", t_list_wide_remove(&l, h), T_LIST_WIDE_OK);
    u32_is("w_gen", l.frames[f][0].gen, 0U);
    u32_is("w_fh", l.free_head, top);
    status_is("w_a3", t_list_wide_push_back(&l, &v, &h), T_LIST_WIDE_OK);
    h_is("w_h3", h, at(1U, 1U));
    refused(&l, tbl, at(0U, 0U));
    refused(&l, tbl, at(0U, 1U));
    refused(&l, tbl, at(0U, top - 1U));
    refused(&l, tbl, at(0U, top));
}

/*
 * Every slot but one freed at its last generation: nothing can be inserted,
 * though one node is live. With that one retired too, the list is empty and
 * still FULL, until init starts anew.
 */
static void test_used_up(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_list_wide_t l;
    t_u32 cap = total_slots();
    t_list_wide_handle_t h = { 0U, 0U };
    t_u32 v = 3U;
    t_u32 k;

    ok(start_list(&l, &sp, tbl));
    for (k = 0U; k < cap; ++k) {
        t_u32 page = k / (t_u32)T_LIST_WIDE_PER_PAGE;

        ok(t_list_wide_push_front(&l, &v, &h));
        /* Test-only reach: the only live node, first and last, is at its last generation. */
        l.frames[tbl[page].frame][k % (t_u32)T_LIST_WIDE_PER_PAGE].gen = top;
        l.head = at(k, top);
        l.tail = l.head;
        if ((k + 1U) < cap) {
            ok(t_list_wide_pop_back(&l, &v));
        }
    }
    h = at(77U, 78U);
    status_is("z_ins", t_list_wide_insert_after(&l, t_list_wide_first(&l), &v, &h),
              T_LIST_WIDE_FULL);
    status_is("z_pf", t_list_wide_push_front(&l, &v, &h), T_LIST_WIDE_FULL);
    u32_is("z_len", t_list_wide_len(&l), 1U);
    status_is("z_rem", t_list_wide_remove(&l, t_list_wide_first(&l)), T_LIST_WIDE_OK);
    status_is("z_pf0", t_list_wide_push_front(&l, &v, &h), T_LIST_WIDE_FULL);
    status_is("z_pb0", t_list_wide_push_back(&l, &v, &h), T_LIST_WIDE_FULL);
    h_is("z_h", h, at(77U, 78U));
    u32_is("z_len0", t_list_wide_len(&l), 0U);
    status_is("z_re", start_list(&l, &sp, tbl), T_LIST_WIDE_OK);
    status_is("z_new", t_list_wide_push_back(&l, &v, &h), T_LIST_WIDE_OK);
    h_is("z_hn", h, at(0U, 1U));
}

/*
 * A pending undo and a stale handle: a null handle leaves the undo alone, a
 * stale handle of a used slot replays it first and answers PAGE_FAULT while
 * the page cannot be pinned, STALE afterwards. No node changes.
 */
static void test_pending_undo(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    t_list_wide_t l;
    const t_list_wide_handle_t nul = { 0U, 0U };
    t_list_wide_handle_t old = { 0U, 0U };
    t_list_wide_handle_t h = { 0U, 0U };
    t_list_wide_handle_t out = { 55U, 56U };
    t_u32 v = 4U;
    t_u32 op;

    ok(start_list(&l, &sp, tbl));
    ok(t_list_wide_push_back(&l, &v, &h));
    ok(t_list_wide_push_back(&l, &v, &old));
    ok(t_list_wide_remove(&l, old));
    for (op = 0U; op < 3U; ++op) {
        t_list_wide_status_t want = T_LIST_WIDE_PAGE_FAULT;
        t_u32 pass;

        /* Test-only reach: one link to restore, and its page at the pin limit. */
        l.undo_slot[0] = t_list_wide_handle_slot(h);
        l.undo_val[0] = at(0U, 0U);
        l.undo_kind[0] = 0U;
        l.undo_len = 1U;
        tbl[0].pins = (t_u32)T_PAGE_PIN_MAX;
        for (pass = 0U; pass < 2U; ++pass) {
            if (op == 0U) {
                status_is("n_nul", t_list_wide_insert_after(&l, nul, &v, &out), T_LIST_WIDE_STALE);
                status_is("n_ins", t_list_wide_insert_after(&l, old, &v, &out), want);
            } else if (op == 1U) {
                status_is("n_nul", t_list_wide_remove(&l, at(0U, 0U)), T_LIST_WIDE_STALE);
                status_is("n_rem", t_list_wide_remove(&l, old), want);
            } else {
                status_is("n_nul", t_list_wide_move_to_front(&l, at(0U, 0U)), T_LIST_WIDE_STALE);
                status_is("n_mtf", t_list_wide_move_to_front(&l, old), want);
            }
            u32_is("n_und", l.undo_len, 1U - pass);
            tbl[0].pins = 0U;
            want = T_LIST_WIDE_STALE;
        }
    }
    h_is("n_out", out, at(55U, 56U));
    u32_is("n_len", t_list_wide_len(&l), 1U);
    h_is("n_first", t_list_wide_first(&l), h);
}

/*
 * A space whose epoch and access counter pass 2^32 goes on: every change
 * works on both sides, and an iterator from before the border is refused
 * after it, also one whose low word is the same again.
 */
static void test_epoch_carry(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    t_list_wide_t l;
    t_list_wide_iter_t old;
    t_list_wide_iter_t it;
    t_u32 v = 1U;
    t_list_wide_handle_t a = { 0U, 0U };
    t_list_wide_handle_t b = { 0U, 0U };
    t_list_wide_handle_t h = { 0U, 0U };

    status_is("y_ok", start_list(&l, &sp, tbl), T_LIST_WIDE_OK);
    sp.epoch.lo = (t_u32)0xFFFFFFFEUL;
    sp.tick.lo = (t_u32)0xFFFFFFFEUL;
    status_is("y_a", t_list_wide_push_back(&l, &v, &a), T_LIST_WIDE_OK);
    status_is("y_ob", t_list_wide_iter_begin(&l, &old), T_LIST_WIDE_OK);
    u32_is("y_olo", old.epoch.lo, (t_u32)0xFFFFFFFFUL);
    v = 2U;
    status_is("y_b", t_list_wide_push_back(&l, &v, &b), T_LIST_WIDE_OK);
    status_is("y_on", t_list_wide_iter_next(&l, &old, &h), T_LIST_WIDE_ITER_INVALIDATED);
    status_is("y_ib", t_list_wide_iter_begin(&l, &it), T_LIST_WIDE_OK);
    u32_is("y_hi", it.epoch.hi, 1U);
    u32_is("y_lo", it.epoch.lo, 0U);
    status_is("y_mv", t_list_wide_move_to_front(&l, b), T_LIST_WIDE_OK);
    status_is("y_in", t_list_wide_iter_next(&l, &it, &h), T_LIST_WIDE_ITER_INVALIDATED);
    status_is("y_ib2", t_list_wide_iter_begin(&l, &it), T_LIST_WIDE_OK);
    status_is("y_n1", t_list_wide_iter_next(&l, &it, &h), T_LIST_WIDE_OK);
    h_is("y_h1", h, b);
    status_is("y_n2", t_list_wide_iter_next(&l, &it, &h), T_LIST_WIDE_OK);
    h_is("y_h2", h, a);
    status_is("y_n3", t_list_wide_iter_next(&l, &it, &h), T_LIST_WIDE_END);
    status_is("y_pop", t_list_wide_pop_front(&l, &v), T_LIST_WIDE_OK);
    u32_is("y_v", v, 2U);
    old.epoch.lo = sp.epoch.lo;
    status_is("y_ol", t_list_wide_iter_next(&l, &old, &h), T_LIST_WIDE_ITER_INVALIDATED);
    u32_is("y_len", t_list_wide_len(&l), 1U);
    u32_is("y_tk", sp.tick.hi, 1U);
}

int main(void)
{
    test_handles();
    test_bad_args();
    test_ops_and_records();
    test_fill_stale_and_lru();
    test_iter_and_faults();
    test_whole_words();
    test_release();
    test_retire();
    test_used_up();
    test_pending_undo();
    test_epoch_carry();
    return 0;
}
