/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool.h"
#include "t_arch_mock.c"

/*
 * CBMC proofs for the generated t_pool reference instance (CP 7.5). L5 runs
 * them with bounds, pointer and overflow checks. Every loop is bounded by
 * a constant (at most MODEL_SLOTS) or by the pool's high mark after a
 * fixed number of allocations, so the unwind bound in tartarus.json covers
 * them all. The page table is the harness's own object, as for any caller.
 * The properties:
 *   - handles round-trip: any slot below 2^20 and generation in 1..4095
 *     pack to a non-null handle that unpacks to the same pair; anything
 *     else packs to the null handle; any non-null value is the handle of
 *     its own fields;
 *   - no generation is used twice: gen_next of any value is gen + 1 in
 *     1..4094 and 0 for every other; in the pool, a slot freed at any
 *     generation g below 4095 comes back at g + 1, and freed at 4095 it
 *     retires (word 0, off the free list, the next alloc takes another
 *     slot); no handle to it at any older generation is live or can be
 *     freed;
 *   - a pool whose slots are all used and none free is FULL, writes no
 *     handle and changes nothing;
 *   - from a pool with SETUP_RECORD_COUNT records of which a symbolic one was freed,
 *     one symbolic operation (alloc, free, get_copy, put, get_read or
 *     get_write then release, is_live) on a handle alloc returned (live or
 *     stale) or on any 32-bit value at all matches an independent model of
 *     live bits, generations and a LIFO free stack: a handle that does not
 *     name a live slot with its generation is STALE for free, get and put
 *     (use-after-free detected) and changes nothing; a second free of the
 *     same handle is always STALE (no double free); alloc reuses the most
 *     recently freed slot, never a live one, with a non-null handle and a
 *     zeroed record; put is seen by get_copy;
 *   - after the setup and after that operation the free list is acyclic
 *     and holds exactly the slots below high that are not live, each once,
 *     in the model's order; the live count matches; every touched slot has
 *     a generation in 1..4095; no page is left pinned;
 *   - any handle whose slot was never handed out (slot field from SETUP_RECORD_COUNT up
 *     to 0xFFFFF, any generation) is STALE for free, get_copy, put,
 *     get_read, get_write and release, is not live, and changes nothing;
 *   - iteration returns the live records in slot order whichever record
 *     was freed; a put does not invalidate an iterator, an alloc or a
 *     free does.
 */

/* Records allocated before the symbolic operation. */
enum { SETUP_RECORD_COUNT = 3 };

/* Slots the model tracks: the setup records plus one fresh alloc. */
enum { MODEL_SLOTS = 4 };

static t_pool_t pool;
static t_page_space_t space;
static t_page_entry_t table[T_POOL_PAGES];

/* The model: live bits, generations, the free stack and the high mark. */
static t_u32 m_live[MODEL_SLOTS];
static t_u32 m_gen[MODEL_SLOTS];
static t_u32 m_stack[MODEL_SLOTS];
static t_u32 m_top;
static t_u32 m_high;
static t_u32 m_count;

/* The handles the setup allocated. */
static t_u32 issued[SETUP_RECORD_COUNT];

/* The slot record of slot s (touched, so its page is resident). */
static t_pool_slot_t *slot_at(t_u32 s)
{
    t_u32 page = s >> (t_u32)T_POOL_PAGE_SHIFT;
    t_u32 frame;

    t_assert((page < (t_u32)T_POOL_PAGES) ? T_TRUE : T_FALSE);
    frame = table[page].frame;
    t_assert((frame < (t_u32)T_POOL_PAGES) ? T_TRUE : T_FALSE);
    return &pool.frames[frame][s & ((t_u32)T_POOL_PER_PAGE - 1U)];
}

/* The model's status for a handle used on a live record (free/get/put). */
static t_u32 model_open(t_u32 h)
{
    t_u32 s = h & (t_u32)0xFFFFFUL;
    t_u32 g = h >> 20U;
    t_u32 st = (t_u32)T_POOL_STALE;

    if ((g >= 1U) && (s < m_high) && (s < (t_u32)MODEL_SLOTS)) {
        if ((m_live[s] == 1U) && (m_gen[s] == g)) {
            st = (t_u32)T_POOL_OK;
        }
    }
    return st;
}

/*
 * The pool equals the model (whose slots are far from their last
 * generation, so none is retired): high, live count, every touched slot's live
 * bit and generation; the free list is the model's free stack from the
 * top down, so it is acyclic and holds every free slot once; no pins.
 */
static void check_state(void)
{
    t_u32 i;
    t_u32 cur = pool.free_head;
    t_u32 left = m_top;

    t_assert((pool.high == m_high) ? T_TRUE : T_FALSE);
    t_assert((pool.live == m_count) ? T_TRUE : T_FALSE);
    t_assert((t_pool_live_count(&pool) == m_count) ? T_TRUE : T_FALSE);
    t_assert(((m_count + m_top) == m_high) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)MODEL_SLOTS; ++i) {
        if (i < m_high) {
            const t_pool_slot_t *q = slot_at(i);

            t_assert((((q->meta >> 12U) & 1U) == m_live[i]) ? T_TRUE : T_FALSE);
            t_assert(((q->meta & 4095U) == m_gen[i]) ? T_TRUE : T_FALSE);
            t_assert(((m_gen[i] >= 1U) && (m_gen[i] <= 4095U)) ? T_TRUE : T_FALSE);
        }
        if (left > 0U) {
            left = left - 1U;
            t_assert((cur == m_stack[left]) ? T_TRUE : T_FALSE);
            t_assert((cur < m_high) ? T_TRUE : T_FALSE);
            cur = slot_at(cur)->next;
        }
    }
    t_assert((left == 0U) ? T_TRUE : T_FALSE);
    t_assert((cur == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_POOL_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* A space over the reference table (one frame per page) and a pool on it. */
static void start(void)
{
    t_u32 n = (t_u32)T_POOL_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_init(&pool, &space) == T_POOL_OK) ? T_TRUE : T_FALSE);
}

/* Init, SETUP_RECORD_COUNT allocations (slots 0.., generation 1) and the free of one. */
static void setup(t_u32 which)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)MODEL_SLOTS; ++i) {
        m_live[i] = 0U;
        m_gen[i] = 0U;
        m_stack[i] = 0U;
    }
    start();
    for (i = 0U; i < (t_u32)SETUP_RECORD_COUNT; ++i) {
        t_assert((t_pool_alloc(&pool, &issued[i]) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((issued[i] == ((t_u32)0x100000UL + i)) ? T_TRUE : T_FALSE);
        issued[i] = (t_u32)0x100000UL + i;
        m_live[i] = 1U;
        m_gen[i] = 1U;
    }
    m_high = (t_u32)SETUP_RECORD_COUNT;
    m_count = (t_u32)SETUP_RECORD_COUNT;
    t_assert((t_pool_free(&pool, issued[which]) == T_POOL_OK) ? T_TRUE : T_FALSE);
    m_live[which] = 0U;
    m_gen[which] = 2U;
    m_stack[0] = which;
    m_top = 1U;
    m_count = m_count - 1U;
    check_state();
}

/* Handles round-trip, out-of-range fields pack to null, 4095 is the last. */
static void prove_handles(void)
{
    t_u32 s = t_nondet_u32();
    t_u32 g = t_nondet_u32();
    t_u32 h = t_pool_handle_pack(s, g);
    t_u32 n = t_pool_gen_next(g);

    if ((s < (t_u32)0x100000UL) && (g >= 1U) && (g <= 4095U)) {
        t_assert((h != 0U) ? T_TRUE : T_FALSE);
        t_assert((t_pool_handle_slot(h) == s) ? T_TRUE : T_FALSE);
        t_assert((t_pool_handle_gen(h) == g) ? T_TRUE : T_FALSE);
        t_assert((h == ((g << 20U) | s)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((h == 0U) ? T_TRUE : T_FALSE);
    }
    if ((g >= 1U) && (g < 4095U)) {
        t_assert((n == (g + 1U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((n == 0U) ? T_TRUE : T_FALSE);
    }
    /* Any non-null value is the handle of its own fields. */
    t_assert(((t_pool_handle_gen(s) == 0U)
              || (t_pool_handle_pack(t_pool_handle_slot(s), t_pool_handle_gen(s)) == s))
                 ? T_TRUE
                 : T_FALSE);
}

/*
 * A slot freed at generation g comes back at g + 1, and at 4095 it retires.
 * Whatever g is, no handle of an older or equal generation names a live
 * record again, and none can free the new one.
 */
static void prove_retire(void)
{
    t_u32 g = t_nondet_u32();
    t_u32 any = t_nondet_u32();
    t_u32 h = 0U;
    t_u32 h2 = 0U;

    t_assume(((g >= 1U) && (g <= 4095U)) ? T_TRUE : T_FALSE);
    t_assume(((any >= 1U) && (any <= g)) ? T_TRUE : T_FALSE);
    start();
    t_assert((t_pool_alloc(&pool, &h) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_free(&pool, h) == T_POOL_OK) ? T_TRUE : T_FALSE);
    /* Test-only reach: the free slot 0 is at generation g. */
    slot_at(0U)->meta = g;
    t_assert((t_pool_alloc(&pool, &h) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((h == (g << 20U)) ? T_TRUE : T_FALSE);
    /* Go on with the same value built from g (keeps the slot concrete). */
    h = g << 20U;
    t_assert((t_pool_free(&pool, h) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_live_count(&pool) == 0U) ? T_TRUE : T_FALSE);
    if (g == 4095U) {
        t_assert((slot_at(0U)->meta == 0U) ? T_TRUE : T_FALSE);
        t_assert((pool.free_head == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE);
        t_assert((t_pool_alloc(&pool, &h2) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((h2 == (t_u32)0x100001UL) ? T_TRUE : T_FALSE);
    } else {
        t_assert((slot_at(0U)->meta == (g + 1U)) ? T_TRUE : T_FALSE);
        t_assert((t_pool_alloc(&pool, &h2) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((h2 == ((g + 1U) << 20U)) ? T_TRUE : T_FALSE);
    }
    t_assert((t_pool_is_live(&pool, any << 20U) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_free(&pool, any << 20U) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_live_count(&pool) == 1U) ? T_TRUE : T_FALSE);
}

/* Every slot used and none free (live or retired alike): alloc is FULL. */
static void prove_used_up(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 h = v;
    t_u32 live = t_nondet_u32();

    start();
    pool.high = (t_u32)T_POOL_PAGES * (t_u32)T_POOL_PER_PAGE;
    t_assume((live <= pool.high) ? T_TRUE : T_FALSE);
    pool.live = live;
    t_assert((t_pool_alloc(&pool, &h) == T_POOL_FULL) ? T_TRUE : T_FALSE);
    t_assert((h == v) ? T_TRUE : T_FALSE);
    t_assert((t_pool_live_count(&pool) == live) ? T_TRUE : T_FALSE);
    t_assert((pool.free_head == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE);
}

/* One operation op on handle h, against the model. */
static void run_op(t_u32 op, t_u32 h, t_u32 v)
{
    t_u32 out = v;
    t_u32 want = model_open(h);
    t_pool_status_t st;

    if (op == 0U) {
        t_u32 got = 0U;
        t_u32 s = m_stack[m_top - 1U];

        st = t_pool_alloc(&pool, &got);
        t_assert((st == T_POOL_OK) ? T_TRUE : T_FALSE);
        /* The free list is not empty: alloc reuses its top, not a live slot. */
        t_assert((m_live[s] == 0U) ? T_TRUE : T_FALSE);
        t_assert((got != 0U) ? T_TRUE : T_FALSE);
        t_assert((got == ((m_gen[s] << 20U) | s)) ? T_TRUE : T_FALSE);
        got = (m_gen[s] << 20U) | s;
        m_top = m_top - 1U;
        m_live[s] = 1U;
        m_count = m_count + 1U;
        t_assert((t_pool_get_copy(&pool, got, &out) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((out == 0U) ? T_TRUE : T_FALSE);
    } else if (op == 1U) {
        st = t_pool_free(&pool, h);
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        if (want == (t_u32)T_POOL_OK) {
            t_u32 s = h & (t_u32)0xFFFFFUL;

            m_live[s] = 0U;
            /* Two uses at most here: far from the last generation. */
            t_assert((m_gen[s] < 4095U) ? T_TRUE : T_FALSE);
            m_gen[s] = m_gen[s] + 1U;
            m_stack[m_top] = s;
            m_top = m_top + 1U;
            m_count = m_count - 1U;
        }
        /* The same handle again is never a second free. */
        t_assert((t_pool_free(&pool, h) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 2U) {
        st = t_pool_get_copy(&pool, h, &out);
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        t_assert((out == ((want == (t_u32)T_POOL_OK) ? 0U : v)) ? T_TRUE : T_FALSE);
    } else if (op == 3U) {
        st = t_pool_put(&pool, h, &v);
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        if (want == (t_u32)T_POOL_OK) {
            t_assert((t_pool_get_copy(&pool, h, &out) == T_POOL_OK) ? T_TRUE : T_FALSE);
            t_assert((out == v) ? T_TRUE : T_FALSE);
        }
    } else if (op == 4U) {
        const t_u32 *rp = NULL;
        t_u32 *wp = NULL;

        if ((v & 1U) == 0U) {
            st = t_pool_get_read(&pool, h, &rp);
        } else {
            st = t_pool_get_write(&pool, h, &wp);
        }
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        if (want == (t_u32)T_POOL_OK) {
            t_assert(((rp != NULL) || (wp != NULL)) ? T_TRUE : T_FALSE);
            t_assert((t_pool_release(&pool, h) == T_POOL_OK) ? T_TRUE : T_FALSE);
        } else {
            t_assert(((rp == NULL) && (wp == NULL)) ? T_TRUE : T_FALSE);
        }
    } else {
        t_bool live = t_pool_is_live(&pool, h);

        t_assert(((live == T_TRUE) == (want == (t_u32)T_POOL_OK)) ? T_TRUE : T_FALSE);
    }
    check_state();
}

/*
 * After the setup freed a symbolic record: a symbolic operation on a
 * handle alloc returned (live or stale) or on any 32-bit value at all.
 */
static void prove_op(void)
{
    t_u32 which = (t_u32)t_nondet_u8();
    t_u32 op = (t_u32)t_nondet_u8();
    t_u32 pick = (t_u32)t_nondet_u8();
    t_u32 h = t_nondet_u32();
    t_u32 v = t_nondet_u32();

    t_assume((which < (t_u32)SETUP_RECORD_COUNT) ? T_TRUE : T_FALSE);
    setup(which);
    if (pick < (t_u32)SETUP_RECORD_COUNT) {
        h = issued[pick];
    }
    run_op(op, h, v);
}

/*
 * Handles whose slot was never handed out (any slot from 3 up, any
 * generation) are STALE for every call that takes a handle, and nothing
 * changes.
 */
static void prove_far(void)
{
    t_u32 h = t_nondet_u32();
    t_u32 v = t_nondet_u32();
    t_u32 out = v;
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;

    t_assume(((h & (t_u32)0xFFFFFUL) >= (t_u32)SETUP_RECORD_COUNT) ? T_TRUE : T_FALSE);
    setup(1U);
    t_assert((t_pool_free(&pool, h) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_get_copy(&pool, h, &out) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    t_assert((out == v) ? T_TRUE : T_FALSE);
    t_assert((t_pool_put(&pool, h, &v) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_get_read(&pool, h, &rp) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_get_write(&pool, h, &wp) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    t_assert(((rp == NULL) && (wp == NULL)) ? T_TRUE : T_FALSE);
    t_assert((t_pool_release(&pool, h) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_is_live(&pool, h) == T_FALSE) ? T_TRUE : T_FALSE);
    check_state();
}

/* Iterators see allocs and frees, not puts, and return the live slots. */
static void prove_iter(void)
{
    t_u32 which;

    for (which = 0U; which < (t_u32)SETUP_RECORD_COUNT; ++which) {
        t_pool_iter_t it;
        t_u32 got = 0U;
        t_u32 v = t_nondet_u32();
        t_u32 first;
        t_u32 second;

        setup(which);
        first = (which == 0U) ? issued[1] : issued[0];
        second = (which == 2U) ? issued[1] : issued[2];
        t_assert((t_pool_iter_begin(&pool, &it) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((t_pool_put(&pool, first, &v) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((t_pool_iter_next(&pool, &it, &got) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((got == first) ? T_TRUE : T_FALSE);
        t_assert((t_pool_iter_next(&pool, &it, &got) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((got == second) ? T_TRUE : T_FALSE);
        t_assert((t_pool_iter_next(&pool, &it, &got) == T_POOL_END) ? T_TRUE : T_FALSE);
        /* Any alloc or free after begin invalidates the iterator. */
        t_assert((t_pool_iter_begin(&pool, &it) == T_POOL_OK) ? T_TRUE : T_FALSE);
        if ((v & 1U) == 0U) {
            t_assert((t_pool_alloc(&pool, &got) == T_POOL_OK) ? T_TRUE : T_FALSE);
        } else {
            t_assert((t_pool_free(&pool, first) == T_POOL_OK) ? T_TRUE : T_FALSE);
        }
        t_assert((t_pool_iter_next(&pool, &it, &got) == T_POOL_ITER_INVALIDATED) ? T_TRUE
                                                                                   : T_FALSE);
    }
}

int main(void)
{
    prove_handles();
    prove_retire();
    prove_used_up();
    prove_op();
    prove_far();
    prove_iter();
    return 0;
}
