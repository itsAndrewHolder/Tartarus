/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list_wide.h"

/*
 * CBMC proof that a node of t_list_wide leaves its slot at the right
 * generation (CP 9.13k), the removals of the step in
 * formal_t_list_wide_gen.c for nodes at any generation. The list has one or
 * two nodes in the first slots, each at any generation of 1 to
 * 4,294,967,295, and no free slot. One of them leaves by remove, pop_front
 * or pop_back: its slot is free one generation up, or retires after the last
 * one, and the other node keeps its generation. Which slot and generation
 * the next node gets from there is in formal_t_list_wide_gen.c.
 */

/* The most nodes of the list. */
enum { NODES = 2 };

/* How the node leaves. */
enum { BY_REMOVE = 0, BY_POP_FRONT = 1, BY_POP_BACK = 2 };

static const t_u32 gen_max = (t_u32)0xFFFFFFFFUL;
static const t_u32 nil = (t_u32)0xFFFFFFFFUL;

static t_list_wide_t list;
static t_page_space_t space;
static t_page_entry_t table[T_LIST_WIDE_PAGES];

/* The generations of the nodes, the same for every run. */
static t_u32 gens[NODES];

/* A handle is what the slot and the generation say. */
static void same(t_list_wide_handle_t h, t_u32 slot, t_u32 gen)
{
    t_assert(((h.slot == slot) && (h.gen == gen)) ? T_TRUE : T_FALSE);
}

/* A list with nodes nodes at generation 1; answers the records of its page. */
static t_list_wide_slot_t *fill(t_u32 nodes)
{
    t_u32 n = (t_u32)T_LIST_WIDE_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);
    t_u32 v = 0U;
    t_u32 i;

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_init(&list, &space) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < nodes; ++i) {
        t_list_wide_handle_t h = { 0U, 0U };

        t_assert((t_list_wide_push_back(&list, &v, &h) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
        same(h, i, 1U);
    }
    t_assert((table[0].frame < (t_u32)T_LIST_WIDE_PAGES) ? T_TRUE : T_FALSE);
    return &list.frames[table[0].frame][0];
}

/* Give node s, one of nodes, generation gen, in its slot and in every link to it. */
static void set_gen(t_list_wide_slot_t *page, t_u32 nodes, t_u32 s, t_u32 gen)
{
    page[s].gen = gen;
    if (s == 0U) {
        list.head.gen = gen;
    } else {
        page[s - 1U].rec.next.gen = gen;
    }
    if ((s + 1U) == nodes) {
        list.tail.gen = gen;
    } else {
        page[s + 1U].rec.prev.gen = gen;
    }
}

/* The node in slot out, the first or the last of nodes, leaves the list by how. */
static void prove(t_u32 nodes, t_u32 out, t_u32 how)
{
    t_list_wide_slot_t *page = fill(nodes);
    t_list_wide_handle_t gone = { 0U, 0U };
    t_u32 v = t_nondet_u32();
    t_u32 up;
    t_u32 s;

    for (s = 0U; s < nodes; ++s) {
        set_gen(page, nodes, s, gens[s]);
    }
    gone.slot = out;
    gone.gen = gens[out];
    if (how == (t_u32)BY_REMOVE) {
        t_assert((t_list_wide_remove(&list, gone) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    } else if (how == (t_u32)BY_POP_BACK) {
        t_assert((t_list_wide_pop_back(&list, &v) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_list_wide_pop_front(&list, &v) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    }
    up = (gone.gen == gen_max) ? 0U : (gone.gen + 1U);
    t_assert((page[out].gen == up) ? T_TRUE : T_FALSE);
    t_assert((list.free_head == ((up == 0U) ? nil : out)) ? T_TRUE : T_FALSE);
    t_assert(((up == 0U) || (page[out].rec.next.slot == nil)) ? T_TRUE : T_FALSE);
    t_assert((page[out].rec.prev.slot == nil) ? T_TRUE : T_FALSE);
    t_assert(((list.high == nodes) && (list.live == (nodes - 1U))) ? T_TRUE : T_FALSE);
    t_assert(((list.undo_len == 0U) && (table[0].pins == 0U)) ? T_TRUE : T_FALSE);
    if (nodes == (t_u32)NODES) {
        t_u32 other = 1U - out;

        /* The other node is the whole list, at its own generation. */
        t_assert((page[other].gen == gens[other]) ? T_TRUE : T_FALSE);
        same(list.head, other, gens[other]);
        same(list.tail, other, gens[other]);
    }
}

int main(void)
{
    gens[0] = t_nondet_u32();
    gens[1] = t_nondet_u32();
    t_assume(((gens[0] >= 1U) && (gens[1] >= 1U)) ? T_TRUE : T_FALSE);
    prove(1U, 0U, (t_u32)BY_REMOVE);
    prove(1U, 0U, (t_u32)BY_POP_FRONT);
    prove(1U, 0U, (t_u32)BY_POP_BACK);
    prove((t_u32)NODES, 0U, (t_u32)BY_REMOVE);
    prove((t_u32)NODES, 1U, (t_u32)BY_REMOVE);
    prove((t_u32)NODES, 0U, (t_u32)BY_POP_FRONT);
    prove((t_u32)NODES, 1U, (t_u32)BY_POP_BACK);
    return 0;
}
