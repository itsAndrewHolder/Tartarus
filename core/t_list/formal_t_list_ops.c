/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list.h"

/*
 * CBMC proofs for core/t_list (CP 7.24): handles round-trip and generation
 * wrap (skipping 0), plus push_front, push_back, pop_front, pop_back and
 * insert_after from a 2-node + 1-freed-slot list checked against an array
 * model in both forward (head -> next) and backward (tail -> prev) directions.
 */

enum { MODEL_MAX = 4 };

static t_list_t list;
static t_page_space_t space;
static t_page_entry_t table[T_LIST_PAGES];

static t_u32 m_ord[MODEL_MAX];
static t_u32 m_val[MODEL_MAX];
static t_u32 m_len;

static t_list_slot_t *slot_at(t_u32 s)
{
    t_u32 page = s >> (t_u32)T_LIST_PAGE_SHIFT;
    t_u32 frame;

    t_assert((page < (t_u32)T_LIST_PAGES) ? T_TRUE : T_FALSE);
    frame = table[page].frame;
    t_assert((frame < (t_u32)T_LIST_PAGES) ? T_TRUE : T_FALSE);
    return &list.frames[frame][s & ((t_u32)T_LIST_PER_PAGE - 1U)];
}

static void start_list(void)
{
    t_u32 n = (t_u32)T_LIST_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_init(&list, &space) == T_LIST_OK) ? T_TRUE : T_FALSE);
}

/* Verify length, both-direction links, payloads, undo_len and pins directly. */
static void check_list(void)
{
    t_u32 i;
    t_u32 cur;

    t_assert((t_list_len(&list) == m_len) ? T_TRUE : T_FALSE);
    t_assert((list.undo_len == 0U) ? T_TRUE : T_FALSE);
    if (m_len == 0U) {
        t_assert((t_list_first(&list) == 0U) ? T_TRUE : T_FALSE);
        t_assert((t_list_last(&list) == 0U) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_list_first(&list) == m_ord[0]) ? T_TRUE : T_FALSE);
        t_assert((t_list_last(&list) == m_ord[m_len - 1U]) ? T_TRUE : T_FALSE);
    }
    cur = list.head;
    for (i = 0U; i < (t_u32)MODEL_MAX; ++i) {
        if (i < m_len) {
            const t_list_slot_t *q;

            t_assert((cur == m_ord[i]) ? T_TRUE : T_FALSE);
            q = slot_at(t_list_handle_slot(cur));
            t_assert((((q->meta >> 12U) & 1U) == 1U) ? T_TRUE : T_FALSE);
            t_assert(((q->meta & 4095U) == t_list_handle_gen(cur)) ? T_TRUE : T_FALSE);
            t_assert((q->rec.payload == m_val[i]) ? T_TRUE : T_FALSE);
            cur = q->rec.next;
        }
    }
    t_assert((cur == 0U) ? T_TRUE : T_FALSE);
    cur = list.tail;
    for (i = 0U; i < (t_u32)MODEL_MAX; ++i) {
        if (i < m_len) {
            t_u32 idx = (m_len - 1U) - i;
            const t_list_slot_t *q;

            t_assert((cur == m_ord[idx]) ? T_TRUE : T_FALSE);
            q = slot_at(t_list_handle_slot(cur));
            cur = q->rec.prev;
        }
    }
    t_assert((cur == 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_LIST_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* Handles round-trip and generation wrap skips 0. */
static void prove_handles(void)
{
    t_u32 s = t_nondet_u32();
    t_u32 g = t_nondet_u32();
    t_u32 h = t_list_handle_pack(s, g);
    t_u32 n = t_list_gen_next(g);

    if ((s < (t_u32)0x100000UL) && (g >= 1U) && (g <= (t_u32)T_LIST_GEN_MAX)) {
        t_assert((h != 0U) ? T_TRUE : T_FALSE);
        t_assert((t_list_handle_slot(h) == s) ? T_TRUE : T_FALSE);
        t_assert((t_list_handle_gen(h) == g) ? T_TRUE : T_FALSE);
    } else {
        t_assert((h == 0U) ? T_TRUE : T_FALSE);
    }
    t_assert(((n >= 1U) && (n <= (t_u32)T_LIST_GEN_MAX)) ? T_TRUE : T_FALSE);
    if ((g >= 1U) && (g < (t_u32)T_LIST_GEN_MAX)) {
        t_assert((n == (g + 1U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((n == 1U) ? T_TRUE : T_FALSE);
    }
}

/* Symbolic push/pop/insert_after from a 2-node + 1-freed-slot list. */
static void prove_ops(void)
{
    t_u32 op = (t_u32)t_nondet_u8();
    t_u32 pick = (t_u32)t_nondet_u8();
    t_u32 v0 = t_nondet_u32();
    t_u32 v1 = t_nondet_u32();
    t_u32 vn = t_nondet_u32();
    t_u32 h0 = 0U;
    t_u32 h1 = 0U;
    t_u32 htmp = 0U;
    t_u32 hnew = 0U;
    t_u32 popped = 0U;

    t_assume((op < 5U) ? T_TRUE : T_FALSE);
    t_assume((pick < 2U) ? T_TRUE : T_FALSE);
    start_list();
    t_assert((t_list_push_back(&list, &v0, &h0) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&list, &v1, &h1) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&list, &vn, &htmp) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_remove(&list, htmp) == T_LIST_OK) ? T_TRUE : T_FALSE);
    m_ord[0] = h0;
    m_val[0] = v0;
    m_ord[1] = h1;
    m_val[1] = v1;
    m_len = 2U;

    if (op == 0U) {
        t_assert((t_list_push_front(&list, &vn, &hnew) == T_LIST_OK) ? T_TRUE : T_FALSE);
        t_assert(((hnew != 0U) && (hnew != htmp)) ? T_TRUE : T_FALSE);
        m_ord[2] = h1;
        m_val[2] = v1;
        m_ord[1] = h0;
        m_val[1] = v0;
        m_ord[0] = hnew;
        m_val[0] = vn;
        m_len = 3U;
    } else if (op == 1U) {
        t_assert((t_list_push_back(&list, &vn, &hnew) == T_LIST_OK) ? T_TRUE : T_FALSE);
        t_assert(((hnew != 0U) && (hnew != htmp)) ? T_TRUE : T_FALSE);
        m_ord[2] = hnew;
        m_val[2] = vn;
        m_len = 3U;
    } else if (op == 2U) {
        t_assert((t_list_pop_front(&list, &popped) == T_LIST_OK) ? T_TRUE : T_FALSE);
        t_assert((popped == v0) ? T_TRUE : T_FALSE);
        t_assert((t_list_is_live(&list, h0) == T_FALSE) ? T_TRUE : T_FALSE);
        m_ord[0] = h1;
        m_val[0] = v1;
        m_len = 1U;
    } else if (op == 3U) {
        t_assert((t_list_pop_back(&list, &popped) == T_LIST_OK) ? T_TRUE : T_FALSE);
        t_assert((popped == v1) ? T_TRUE : T_FALSE);
        t_assert((t_list_is_live(&list, h1) == T_FALSE) ? T_TRUE : T_FALSE);
        m_len = 1U;
    } else {
        t_u32 anchor = (pick == 0U) ? h0 : h1;

        t_assert((t_list_insert_after(&list, anchor, &vn, &hnew) == T_LIST_OK) ? T_TRUE : T_FALSE);
        t_assert((hnew != 0U) ? T_TRUE : T_FALSE);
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
    prove_handles();
    prove_ops();
    return 0;
}
