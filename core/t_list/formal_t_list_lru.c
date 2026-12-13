/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list.h"

/*
 * CBMC proof for core/t_list move_to_front (CP 7.24): promoting any node of
 * a 1-, 2-, or 3-node list moves it to head, preserves exact membership and
 * payloads, and keeps forward and backward links consistent with zero pins.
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
    t_assert((list.head == ord[0]) ? T_TRUE : T_FALSE);
    t_assert((list.tail == ord[len - 1U]) ? T_TRUE : T_FALSE);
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

/* move_to_front preserves membership on 1-, 2-, and 3-node lists. */
static void prove_move_to_front(void)
{
    t_u32 n = (t_u32)t_nondet_u8();
    t_u32 pick = (t_u32)t_nondet_u8();
    t_u32 v[3];
    t_u32 h[3] = { 0U, 0U, 0U };
    t_u32 ord[3] = { 0U, 0U, 0U };
    t_u32 vals[3] = { 0U, 0U, 0U };
    t_u32 i;
    t_u32 pos = 1U;

    t_assume(((n >= 1U) && (n <= 3U) && (pick < n)) ? T_TRUE : T_FALSE);
    v[0] = t_nondet_u32();
    v[1] = t_nondet_u32();
    v[2] = t_nondet_u32();
    start_list();
    for (i = 0U; i < 3U; ++i) {
        if (i < n) {
            t_assert((t_list_push_back(&list, &v[i], &h[i]) == T_LIST_OK) ? T_TRUE : T_FALSE);
        }
    }
    t_assert((t_list_move_to_front(&list, h[pick]) == T_LIST_OK) ? T_TRUE : T_FALSE);
    ord[0] = h[pick];
    vals[0] = v[pick];
    for (i = 0U; i < 3U; ++i) {
        if ((i < n) && (i != pick)) {
            ord[pos] = h[i];
            vals[pos] = v[i];
            pos = pos + 1U;
        }
    }
    check_exact(ord, vals, n);
}

int main(void)
{
    prove_move_to_front();
    return 0;
}
