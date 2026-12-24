/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list_wide.h"

/*
 * CBMC proof for t_list_wide stale/null handle refusal and iteration
 * (CP 9.13k, after formal_t_list_stale.c): any two words that are not a live
 * handle (null, freed, wrong gen, high slot) return T_LIST_WIDE_STALE
 * without writing outputs or changing the list;
 * iter_begin/iter_next follow list order, survive put, and invalidate on
 * structural change.
 */

static t_list_wide_t list;
static t_page_space_t space;
static t_page_entry_t table[T_LIST_WIDE_PAGES];

/* T_TRUE when a and b are the same handle, both words. */
static t_bool same(t_list_wide_handle_t a, t_list_wide_handle_t b)
{
    return ((a.slot == b.slot) && (a.gen == b.gen)) ? T_TRUE : T_FALSE;
}

static void start_list(void)
{
    t_u32 n = (t_u32)T_LIST_WIDE_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_init(&list, &space) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
}

/* Any non-live handle returns STALE without modifying list or outputs. */
static void prove_stale_untouched(void)
{
    t_list_wide_handle_t h;
    t_u32 op = (t_u32)t_nondet_u8();
    t_u32 v0 = t_nondet_u32();
    t_u32 v1 = t_nondet_u32();
    t_list_wide_handle_t h0 = { 0U, 0U };
    t_list_wide_handle_t h1 = { 0U, 0U };
    t_list_wide_handle_t htmp = { 0U, 0U };
    t_u32 out = 55U;
    t_list_wide_handle_t hout = { 55U, 56U };
    t_u32 val = 88U;
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_u32 fh_before;
    t_u32 hi_before;
    t_list_wide_handle_t head_before;
    t_list_wide_handle_t tail_before;

    t_assume((op < 11U) ? T_TRUE : T_FALSE);
    h.slot = t_nondet_u32();
    h.gen = t_nondet_u32();
    start_list();
    t_assert((t_list_wide_push_back(&list, &v0, &h0) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_push_back(&list, &v1, &h1) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_push_back(&list, &val, &htmp) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_remove(&list, htmp) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assume(((same(h, h0) == T_FALSE) && (same(h, h1) == T_FALSE)) ? T_TRUE : T_FALSE);

    fh_before = list.free_head;
    hi_before = list.high;
    head_before = list.head;
    tail_before = list.tail;
    if (op == 0U) {
        t_assert((t_list_wide_is_live(&list, h) == T_FALSE) ? T_TRUE : T_FALSE);
    } else if (op == 1U) {
        t_assert((t_list_wide_remove(&list, h) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 2U) {
        t_assert((t_list_wide_move_to_front(&list, h) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 3U) {
        t_assert((t_list_wide_insert_after(&list, h, &val, &hout) == T_LIST_WIDE_STALE)
                     ? T_TRUE
                     : T_FALSE);
    } else if (op == 4U) {
        t_assert((t_list_wide_next(&list, h, &hout) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 5U) {
        t_assert((t_list_wide_prev(&list, h, &hout) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 6U) {
        t_assert((t_list_wide_get_copy(&list, h, &out) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 7U) {
        t_assert((t_list_wide_put(&list, h, &val) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 8U) {
        t_assert((t_list_wide_get_read(&list, h, &rp) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 9U) {
        t_assert((t_list_wide_get_write(&list, h, &wp) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_list_wide_release(&list, h) == T_LIST_WIDE_STALE) ? T_TRUE : T_FALSE);
    }
    t_assert(((out == 55U) && (rp == NULL) && (wp == NULL)) ? T_TRUE : T_FALSE);
    t_assert(((hout.slot == 55U) && (hout.gen == 56U)) ? T_TRUE : T_FALSE);
    t_assert(((list.free_head == fh_before) && (list.high == hi_before)) ? T_TRUE : T_FALSE);
    t_assert(same(list.head, head_before));
    t_assert(same(list.tail, tail_before));
    t_assert(((t_list_wide_len(&list) == 2U) && (list.undo_len == 0U)) ? T_TRUE : T_FALSE);
    t_assert(((table[0].pins == 0U) && (table[1].pins == 0U)) ? T_TRUE : T_FALSE);
}

/* Iterators yield list order, survive put, and invalidate on structural change. */
static void prove_iter(void)
{
    t_u32 v0 = t_nondet_u32();
    t_u32 v1 = t_nondet_u32();
    t_u32 v2 = t_nondet_u32();
    t_list_wide_handle_t h0 = { 0U, 0U };
    t_list_wide_handle_t h1 = { 0U, 0U };
    t_list_wide_handle_t got = { 0U, 0U };
    t_list_wide_handle_t prv = { 0U, 0U };
    t_list_wide_iter_t it;

    start_list();
    t_assert((t_list_wide_push_back(&list, &v0, &h0) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_push_back(&list, &v1, &h1) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_iter_begin(&list, &it) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_put(&list, h0, &v2) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_iter_next(&list, &it, &got) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert(same(got, h0));
    t_assert((t_list_wide_iter_next(&list, &it, &got) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert(same(got, h1));
    t_assert((t_list_wide_prev(&list, h1, &prv) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert(same(prv, h0));
    t_assert((t_list_wide_iter_next(&list, &it, &got) == T_LIST_WIDE_END) ? T_TRUE : T_FALSE);

    t_assert((t_list_wide_iter_begin(&list, &it) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    if ((v2 & 1U) == 0U) {
        t_assert((t_list_wide_move_to_front(&list, h1) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_list_wide_remove(&list, h0) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    }
    t_assert((t_list_wide_iter_next(&list, &it, &got) == T_LIST_WIDE_ITER_INVALIDATED)
                 ? T_TRUE
                 : T_FALSE);
}

int main(void)
{
    prove_stale_untouched();
    prove_iter();
    return 0;
}
