/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list_wide.h"

/*
 * CBMC proofs for the generations of t_list_wide (CP 9.13k): no handle is
 * given out twice, a list with no slot left is FULL and stays as it is, and
 * release gives back only the pin of the node its handle names.
 *
 * The step proof is the step of an induction over the calls since init. Per
 * slot a model keeps what the slot is and the last generation it was given
 * out with, 0 for none:
 *   - a slot from high up was never given out;
 *   - the slot of a node is at its last generation;
 *   - a free slot is one generation past it, and on the free list once;
 *   - a retired slot is at generation 0 and off the list, and its last
 *     generation was 4,294,967,295.
 * build() sets the list to a state of the model and check() requires the
 * list to be in one. The model is empty after init. From every state with 0
 * to STEP_SLOTS slots used, at most one of them a node, and no undo pending,
 * each insert takes the slot and the generation the model gives, which is
 * above the slot's last one, each removal retires the slot or makes it free
 * one generation up, and the list is in the model's next state. So the
 * generations of one slot only rise, and no two calls give out the same
 * pair. A free slot has any generation here, a node 7 or the last one;
 * formal_t_list_wide_leave.c does the removals for one and two nodes at any
 * generation. A call changes the generation of one slot, the free list's
 * head or the slot of its node, so more slots add no new case; the links of
 * lists of two and three nodes are in formal_t_list_wide_ops.c, _remove.c
 * and _lru.c. The undo after a page that cannot be loaded is for the tests:
 * the page of these lists stays resident.
 */

/* Slots of the symbolic state. */
enum { STEP_SLOTS = 2 };

/* What a slot is; NODE_LAST is a node at the last generation. */
enum { UNUSED = 0, NODE = 1, NODE_LAST = 2, FREE = 3, RETIRED = 4 };

static const t_u32 gen_max = (t_u32)0xFFFFFFFFUL;
static const t_u32 nil = (t_u32)0xFFFFFFFFUL;
static const t_u32 no_node = (t_u32)0xFFFFFFFFUL;

static t_list_wide_t list;
static t_page_space_t space;
static t_page_entry_t table[T_LIST_WIDE_PAGES];

/* The records of page 0, which prepare() made resident. */
static t_list_wide_slot_t *page;

/* The model: each slot, the free list from its end to its head, and the slots used. */
static t_u32 what[STEP_SLOTS + 1];
static t_u32 last[STEP_SLOTS + 1];
static t_u32 stack[STEP_SLOTS + 1];
static t_u32 top;
static t_u32 high;

/* The generation put_slot() gives a NODE. */
static t_u32 node_gen;

/* The handle of slot with generation gen. */
static t_list_wide_handle_t at(t_u32 slot, t_u32 gen)
{
    t_list_wide_handle_t h;

    h.slot = slot;
    h.gen = gen;
    return h;
}

/* A list over the reference table whose page 0 is resident and unpinned. */
static void prepare(void)
{
    t_u32 n = (t_u32)T_LIST_WIDE_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);
    t_list_wide_handle_t h = { 0U, 0U };
    t_u32 v = 0U;

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_init(&list, &space) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    /* The model at its start: nothing used. */
    t_assert(((list.high == 0U) && (list.free_head == nil) && (list.live == 0U)) ? T_TRUE
                                                                                : T_FALSE);
    t_assert((t_list_wide_push_back(&list, &v, &h) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert(((h.slot == 0U) && (h.gen == 1U)) ? T_TRUE : T_FALSE);
    t_assert((table[0].frame < (t_u32)T_LIST_WIDE_PAGES) ? T_TRUE : T_FALSE);
    page = &list.frames[table[0].frame][0];
}

/* The generation the model says slot s holds. */
static t_u32 stored_gen(t_u32 s)
{
    t_u32 gen = 0U;

    if ((what[s] == (t_u32)NODE) || (what[s] == (t_u32)NODE_LAST)) {
        gen = last[s];
    } else if (what[s] == (t_u32)FREE) {
        gen = last[s] + 1U;
    } else {
        t_assert(((what[s] != (t_u32)RETIRED) || (last[s] == gen_max)) ? T_TRUE : T_FALSE);
    }
    return gen;
}

/* Require the list to be in the state of the model. */
static void check(void)
{
    t_u32 live = 0U;
    t_u32 next = nil;
    t_u32 s;

    for (s = 0U; s <= (t_u32)STEP_SLOTS; ++s) {
        t_bool node = ((what[s] == (t_u32)NODE) || (what[s] == (t_u32)NODE_LAST)) ? T_TRUE
                                                                                : T_FALSE;

        if (s < high) {
            t_assert((page[s].gen == stored_gen(s)) ? T_TRUE : T_FALSE);
            t_assert(((page[s].rec.prev.slot != no_node) == (node == T_TRUE)) ? T_TRUE : T_FALSE);
        }
        live += (node == T_TRUE) ? 1U : 0U;
    }
    for (s = 0U; s < top; ++s) {
        t_assert((page[stack[s]].rec.next.slot == next) ? T_TRUE : T_FALSE);
        next = stack[s];
    }
    t_assert(((list.free_head == next) && (list.high == high)) ? T_TRUE : T_FALSE);
    t_assert(((list.live == live) && (list.undo_len == 0U)) ? T_TRUE : T_FALSE);
    t_assert(((table[0].pins == 0U) && (table[1].pins == 0U)) ? T_TRUE : T_FALSE);
}

/* Put slot s into the list and the model as kind; a free slot at any generation. */
static void put_slot(t_u32 s, t_u32 kind)
{
    t_u32 gen = gen_max;

    what[s] = kind;
    if (kind == (t_u32)NODE) {
        gen = node_gen;
    } else if (kind == (t_u32)FREE) {
        gen = t_nondet_u32();
        t_assume(((gen >= 1U) && (gen < gen_max)) ? T_TRUE : T_FALSE);
    } else {
        /* A node at the last generation, or a slot retired after it. */
    }
    last[s] = gen;
    page[s].gen = stored_gen(s);
    page[s].rec.prev = at(no_node, 0U);
    page[s].rec.next = at(nil, 0U);
    if (kind == (t_u32)FREE) {
        page[s].rec.next = at(list.free_head, 0U);
        list.free_head = s;
        stack[top] = s;
        top = top + 1U;
    } else if (kind != (t_u32)RETIRED) {
        page[s].rec.prev = at(0U, 0U);
        page[s].rec.next = at(0U, 0U);
        list.head = at(s, gen);
        list.tail = at(s, gen);
        list.live = 1U;
    } else {
        /* Retired: on no list. */
    }
}

/* Slot 0 is a and slot 1 is b (UNUSED for a slot from high up), put in that order or b first. */
static void build(t_u32 a, t_u32 b, t_bool b_first)
{
    t_u32 s;

    for (s = 0U; s <= (t_u32)STEP_SLOTS; ++s) {
        what[s] = (t_u32)UNUSED;
        last[s] = 0U;
    }
    top = 0U;
    high = 0U;
    list.free_head = nil;
    list.head = at(0U, 0U);
    list.tail = at(0U, 0U);
    list.live = 0U;
    if (b_first == T_TRUE) {
        put_slot(1U, b);
    }
    if (a != (t_u32)UNUSED) {
        put_slot(0U, a);
        high = 1U;
    }
    if (b != (t_u32)UNUSED) {
        high = 2U;
        if (b_first == T_FALSE) {
            put_slot(1U, b);
        }
    }
    list.high = high;
    check();
}

/* An insert answered st and gave got: it must be the model's next handle, never given out yet. */
static void inserted(t_list_wide_status_t st, t_list_wide_handle_t got)
{
    t_u32 s = high;
    t_u32 gen = 1U;

    if (top > 0U) {
        top = top - 1U;
        s = stack[top];
        gen = stored_gen(s);
    } else {
        high = high + 1U;
    }
    t_assert((st == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert(((got.slot == s) && (got.gen == gen)) ? T_TRUE : T_FALSE);
    /* Above every generation the slot was given out with, so never null. */
    t_assert((gen > last[s]) ? T_TRUE : T_FALSE);
    what[s] = (t_u32)NODE;
    last[s] = gen;
    check();
}

/* A removal of the node in slot s answered st: the slot is free one generation up, or retires. */
static void removed(t_list_wide_status_t st, t_u32 s)
{
    t_assert((st == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    if (what[s] == (t_u32)NODE_LAST) {
        what[s] = (t_u32)RETIRED;
    } else {
        what[s] = (t_u32)FREE;
        stack[top] = s;
        top = top + 1U;
    }
    t_assert((t_list_wide_is_live(&list, at(s, last[s])) == T_FALSE) ? T_TRUE : T_FALSE);
    check();
}

/* Every insert and every removal from the states of one shape. */
static void prove_step(t_u32 a, t_u32 b, t_bool b_first)
{
    t_u32 v = t_nondet_u32();
    t_list_wide_handle_t got = { 0U, 0U };
    t_u32 node = (t_u32)STEP_SLOTS;

    if ((a == (t_u32)NODE) || (a == (t_u32)NODE_LAST)) {
        node = 0U;
    } else if ((b == (t_u32)NODE) || (b == (t_u32)NODE_LAST)) {
        node = 1U;
    } else {
        /* No node: the removals have nothing to do. */
    }
    build(a, b, b_first);
    inserted(t_list_wide_push_front(&list, &v, &got), got);
    build(a, b, b_first);
    inserted(t_list_wide_push_back(&list, &v, &got), got);
    if (node < (t_u32)STEP_SLOTS) {
        build(a, b, b_first);
        inserted(t_list_wide_insert_after(&list, list.head, &v, &got), got);
        build(a, b, b_first);
        removed(t_list_wide_remove(&list, list.head), node);
        build(a, b, b_first);
        removed(t_list_wide_pop_front(&list, &v), node);
        build(a, b, b_first);
        removed(t_list_wide_pop_back(&list, &v), node);
    }
}

/*
 * The step from every shape with at most one node; the order matters for two
 * free slots. The generation of the node is 7 or the last one here, and any
 * at all in formal_t_list_wide_leave.c.
 */
static void prove_steps(void)
{
    t_u32 other;

    node_gen = 7U;
    prove_step((t_u32)UNUSED, (t_u32)UNUSED, T_FALSE);
    prove_step((t_u32)NODE, (t_u32)UNUSED, T_FALSE);
    prove_step((t_u32)NODE_LAST, (t_u32)UNUSED, T_FALSE);
    prove_step((t_u32)FREE, (t_u32)UNUSED, T_FALSE);
    prove_step((t_u32)RETIRED, (t_u32)UNUSED, T_FALSE);
    for (other = (t_u32)FREE; other <= (t_u32)RETIRED; ++other) {
        prove_step((t_u32)NODE, other, T_FALSE);
        prove_step((t_u32)NODE_LAST, other, T_FALSE);
        prove_step(other, (t_u32)NODE, T_FALSE);
        prove_step(other, (t_u32)NODE_LAST, T_FALSE);
        prove_step((t_u32)FREE, other, T_FALSE);
        prove_step((t_u32)RETIRED, other, T_FALSE);
    }
    prove_step((t_u32)FREE, (t_u32)FREE, T_TRUE);
}

/* gen_next steps up by one, and gives 0 after the last generation and for 0. */
static void prove_gen_next(void)
{
    t_u32 g = t_nondet_u32();
    t_u32 n = t_list_wide_gen_next(g);

    if ((g >= 1U) && (g < gen_max)) {
        t_assert((n == (g + 1U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((n == 0U) ? T_TRUE : T_FALSE);
    }
}

/*
 * release of any two words, while slot 0 is a node (NODE: at any generation
 * below the last; NODE_LAST: at the last), slot 1 is free, and any number of
 * pins is held on their page: it takes one pin when the handle names the
 * node and one is held, and none otherwise.
 */
static void prove_release(t_u32 kind)
{
    t_u32 pins = t_nondet_u32();
    t_u32 gen;
    t_u32 want_pins = pins;
    t_list_wide_status_t want = T_LIST_WIDE_STALE;
    t_list_wide_handle_t h;

    t_assume((pins <= (t_u32)T_PAGE_PIN_MAX) ? T_TRUE : T_FALSE);
    node_gen = t_nondet_u32();
    t_assume(((node_gen >= 1U) && (node_gen < gen_max)) ? T_TRUE : T_FALSE);
    build(kind, (t_u32)FREE, T_FALSE);
    gen = last[0];
    h.slot = t_nondet_u32();
    h.gen = t_nondet_u32();
    table[0].pins = pins;
    if ((h.slot == 0U) && (h.gen == gen)) {
        want = (pins > 0U) ? T_LIST_WIDE_OK : T_LIST_WIDE_PAGE_FAULT;
        want_pins = (pins > 0U) ? (pins - 1U) : 0U;
    }
    t_assert((t_list_wide_release(&list, h) == want) ? T_TRUE : T_FALSE);
    t_assert(((table[0].pins == want_pins) && (table[1].pins == 0U)) ? T_TRUE : T_FALSE);
    table[0].pins = 0U;
    check();
}

/* Every slot used and none free (with a node or retired alike): no node fits. */
static void prove_used_up(void)
{
    t_u32 v = t_nondet_u32();
    t_list_wide_handle_t out = { 55U, 56U };

    build((t_u32)NODE, (t_u32)RETIRED, T_FALSE);
    list.high = (t_u32)T_LIST_WIDE_PAGES * (t_u32)T_LIST_WIDE_PER_PAGE;
    t_assert((t_list_wide_push_front(&list, &v, &out) == T_LIST_WIDE_FULL) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_push_back(&list, &v, &out) == T_LIST_WIDE_FULL) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_insert_after(&list, list.head, &v, &out) == T_LIST_WIDE_FULL)
                 ? T_TRUE
                 : T_FALSE);
    t_assert(((out.slot == 55U) && (out.gen == 56U)) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_len(&list) == 1U) ? T_TRUE : T_FALSE);
    t_assert(((list.head.slot == 0U) && (list.head.gen == node_gen)) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_gen_next();
    prepare();
    prove_steps();
    prove_used_up();
    /* A fresh list each time: what the calls before it left would only slow the proof. */
    prepare();
    prove_release((t_u32)NODE);
    prepare();
    prove_release((t_u32)NODE_LAST);
    return 0;
}
