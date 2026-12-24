/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list.h"

/*
 * CBMC proofs for core/t_list (CP 9.13j): no generation of a slot is used
 * twice (freed at 4095 it retires, at any lower one it comes back one higher,
 * and no older handle is live again or can remove the new node), and a list
 * with no slot left is FULL and stays as it is.
 */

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

/*
 * A slot freed at generation g comes back at g + 1, and at 4095 it retires:
 * its word is 0 and the next node takes another slot. No handle of an older
 * or equal generation is live again or can remove the new node.
 */
static void prove_retire(void)
{
    t_u32 g = t_nondet_u32();
    t_u32 any = t_nondet_u32();
    t_u32 v = t_nondet_u32();
    t_u32 h = 0U;
    t_u32 h2 = 0U;

    t_assume(((g >= 1U) && (g <= (t_u32)T_LIST_GEN_MAX)) ? T_TRUE : T_FALSE);
    t_assume(((any >= 1U) && (any <= g)) ? T_TRUE : T_FALSE);
    start_list();
    t_assert((t_list_push_back(&list, &v, &h) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_remove(&list, h) == T_LIST_OK) ? T_TRUE : T_FALSE);
    /* Test-only reach: the free slot 0 is at generation g. */
    slot_at(0U)->meta = g;
    t_assert((t_list_push_back(&list, &v, &h) == T_LIST_OK) ? T_TRUE : T_FALSE);
    t_assert((h == (g << 20U)) ? T_TRUE : T_FALSE);
    /* Go on with the same value built from g (keeps the slot concrete). */
    h = g << 20U;
    t_assert((t_list_remove(&list, h) == T_LIST_OK) ? T_TRUE : T_FALSE);
    if (g == (t_u32)T_LIST_GEN_MAX) {
        t_assert((slot_at(0U)->meta == 0U) ? T_TRUE : T_FALSE);
        t_assert((list.free_head == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE);
        t_assert((t_list_push_back(&list, &v, &h2) == T_LIST_OK) ? T_TRUE : T_FALSE);
        t_assert((h2 == (t_u32)0x100001UL) ? T_TRUE : T_FALSE);
    } else {
        t_assert((slot_at(0U)->meta == (g + 1U)) ? T_TRUE : T_FALSE);
        t_assert((t_list_push_back(&list, &v, &h2) == T_LIST_OK) ? T_TRUE : T_FALSE);
        t_assert((h2 == ((g + 1U) << 20U)) ? T_TRUE : T_FALSE);
    }
    t_assert((t_list_is_live(&list, any << 20U) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_list_remove(&list, any << 20U) == T_LIST_STALE) ? T_TRUE : T_FALSE);
    t_assert((t_list_len(&list) == 1U) ? T_TRUE : T_FALSE);
}

/* Every slot used and none free (live or retired alike): no node fits. */
static void prove_used_up(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 h = 0U;
    t_u32 out = v;

    start_list();
    t_assert((t_list_push_back(&list, &v, &h) == T_LIST_OK) ? T_TRUE : T_FALSE);
    list.high = (t_u32)T_LIST_PAGES * (t_u32)T_LIST_PER_PAGE;
    t_assert((t_list_push_front(&list, &v, &out) == T_LIST_FULL) ? T_TRUE : T_FALSE);
    t_assert((t_list_push_back(&list, &v, &out) == T_LIST_FULL) ? T_TRUE : T_FALSE);
    t_assert((t_list_insert_after(&list, (t_u32)0x100000UL, &v, &out) == T_LIST_FULL) ? T_TRUE
                                                                                     : T_FALSE);
    t_assert((out == v) ? T_TRUE : T_FALSE);
    t_assert((t_list_len(&list) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_list_first(&list) == (t_u32)0x100000UL) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_retire();
    prove_used_up();
    return 0;
}
