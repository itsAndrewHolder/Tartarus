/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool.h"
#include "tartarus_arch.h"

/*
 * CBMC proofs for the shared owner of t_pool (CP 9.13m): every
 * t_pool_shared_* call, in one thread. formal_t_pool.c proves the plain
 * calls, which run inside the lock, from more states; here the pool has two
 * live records with any values. The properties:
 *   - init makes an empty pool with a free lock from any earlier counts and
 *     lock word, and refuses a NULL owner and a space that is not initialised;
 *   - every call refuses a NULL owner and a NULL argument and writes no
 *     output;
 *   - alloc gives a zeroed record, get_copy sees what put wrote, a freed
 *     handle is stale and its slot comes back one generation up;
 *   - is_live, get_copy, put and free of any 32-bit value answer as a model
 *     of the two records;
 *   - alloc is FULL when every slot is used, over one page and over two, and
 *     alloc and free are EPOCH_LIMIT at the last epoch; neither writes a
 *     handle or changes the live count;
 *   - iteration gives the live records in slot order; put keeps an iterator
 *     current, alloc and free do not;
 *   - enter gives the pool with the lock taken; leave refuses and keeps the
 *     lock while a page is pinned, frees it after the last release, and
 *     answers NOT_LOCKED when the lock is free;
 *   - a by-value call that finds the lock taken waits, and then answers for
 *     the pool as the holder left it.
 * check_idle() says that the lock is free and no page is pinned; a call that
 * finds the lock taken where it should be free fails in the relax hook. The
 * holder in the last property is that hook, which lets go at the first turn:
 * one order of events in one thread. Threads that run at once are the matter
 * of test_t_pool_tsan.c, and the lock's word is the C model of t_atomic.
 */

/* The records that setup() makes, in slots 0 and 1. */
enum { RECORDS = 2 };

/* Their handles, at generation 1, and the second slot's next handle. */
static const t_u32 first = (t_u32)0x100000UL;
static const t_u32 second = (t_u32)0x100001UL;
static const t_u32 again = (t_u32)0x200001UL;

static t_pool_shared_t shared;
static t_page_space_t space;
static t_page_entry_t table[T_POOL_PAGES];

/* The values of the two records. */
static t_u32 model[RECORDS];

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
 * A turn of a wait for the lock. In prove_wait() the holder frees the second
 * record here and leaves; anywhere else the lock had to be free, so a wait is
 * a failure.
 */
void t_arch_cpu_relax(void)
{
    t_assert((held == T_TRUE) ? T_TRUE : T_FALSE);
    if (held == T_TRUE) {
        held = T_FALSE;
        t_assert((t_pool_free(&shared.value, second) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((t_pool_shared_leave(&shared) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    }
}

/* The lock is free and no page is pinned. */
static void check_idle(void)
{
    t_u32 i;

    t_assert((t_atomic_u32_load_relaxed(&shared.guard.lock.word) == 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_POOL_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* h names a live record, whose value is v. */
static void check_record(t_u32 h, t_u32 v)
{
    t_u32 out = 0U;

    t_assert((t_pool_shared_get_copy(&shared, h, &out) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((out == v) ? T_TRUE : T_FALSE);
    check_idle();
}

/* An empty shared pool over pages pages, made from any earlier counts and lock word. */
static void start(t_u32 pages)
{
    t_page_status_t ps = t_page_space_init(&space, pages, table, pages, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    held = T_FALSE;
    shared.value.space = NULL;
    shared.value.free_head = t_nondet_u32();
    shared.value.high = t_nondet_u32();
    shared.value.live = t_nondet_u32();
    shared.guard.space = NULL;
    shared.guard.pinned_pages = t_nondet_u32();
    t_atomic_u32_init(&shared.guard.lock.word, t_nondet_u32());
    t_assert((t_pool_shared_init(&shared, &space) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((shared.guard.space == &space) ? T_TRUE : T_FALSE);
    t_assert((shared.guard.pinned_pages == 0U) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_live_count(&shared) == 0U) ? T_TRUE : T_FALSE);
    check_idle();
}

/* Make the next record, which must get handle want, and give it the value *v. */
static void add(t_u32 want, const t_u32 *v)
{
    t_u32 h = 0U;

    t_assert((t_pool_shared_alloc(&shared, &h) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((h == want) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_put(&shared, want, v) == T_POOL_OK) ? T_TRUE : T_FALSE);
    check_idle();
}

/* A new pool whose records first and second hold any values, kept in model. */
static void setup(void)
{
    start((t_u32)T_POOL_PAGES);
    model[0] = t_nondet_u32();
    model[1] = t_nondet_u32();
    add(first, &model[0]);
    add(second, &model[1]);
}

/* A NULL owner is refused by every call; no other argument is NULL. */
static void check_null_owner(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 out = v;
    t_pool_iter_t it;

    it.slot = v;
    it.epoch.hi = 0U;
    it.epoch.lo = 0U;
    t_assert((t_pool_shared_init(NULL, &space) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_iter_begin(NULL, &it) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_iter_next(NULL, &it, &out) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_alloc(NULL, &out) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_free(NULL, first) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_get_copy(NULL, first, &out) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_put(NULL, first, &v) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_is_live(NULL, first) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_live_count(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_enter(NULL) == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_leave(NULL) == T_PAGE_SHARED_ERR_ARG) ? T_TRUE : T_FALSE);
    /* No output was written. */
    t_assert((out == v) ? T_TRUE : T_FALSE);
    t_assert(((it.slot == v) && (it.epoch.hi == 0U) && (it.epoch.lo == 0U)) ? T_TRUE : T_FALSE);
}

/* A NULL argument is refused inside the lock, which is free again after it. */
static void check_null_argument(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 out = v;
    t_pool_iter_t it;

    it.slot = v;
    it.epoch.hi = 0U;
    it.epoch.lo = 0U;
    t_assert((t_pool_shared_alloc(&shared, NULL) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_get_copy(&shared, first, NULL) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_put(&shared, first, NULL) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_iter_begin(&shared, NULL) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_iter_next(&shared, NULL, &out) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_iter_next(&shared, &it, NULL) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    check_idle();
    /* No output was written. */
    t_assert((out == v) ? T_TRUE : T_FALSE);
    t_assert(((it.slot == v) && (it.epoch.hi == 0U) && (it.epoch.lo == 0U)) ? T_TRUE : T_FALSE);
}

/* What is refused before any work: no space, no owner, no place for the answer. */
static void prove_refusals(void)
{
    /* No space, and one that t_page_space_init did not set up: still no pool. */
    shared.value.space = NULL;
    space.table = NULL;
    t_assert((t_pool_shared_init(&shared, NULL) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_init(&shared, &space) == T_POOL_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((shared.value.space == NULL) ? T_TRUE : T_FALSE);
    setup();
    check_null_owner();
    check_null_argument();
    t_assert((t_pool_shared_live_count(&shared) == (t_u32)RECORDS) ? T_TRUE : T_FALSE);
    check_record(first, model[0]);
    check_record(second, model[1]);
}

/* The life of a record: written, read, freed, and its slot used again. */
static void prove_records(void)
{
    t_u32 h = 0U;

    setup();
    check_record(first, model[0]);
    check_record(second, model[1]);
    t_assert((t_pool_shared_live_count(&shared) == (t_u32)RECORDS) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_is_live(&shared, second) == T_TRUE) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_free(&shared, second) == T_POOL_OK) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_live_count(&shared) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_is_live(&shared, second) == T_FALSE) ? T_TRUE : T_FALSE);
    /* The slot held any value; its next record is zeroed. */
    t_assert((t_pool_shared_alloc(&shared, &h) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((h == again) ? T_TRUE : T_FALSE);
    check_record(again, 0U);
    check_record(first, model[0]);
    t_assert((t_pool_shared_live_count(&shared) == (t_u32)RECORDS) ? T_TRUE : T_FALSE);
    /* The old handle of the slot stays stale. */
    t_assert((t_pool_shared_is_live(&shared, second) == T_FALSE) ? T_TRUE : T_FALSE);
    check_idle();
}

/* Any 32-bit value as a handle, against the model of the two records. */
static void prove_any_handle(void)
{
    t_u32 h = t_nondet_u32();
    t_u32 v = t_nondet_u32();
    t_u32 out = v;
    t_bool live = ((h == first) || (h == second)) ? T_TRUE : T_FALSE;
    t_pool_status_t want = (live == T_TRUE) ? T_POOL_OK : T_POOL_STALE;
    t_u32 old;

    setup();
    old = (h == first) ? model[0] : model[1];
    t_assert((t_pool_shared_is_live(&shared, h) == live) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_get_copy(&shared, h, &out) == want) ? T_TRUE : T_FALSE);
    t_assert((out == ((live == T_TRUE) ? old : v)) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_put(&shared, h, &v) == want) ? T_TRUE : T_FALSE);
    check_idle();
    check_record(first, (h == first) ? v : model[0]);
    check_record(second, (h == second) ? v : model[1]);
    t_assert((t_pool_shared_free(&shared, h) == want) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_live_count(&shared) == ((live == T_TRUE) ? 1U : 2U)) ? T_TRUE
                                                                                 : T_FALSE);
    /* Whatever h was, it names no record now, and a second free is refused. */
    t_assert((t_pool_shared_is_live(&shared, h) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_free(&shared, h) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    check_idle();
    /* The free took no other record. */
    if (h != first) {
        check_record(first, model[0]);
    }
    if (h != second) {
        check_record(second, model[1]);
    }
}

/* Every slot used, over one page and over two: alloc is FULL. */
static void prove_used_up(void)
{
    t_u32 pages;

    for (pages = 1U; pages <= (t_u32)T_POOL_PAGES; ++pages) {
        t_u32 slots = pages * (t_u32)T_POOL_PER_PAGE;
        t_u32 v = t_nondet_u32();
        t_u32 h = v;

        start(pages);
        /* Test-only reach: the counts of a pool whose slots are all live. */
        shared.value.high = slots;
        shared.value.live = slots;
        t_assert((t_pool_shared_alloc(&shared, &h) == T_POOL_FULL) ? T_TRUE : T_FALSE);
        t_assert((h == v) ? T_TRUE : T_FALSE);
        t_assert((t_pool_shared_live_count(&shared) == slots) ? T_TRUE : T_FALSE);
        check_idle();
    }
}

/* At the space's last epoch alloc and free are refused and change nothing. */
static void prove_last_epoch(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 h = v;

    setup();
    /* Test-only reach: the epoch after 2^64 - 1 changes. */
    space.epoch.hi = (t_u32)0xFFFFFFFFUL;
    space.epoch.lo = (t_u32)0xFFFFFFFFUL;
    t_assert((t_pool_shared_alloc(&shared, &h) == T_POOL_EPOCH_LIMIT) ? T_TRUE : T_FALSE);
    t_assert((h == v) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_free(&shared, first) == T_POOL_EPOCH_LIMIT) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_live_count(&shared) == (t_u32)RECORDS) ? T_TRUE : T_FALSE);
    check_record(first, model[0]);
    check_record(second, model[1]);
}

/* The live records in slot order; put keeps the iterator, alloc and free do not. */
static void prove_iter(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 got = 0U;
    t_pool_iter_t it;

    setup();
    t_assert((t_pool_shared_iter_begin(&shared, &it) == T_POOL_OK) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_put(&shared, first, &v) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_iter_next(&shared, &it, &got) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((got == first) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_iter_next(&shared, &it, &got) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((got == second) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_iter_next(&shared, &it, &got) == T_POOL_END) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_iter_begin(&shared, &it) == T_POOL_OK) ? T_TRUE : T_FALSE);
    if ((v & 1U) == 0U) {
        t_u32 made = 0U;

        t_assert((t_pool_shared_alloc(&shared, &made) == T_POOL_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_pool_shared_free(&shared, first) == T_POOL_OK) ? T_TRUE : T_FALSE);
    }
    t_assert((t_pool_shared_iter_next(&shared, &it, &got) == T_POOL_ITER_INVALIDATED) ? T_TRUE
                                                                                      : T_FALSE);
    /* END and ITER_INVALIDATED wrote no handle. */
    t_assert((got == second) ? T_TRUE : T_FALSE);
    check_idle();
}

/* Pointer access between enter and leave, with two pins on one page. */
static void prove_bracket(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 *slot = NULL;
    const t_u32 *view = NULL;
    t_pool_t *pool;

    setup();
    pool = t_pool_shared_enter(&shared);
    t_assert((pool == &shared.value) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&shared.guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    t_assert((t_pool_get_write(pool, first, &slot) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((*slot == model[0]) ? T_TRUE : T_FALSE);
    *slot = v;
    t_assert((t_pool_get_read(pool, second, &view) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((*view == model[1]) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_leave(&shared) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&shared.guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    /* One of the two pins is left: refused again, and the lock is still taken. */
    t_assert((t_pool_release(pool, second) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_leave(&shared) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&shared.guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    t_assert((t_pool_release(pool, first) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_leave(&shared) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    check_idle();
    t_assert((t_pool_shared_leave(&shared) == T_PAGE_SHARED_NOT_LOCKED) ? T_TRUE : T_FALSE);
    check_idle();
    check_record(first, v);
    check_record(second, model[1]);
}

/*
 * One by-value call while the lock is taken. The holder, the relax hook,
 * frees the second record and leaves. What each branch expects is right only
 * after that free, so a call that did its work before it fails here.
 */
static void prove_wait(void)
{
    t_u32 op = (t_u32)t_nondet_u8() & 7U;
    t_u32 v = t_nondet_u32();
    t_u32 got = v;
    t_pool_iter_t it;

    setup();
    t_assert((t_pool_shared_iter_begin(&shared, &it) == T_POOL_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_enter(&shared) == &shared.value) ? T_TRUE : T_FALSE);
    held = T_TRUE;
    if (op == 0U) {
        /* The slot the holder freed, not slot 2. */
        t_assert((t_pool_shared_alloc(&shared, &got) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((got == again) ? T_TRUE : T_FALSE);
    } else if (op == 1U) {
        t_assert((t_pool_shared_free(&shared, second) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 2U) {
        t_assert((t_pool_shared_get_copy(&shared, second, &got) == T_POOL_STALE) ? T_TRUE
                                                                                 : T_FALSE);
        t_assert((got == v) ? T_TRUE : T_FALSE);
    } else if (op == 3U) {
        t_assert((t_pool_shared_put(&shared, second, &v) == T_POOL_STALE) ? T_TRUE : T_FALSE);
    } else if (op == 4U) {
        t_assert((t_pool_shared_is_live(&shared, second) == T_FALSE) ? T_TRUE : T_FALSE);
    } else if (op == 5U) {
        t_assert((t_pool_shared_live_count(&shared) == 1U) ? T_TRUE : T_FALSE);
    } else if (op == 6U) {
        t_assert((t_pool_shared_iter_next(&shared, &it, &got) == T_POOL_ITER_INVALIDATED)
                     ? T_TRUE
                     : T_FALSE);
        t_assert((got == v) ? T_TRUE : T_FALSE);
    } else {
        /* It starts at the epoch after the free, so its first step works. */
        t_assert((t_pool_shared_iter_begin(&shared, &it) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((t_pool_shared_iter_next(&shared, &it, &got) == T_POOL_OK) ? T_TRUE : T_FALSE);
        t_assert((got == first) ? T_TRUE : T_FALSE);
    }
    /* The call did wait, and it gave the lock back. */
    t_assert((held == T_FALSE) ? T_TRUE : T_FALSE);
    check_idle();
    check_record(first, model[0]);
}

int main(void)
{
    prove_refusals();
    prove_records();
    prove_any_handle();
    prove_used_up();
    prove_last_epoch();
    prove_iter();
    prove_bracket();
    prove_wait();
    return 0;
}
