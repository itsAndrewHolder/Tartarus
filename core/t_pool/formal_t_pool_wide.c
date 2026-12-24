/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool_wide.h"
#include "t_arch_mock.c"

/*
 * CBMC proofs for t_pool_wide, the instance with handles of two words
 * (CP 9.13k). The model and the bounds are those of formal_t_pool.c; a
 * handle here is any pair of 32-bit words. formal_t_pool_wide_gen.c proves
 * the generations and release. The properties:
 *   - handles round-trip: any slot with any generation but 0 packs to a
 *     handle that holds both; generation 0 gives the null handle;
 *   - a pool whose slots are all used and none free is FULL, writes no
 *     handle and changes nothing;
 *   - from a pool with SETUP_RECORD_COUNT records of which a symbolic one
 *     was freed, one symbolic operation on a handle alloc returned or on any
 *     two words (so also a slot never handed out) matches an independent
 *     model of live bits, generations and a LIFO free stack: a handle that
 *     does not name a live slot with its generation is STALE and changes
 *     nothing, a second free is STALE, alloc reuses the most recently freed
 *     slot with a zeroed record, put is seen by get_copy;
 *   - after the setup and after that operation the free list is acyclic and
 *     holds exactly the slots below high that are not live, each once; no
 *     page is left pinned;
 *   - iteration returns the live records in slot order; a put does not
 *     invalidate an iterator, an alloc or a free does.
 */

/* Records allocated before the symbolic operation. */
enum { SETUP_RECORD_COUNT = 3 };

/* Slots the model tracks: the setup records plus one fresh alloc. */
enum { MODEL_SLOTS = 4 };

static t_pool_wide_t pool;
static t_page_space_t space;
static t_page_entry_t table[T_POOL_WIDE_PAGES];

/* The model: live bits, generations, the free stack and the high mark. */
static t_u32 m_live[MODEL_SLOTS];
static t_u32 m_gen[MODEL_SLOTS];
static t_u32 m_stack[MODEL_SLOTS];
static t_u32 m_top;
static t_u32 m_high;
static t_u32 m_count;

/* The handles the setup allocated. */
static t_pool_wide_handle_t issued[SETUP_RECORD_COUNT];

/* The handle of slot with generation gen. */
static t_pool_wide_handle_t at(t_u32 slot, t_u32 gen)
{
    t_pool_wide_handle_t h;

    h.slot = slot;
    h.gen = gen;
    return h;
}

/* T_TRUE when h holds slot and gen. */
static t_bool is_at(t_pool_wide_handle_t h, t_u32 slot, t_u32 gen)
{
    return ((h.slot == slot) && (h.gen == gen)) ? T_TRUE : T_FALSE;
}

/* The slot record of slot s (touched, so its page is resident). */
static t_pool_wide_slot_t *slot_at(t_u32 s)
{
    t_u32 page = s >> (t_u32)T_POOL_WIDE_PAGE_SHIFT;
    t_u32 frame;

    t_assert((page < (t_u32)T_POOL_WIDE_PAGES) ? T_TRUE : T_FALSE);
    frame = table[page].frame;
    t_assert((frame < (t_u32)T_POOL_WIDE_PAGES) ? T_TRUE : T_FALSE);
    return &pool.frames[frame][s & ((t_u32)T_POOL_WIDE_PER_PAGE - 1U)];
}

/* The model's status for a handle used on a live record (free/get/put). */
static t_u32 model_open(t_pool_wide_handle_t h)
{
    t_u32 st = (t_u32)T_POOL_WIDE_STALE;

    if ((h.gen >= 1U) && (h.slot < m_high) && (h.slot < (t_u32)MODEL_SLOTS)) {
        if ((m_live[h.slot] == 1U) && (m_gen[h.slot] == h.gen)) {
            st = (t_u32)T_POOL_WIDE_OK;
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
    t_assert((t_pool_wide_live_count(&pool) == m_count) ? T_TRUE : T_FALSE);
    t_assert(((m_count + m_top) == m_high) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)MODEL_SLOTS; ++i) {
        if (i < m_high) {
            const t_pool_wide_slot_t *q = slot_at(i);

            t_bool live = (q->next == (t_u32)0xFFFFFFFEUL) ? T_TRUE : T_FALSE;

            t_assert(((live == T_TRUE) == (m_live[i] == 1U)) ? T_TRUE : T_FALSE);
            t_assert((q->gen == m_gen[i]) ? T_TRUE : T_FALSE);
            t_assert((m_gen[i] >= 1U) ? T_TRUE : T_FALSE);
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
    for (i = 0U; i < (t_u32)T_POOL_WIDE_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* A space over the reference table (one frame per page) and a pool on it. */
static void start(void)
{
    t_u32 n = (t_u32)T_POOL_WIDE_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_wide_init(&pool, &space) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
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
        t_assert((t_pool_wide_alloc(&pool, &issued[i]) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert(is_at(issued[i], i, 1U));
        issued[i] = at(i, 1U);
        m_live[i] = 1U;
        m_gen[i] = 1U;
    }
    m_high = (t_u32)SETUP_RECORD_COUNT;
    m_count = (t_u32)SETUP_RECORD_COUNT;
    t_assert((t_pool_wide_free(&pool, issued[which]) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
    m_live[which] = 0U;
    m_gen[which] = 2U;
    m_stack[0] = which;
    m_top = 1U;
    m_count = m_count - 1U;
    check_state();
}

/* Any slot and generation make a handle of both; generation 0 makes the null handle. */
static void prove_handles(void)
{
    t_u32 s = t_nondet_u32();
    t_u32 g = t_nondet_u32();
    t_pool_wide_handle_t h = t_pool_wide_handle_pack(s, g);

    t_assert(is_at(h, (g != 0U) ? s : 0U, g));
    t_assert((t_pool_wide_handle_slot(h) == h.slot) ? T_TRUE : T_FALSE);
    t_assert((t_pool_wide_handle_gen(h) == g) ? T_TRUE : T_FALSE);
}

/* Every slot used and none free (live or retired alike): alloc is FULL. */
static void prove_used_up(void)
{
    t_u32 s = t_nondet_u32();
    t_u32 g = t_nondet_u32();
    t_pool_wide_handle_t h = at(s, g);
    t_u32 live = t_nondet_u32();

    start();
    pool.high = (t_u32)T_POOL_WIDE_PAGES * (t_u32)T_POOL_WIDE_PER_PAGE;
    t_assume((live <= pool.high) ? T_TRUE : T_FALSE);
    pool.live = live;
    t_assert((t_pool_wide_alloc(&pool, &h) == T_POOL_WIDE_FULL) ? T_TRUE : T_FALSE);
    t_assert(is_at(h, s, g));
    t_assert((t_pool_wide_live_count(&pool) == live) ? T_TRUE : T_FALSE);
    t_assert((pool.free_head == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE);
}

/* One operation op on handle h, against the model. */
static void run_op(t_u32 op, t_pool_wide_handle_t h, t_u32 v)
{
    t_u32 out = v;
    t_u32 want = model_open(h);
    t_pool_wide_status_t st;

    if (op == 0U) {
        t_pool_wide_handle_t got = { 0U, 0U };
        t_u32 s = m_stack[m_top - 1U];

        st = t_pool_wide_alloc(&pool, &got);
        t_assert((st == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        /* The free list is not empty: alloc reuses its top, not a live slot. */
        t_assert((m_live[s] == 0U) ? T_TRUE : T_FALSE);
        t_assert((got.gen != 0U) ? T_TRUE : T_FALSE);
        t_assert(is_at(got, s, m_gen[s]));
        got = at(s, m_gen[s]);
        m_top = m_top - 1U;
        m_live[s] = 1U;
        m_count = m_count + 1U;
        t_assert((t_pool_wide_get_copy(&pool, got, &out) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert((out == 0U) ? T_TRUE : T_FALSE);
    } else if (op == 1U) {
        st = t_pool_wide_free(&pool, h);
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        if (want == (t_u32)T_POOL_WIDE_OK) {
            t_u32 s = h.slot;

            m_live[s] = 0U;
            /* Two uses at most here: far from the last generation. */
            t_assert((m_gen[s] < 4U) ? T_TRUE : T_FALSE);
            m_gen[s] = m_gen[s] + 1U;
            m_stack[m_top] = s;
            m_top = m_top + 1U;
            m_count = m_count - 1U;
        }
        /* The same handle again is never a second free. */
        t_assert((t_pool_wide_free(&pool, h) == T_POOL_WIDE_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 2U) {
        st = t_pool_wide_get_copy(&pool, h, &out);
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        t_assert((out == ((want == (t_u32)T_POOL_WIDE_OK) ? 0U : v)) ? T_TRUE : T_FALSE);
    } else if (op == 3U) {
        st = t_pool_wide_put(&pool, h, &v);
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        if (want == (t_u32)T_POOL_WIDE_OK) {
            t_assert((t_pool_wide_get_copy(&pool, h, &out) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
            t_assert((out == v) ? T_TRUE : T_FALSE);
        }
    } else if (op == 4U) {
        const t_u32 *rp = NULL;
        t_u32 *wp = NULL;

        if ((v & 1U) == 0U) {
            st = t_pool_wide_get_read(&pool, h, &rp);
        } else {
            st = t_pool_wide_get_write(&pool, h, &wp);
        }
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        if (want == (t_u32)T_POOL_WIDE_OK) {
            t_assert(((rp != NULL) || (wp != NULL)) ? T_TRUE : T_FALSE);
            t_assert((t_pool_wide_release(&pool, h) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        } else {
            t_assert(((rp == NULL) && (wp == NULL)) ? T_TRUE : T_FALSE);
        }
    } else {
        t_bool live = t_pool_wide_is_live(&pool, h);

        t_assert(((live == T_TRUE) == (want == (t_u32)T_POOL_WIDE_OK)) ? T_TRUE : T_FALSE);
    }
    check_state();
}

/*
 * After the setup freed a symbolic record: a symbolic operation on a
 * handle alloc returned (live or stale) or on any two words at all.
 */
static void prove_op(void)
{
    t_u32 which = (t_u32)t_nondet_u8();
    t_u32 op = (t_u32)t_nondet_u8();
    t_u32 pick = (t_u32)t_nondet_u8();
    t_u32 s = t_nondet_u32();
    t_u32 g = t_nondet_u32();
    t_pool_wide_handle_t h = at(s, g);
    t_u32 v = t_nondet_u32();

    t_assume((which < (t_u32)SETUP_RECORD_COUNT) ? T_TRUE : T_FALSE);
    setup(which);
    if (pick < (t_u32)SETUP_RECORD_COUNT) {
        h = issued[pick];
    }
    run_op(op, h, v);
}

/* Iterators see allocs and frees, not puts, and return the live slots. */
static void prove_iter(void)
{
    t_u32 which;

    for (which = 0U; which < (t_u32)SETUP_RECORD_COUNT; ++which) {
        t_pool_wide_iter_t it;
        t_pool_wide_handle_t got = { 0U, 0U };
        t_u32 v = t_nondet_u32();
        t_pool_wide_handle_t first;
        t_pool_wide_handle_t second;

        setup(which);
        first = (which == 0U) ? issued[1] : issued[0];
        second = (which == 2U) ? issued[1] : issued[2];
        t_assert((t_pool_wide_iter_begin(&pool, &it) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert((t_pool_wide_put(&pool, first, &v) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert((t_pool_wide_iter_next(&pool, &it, &got) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert(is_at(got, first.slot, first.gen));
        t_assert((t_pool_wide_iter_next(&pool, &it, &got) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        t_assert(is_at(got, second.slot, second.gen));
        t_assert((t_pool_wide_iter_next(&pool, &it, &got) == T_POOL_WIDE_END) ? T_TRUE : T_FALSE);
        /* Any alloc or free after begin invalidates the iterator. */
        t_assert((t_pool_wide_iter_begin(&pool, &it) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        if ((v & 1U) == 0U) {
            t_assert((t_pool_wide_alloc(&pool, &got) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        } else {
            t_assert((t_pool_wide_free(&pool, first) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
        }
        t_assert((t_pool_wide_iter_next(&pool, &it, &got) == T_POOL_WIDE_ITER_INVALIDATED)
                     ? T_TRUE
                     : T_FALSE);
    }
}

int main(void)
{
    prove_handles();
    prove_used_up();
    prove_op();
    prove_iter();
    return 0;
}
