/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list.h"

/*
 * CBMC proof for core/t_list remove and slot reuse (CP 7.24): removing any
 * node from a 1-, 2-, or 3-node list keeps forward and backward links
 * consistent with no lost or duplicated nodes, makes the removed handle
 * STALE, and re-allocating reuses the freed slot with gen + 1 (never 0)
 * while keeping the old handle STALE. The six (length, position) cases run
 * one after another with both numbers concrete and every payload symbolic:
 * together they are the whole domain, and each starts from the list state
 * the one before it left.
 */

enum { MODEL_MAX = 4 };

static t_list_t list;
static t_page_space_t space;
static t_page_entry_t table[T_LIST_PAGES];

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

static void check_exact(const t_u32 *ord, const t_u32 *vals, t_u32 len)
{
    t_u32 i;
    t_u32 cur;

    t_assert((t_list_len(&list) == len) ? T_TRUE : T_FALSE);
    t_assert((list.undo_len == 0U) ? T_TRUE : T_FALSE);
    if (len == 0U) {
        t_assert((list.head == 0U) ? T_TRUE : T_FALSE);
        t_assert((list.tail == 0U) ? T_TRUE : T_FALSE);
    } else {
        t_assert((list.head == ord[0]) ? T_TRUE : T_FALSE);
        t_assert((list.tail == ord[len - 1U]) ? T_TRUE : T_FALSE);
    }
    cur = list.head;
    for (i = 0U; i < (t_u32)MODEL_MAX; ++i) {
        if (i < len) {
            const t_list_slot_t *q = slot_at(t_list_handle_slot(cur));

            t_assert((cur == ord[i]) ? T_TRUE : T_FALSE);
            t_assert((((q->meta >> 12U) & 1U) == 1U) ? T_TRUE : T_FALSE);
            t_assert(((q->meta & 4095U) == t_list_handle_gen(cur)) ? T_TRUE : T_FALSE);
            t_assert((q->rec.payload == vals[i]) ? T_TRUE : T_FALSE);
            cur = q->rec.next;
        }
    }
    t_assert((cur == 0U) ? T_TRUE : T_FALSE);
    cur = list.tail;
    for (i = 0U; i < (t_u32)MODEL_MAX; ++i) {
        if (i < len) {
            t_u32 idx = (len - 1U) - i;
            const t_list_slot_t *q = slot_at(t_list_handle_slot(cur));

            t_assert((cur == ord[idx]) ? T_TRUE : T_FALSE);
            cur = q->rec.prev;
        }
    }
    t_assert((cur == 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_LIST_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* Remove node pick of an n-node list, then verify reuse keeps old handle stale. */
static void prove_remove(t_u32 n, t_u32 pick)
{
    t_u32 v[3];
    t_u32 h[3] = { 0U, 0U, 0U };
    t_u32 ord[3] = { 0U, 0U, 0U };
    t_u32 vals[3] = { 0U, 0U, 0U };
    t_u32 hnew = 0U;
    t_u32 vn = t_nondet_u32();
    t_u32 removed;
    t_u32 i;
    t_u32 out_len = 0U;

    v[0] = t_nondet_u32();
    v[1] = t_nondet_u32();
    v[2] = t_nondet_u32();
    start_list();
    for (i = 0U; i < 3U; ++i) {
        if (i < n) {
            t_assert((t_list_push_back(&list, &v[i], &h[i]) == T_LIST_OK) ? T_TRUE : T_FALSE);
        }
    }
    removed = h[pick];
    t_assert((t_list_remove(&list, removed) == T_LIST_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 3U; ++i) {
        if ((i < n) && (i != pick)) {
            ord[out_len] = h[i];
            vals[out_len] = v[i];
            out_len = out_len + 1U;
        }
    }
    check_exact(ord, vals, out_len);
    t_assert((t_list_remove(&list, removed) == T_LIST_STALE) ? T_TRUE : T_FALSE);
    t_assert((t_list_is_live(&list, removed) == T_FALSE) ? T_TRUE : T_FALSE);

    /* Push reuses the freed slot with incremented generation (never 0). */
    t_assert((t_list_push_back(&list, &vn, &hnew) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((hnew != 0U) ? T_TRUE : T_FALSE);
    t_assert((t_list_handle_slot(hnew) == t_list_handle_slot(removed)) ? T_TRUE : T_FALSE);
    t_assert((t_list_handle_gen(hnew) == t_list_gen_next(t_list_handle_gen(removed)))
                 ? T_TRUE
                 : T_FALSE);
    ord[out_len] = hnew;
    vals[out_len] = vn;
    check_exact(ord, vals, out_len + 1U);
    t_assert((t_list_remove(&list, removed) == T_LIST_STALE) ? T_TRUE : T_FALSE);
}

int main(void)
{
    t_u32 n;
    t_u32 pick;

    for (n = 1U; n <= 3U; ++n) {
        for (pick = 0U; pick < n; ++pick) {
            prove_remove(n, pick);
        }
    }
    return 0;
}
