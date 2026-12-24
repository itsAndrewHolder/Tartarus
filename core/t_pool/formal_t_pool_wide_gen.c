/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool_wide.h"
#include "t_arch_mock.c"

/*
 * CBMC proofs for the generations of t_pool_wide (CP 9.13k): no handle is
 * given out twice, and release gives back only the pin of the record its
 * handle names.
 *
 * prove_step is the step of an induction over the calls since init. A ghost
 * array holds the last generation each slot was given out with, 0 for none.
 * The invariant:
 *   - a slot from high up was never given out;
 *   - a live slot is at its last generation;
 *   - a free slot is one generation past it, and on the free list once;
 *   - a retired slot is at generation 0 and off the list, and its last
 *     generation was 4,294,967,295.
 * It holds after init, where high is 0. From any state that satisfies it,
 * with 0 to STEP_SLOTS slots used, each live, free or retired at any
 * generation and the free ones in either order, one alloc, or one free of
 * any two words, keeps it, and alloc gives a generation above the slot's
 * last one. So the generations of one slot only rise, and no two calls give
 * out the same pair. A call reads and writes one slot, the free list's head
 * or the slot of its handle, so more slots add no new case; get, put,
 * release and iteration write no generation (formal_t_pool_wide.c, where the
 * state after each of them equals the model).
 */

/* Slots of the symbolic state. */
enum { STEP_SLOTS = 2 };

/* What a used slot is. */
enum { SLOT_LIVE = 0, SLOT_FREE = 1, SLOT_RETIRED = 2 };

static const t_u32 gen_max = (t_u32)0xFFFFFFFFUL;
static const t_u32 nil = (t_u32)0xFFFFFFFFUL;
static const t_u32 live_mark = (t_u32)0xFFFFFFFEUL;

static t_pool_wide_t pool;
static t_page_space_t space;
static t_page_entry_t table[T_POOL_WIDE_PAGES];

/* The ghost: the last generation each slot was given out with, 0 for none. */
static t_u32 last[STEP_SLOTS + 1];

/* The slot record of slot s on page 0, which prepare() made resident. */
static t_pool_wide_slot_t *slot_at(t_u32 s)
{
    t_u32 frame = table[0].frame;

    t_assert(((frame < (t_u32)T_POOL_WIDE_PAGES) && (s < (t_u32)T_POOL_WIDE_PER_PAGE)) ? T_TRUE
                                                                                      : T_FALSE);
    return &pool.frames[frame][s];
}

/* A pool over the reference table whose page 0 is resident and unpinned. */
static void prepare(void)
{
    t_u32 n = (t_u32)T_POOL_WIDE_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);
    t_pool_wide_handle_t h = { 0U, 0U };

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_wide_init(&pool, &space) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
    /* The invariant at its start: nothing used. */
    t_assert(((pool.high == 0U) && (pool.free_head == nil)) ? T_TRUE : T_FALSE);
    t_assert((t_pool_wide_alloc(&pool, &h) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
    t_assert(((h.slot == 0U) && (h.gen == 1U)) ? T_TRUE : T_FALSE);
}

/* Require the invariant for slots 0..STEP_SLOTS and the free list from its head. */
static void check_invariant(void)
{
    t_u32 seen[STEP_SLOTS + 1];
    t_u32 cur = pool.free_head;
    t_u32 live = 0U;
    t_u32 i;

    for (i = 0U; i <= (t_u32)STEP_SLOTS; ++i) {
        seen[i] = 0U;
    }
    for (i = 0U; i <= (t_u32)STEP_SLOTS; ++i) {
        if (cur != nil) {
            t_assert((cur < pool.high) ? T_TRUE : T_FALSE);
            t_assert((seen[cur] == 0U) ? T_TRUE : T_FALSE);
            seen[cur] = 1U;
            cur = slot_at(cur)->next;
        }
    }
    t_assert((cur == nil) ? T_TRUE : T_FALSE);
    for (i = 0U; i <= (t_u32)STEP_SLOTS; ++i) {
        const t_pool_wide_slot_t *q = slot_at(i);

        if (i >= pool.high) {
            t_assert(((last[i] == 0U) && (seen[i] == 0U)) ? T_TRUE : T_FALSE);
        } else if (seen[i] == 1U) {
            t_assert(((last[i] < gen_max) && (q->gen == (last[i] + 1U))) ? T_TRUE : T_FALSE);
            t_assert((q->next != live_mark) ? T_TRUE : T_FALSE);
        } else if (q->next == live_mark) {
            t_assert(((last[i] >= 1U) && (q->gen == last[i])) ? T_TRUE : T_FALSE);
            live = live + 1U;
        } else {
            t_assert(((last[i] == gen_max) && (q->gen == 0U)) ? T_TRUE : T_FALSE);
        }
    }
    t_assert((pool.live == live) ? T_TRUE : T_FALSE);
    t_assert(((table[0].pins == 0U) && (table[1].pins == 0U)) ? T_TRUE : T_FALSE);
}

/* Put the pool in any state of the invariant with high slots used. */
static void any_state(void)
{
    t_u32 high = (t_u32)t_nondet_u8();
    t_u32 turn = (t_u32)t_nondet_u8();
    t_u32 i;

    t_assume((high <= (t_u32)STEP_SLOTS) ? T_TRUE : T_FALSE);
    pool.high = high;
    pool.live = 0U;
    pool.free_head = nil;
    last[STEP_SLOTS] = 0U;
    for (i = 0U; i < (t_u32)STEP_SLOTS; ++i) {
        /* Either order of the free list: slots 0, 1 or 1, 0 are pushed. */
        t_u32 s = ((turn & 1U) == 0U) ? i : (((t_u32)STEP_SLOTS - 1U) - i);
        t_u32 what = (t_u32)t_nondet_u8();
        t_u32 gen = t_nondet_u32();
        t_pool_wide_slot_t *q = slot_at(s);

        t_assume((what <= (t_u32)SLOT_RETIRED) ? T_TRUE : T_FALSE);
        last[s] = 0U;
        if (s < high) {
            last[s] = gen;
            q->rec = 0U;
            if (what == (t_u32)SLOT_LIVE) {
                t_assume((gen >= 1U) ? T_TRUE : T_FALSE);
                q->gen = gen;
                q->next = live_mark;
                pool.live = pool.live + 1U;
            } else if (what == (t_u32)SLOT_FREE) {
                t_assume(((gen >= 1U) && (gen < gen_max)) ? T_TRUE : T_FALSE);
                q->gen = gen + 1U;
                q->next = pool.free_head;
                pool.free_head = s;
            } else {
                t_assume((gen == gen_max) ? T_TRUE : T_FALSE);
                q->gen = 0U;
                q->next = nil;
            }
        }
    }
}

/* One alloc, or one free of any two words, from any state of the invariant. */
static void prove_step(void)
{
    t_pool_wide_handle_t h;
    t_u32 op = (t_u32)t_nondet_u8();

    h.slot = t_nondet_u32();
    h.gen = t_nondet_u32();
    any_state();
    check_invariant();
    if ((op & 1U) == 0U) {
        t_assert((t_pool_wide_alloc(&pool, &h) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert((h.slot <= (t_u32)STEP_SLOTS) ? T_TRUE : T_FALSE);
        /* Above every generation the slot was given out with, so never null. */
        t_assert((h.gen > last[h.slot]) ? T_TRUE : T_FALSE);
        last[h.slot] = h.gen;
        t_assert((t_pool_wide_is_live(&pool, h) == T_TRUE) ? T_TRUE : T_FALSE);
    } else {
        t_bool names = T_FALSE;
        t_pool_wide_status_t st;

        if (h.slot < pool.high) {
            const t_pool_wide_slot_t *q = slot_at(h.slot);

            names = ((q->next == live_mark) && (last[h.slot] == h.gen)) ? T_TRUE : T_FALSE;
        }
        st = t_pool_wide_free(&pool, h);
        t_assert((st == ((names == T_TRUE) ? T_POOL_WIDE_OK : T_POOL_WIDE_STALE)) ? T_TRUE
                                                                                 : T_FALSE);
        t_assert((t_pool_wide_is_live(&pool, h) == T_FALSE) ? T_TRUE : T_FALSE);
    }
    check_invariant();
}

/* gen_next steps up by one, and gives 0 after the last generation and for 0. */
static void prove_gen_next(void)
{
    t_u32 g = t_nondet_u32();
    t_u32 n = t_pool_wide_gen_next(g);

    if ((g >= 1U) && (g < gen_max)) {
        t_assert((n == (g + 1U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((n == 0U) ? T_TRUE : T_FALSE);
    }
}

/*
 * release of any two words, while slot 0 is live at any generation, slot 1
 * is free, and any number of pins is held on their page: it takes one pin
 * when the handle names the live record and one is held, and none otherwise.
 */
static void prove_release(void)
{
    t_u32 pins = t_nondet_u32();
    t_u32 gen = t_nondet_u32();
    t_u32 want_pins = pins;
    t_pool_wide_status_t want = T_POOL_WIDE_STALE;
    t_pool_wide_handle_t h;

    t_assume((pins <= (t_u32)T_PAGE_PIN_MAX) ? T_TRUE : T_FALSE);
    t_assume((gen >= 1U) ? T_TRUE : T_FALSE);
    h.slot = t_nondet_u32();
    h.gen = t_nondet_u32();
    pool.high = 2U;
    pool.live = 1U;
    pool.free_head = 1U;
    slot_at(0U)->gen = gen;
    slot_at(0U)->next = live_mark;
    slot_at(1U)->gen = 2U;
    slot_at(1U)->next = nil;
    table[0].pins = pins;
    if ((h.slot == 0U) && (h.gen == gen)) {
        want = (pins > 0U) ? T_POOL_WIDE_OK : T_POOL_WIDE_PAGE_FAULT;
        want_pins = (pins > 0U) ? (pins - 1U) : 0U;
    }
    t_assert((t_pool_wide_release(&pool, h) == want) ? T_TRUE : T_FALSE);
    t_assert(((table[0].pins == want_pins) && (table[1].pins == 0U)) ? T_TRUE : T_FALSE);
    t_assert(((slot_at(0U)->gen == gen) && (slot_at(0U)->next == live_mark)) ? T_TRUE : T_FALSE);
    t_assert(((pool.live == 1U) && (pool.free_head == 1U)) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_gen_next();
    prepare();
    prove_step();
    prove_release();
    return 0;
}
