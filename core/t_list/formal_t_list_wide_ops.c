/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list_wide.h"

/*
 * CBMC proofs for t_list_wide (CP 9.13k, after formal_t_list_ops.c; handles
 * of two words): handles round-trip, plus push_front, push_back, pop_front, pop_back and
 * insert_after from a 2-node + 1-freed-slot list checked against an array
 * model in both forward (head -> next) and backward (tail -> prev) directions.
 */

enum { MODEL_MAX = 4 };

static t_list_wide_t list;
static t_page_space_t space;
static t_page_entry_t table[T_LIST_WIDE_PAGES];

static t_list_wide_handle_t m_ord[MODEL_MAX];
static t_u32 m_val[MODEL_MAX];
static t_u32 m_len;

/* T_TRUE when a and b are the same handle, both words. */
static t_bool same(t_list_wide_handle_t a, t_list_wide_handle_t b)
{
    return ((a.slot == b.slot) && (a.gen == b.gen)) ? T_TRUE : T_FALSE;
}

static t_list_wide_slot_t *slot_at(t_u32 s)
{
    t_u32 page = s >> (t_u32)T_LIST_WIDE_PAGE_SHIFT;
    t_u32 frame;

    t_assert((page < (t_u32)T_LIST_WIDE_PAGES) ? T_TRUE : T_FALSE);
    frame = table[page].frame;
    t_assert((frame < (t_u32)T_LIST_WIDE_PAGES) ? T_TRUE : T_FALSE);
    return &list.frames[frame][s & ((t_u32)T_LIST_WIDE_PER_PAGE - 1U)];
}

static void start_list(void)
{
    t_u32 n = (t_u32)T_LIST_WIDE_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_init(&list, &space) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
}

/* Verify length, both-direction links, payloads, undo_len and pins directly. */
static void check_list(void)
{
    t_u32 i;
    t_list_wide_handle_t cur;

    t_assert((t_list_wide_len(&list) == m_len) ? T_TRUE : T_FALSE);
    t_assert((list.undo_len == 0U) ? T_TRUE : T_FALSE);
    if (m_len == 0U) {
        t_assert((t_list_wide_first(&list).gen == 0U) ? T_TRUE : T_FALSE);
        t_assert((t_list_wide_last(&list).gen == 0U) ? T_TRUE : T_FALSE);
    } else {
        t_assert(same(t_list_wide_first(&list), m_ord[0]));
        t_assert(same(t_list_wide_last(&list), m_ord[m_len - 1U]));
    }
    cur = list.head;
    for (i = 0U; i < (t_u32)MODEL_MAX; ++i) {
        if (i < m_len) {
            const t_list_wide_slot_t *q;

            t_assert(same(cur, m_ord[i]));
            q = slot_at(t_list_wide_handle_slot(cur));
            t_assert((q->rec.prev.slot != (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE);
            t_assert(((cur.gen != 0U) && (q->gen == cur.gen)) ? T_TRUE : T_FALSE);
            t_assert((q->rec.payload == m_val[i]) ? T_TRUE : T_FALSE);
            cur = q->rec.next;
        }
    }
    t_assert((cur.gen == 0U) ? T_TRUE : T_FALSE);
    cur = list.tail;
    for (i = 0U; i < (t_u32)MODEL_MAX; ++i) {
        if (i < m_len) {
            t_u32 idx = (m_len - 1U) - i;
            const t_list_wide_slot_t *q;

            t_assert(same(cur, m_ord[idx]));
            q = slot_at(t_list_wide_handle_slot(cur));
            cur = q->rec.prev;
        }
    }
    t_assert((cur.gen == 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_LIST_WIDE_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* Any slot and generation make a handle of both; generation 0 makes the null handle. */
static void prove_handles(void)
{
    t_u32 s = t_nondet_u32();
    t_u32 g = t_nondet_u32();
    t_list_wide_handle_t h = t_list_wide_handle_pack(s, g);

    t_assert(((h.gen == g) && (h.slot == ((g != 0U) ? s : 0U))) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_handle_slot(h) == h.slot) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_handle_gen(h) == g) ? T_TRUE : T_FALSE);
}

/* Operation op from a 2-node + 1-freed-slot list; pick chooses insert_after's anchor. */
static void prove_ops(t_u32 op, t_u32 pick)
{
    t_u32 v0 = t_nondet_u32();
    t_u32 v1 = t_nondet_u32();
    t_u32 vn = t_nondet_u32();
    t_list_wide_handle_t h0 = { 0U, 0U };
    t_list_wide_handle_t h1 = { 0U, 0U };
    t_list_wide_handle_t htmp = { 0U, 0U };
    t_list_wide_handle_t hnew = { 0U, 0U };
    t_u32 popped = 0U;

    start_list();
    t_assert((t_list_wide_push_back(&list, &v0, &h0) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_push_back(&list, &v1, &h1) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_push_back(&list, &vn, &htmp) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_remove(&list, htmp) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    m_ord[0] = h0;
    m_val[0] = v0;
    m_ord[1] = h1;
    m_val[1] = v1;
    m_len = 2U;

    if (op == 0U) {
        t_assert((t_list_wide_push_front(&list, &vn, &hnew) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert(((hnew.gen != 0U) && (same(hnew, htmp) == T_FALSE)) ? T_TRUE : T_FALSE);
        m_ord[2] = h1;
        m_val[2] = v1;
        m_ord[1] = h0;
        m_val[1] = v0;
        m_ord[0] = hnew;
        m_val[0] = vn;
        m_len = 3U;
    } else if (op == 1U) {
        t_assert((t_list_wide_push_back(&list, &vn, &hnew) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert(((hnew.gen != 0U) && (same(hnew, htmp) == T_FALSE)) ? T_TRUE : T_FALSE);
        m_ord[2] = hnew;
        m_val[2] = vn;
        m_len = 3U;
    } else if (op == 2U) {
        t_assert((t_list_wide_pop_front(&list, &popped) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert((popped == v0) ? T_TRUE : T_FALSE);
        t_assert((t_list_wide_is_live(&list, h0) == T_FALSE) ? T_TRUE : T_FALSE);
        m_ord[0] = h1;
        m_val[0] = v1;
        m_len = 1U;
    } else if (op == 3U) {
        t_assert((t_list_wide_pop_back(&list, &popped) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert((popped == v1) ? T_TRUE : T_FALSE);
        t_assert((t_list_wide_is_live(&list, h1) == T_FALSE) ? T_TRUE : T_FALSE);
        m_len = 1U;
    } else {
        t_list_wide_handle_t anchor = (pick == 0U) ? h0 : h1;

        t_assert((t_list_wide_insert_after(&list, anchor, &vn, &hnew) == T_LIST_WIDE_OK)
                     ? T_TRUE
                     : T_FALSE);
        t_assert((hnew.gen != 0U) ? T_TRUE : T_FALSE);
        if (pick == 0U) {
            m_ord[2] = h1;
            m_val[2] = v1;
            m_ord[1] = hnew;
            m_val[1] = vn;
        } else {
            m_ord[2] = hnew;
            m_val[2] = vn;
        }
        m_len = 3U;
    }
    check_list();
}

int main(void)
{
    t_u32 op;

    prove_handles();
    for (op = 0U; op < 5U; ++op) {
        prove_ops(op, 0U);
    }
    prove_ops(4U, 1U);
    return 0;
}
