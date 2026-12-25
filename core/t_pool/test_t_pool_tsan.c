/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include <pthread.h>
#include "t_pool.h"
#include "t_pool_wide.h"
#include "t_arch_mock.c"

/*
 * Cross-thread use of the shared pool (CP 9.9, under L4-tsan). Four workers
 * mix the by-value calls with pointer access between enter and leave: a leave
 * while the record is pinned refuses with PIN_ACROSS_UNLOCK and keeps the
 * lock and a leave after the release succeeds. Only the entering thread
 * leaves, so the double leave (NOT_LOCKED) runs on main once every worker
 * joined. One worker frees a handle main still holds, so main sees it
 * stale; main's iterator, begun before the workers, sees ITER_INVALIDATED.
 * The same workers then share a pool over a secret space, which stays
 * resident-only and refuses any spilling backend. Last, a shared pool whose
 * handles are two words: its lock and guarded calls come from the same
 * template, so two workers with fewer rounds do it, without the secret space
 * and the second leave, and the build with the type sanitizer ends in time.
 */

enum { THREADS = 4, STEPS = 256, WIDE_THREADS = 2, WIDE_STEPS = 64 };

typedef struct job_s {
    t_pool_shared_t *shared;
    t_u32 doomed;
} job_t;

typedef struct wide_job_s {
    t_pool_wide_shared_t *shared;
    t_pool_wide_handle_t doomed;
} wide_job_t;

static t_page_status_t refuse_page(t_u32 page, t_u32 frame)
{
    t_assert(((page < 2U) && (frame < 2U)) ? T_TRUE : T_FALSE);
    return T_PAGE_BACKEND_FAULT;
}

static const t_page_ops_t spill_ops = { &refuse_page, &refuse_page };

static void check(t_pool_status_t got, t_pool_status_t expected)
{
    t_assert((got == expected) ? T_TRUE : T_FALSE);
}

static void check_leave(t_page_shared_status_t got, t_page_shared_status_t expected)
{
    t_assert((got == expected) ? T_TRUE : T_FALSE);
}

/* The by-value calls that only read, while the caller's own record key is live:
 * the others only add to that, so an iterator finds one unless it is old. */
static void read_by_value(t_pool_shared_t *shared, t_u32 key)
{
    t_pool_iter_t it;
    t_pool_status_t next;
    t_u32 found = 0U;

    t_assert((t_pool_shared_is_live(shared, key) == T_TRUE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_live_count(shared) >= 1U) ? T_TRUE : T_FALSE);
    check(t_pool_shared_iter_begin(shared, &it), T_POOL_OK);
    next = t_pool_shared_iter_next(shared, &it, &found);
    t_assert(((next == T_POOL_OK) || (next == T_POOL_ITER_INVALIDATED)) ? T_TRUE : T_FALSE);
}

static void *worker(void *arg)
{
    /* SAFETY: main keeps the job and its shared pool live until every join. */
    const job_t *job = (const job_t *)arg;
    t_pool_shared_t *shared = job->shared;
    t_u32 i;

    if (job->doomed != 0U) {
        check(t_pool_shared_free(shared, job->doomed), T_POOL_OK);
    }
    for (i = 0U; i < (t_u32)STEPS; ++i) {
        t_u32 key = 0U;
        t_u32 copy = 0U;
        t_u32 *slot = NULL;
        t_pool_t *pool;

        check(t_pool_shared_alloc(shared, &key), T_POOL_OK);
        check(t_pool_shared_put(shared, key, &i), T_POOL_OK);
        if ((i % 4U) == 0U) {
            read_by_value(shared, key);
        }
        pool = t_pool_shared_enter(shared);
        check(t_pool_get_write(pool, key, &slot), T_POOL_OK);
        t_assert((*slot == i) ? T_TRUE : T_FALSE);
        *slot = key;
        check_leave(t_pool_shared_leave(shared), T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
        t_assert((t_spinlock_trylock(&shared->guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
        check(t_pool_release(pool, key), T_POOL_OK);
        check_leave(t_pool_shared_leave(shared), T_PAGE_SHARED_OK);
        check(t_pool_shared_get_copy(shared, key, &copy), T_POOL_OK);
        t_assert((copy == key) ? T_TRUE : T_FALSE);
        check(t_pool_shared_free(shared, key), T_POOL_OK);
        check(t_pool_shared_get_copy(shared, key, &copy), T_POOL_STALE);
    }
    return NULL;
}

static void run_workers(t_pool_shared_t *shared, t_u32 doomed)
{
    pthread_t threads[THREADS];
    job_t jobs[THREADS];
    t_u32 i;

    for (i = 0U; i < (t_u32)THREADS; ++i) {
        jobs[i].shared = shared;
        jobs[i].doomed = (i == 0U) ? doomed : 0U;
        t_assert((pthread_create(&threads[i], NULL, &worker, &jobs[i]) == 0) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)THREADS; ++i) {
        void *result = NULL;

        t_assert((pthread_join(threads[i], &result) == 0) ? T_TRUE : T_FALSE);
    }
}

static void test_plain_space(void)
{
    t_pool_shared_t shared;
    t_page_entry_t table[2];
    t_page_space_t space;
    t_pool_iter_t it;
    t_pool_t *pool;
    t_u32 keep = 0U;
    t_u32 doomed = 0U;
    t_u32 handle = 0U;
    t_u32 value = 7U;
    const t_u32 *view = NULL;

    t_assert((t_page_space_init(&space, 2U, table, 2U, &T_PAGE_OPS_NONE) == T_PAGE_OK)
             ? T_TRUE : T_FALSE);
    check(t_pool_shared_init(&shared, &space), T_POOL_OK);
    check(t_pool_shared_alloc(&shared, &keep), T_POOL_OK);
    check(t_pool_shared_put(&shared, keep, &value), T_POOL_OK);
    check(t_pool_shared_alloc(&shared, &doomed), T_POOL_OK);
    check(t_pool_shared_iter_begin(&shared, &it), T_POOL_OK);
    run_workers(&shared, doomed);
    /* Another thread freed doomed and changed the structure. */
    check(t_pool_shared_iter_next(&shared, &it, &handle), T_POOL_ITER_INVALIDATED);
    t_assert((t_pool_shared_is_live(&shared, doomed) == T_FALSE) ? T_TRUE : T_FALSE);
    check(t_pool_shared_get_copy(&shared, doomed, &value), T_POOL_STALE);
    check(t_pool_shared_free(&shared, doomed), T_POOL_STALE);
    t_assert((t_pool_shared_live_count(&shared) == 1U) ? T_TRUE : T_FALSE);
    pool = t_pool_shared_enter(&shared);
    check(t_pool_get_read(pool, keep, &view), T_POOL_OK);
    t_assert((*view == 7U) ? T_TRUE : T_FALSE);
    check(t_pool_get_read(pool, doomed, &view), T_POOL_STALE);
    check_leave(t_pool_shared_leave(&shared), T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
    check(t_pool_release(pool, keep), T_POOL_OK);
    check_leave(t_pool_shared_leave(&shared), T_PAGE_SHARED_OK);
    /* A second leave, with every worker joined, finds the lock free. */
    check_leave(t_pool_shared_leave(&shared), T_PAGE_SHARED_NOT_LOCKED);
    check(t_pool_shared_free(&shared, keep), T_POOL_OK);
    t_assert((t_pool_shared_live_count(&shared) == 0U) ? T_TRUE : T_FALSE);
}

static void test_secret_space(void)
{
    static t_u32 words[2];
    t_pool_shared_t shared;
    t_page_entry_t table[2];
    t_page_space_t secret;

    t_assert((t_page_secret_init(&secret, 2U, table, &spill_ops, words, 2U)
              == T_PAGE_SECRET_NO_SPILL)
             ? T_TRUE : T_FALSE);
    t_assert((t_page_secret_init(&secret, 2U, table, &T_PAGE_OPS_NONE, words, 2U) == T_PAGE_OK)
             ? T_TRUE : T_FALSE);
    check(t_pool_shared_init(&shared, &secret), T_POOL_OK);
    run_workers(&shared, 0U);
    t_assert((t_page_pages(&secret) == 2U) ? T_TRUE : T_FALSE);
    t_assert((t_pool_shared_live_count(&shared) == 0U) ? T_TRUE : T_FALSE);
    (void)t_pool_shared_enter(&shared);
    t_assert((t_page_release(&secret) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    check_leave(t_pool_shared_leave(&shared), T_PAGE_SHARED_OK);
}

static void check_wide(t_pool_wide_status_t got, t_pool_wide_status_t expected)
{
    t_assert((got == expected) ? T_TRUE : T_FALSE);
}

/* read_by_value for handles of two words. */
static void read_wide(t_pool_wide_shared_t *shared, t_pool_wide_handle_t key)
{
    t_pool_wide_iter_t it;
    t_pool_wide_status_t next;
    t_pool_wide_handle_t found = { 0U, 0U };

    t_assert((t_pool_wide_shared_is_live(shared, key) == T_TRUE) ? T_TRUE : T_FALSE);
    t_assert((t_pool_wide_shared_live_count(shared) >= 1U) ? T_TRUE : T_FALSE);
    check_wide(t_pool_wide_shared_iter_begin(shared, &it), T_POOL_WIDE_OK);
    next = t_pool_wide_shared_iter_next(shared, &it, &found);
    t_assert(((next == T_POOL_WIDE_OK) || (next == T_POOL_WIDE_ITER_INVALIDATED)) ? T_TRUE
                                                                                 : T_FALSE);
}

static void *wide_worker(void *arg)
{
    /* SAFETY: main keeps the job and its shared pool live until every join. */
    const wide_job_t *job = (const wide_job_t *)arg;
    t_pool_wide_shared_t *shared = job->shared;
    t_u32 i;

    if (job->doomed.gen != 0U) {
        check_wide(t_pool_wide_shared_free(shared, job->doomed), T_POOL_WIDE_OK);
    }
    for (i = 0U; i < (t_u32)WIDE_STEPS; ++i) {
        t_pool_wide_handle_t key = { 0U, 0U };
        t_u32 copy = 0U;
        t_u32 *slot = NULL;
        t_pool_wide_t *pool;

        check_wide(t_pool_wide_shared_alloc(shared, &key), T_POOL_WIDE_OK);
        check_wide(t_pool_wide_shared_put(shared, key, &i), T_POOL_WIDE_OK);
        if ((i % 4U) == 0U) {
            read_wide(shared, key);
        }
        pool = t_pool_wide_shared_enter(shared);
        check_wide(t_pool_wide_get_write(pool, key, &slot), T_POOL_WIDE_OK);
        t_assert((*slot == i) ? T_TRUE : T_FALSE);
        *slot = key.gen;
        check_leave(t_pool_wide_shared_leave(shared), T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
        t_assert((t_spinlock_trylock(&shared->guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
        check_wide(t_pool_wide_release(pool, key), T_POOL_WIDE_OK);
        check_leave(t_pool_wide_shared_leave(shared), T_PAGE_SHARED_OK);
        check_wide(t_pool_wide_shared_get_copy(shared, key, &copy), T_POOL_WIDE_OK);
        t_assert((copy == key.gen) ? T_TRUE : T_FALSE);
        check_wide(t_pool_wide_shared_free(shared, key), T_POOL_WIDE_OK);
        check_wide(t_pool_wide_shared_get_copy(shared, key, &copy), T_POOL_WIDE_STALE);
    }
    return NULL;
}

static void test_wide_handles(void)
{
    t_pool_wide_shared_t shared;
    t_page_entry_t table[2];
    t_page_space_t space;
    pthread_t threads[WIDE_THREADS];
    wide_job_t jobs[WIDE_THREADS];
    t_pool_wide_handle_t doomed = { 0U, 0U };
    t_pool_wide_handle_t next = { 0U, 0U };
    t_pool_wide_iter_t it;
    t_u32 copy = 0U;
    t_u32 i;

    t_assert((t_page_space_init(&space, 2U, table, 2U, &T_PAGE_OPS_NONE) == T_PAGE_OK)
             ? T_TRUE : T_FALSE);
    check_wide(t_pool_wide_shared_init(&shared, &space), T_POOL_WIDE_OK);
    check_wide(t_pool_wide_shared_alloc(&shared, &doomed), T_POOL_WIDE_OK);
    check_wide(t_pool_wide_shared_iter_begin(&shared, &it), T_POOL_WIDE_OK);
    for (i = 0U; i < (t_u32)WIDE_THREADS; ++i) {
        jobs[i].shared = &shared;
        jobs[i].doomed.slot = doomed.slot;
        jobs[i].doomed.gen = (i == 0U) ? doomed.gen : 0U;
        t_assert((pthread_create(&threads[i], NULL, &wide_worker, &jobs[i]) == 0)
                 ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)WIDE_THREADS; ++i) {
        void *result = NULL;

        t_assert((pthread_join(threads[i], &result) == 0) ? T_TRUE : T_FALSE);
    }
    /* Another thread freed doomed and changed the structure. */
    check_wide(t_pool_wide_shared_iter_next(&shared, &it, &next), T_POOL_WIDE_ITER_INVALIDATED);
    check_wide(t_pool_wide_shared_get_copy(&shared, doomed, &copy), T_POOL_WIDE_STALE);
    check_wide(t_pool_wide_shared_free(&shared, doomed), T_POOL_WIDE_STALE);
    t_assert((t_pool_wide_shared_live_count(&shared) == 0U) ? T_TRUE : T_FALSE);
}

int main(void)
{
    test_plain_space();
    test_secret_space();
    test_wide_handles();
    return 0;
}
