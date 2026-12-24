/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list.h"

/*
 * Unit and cross-lane differential tests for core/t_list (CP 7.24).
 * Exercises all 25 exported functions, all 9 status codes, LRU capacity-8
 * 100-access sequence, stale/null handle rejections, a slot that retires at
 * generation 4095 and a list used up that way, short-space FULL,
 * foreign-frame PAGE_FAULT, EPOCH_LIMIT, mid-operation undo rollback on
 * PAGE_FAULT, the undo a stale handle still replays, and a space whose
 * counters pass 2^32. Uses automatic t_list_t objects inside tests (with
 * static tables) so clang 20 TypeSanitizer stays clean and every function
 * frame stays well below 2048 bytes.
 */

static void status_is(const char *tag, t_list_status_t got, t_list_status_t want)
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

static t_u32 total_slots(void)
{
    return (t_u32)T_LIST_PAGES * (t_u32)T_LIST_PER_PAGE;
}

static t_list_status_t start_list(t_list_t *l, t_page_space_t *sp, t_page_entry_t *tbl)
{
    t_u32 n = (t_u32)T_LIST_PAGES;
    t_page_status_t ps = t_page_space_init(sp, n, tbl, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    return t_list_init(l, sp);
}

static void test_handles(void)
{
    t_u32 h = t_list_handle_pack(17U, 3U);

    u32_is("h_slot", t_list_handle_slot(h), 17U);
    u32_is("h_gen", t_list_handle_gen(h), 3U);
    u32_is("h_null_g0", t_list_handle_pack(0U, 0U), 0U);
    u32_is("h_null_hi", t_list_handle_pack((t_u32)0x100000UL, 1U), 0U);
    u32_is("h_null_gm", t_list_handle_pack(0U, (t_u32)T_LIST_GEN_MAX + 1U), 0U);
    u32_is("h_gn_0", t_list_gen_next(0U), 0U);
    u32_is("h_gn_1", t_list_gen_next(1U), 2U);
    u32_is("h_gn_max", t_list_gen_next((t_u32)T_LIST_GEN_MAX), 0U);
}

static void test_bad_args(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    t_list_t l;
    t_list_t bad;
    t_list_iter_t it;
    t_u32 v = 1U;
    t_u32 out = 0U;
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;

    bad.space = NULL;
    status_is("a_init_nl", t_list_init(NULL, &sp), T_LIST_ERR_ARG);
    status_is("a_init_ns", t_list_init(&l, NULL), T_LIST_ERR_ARG);
    status_is("a_init_us", t_list_init(&l, &sp), T_LIST_ERR_ARG);
    status_is("a_init_ok", start_list(&l, &sp, tbl), T_LIST_OK);

    u32_is("a_first_bad", t_list_first(&bad), 0U);
    u32_is("a_last_bad", t_list_last(&bad), 0U);
    u32_is("a_len_bad", t_list_len(&bad), 0U);
    bool_is("a_live_bad", t_list_is_live(&bad, 0U), T_FALSE);

    status_is("a_pf_nv", t_list_push_front(&l, NULL, &out), T_LIST_ERR_ARG);
    status_is("a_pf_nh", t_list_push_front(&l, &v, NULL), T_LIST_ERR_ARG);
    status_is("a_pb_nv", t_list_push_back(&l, NULL, &out), T_LIST_ERR_ARG);
    status_is("a_pof_no", t_list_pop_front(&l, NULL), T_LIST_ERR_ARG);
    status_is("a_pob_no", t_list_pop_back(&l, NULL), T_LIST_ERR_ARG);
    status_is("a_ins_nv", t_list_insert_after(&l, 0U, NULL, &out), T_LIST_ERR_ARG);
    status_is("a_rem_nl", t_list_remove(NULL, 0U), T_LIST_ERR_ARG);
    status_is("a_mtf_nl", t_list_move_to_front(NULL, 0U), T_LIST_ERR_ARG);
    status_is("a_nxt_no", t_list_next(&l, 0U, NULL), T_LIST_ERR_ARG);
    status_is("a_prv_no", t_list_prev(&l, 0U, NULL), T_LIST_ERR_ARG);
    status_is("a_gc_no", t_list_get_copy(&l, 0U, NULL), T_LIST_ERR_ARG);
    status_is("a_put_ni", t_list_put(&l, 0U, NULL), T_LIST_ERR_ARG);
    status_is("a_gr_no", t_list_get_read(&l, 0U, NULL), T_LIST_ERR_ARG);
    status_is("a_gw_no", t_list_get_write(&l, 0U, NULL), T_LIST_ERR_ARG);
    status_is("a_rel_nl", t_list_release(NULL, 0U), T_LIST_ERR_ARG);
    status_is("a_ib_ni", t_list_iter_begin(&l, NULL), T_LIST_ERR_ARG);
    status_is("a_in_no", t_list_iter_next(&l, &it, NULL), T_LIST_ERR_ARG);

    /* Empty pop checks. */
    status_is("a_pof_em", t_list_pop_front(&l, &out), T_LIST_EMPTY);
    status_is("a_pob_em", t_list_pop_back(&l, &out), T_LIST_EMPTY);

    /* Corrupt struct fields fail list_valid. */
    l.high = total_slots() + 1U;
    status_is("a_corrupt", t_list_get_read(&l, 1U, &rp), T_LIST_ERR_ARG);
    status_is("a_corrupt2", t_list_get_write(&l, 1U, &wp), T_LIST_ERR_ARG);
}

static void test_ops_and_records(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    t_list_t l;
    t_u32 h1 = 0U;
    t_u32 h2 = 0U;
    t_u32 h3 = 0U;
    t_u32 h4 = 0U;
    t_u32 v = 0U;
    t_u32 nxt = 0U;
    t_u32 prv = 0U;
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;

    t_assert((start_list(&l, &sp, tbl) == T_LIST_OK) ? T_TRUE : T_FALSE);
    v = 10U;
    status_is("o_pf1", t_list_push_front(&l, &v, &h1), T_LIST_OK);
    v = 30U;
    status_is("o_pb3", t_list_push_back(&l, &v, &h3), T_LIST_OK);
    v = 20U;
    status_is("o_ins2", t_list_insert_after(&l, h1, &v, &h2), T_LIST_OK);
    v = 40U;
    status_is("o_ins4", t_list_insert_after(&l, h3, &v, &h4), T_LIST_OK);
    u32_is("o_len4", t_list_len(&l), 4U);
    u32_is("o_first", t_list_first(&l), h1);
    u32_is("o_last", t_list_last(&l), h4);

    /* Forward and backward links: [10, 20, 30, 40]. */
    status_is("o_n1", t_list_next(&l, h1, &nxt), T_LIST_OK);
    u32_is("o_n1v", nxt, h2);
    status_is("o_p4", t_list_prev(&l, h4, &prv), T_LIST_OK);
    u32_is("o_p4v", prv, h3);

    /* Payload accessors: get_copy, put, get_read, get_write, release. */
    status_is("o_gc", t_list_get_copy(&l, h2, &v), T_LIST_OK);
    u32_is("o_gcv", v, 20U);
    v = 25U;
    status_is("o_put", t_list_put(&l, h2, &v), T_LIST_OK);
    status_is("o_gr", t_list_get_read(&l, h2, &rp), T_LIST_OK);
    u32_is("o_grv", *rp, 25U);
    status_is("o_rel1", t_list_release(&l, h2), T_LIST_OK);
    status_is("o_gw", t_list_get_write(&l, h2, &wp), T_LIST_OK);
    *wp = 22U;
    status_is("o_rel2", t_list_release(&l, h2), T_LIST_OK);
    status_is("o_rel_ex", t_list_release(&l, h2), T_LIST_PAGE_FAULT);
    status_is("o_rel_st", t_list_release(&l, 0U), T_LIST_STALE);

    /* move_to_front (head no-op, middle, tail) and remove/pop. */
    status_is("o_mtf_h", t_list_move_to_front(&l, h1), T_LIST_OK);
    status_is("o_mtf_m", t_list_move_to_front(&l, h2), T_LIST_OK);
    u32_is("o_first2", t_list_first(&l), h2);
    status_is("o_mtf_t", t_list_move_to_front(&l, h4), T_LIST_OK);
    u32_is("o_first4", t_list_first(&l), h4);
    u32_is("o_last3", t_list_last(&l), h3);

    /* Order is now [h4(40), h2(22), h1(10), h3(30)]. */
    status_is("o_rem2", t_list_remove(&l, h2), T_LIST_OK);
    status_is("o_pof", t_list_pop_front(&l, &v), T_LIST_OK);
    u32_is("o_pofv", v, 40U);
    status_is("o_pob", t_list_pop_back(&l, &v), T_LIST_OK);
    u32_is("o_pobv", v, 30U);
    status_is("o_pob2", t_list_pop_back(&l, &v), T_LIST_OK);
    u32_is("o_pob2v", v, 10U);
    u32_is("o_len0", t_list_len(&l), 0U);
}

static void test_fill_stale_and_lru(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    static t_u32 handles[16];
    static t_u32 lru_h[8];
    static t_u32 lru_k[8];
    t_list_t list;
    t_u32 cap = total_slots();
    t_u32 i;
    t_u32 h = 0U;
    t_u32 out = 0U;
    t_u32 hits = 0U;
    t_u32 misses = 0U;

    t_assert((start_list(&list, &sp, tbl) == T_LIST_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < cap; ++i) {
        t_u32 val = (i + 1U) & 0xFFU;

        t_assert((t_list_push_back(&list, &val, &handles[i]) == T_LIST_OK) ? T_TRUE : T_FALSE);
    }
    status_is("f_full", t_list_push_front(&list, &cap, &h), T_LIST_FULL);
    status_is("f_st_full", t_list_insert_after(&list, 0U, &cap, &h), T_LIST_STALE);

    /* Free and verify stale rejections across all handle operations. */
    status_is("f_rem", t_list_remove(&list, handles[5]), T_LIST_OK);
    status_is("f_drem", t_list_remove(&list, handles[5]), T_LIST_STALE);
    status_is("f_smtf", t_list_move_to_front(&list, handles[5]), T_LIST_STALE);
    status_is("f_sins", t_list_insert_after(&list, handles[5], &cap, &h), T_LIST_STALE);
    status_is("f_snxt", t_list_next(&list, handles[5], &out), T_LIST_STALE);
    status_is("f_sprv", t_list_prev(&list, handles[5], &out), T_LIST_STALE);
    status_is("f_sgc", t_list_get_copy(&list, handles[5], &out), T_LIST_STALE);
    status_is("f_sput", t_list_put(&list, handles[5], &cap), T_LIST_STALE);
    bool_is("f_slive", t_list_is_live(&list, handles[5]), T_FALSE);

    /* Capacity-8 LRU over 100 deterministic accesses (mix of hits and evictions). */
    t_assert((start_list(&list, &sp, tbl) == T_LIST_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 8U; ++i) {
        lru_h[i] = 0U;
        lru_k[i] = 0U;
    }
    for (i = 0U; i < 100U; ++i) {
        t_u32 key = ((i % 3U) == 0U) ? (i % 5U) : (((i * 7U) + 3U) % 12U);
        t_u32 found = 8U;
        t_u32 j;

        for (j = 0U; j < t_list_len(&list); ++j) {
            if (lru_k[j] == key) {
                found = j;
            }
        }
        if (found < 8U) {
            t_u32 fh = lru_h[found];
            t_u32 fk = lru_k[found];

            hits = hits + 1U;
            t_assert((t_list_move_to_front(&list, fh) == T_LIST_OK) ? T_TRUE : T_FALSE);
            for (j = found; j > 0U; --j) {
                lru_h[j] = lru_h[j - 1U];
                lru_k[j] = lru_k[j - 1U];
            }
            lru_h[0] = fh;
            lru_k[0] = fk;
        } else {
            t_u32 evicted = 0U;
            t_u32 nh = 0U;
            t_u32 nlen = t_list_len(&list);

            misses = misses + 1U;
            if (nlen == 8U) {
                t_assert((t_list_pop_back(&list, &evicted) == T_LIST_OK) ? T_TRUE : T_FALSE);
                t_assert((evicted == lru_k[7]) ? T_TRUE : T_FALSE);
                nlen = 7U;
            }
            t_assert((t_list_push_front(&list, &key, &nh) == T_LIST_OK) ? T_TRUE : T_FALSE);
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
        t_u32 cur = t_list_first(&list);
        t_u32 ov = 0U;
        t_u32 k;

        for (k = 0U; k < 8U; ++k) {
            t_assert((cur == lru_h[k]) ? T_TRUE : T_FALSE);
            t_assert((t_list_get_copy(&list, cur, &ov) == T_LIST_OK) ? T_TRUE : T_FALSE);
            t_assert((ov == lru_k[k]) ? T_TRUE : T_FALSE);
            t_assert((t_list_next(&list, cur, &cur) == T_LIST_OK) ? T_TRUE : T_FALSE);
        }
        t_assert((cur == 0U) ? T_TRUE : T_FALSE);
        cur = t_list_last(&list);
        for (k = 0U; k < 8U; ++k) {
            t_assert((cur == lru_h[7U - k]) ? T_TRUE : T_FALSE);
            t_assert((t_list_prev(&list, cur, &cur) == T_LIST_OK) ? T_TRUE : T_FALSE);
        }
        t_assert((cur == 0U) ? T_TRUE : T_FALSE);
    }
    t_emit_u32("lru_hits", hits);
    t_emit_u32("lru_miss", misses);
    u32_is("lru_len", t_list_len(&list), 8U);
}

static void test_iter_retire_and_faults(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[3];
    t_list_t l;
    t_list_iter_t it;
    t_u32 h0 = 0U;
    t_u32 h1 = 0U;
    t_u32 h2 = 0U;
    t_u32 got = 0U;
    t_u32 v = 7U;
    t_u32 frame = 0U;

    t_assert((start_list(&l, &sp, tbl) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&l, &v, &h0) == T_LIST_OK) ? T_TRUE : T_FALSE);
    v = 8U;
    t_assert((t_list_push_back(&l, &v, &h1) == T_LIST_OK) ? T_TRUE : T_FALSE);

    /* Iterator order + put survives + structural invalidation. */
    status_is("i_beg", t_list_iter_begin(&l, &it), T_LIST_OK);
    v = 9U;
    status_is("i_put", t_list_put(&l, h0, &v), T_LIST_OK);
    status_is("i_n0", t_list_iter_next(&l, &it, &got), T_LIST_OK);
    u32_is("i_h0", got, h0);
    status_is("i_n1", t_list_iter_next(&l, &it, &got), T_LIST_OK);
    u32_is("i_h1", got, h1);
    status_is("i_end", t_list_iter_next(&l, &it, &got), T_LIST_END);
    status_is("i_beg2", t_list_iter_begin(&l, &it), T_LIST_OK);
    status_is("i_mtf", t_list_move_to_front(&l, h1), T_LIST_OK);
    status_is("i_inv", t_list_iter_next(&l, &it, &got), T_LIST_ITER_INVALIDATED);

    /* Generations 4094 and 4095, then the slot retires and the next one is used. */
    t_assert((start_list(&l, &sp, tbl) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&l, &v, &h0) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_remove(&l, h0) == T_LIST_OK) ? T_TRUE : T_FALSE);
    l.frames[tbl[0].frame][0].meta = (t_u32)T_LIST_GEN_MAX - 1U;
    t_assert((t_list_push_back(&l, &v, &h0) == T_LIST_OK) ? T_TRUE : T_FALSE);
    u32_is("w_g1", t_list_handle_gen(h0), (t_u32)T_LIST_GEN_MAX - 1U);
    t_assert((t_list_remove(&l, h0) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&l, &v, &h1) == T_LIST_OK) ? T_TRUE : T_FALSE);
    u32_is("w_g2", t_list_handle_gen(h1), (t_u32)T_LIST_GEN_MAX);
    t_assert((t_list_remove(&l, h1) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&l, &v, &h2) == T_LIST_OK) ? T_TRUE : T_FALSE);
    u32_is("w_g3", t_list_handle_gen(h2), 1U);
    u32_is("w_s3", t_list_handle_slot(h2), 1U);
    u32_is("w_word", l.frames[tbl[0].frame][0].meta, 0U);
    bool_is("w_old", t_list_is_live(&l, t_list_handle_pack(0U, 1U)), T_FALSE);
    bool_is("w_last", t_list_is_live(&l, h1), T_FALSE);
    status_is("w_orem", t_list_remove(&l, t_list_handle_pack(0U, 1U)), T_LIST_STALE);
    u32_is("w_len", t_list_len(&l), 1U);

    /* EPOCH_LIMIT on push/pop/remove/move_to_front. */
    t_assert((t_list_push_back(&l, &v, &h1) == T_LIST_OK) ? T_TRUE : T_FALSE);
    sp.epoch.hi = (t_u32)0xFFFFFFFFUL;
    sp.epoch.lo = (t_u32)0xFFFFFFFFUL;
    status_is("e_pf", t_list_push_front(&l, &v, &h0), T_LIST_EPOCH_LIMIT);
    status_is("e_pof", t_list_pop_front(&l, &got), T_LIST_EPOCH_LIMIT);
    status_is("e_pob", t_list_pop_back(&l, &got), T_LIST_EPOCH_LIMIT);
    status_is("e_rem", t_list_remove(&l, h1), T_LIST_EPOCH_LIMIT);
    status_is("e_mtf", t_list_move_to_front(&l, h1), T_LIST_EPOCH_LIMIT);
    status_is("e_ins", t_list_insert_after(&l, h1, &v, &h0), T_LIST_EPOCH_LIMIT);
    u32_is("e_len", t_list_len(&l), 2U);
    /* One step before the last value there is still one change to count. */
    sp.epoch.lo = (t_u32)0xFFFFFFFEUL;
    status_is("e_rem1", t_list_remove(&l, h1), T_LIST_OK);
    status_is("e_pf1", t_list_push_front(&l, &v, &h0), T_LIST_EPOCH_LIMIT);

    /* Pin limit -> PAGE_FAULT and mid-op undo rollback when page 1 is saturated. */
    t_assert((start_list(&l, &sp, tbl) == T_LIST_OK) ? T_TRUE : T_FALSE);
    for (got = 0U; got < (t_u32)T_LIST_PER_PAGE; ++got) {
        t_assert((t_list_push_back(&l, &got, &h0) == T_LIST_OK) ? T_TRUE : T_FALSE);
    }
    /* Slot T_LIST_PER_PAGE lives on page 1; saturate page 1 pins so push_back rolls back. */
    t_assert((t_page_pin(&sp, 1U, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    tbl[1].pins = (t_u32)T_PAGE_PIN_MAX;
    {
        t_u32 fh0 = l.free_head;
        t_u32 hi0 = l.high;
        t_u32 hd0 = l.head;
        t_u32 tl0 = l.tail;

        status_is("u_pf", t_list_push_back(&l, &v, &h1), T_LIST_PAGE_FAULT);
        u32_is("u_len", l.undo_len, 0U);
        u32_is("u_cnt", t_list_len(&l), (t_u32)T_LIST_PER_PAGE);
        t_assert(((l.free_head == fh0) && (l.high == hi0)) ? T_TRUE : T_FALSE);
        t_assert(((l.head == hd0) && (l.tail == tl0)) ? T_TRUE : T_FALSE);
    }
    status_is("u_tailn", t_list_next(&l, h0, &got), T_LIST_OK);
    u32_is("u_tail0", got, 0U);
    tbl[1].pins = 1U;
    t_assert((t_page_unpin(&sp, 1U) == T_PAGE_OK) ? T_TRUE : T_FALSE);

    /* Short space (1 page -> FULL after T_LIST_PER_PAGE) and foreign frame -> PAGE_FAULT. */
    t_assert((t_page_space_init(&sp, 2U, tbl, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK)
                 ? T_TRUE
                 : T_FALSE);
    t_assert((t_list_init(&l, &sp) == T_LIST_OK) ? T_TRUE : T_FALSE);
    for (got = 0U; got < (t_u32)T_LIST_PER_PAGE; ++got) {
        t_assert((t_list_push_back(&l, &got, &h0) == T_LIST_OK) ? T_TRUE : T_FALSE);
    }
    status_is("s_full", t_list_push_back(&l, &v, &h1), T_LIST_FULL);

    t_assert((t_page_space_init(&sp, 3U, tbl, 3U, &T_PAGE_OPS_NONE) == T_PAGE_OK)
                 ? T_TRUE
                 : T_FALSE);
    t_assert((t_page_pin(&sp, 1U, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_pin(&sp, 2U, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_init(&l, &sp) == T_LIST_OK) ? T_TRUE : T_FALSE);
    status_is("s_ff", t_list_push_front(&l, &v, &h0), T_LIST_PAGE_FAULT);
    u32_is("s_ff_p0", tbl[0].pins, 0U);
}

/*
 * Every slot but one freed at its last generation: nothing can be inserted,
 * though one node is live. With that one retired too, the list is empty and
 * still FULL, until init starts anew.
 */
static void test_used_up(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    t_list_t l;
    t_u32 cap = total_slots();
    t_u32 h = 0U;
    t_u32 v = 3U;
    t_u32 k;

    t_assert((start_list(&l, &sp, tbl) == T_LIST_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < cap; ++k) {
        t_assert((t_list_push_front(&l, &v, &h) == T_LIST_OK) ? T_TRUE : T_FALSE);
        /* Test-only reach: the only live node, first and last, is at generation 4095. */
        l.frames[tbl[k / (t_u32)T_LIST_PER_PAGE].frame][k % (t_u32)T_LIST_PER_PAGE].meta =
            (t_u32)0x1FFFUL;
        l.head = t_list_handle_pack(k, (t_u32)T_LIST_GEN_MAX);
        l.tail = l.head;
        if ((k + 1U) < cap) {
            t_assert((t_list_pop_back(&l, &v) == T_LIST_OK) ? T_TRUE : T_FALSE);
        }
    }
    h = 77U;
    status_is("z_ins", t_list_insert_after(&l, t_list_first(&l), &v, &h), T_LIST_FULL);
    status_is("z_pf", t_list_push_front(&l, &v, &h), T_LIST_FULL);
    u32_is("z_len", t_list_len(&l), 1U);
    status_is("z_rem", t_list_remove(&l, t_list_first(&l)), T_LIST_OK);
    status_is("z_pf0", t_list_push_front(&l, &v, &h), T_LIST_FULL);
    status_is("z_pb0", t_list_push_back(&l, &v, &h), T_LIST_FULL);
    u32_is("z_h", h, 77U);
    u32_is("z_len0", t_list_len(&l), 0U);
    status_is("z_re", start_list(&l, &sp, tbl), T_LIST_OK);
    status_is("z_new", t_list_push_back(&l, &v, &h), T_LIST_OK);
    u32_is("z_hn", h, t_list_handle_pack(0U, 1U));
}

/*
 * A pending undo and a stale handle: a null handle leaves the undo alone, a
 * stale handle of a used slot replays it first and answers PAGE_FAULT while
 * the page cannot be pinned, STALE afterwards. No node changes.
 */
static void test_pending_undo(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    t_list_t l;
    t_u32 old = 0U;
    t_u32 h = 0U;
    t_u32 out = 55U;
    t_u32 v = 4U;
    t_u32 op;

    t_assert((start_list(&l, &sp, tbl) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&l, &v, &h) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&l, &v, &old) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_remove(&l, old) == T_LIST_OK) ? T_TRUE : T_FALSE);
    for (op = 0U; op < 3U; ++op) {
        t_list_status_t want = T_LIST_PAGE_FAULT;
        t_u32 pass;

        /* Test-only reach: one link to restore, and its page at the pin limit. */
        l.undo_slot[0] = t_list_handle_slot(h);
        l.undo_val[0] = 0U;
        l.undo_kind[0] = 0U;
        l.undo_len = 1U;
        tbl[0].pins = (t_u32)T_PAGE_PIN_MAX;
        for (pass = 0U; pass < 2U; ++pass) {
            if (op == 0U) {
                status_is("n_nul", t_list_insert_after(&l, 0U, &v, &out), T_LIST_STALE);
                status_is("n_ins", t_list_insert_after(&l, old, &v, &out), want);
            } else if (op == 1U) {
                status_is("n_nul", t_list_remove(&l, 0U), T_LIST_STALE);
                status_is("n_rem", t_list_remove(&l, old), want);
            } else {
                status_is("n_nul", t_list_move_to_front(&l, 0U), T_LIST_STALE);
                status_is("n_mtf", t_list_move_to_front(&l, old), want);
            }
            u32_is("n_und", l.undo_len, 1U - pass);
            tbl[0].pins = 0U;
            want = T_LIST_STALE;
        }
    }
    u32_is("n_out", out, 55U);
    u32_is("n_len", t_list_len(&l), 1U);
    u32_is("n_first", t_list_first(&l), h);
}

/*
 * A space whose epoch and access counter pass 2^32 goes on: every change
 * works on both sides, and an iterator from before the border is refused
 * after it, also one whose low word is the same again.
 */
static void test_epoch_carry(void)
{
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    t_list_t l;
    t_list_iter_t old;
    t_list_iter_t it;
    t_u32 v = 1U;
    t_u32 a = 0U;
    t_u32 b = 0U;
    t_u32 h = 0U;

    status_is("y_ok", start_list(&l, &sp, tbl), T_LIST_OK);
    sp.epoch.lo = (t_u32)0xFFFFFFFEUL;
    sp.tick.lo = (t_u32)0xFFFFFFFEUL;
    status_is("y_a", t_list_push_back(&l, &v, &a), T_LIST_OK);
    status_is("y_ob", t_list_iter_begin(&l, &old), T_LIST_OK);
    u32_is("y_olo", old.epoch.lo, (t_u32)0xFFFFFFFFUL);
    v = 2U;
    status_is("y_b", t_list_push_back(&l, &v, &b), T_LIST_OK);
    status_is("y_on", t_list_iter_next(&l, &old, &h), T_LIST_ITER_INVALIDATED);
    status_is("y_ib", t_list_iter_begin(&l, &it), T_LIST_OK);
    u32_is("y_hi", it.epoch.hi, 1U);
    u32_is("y_lo", it.epoch.lo, 0U);
    status_is("y_mv", t_list_move_to_front(&l, b), T_LIST_OK);
    status_is("y_in", t_list_iter_next(&l, &it, &h), T_LIST_ITER_INVALIDATED);
    status_is("y_ib2", t_list_iter_begin(&l, &it), T_LIST_OK);
    status_is("y_n1", t_list_iter_next(&l, &it, &h), T_LIST_OK);
    u32_is("y_h1", h, b);
    status_is("y_n2", t_list_iter_next(&l, &it, &h), T_LIST_OK);
    u32_is("y_h2", h, a);
    status_is("y_n3", t_list_iter_next(&l, &it, &h), T_LIST_END);
    status_is("y_pop", t_list_pop_front(&l, &v), T_LIST_OK);
    u32_is("y_v", v, 2U);
    old.epoch.lo = sp.epoch.lo;
    status_is("y_ol", t_list_iter_next(&l, &old, &h), T_LIST_ITER_INVALIDATED);
    u32_is("y_len", t_list_len(&l), 1U);
    u32_is("y_tk", sp.tick.hi, 1U);
}

int main(void)
{
    test_handles();
    test_bad_args();
    test_ops_and_records();
    test_fill_stale_and_lru();
    test_iter_retire_and_faults();
    test_used_up();
    test_pending_undo();
    test_epoch_carry();
    return 0;
}
