/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_vec.h"
#include "tartarus_arch.h"

/*
 * CBMC proofs for the shared owner of t_vec (CP 9.13m): every t_vec_shared_*
 * call, in one thread. formal_t_vec.c proves the plain calls, which run
 * inside the lock, from more states; here the vector has two elements with
 * any values, or none. The properties:
 *   - init makes an empty vector with a free lock from any earlier counts
 *     and lock word, with room for 16 elements over one page and 32 over
 *     two, and refuses a NULL owner and a space that is not initialised;
 *   - every call refuses a NULL owner and a NULL argument and writes no
 *     output;
 *   - get and set of any index answer as a model of the two elements, pop
 *     gives them back last first, and clear leaves none;
 *   - reserve of any number is OK exactly when that many more fit;
 *   - the last free place takes a push, the next push is FULL, and pop is
 *     EMPTY without an element; at the last epoch push, pop and clear are
 *     EPOCH_LIMIT, but a push on a full vector is FULL there too; a refused
 *     call writes no output and keeps the length;
 *   - iteration gives the elements in index order; set keeps an iterator
 *     current, push, pop and clear do not;
 *   - enter gives the vector with the lock taken; leave refuses and keeps
 *     the lock while a page is pinned, frees it after the last unpin, and
 *     answers NOT_LOCKED when the lock is free;
 *   - a by-value call that finds the lock taken waits, and then answers for
 *     the vector as the holder left it.
 * check_idle() says that the lock is free and no page is pinned; a call that
 * finds the lock taken where it should be free fails in the relax hook. The
 * holder in the last property is that hook, which lets go at the first turn:
 * one order of events in one thread. Threads that run at once are the matter
 * of test_t_vec_tsan.c, and the lock's word is the C model of t_atomic.
 */

/* The elements that setup() pushes. */
enum { ELEMENTS = 2 };

static t_vec_shared_t shared;
static t_page_space_t space;
static t_page_entry_t table[T_VEC_PAGES];

/* The values of the two elements. */
static t_u32 model[ELEMENTS];

/* T_TRUE while prove_wait() holds the lock for the relax hook to let go. */
static t_bool held;

/* The lock's interrupt hooks, which no shared call uses. */
t_u32 t_arch_irq_disable_save(void)
{
    return 0U;
}

void t_arch_irq_restore(t_u32 state)
{
    (void)state;
}

/*
 * A turn of a wait for the lock. In prove_wait() the holder pops the last
 * element here, finds it as setup() pushed it, and leaves; anywhere else the
 * lock had to be free, so a wait is a failure.
 */
void t_arch_cpu_relax(void)
{
    t_assert((held == T_TRUE) ? T_TRUE : T_FALSE);
    if (held == T_TRUE) {
        t_u32 last = 0U;

        held = T_FALSE;
        t_assert((t_vec_pop(&shared.value, &last) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((last == model[1]) ? T_TRUE : T_FALSE);
        t_assert((t_vec_shared_leave(&shared) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    }
}

/* The lock is free and no page is pinned. */
static void check_idle(void)
{
    t_u32 i;

    t_assert((t_atomic_u32_load_relaxed(&shared.guard.lock.word) == 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_VEC_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* The vector has n elements. */
static void check_length(t_u32 n)
{
    t_assert((t_vec_shared_len(&shared) == n) ? T_TRUE : T_FALSE);
    check_idle();
}

/* Element i is v. */
static void check_element(t_u32 i, t_u32 v)
{
    t_u32 out = 0U;

    t_assert((t_vec_shared_get(&shared, i, &out) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((out == v) ? T_TRUE : T_FALSE);
    check_idle();
}

/* An empty shared vector over pages pages, made from any earlier counts and lock word. */
static void start(t_u32 pages)
{
    t_page_status_t ps = t_page_space_init(&space, pages, table, pages, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    held = T_FALSE;
    shared.value.space = NULL;
    shared.value.len = t_nondet_u32();
    shared.value.cap = t_nondet_u32();
    shared.guard.space = NULL;
    shared.guard.pinned_pages = t_nondet_u32();
    t_atomic_u32_init(&shared.guard.lock.word, t_nondet_u32());
    t_assert((t_vec_shared_init(&shared, &space) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((shared.guard.space == &space) ? T_TRUE : T_FALSE);
    t_assert((shared.guard.pinned_pages == 0U) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_vec_shared_cap(&shared) == (pages * (t_u32)T_VEC_PER_PAGE)) ? T_TRUE : T_FALSE);
    check_length(0U);
}

/* A new vector of two elements with any values, kept in model. */
static void setup(void)
{
    t_u32 i;

    start((t_u32)T_VEC_PAGES);
    for (i = 0U; i < (t_u32)ELEMENTS; ++i) {
        model[i] = t_nondet_u32();
        t_assert((t_vec_shared_push(&shared, &model[i]) == T_VEC_OK) ? T_TRUE : T_FALSE);
        check_length(i + 1U);
    }
}

/* A NULL owner is refused by every call; no other argument is NULL. */
static void check_null_owner(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 out = v;
    t_vec_iter_t it;

    it.index = v;
    it.epoch.hi = 0U;
    it.epoch.lo = 0U;
    t_assert((t_vec_shared_init(NULL, &space) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_begin(NULL, &it) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_next(NULL, &it, &out) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_push(NULL, &v) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_pop(NULL, &out) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_get(NULL, 0U, &out) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_set(NULL, 0U, &v) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_len(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_cap(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_clear(NULL) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_reserve(NULL, 0U) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_enter(NULL) == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_leave(NULL) == T_PAGE_SHARED_ERR_ARG) ? T_TRUE : T_FALSE);
    /* No output was written. */
    t_assert((out == v) ? T_TRUE : T_FALSE);
    t_assert(((it.index == v) && (it.epoch.hi == 0U) && (it.epoch.lo == 0U)) ? T_TRUE : T_FALSE);
}

/* A NULL argument is refused inside the lock, which is free again after it. */
static void check_null_argument(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 out = v;
    t_vec_iter_t it;

    it.index = v;
    it.epoch.hi = 0U;
    it.epoch.lo = 0U;
    t_assert((t_vec_shared_push(&shared, NULL) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_pop(&shared, NULL) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_get(&shared, 0U, NULL) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_set(&shared, 0U, NULL) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_begin(&shared, NULL) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_next(&shared, NULL, &out) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_next(&shared, &it, NULL) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    check_idle();
    /* No output was written. */
    t_assert((out == v) ? T_TRUE : T_FALSE);
    t_assert(((it.index == v) && (it.epoch.hi == 0U) && (it.epoch.lo == 0U)) ? T_TRUE : T_FALSE);
}

/* What is refused before any work: no space, no owner, no place for the answer. */
static void prove_refusals(void)
{
    /* No space, and one that t_page_space_init did not set up: still no vector. */
    shared.value.space = NULL;
    space.table = NULL;
    t_assert((t_vec_shared_init(&shared, NULL) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_init(&shared, &space) == T_VEC_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((shared.value.space == NULL) ? T_TRUE : T_FALSE);
    setup();
    check_null_owner();
    check_null_argument();
    check_length((t_u32)ELEMENTS);
    check_element(0U, model[0]);
    check_element(1U, model[1]);
}

/* Any index and any number, against the model of the two elements. */
static void prove_elements(void)
{
    t_u32 room = ((t_u32)T_VEC_PAGES * (t_u32)T_VEC_PER_PAGE) - (t_u32)ELEMENTS;
    t_u32 i = t_nondet_u32();
    t_u32 n = t_nondet_u32();
    t_u32 v = t_nondet_u32();
    t_u32 out = v;
    t_vec_status_t want = (i < (t_u32)ELEMENTS) ? T_VEC_OK : T_VEC_RANGE;

    setup();
    t_assert((t_vec_shared_reserve(&shared, n) == ((n <= room) ? T_VEC_OK : T_VEC_FULL)) ? T_TRUE
                                                                                         : T_FALSE);
    t_assert((t_vec_shared_get(&shared, i, &out) == want) ? T_TRUE : T_FALSE);
    if (i == 0U) {
        t_assert((out == model[0]) ? T_TRUE : T_FALSE);
    } else if (i == 1U) {
        t_assert((out == model[1]) ? T_TRUE : T_FALSE);
    } else {
        t_assert((out == v) ? T_TRUE : T_FALSE);
    }
    check_idle();
    t_assert((t_vec_shared_set(&shared, i, &v) == want) ? T_TRUE : T_FALSE);
    check_length((t_u32)ELEMENTS);
    /* The last element first; the value that set wrote is where i says. */
    t_assert((t_vec_shared_pop(&shared, &out) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((out == ((i == 1U) ? v : model[1])) ? T_TRUE : T_FALSE);
    check_length(1U);
    t_assert((t_vec_shared_pop(&shared, &out) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((out == ((i == 0U) ? v : model[0])) ? T_TRUE : T_FALSE);
    check_length(0U);
}

/* Without an element: pop is EMPTY and any index is out of range. clear gets there too. */
static void prove_empty(void)
{
    t_u32 i = t_nondet_u32();
    t_u32 v = t_nondet_u32();
    t_u32 out = v;
    t_vec_iter_t it;

    setup();
    t_assert((t_vec_shared_clear(&shared) == T_VEC_OK) ? T_TRUE : T_FALSE);
    check_length(0U);
    t_assert((t_vec_shared_pop(&shared, &out) == T_VEC_EMPTY) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_get(&shared, i, &out) == T_VEC_RANGE) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_set(&shared, i, &v) == T_VEC_RANGE) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_begin(&shared, &it) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_next(&shared, &it, &out) == T_VEC_END) ? T_TRUE : T_FALSE);
    t_assert((out == v) ? T_TRUE : T_FALSE);
    /* A clear of an empty vector ends an iterator as well. */
    t_assert((t_vec_shared_clear(&shared) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_next(&shared, &it, &out) == T_VEC_ITER_INVALIDATED) ? T_TRUE
                                                                                    : T_FALSE);
    check_length(0U);
}

/* The last place, over one page and over two: one push fits and the next is FULL. */
static void prove_full(void)
{
    t_u32 pages;

    for (pages = 1U; pages <= (t_u32)T_VEC_PAGES; ++pages) {
        t_u32 cap = pages * (t_u32)T_VEC_PER_PAGE;
        t_u32 v = t_nondet_u32();

        start(pages);
        /* Test-only reach: the length of a vector with one place left. */
        shared.value.len = cap - 1U;
        t_assert((t_vec_shared_reserve(&shared, 1U) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((t_vec_shared_push(&shared, &v) == T_VEC_OK) ? T_TRUE : T_FALSE);
        check_length(cap);
        t_assert((t_vec_shared_reserve(&shared, 0U) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((t_vec_shared_reserve(&shared, 1U) == T_VEC_FULL) ? T_TRUE : T_FALSE);
        t_assert((t_vec_shared_push(&shared, &v) == T_VEC_FULL) ? T_TRUE : T_FALSE);
        check_length(cap);
        check_element(cap - 1U, v);
    }
}

/* At the space's last epoch push, pop and clear are refused and change nothing. */
static void prove_last_epoch(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 out = v;

    setup();
    /* Test-only reach: the epoch after 2^64 - 1 changes. */
    space.epoch.hi = (t_u32)0xFFFFFFFFUL;
    space.epoch.lo = (t_u32)0xFFFFFFFFUL;
    t_assert((t_vec_shared_push(&shared, &v) == T_VEC_EPOCH_LIMIT) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_pop(&shared, &out) == T_VEC_EPOCH_LIMIT) ? T_TRUE : T_FALSE);
    t_assert((out == v) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_clear(&shared) == T_VEC_EPOCH_LIMIT) ? T_TRUE : T_FALSE);
    check_length((t_u32)ELEMENTS);
    check_element(0U, model[0]);
    check_element(1U, model[1]);
    /* FULL comes before EPOCH_LIMIT. Test-only reach: the length of a full vector. */
    shared.value.len = (t_u32)T_VEC_PAGES * (t_u32)T_VEC_PER_PAGE;
    t_assert((t_vec_shared_push(&shared, &v) == T_VEC_FULL) ? T_TRUE : T_FALSE);
    check_idle();
}

/* The elements in index order; set keeps the iterator, push, pop and clear do not. */
static void prove_iter(void)
{
    t_u32 which = (t_u32)t_nondet_u8();
    t_u32 v = t_nondet_u32();
    t_u32 got = 0U;
    t_vec_iter_t it;

    setup();
    t_assert((t_vec_shared_iter_begin(&shared, &it) == T_VEC_OK) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_vec_shared_set(&shared, 1U, &v) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_next(&shared, &it, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((got == model[0]) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_vec_shared_iter_next(&shared, &it, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((got == v) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_iter_next(&shared, &it, &got) == T_VEC_END) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_vec_shared_iter_begin(&shared, &it) == T_VEC_OK) ? T_TRUE : T_FALSE);
    if (which == 0U) {
        t_assert((t_vec_shared_push(&shared, &v) == T_VEC_OK) ? T_TRUE : T_FALSE);
    } else if (which == 1U) {
        t_u32 last = 0U;

        t_assert((t_vec_shared_pop(&shared, &last) == T_VEC_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_vec_shared_clear(&shared) == T_VEC_OK) ? T_TRUE : T_FALSE);
    }
    t_assert((t_vec_shared_iter_next(&shared, &it, &got) == T_VEC_ITER_INVALIDATED) ? T_TRUE
                                                                                    : T_FALSE);
    /* END and ITER_INVALIDATED wrote no element. */
    t_assert((got == v) ? T_TRUE : T_FALSE);
    check_idle();
}

/* Pointer access between enter and leave, with two pins on one page. */
static void prove_bracket(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 *slot = NULL;
    const t_u32 *view = NULL;
    t_vec_t *vec;

    setup();
    vec = t_vec_shared_enter(&shared);
    t_assert((vec == &shared.value) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&shared.guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    t_assert((t_vec_pin_write(vec, 0U, &slot) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((*slot == model[0]) ? T_TRUE : T_FALSE);
    *slot = v;
    t_assert((t_vec_pin_read(vec, 1U, &view) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((*view == model[1]) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_leave(&shared) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&shared.guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    /* One of the two pins is left: refused again, and the lock is still taken. */
    t_assert((t_vec_unpin(vec, 1U) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_leave(&shared) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&shared.guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    t_assert((t_vec_unpin(vec, 0U) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_leave(&shared) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_vec_shared_leave(&shared) == T_PAGE_SHARED_NOT_LOCKED) ? T_TRUE : T_FALSE);
    check_idle();
    check_element(0U, v);
    check_element(1U, model[1]);
}

/*
 * One by-value call while the lock is taken. The holder, the relax hook, pops
 * the last element and leaves. A call that did its work before that pop fails,
 * here or in the hook. Only cap is the same before and after: there held shows
 * that the call waited, not that it read the value after the wait.
 */
static void prove_wait(void)
{
    t_u32 op = (t_u32)t_nondet_u8() & 15U;
    t_u32 room = ((t_u32)T_VEC_PAGES * (t_u32)T_VEC_PER_PAGE) - 1U;
    t_u32 v = t_nondet_u32();
    t_u32 got = v;
    t_vec_iter_t it;

    setup();
    t_assert((t_vec_shared_iter_begin(&shared, &it) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_enter(&shared) == &shared.value) ? T_TRUE : T_FALSE);
    held = T_TRUE;
    if (op == 0U) {
        t_assert((t_vec_shared_push(&shared, &v) == T_VEC_OK) ? T_TRUE : T_FALSE);
        /* It took the place of the element that the holder popped. */
        check_length((t_u32)ELEMENTS);
        check_element(1U, v);
    } else if (op == 1U) {
        t_assert((t_vec_shared_pop(&shared, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((got == model[0]) ? T_TRUE : T_FALSE);
        check_length(0U);
    } else if (op == 2U) {
        t_assert((t_vec_shared_get(&shared, 1U, &got) == T_VEC_RANGE) ? T_TRUE : T_FALSE);
        t_assert((got == v) ? T_TRUE : T_FALSE);
    } else if (op == 3U) {
        t_assert((t_vec_shared_set(&shared, 1U, &v) == T_VEC_RANGE) ? T_TRUE : T_FALSE);
    } else if (op == 4U) {
        t_assert((t_vec_shared_len(&shared) == 1U) ? T_TRUE : T_FALSE);
    } else if (op == 5U) {
        t_assert((t_vec_shared_cap(&shared) == (room + 1U)) ? T_TRUE : T_FALSE);
    } else if (op == 6U) {
        /* Room for all but one: before the pop this was FULL. */
        t_assert((t_vec_shared_reserve(&shared, room) == T_VEC_OK) ? T_TRUE : T_FALSE);
    } else if (op == 7U) {
        /* Done before the pop, it would leave nothing for the holder to pop. */
        t_assert((t_vec_shared_clear(&shared) == T_VEC_OK) ? T_TRUE : T_FALSE);
        check_length(0U);
    } else if (op == 8U) {
        t_assert((t_vec_shared_iter_next(&shared, &it, &got) == T_VEC_ITER_INVALIDATED) ? T_TRUE
                                                                                        : T_FALSE);
        t_assert((got == v) ? T_TRUE : T_FALSE);
    } else {
        /* It starts at the epoch after the pop, so its first step works. */
        t_assert((t_vec_shared_iter_begin(&shared, &it) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((t_vec_shared_iter_next(&shared, &it, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
        t_assert((got == model[0]) ? T_TRUE : T_FALSE);
    }
    /* The call did wait, and it gave the lock back. */
    t_assert((held == T_FALSE) ? T_TRUE : T_FALSE);
    check_idle();
}

int main(void)
{
    prove_refusals();
    prove_elements();
    prove_empty();
    prove_full();
    prove_last_epoch();
    prove_iter();
    prove_bracket();
    prove_wait();
    return 0;
}
