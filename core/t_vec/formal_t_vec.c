/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_vec.h"
#include "t_arch_mock.c"

/*
 * CBMC proofs for the generated t_vec reference instance (CP 7.6). L5 runs
 * them with bounds, pointer and overflow checks, so every element access
 * the vector makes is also proved to stay inside its frames (no write past
 * the last page). Every loop is bounded by a constant (at most
 * MODEL_SLOTS), so the unwind bound in tartarus.json covers them all. The
 * page table is the harness's own object, as for any caller. Indices
 * stored through are kept small (the CP 7.5 lesson: a symbolic offset into
 * the whole frame array makes the formula explode); indices that are only
 * compared stay fully symbolic. The properties:
 *   - from a vector holding SETUP_PUSH_COUNT symbolic values, one symbolic operation
 *     (push, pop, get, set, pin_read or pin_write then unpin, clear,
 *     reserve) with a fully symbolic index and value matches an independent
 *     model: statuses (RANGE exactly when the index is at or past len,
 *     EMPTY only on an empty vector), the values returned, len <= cap,
 *     push and pop balance (len moves by exactly one), the epoch moves by
 *     one exactly on a successful push, pop or clear, and no page is left
 *     pinned;
 *   - at a length k of 0, one page, cap - 1 or cap (every page first
 *     touched through the API), push is FULL exactly at cap and changes
 *     nothing, and otherwise writes the element at index k, which get
 *     returns; at cap - 1 it lands in the last slot of the last frame;
 *   - iteration returns the elements in index order; set does not
 *     invalidate an iterator, a push, a pop or a clear does.
 */

/* Elements pushed before the symbolic operation. */
enum { SETUP_PUSH_COUNT = 3 };

/* Elements the model tracks: the setup plus one push. */
enum { MODEL_SLOTS = 4 };

static t_vec_t vec;
static t_page_space_t space;
static t_page_entry_t table[T_VEC_PAGES];

/* The model: the values and the length. */
static t_u32 m_val[MODEL_SLOTS];
static t_u32 m_len;

/* A space over the reference table (one frame per page) and a vector on it. */
static void start(void)
{
    t_u32 n = (t_u32)T_VEC_PAGES;
    t_page_status_t ps = t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_init(&vec, &space) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_cap(&vec) == ((t_u32)T_VEC_PAGES * (t_u32)T_VEC_PER_PAGE)) ? T_TRUE
                                                                               : T_FALSE);
}

/* The vector equals the model and holds no pin. */
static void check_state(void)
{
    t_u32 i;

    t_assert((vec.len == m_len) ? T_TRUE : T_FALSE);
    t_assert((t_vec_len(&vec) <= t_vec_cap(&vec)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)MODEL_SLOTS; ++i) {
        if (i < m_len) {
            t_assert((vec.frames[0][i] == m_val[i]) ? T_TRUE : T_FALSE);
        }
    }
    for (i = 0U; i < (t_u32)T_VEC_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* Init and SETUP_PUSH_COUNT pushes of symbolic values. */
static void setup(void)
{
    t_u32 i;

    start();
    for (i = 0U; i < (t_u32)MODEL_SLOTS; ++i) {
        m_val[i] = 0U;
    }
    for (i = 0U; i < (t_u32)SETUP_PUSH_COUNT; ++i) {
        t_u32 x = t_nondet_u32();

        t_assert((t_vec_push(&vec, &x) == T_VEC_OK) ? T_TRUE : T_FALSE);
        m_val[i] = x;
    }
    m_len = (t_u32)SETUP_PUSH_COUNT;
    check_state();
}

/* The model's value at index i, which is below m_len. */
static t_u32 model_at(t_u32 i)
{
    t_u32 x = 0U;
    t_u32 k;

    for (k = 0U; k < (t_u32)MODEL_SLOTS; ++k) {
        if (k == i) {
            x = m_val[k];
        }
    }
    return x;
}

/* T_TRUE when the epoch is n steps past e0 (the proofs stay below 2^32 steps). */
static t_bool moved(t_page_count_t e0, t_u32 n)
{
    t_page_count_t now = t_page_epoch(&space);

    return ((now.hi == e0.hi) && (now.lo == (e0.lo + n))) ? T_TRUE : T_FALSE;
}

/* One operation op with index i and value x, against the model. */
static void run_op(t_u32 op, t_u32 i, t_u32 x)
{
    t_u32 out = x;
    t_page_count_t e0 = t_page_epoch(&space);
    t_u32 bump = 0U;
    t_u32 want = (i < m_len) ? (t_u32)T_VEC_OK : (t_u32)T_VEC_RANGE;
    t_vec_status_t st;

    if (op == 0U) {
        st = t_vec_push(&vec, &x);
        t_assert((st == T_VEC_OK) ? T_TRUE : T_FALSE);
        m_val[m_len] = x;
        m_len = m_len + 1U;
        bump = 1U;
    } else if (op == 1U) {
        st = t_vec_pop(&vec, &out);
        t_assert((st == T_VEC_OK) ? T_TRUE : T_FALSE);
        m_len = m_len - 1U;
        t_assert((out == m_val[m_len]) ? T_TRUE : T_FALSE);
        bump = 1U;
    } else if (op == 2U) {
        st = t_vec_get(&vec, i, &out);
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        t_assert((out == ((want == (t_u32)T_VEC_OK) ? model_at(i) : x)) ? T_TRUE : T_FALSE);
    } else if (op == 3U) {
        st = t_vec_set(&vec, i, &x);
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        if (want == (t_u32)T_VEC_OK) {
            t_u32 k;

            for (k = 0U; k < (t_u32)MODEL_SLOTS; ++k) {
                if (k == i) {
                    m_val[k] = x;
                }
            }
        }
    } else if (op == 4U) {
        const t_u32 *rp = NULL;
        t_u32 *wp = NULL;

        if ((x & 1U) == 0U) {
            st = t_vec_pin_read(&vec, i, &rp);
        } else {
            st = t_vec_pin_write(&vec, i, &wp);
        }
        t_assert(((t_u32)st == want) ? T_TRUE : T_FALSE);
        if (want == (t_u32)T_VEC_OK) {
            t_assert(((rp != NULL) || (wp != NULL)) ? T_TRUE : T_FALSE);
            if (rp != NULL) {
                t_assert((*rp == model_at(i)) ? T_TRUE : T_FALSE);
            }
            t_assert((t_vec_unpin(&vec, i) == T_VEC_OK) ? T_TRUE : T_FALSE);
            /* The page holds no pin now: a second unpin is refused. */
            t_assert((t_vec_unpin(&vec, i) == T_VEC_PAGE_FAULT) ? T_TRUE : T_FALSE);
        } else {
            t_assert(((rp == NULL) && (wp == NULL)) ? T_TRUE : T_FALSE);
        }
    } else if (op == 5U) {
        st = t_vec_clear(&vec);
        t_assert((st == T_VEC_OK) ? T_TRUE : T_FALSE);
        m_len = 0U;
        bump = 1U;
    } else {
        t_u32 room = t_vec_cap(&vec) - m_len;

        st = t_vec_reserve(&vec, x);
        t_assert((st == ((x <= room) ? T_VEC_OK : T_VEC_FULL)) ? T_TRUE : T_FALSE);
    }
    t_assert(moved(e0, bump));
    check_state();
}

/* After SETUP_PUSH_COUNT symbolic pushes: one symbolic operation, index and value. */
static void prove_op(void)
{
    t_u32 op = (t_u32)t_nondet_u8();
    t_u32 i = t_nondet_u32();
    t_u32 x = t_nondet_u32();

    setup();
    run_op(op, i, x);
}

/* An empty vector: pop is EMPTY, every index is RANGE, nothing changes. */
static void prove_empty(void)
{
    t_u32 i = t_nondet_u32();
    t_u32 x = t_nondet_u32();
    t_u32 out = x;
    t_page_count_t e0;

    start();
    m_len = 0U;
    e0 = t_page_epoch(&space);
    t_assert((t_vec_pop(&vec, &out) == T_VEC_EMPTY) ? T_TRUE : T_FALSE);
    t_assert((t_vec_get(&vec, i, &out) == T_VEC_RANGE) ? T_TRUE : T_FALSE);
    t_assert((t_vec_set(&vec, i, &x) == T_VEC_RANGE) ? T_TRUE : T_FALSE);
    t_assert((out == x) ? T_TRUE : T_FALSE);
    t_assert(moved(e0, 0U));
    check_state();
}

/*
 * Touch every page through the API (concrete indices), set the length to k
 * (a test-only reach into the private len), then push: FULL exactly at
 * cap, else the element lands at index k.
 */
static void prove_full(void)
{
    t_u32 cap = (t_u32)T_VEC_PAGES * (t_u32)T_VEC_PER_PAGE;
    t_u32 k = t_nondet_u32();
    t_u32 x = t_nondet_u32();
    t_u32 out = 0U;
    t_u32 p;
    t_page_count_t e0;

    start();
    for (p = 0U; p < (t_u32)T_VEC_PAGES; ++p) {
        vec.len = (p << (t_u32)T_VEC_PAGE_SHIFT);
        t_assert((t_vec_push(&vec, &x) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((table[p].frame == p) ? T_TRUE : T_FALSE);
    }
    t_assume(((k == cap) || (k == (cap - 1U)) || (k == 0U) || (k == (t_u32)T_VEC_PER_PAGE))
                 ? T_TRUE
                 : T_FALSE);
    vec.len = k;
    e0 = t_page_epoch(&space);
    if (k == cap) {
        t_assert((t_vec_push(&vec, &x) == T_VEC_FULL) ? T_TRUE : T_FALSE);
        t_assert((t_vec_reserve(&vec, 1U) == T_VEC_FULL) ? T_TRUE : T_FALSE);
        t_assert((vec.len == cap) ? T_TRUE : T_FALSE);
        t_assert(moved(e0, 0U));
    } else {
        t_assert((t_vec_push(&vec, &x) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((vec.len == (k + 1U)) ? T_TRUE : T_FALSE);
        t_assert((t_vec_get(&vec, k, &out) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((out == x) ? T_TRUE : T_FALSE);
        t_assert(moved(e0, 1U));
    }
    t_assert((vec.len <= cap) ? T_TRUE : T_FALSE);
    if (k == (cap - 1U)) {
        t_assert((vec.frames[T_VEC_PAGES - 1][T_VEC_PER_PAGE - 1] == x) ? T_TRUE : T_FALSE);
    }
    for (p = 0U; p < (t_u32)T_VEC_PAGES; ++p) {
        t_assert((table[p].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* Iteration in index order; set keeps the iterator, push/pop/clear do not. */
static void prove_iter(void)
{
    t_vec_iter_t it;
    t_u32 which = (t_u32)t_nondet_u8();
    t_u32 x = t_nondet_u32();
    t_u32 got = 0U;
    t_u32 i;

    setup();
    t_assert((t_vec_iter_begin(&vec, &it) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_set(&vec, 1U, &x) == T_VEC_OK) ? T_TRUE : T_FALSE);
    m_val[1] = x;
    for (i = 0U; i < (t_u32)SETUP_PUSH_COUNT; ++i) {
        t_assert((t_vec_iter_next(&vec, &it, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((got == m_val[i]) ? T_TRUE : T_FALSE);
    }
    t_assert((t_vec_iter_next(&vec, &it, &got) == T_VEC_END) ? T_TRUE : T_FALSE);
    t_assert((t_vec_iter_begin(&vec, &it) == T_VEC_OK) ? T_TRUE : T_FALSE);
    if (which == 0U) {
        t_assert((t_vec_push(&vec, &x) == T_VEC_OK) ? T_TRUE : T_FALSE);
    } else if (which == 1U) {
        t_assert((t_vec_pop(&vec, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_vec_clear(&vec) == T_VEC_OK) ? T_TRUE : T_FALSE);
    }
    t_assert((t_vec_iter_next(&vec, &it, &got) == T_VEC_ITER_INVALIDATED) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_op();
    prove_empty();
    prove_full();
    prove_iter();
    return 0;
}
