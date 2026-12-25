/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include <pthread.h>
#include "t_vec.h"
#include "t_arch_mock.c"

/*
 * Cross-thread use of the shared vector (CP 9.9, under L4-tsan). Four workers
 * mix the by-value calls with pointer access between enter and leave: a
 * leave while an element is pinned refuses with PIN_ACROSS_UNLOCK and keeps
 * the lock, a leave after the unpin succeeds. One worker pops the element
 * main pushed, so main's index 0 is out of range afterwards and main's
 * iterator, begun before the workers, sees ITER_INVALIDATED. Only the
 * entering thread leaves, so the double leave (NOT_LOCKED) runs on main once
 * every worker joined. Then two workers push into and clear one vector. The
 * four workers also share a vector over a secret space, which stays
 * resident-only and refuses any spilling backend.
 */

enum { THREADS = 4, STEPS = 256, CLEARERS = 2, CLEAR_STEPS = 64 };

typedef struct job_s {
    t_vec_shared_t *shared;
    t_bool take_first;
} job_t;

static t_page_status_t refuse_page(t_u32 page, t_u32 frame)
{
    t_assert(((page < 2U) && (frame < 2U)) ? T_TRUE : T_FALSE);
    return T_PAGE_BACKEND_FAULT;
}

static const t_page_ops_t spill_ops = { &refuse_page, &refuse_page };

static void check(t_vec_status_t got, t_vec_status_t expected)
{
    t_assert((got == expected) ? T_TRUE : T_FALSE);
}

static void check_leave(t_page_shared_status_t got, t_page_shared_status_t expected)
{
    t_assert((got == expected) ? T_TRUE : T_FALSE);
}

/* The by-value calls that a worker makes while an element of its own is in the
 * vector: the others only add to that, so element 0 exists. */
static void use_by_value(t_vec_shared_t *shared, t_u32 value)
{
    t_vec_iter_t it;
    t_vec_status_t next;
    t_u32 copy = 0U;
    const t_u32 len = t_vec_shared_len(shared);

    t_assert(((len >= 1U) && (len <= ((t_u32)THREADS + 1U))) ? T_TRUE : T_FALSE);
    check(t_vec_shared_reserve(shared, 4U), T_VEC_OK);
    t_assert((t_vec_shared_cap(shared) >= 4U) ? T_TRUE : T_FALSE);
    check(t_vec_shared_set(shared, 0U, &value), T_VEC_OK);
    check(t_vec_shared_get(shared, 0U, &copy), T_VEC_OK);
    check(t_vec_shared_iter_begin(shared, &it), T_VEC_OK);
    next = t_vec_shared_iter_next(shared, &it, &copy);
    t_assert(((next == T_VEC_OK) || (next == T_VEC_ITER_INVALIDATED)) ? T_TRUE : T_FALSE);
}

/* A push and a clear, which may take the other worker's element too. */
static void *clearer(void *arg)
{
    /* SAFETY: main keeps the job and its shared vector live until every join. */
    const job_t *job = (const job_t *)arg;
    t_u32 i;

    for (i = 0U; i < (t_u32)CLEAR_STEPS; ++i) {
        check(t_vec_shared_push(job->shared, &i), T_VEC_OK);
        t_assert((t_vec_shared_len(job->shared) <= (t_u32)CLEARERS) ? T_TRUE : T_FALSE);
        check(t_vec_shared_clear(job->shared), T_VEC_OK);
    }
    return NULL;
}

static void *worker(void *arg)
{
    /* SAFETY: main keeps the job and its shared vector live until every join. */
    const job_t *job = (const job_t *)arg;
    t_vec_shared_t *shared = job->shared;
    t_u32 i;

    if (job->take_first == T_TRUE) {
        t_u32 first = 0U;

        check(t_vec_shared_pop(shared, &first), T_VEC_OK);
    }
    for (i = 0U; i < (t_u32)STEPS; ++i) {
        t_u32 copy = 0U;
        t_u32 *slot = NULL;
        t_u32 idx;
        t_vec_t *vec;

        check(t_vec_shared_push(shared, &i), T_VEC_OK);
        if ((i % 4U) == 0U) {
            use_by_value(shared, i);
        }
        check(t_vec_shared_pop(shared, &copy), T_VEC_OK);
        vec = t_vec_shared_enter(shared);
        check(t_vec_push(vec, &i), T_VEC_OK);
        idx = t_vec_len(vec) - 1U;
        check(t_vec_pin_write(vec, idx, &slot), T_VEC_OK);
        t_assert((*slot == i) ? T_TRUE : T_FALSE);
        *slot = i + 1000U;
        check_leave(t_vec_shared_leave(shared), T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
        t_assert((t_spinlock_trylock(&shared->guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
        check(t_vec_unpin(vec, idx), T_VEC_OK);
        check(t_vec_pop(vec, &copy), T_VEC_OK);
        t_assert((copy == (i + 1000U)) ? T_TRUE : T_FALSE);
        check_leave(t_vec_shared_leave(shared), T_PAGE_SHARED_OK);
    }
    return NULL;
}

static void run_workers(t_vec_shared_t *shared, t_bool take_first)
{
    pthread_t threads[THREADS];
    job_t jobs[THREADS];
    t_u32 i;

    for (i = 0U; i < (t_u32)THREADS; ++i) {
        jobs[i].shared = shared;
        jobs[i].take_first = (i == 0U) ? take_first : T_FALSE;
        t_assert((pthread_create(&threads[i], NULL, &worker, &jobs[i]) == 0) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)THREADS; ++i) {
        void *result = NULL;

        t_assert((pthread_join(threads[i], &result) == 0) ? T_TRUE : T_FALSE);
    }
}

static void run_clearers(t_vec_shared_t *shared)
{
    pthread_t threads[CLEARERS];
    job_t job;
    t_u32 i;

    job.shared = shared;
    job.take_first = T_FALSE;
    for (i = 0U; i < (t_u32)CLEARERS; ++i) {
        t_assert((pthread_create(&threads[i], NULL, &clearer, &job) == 0) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)CLEARERS; ++i) {
        void *result = NULL;

        t_assert((pthread_join(threads[i], &result) == 0) ? T_TRUE : T_FALSE);
    }
}

static void test_plain_space(void)
{
    t_vec_shared_t shared;
    t_page_entry_t table[2];
    t_page_space_t space;
    t_vec_iter_t it;
    t_vec_t *vec;
    t_u32 value = 7U;
    const t_u32 *view = NULL;
    t_u32 *slot = NULL;

    t_assert((t_page_space_init(&space, 2U, table, 2U, &T_PAGE_OPS_NONE) == T_PAGE_OK)
             ? T_TRUE : T_FALSE);
    check(t_vec_shared_init(&shared, &space), T_VEC_OK);
    check(t_vec_shared_reserve(&shared, 4U), T_VEC_OK);
    t_assert((t_vec_shared_cap(&shared) >= 4U) ? T_TRUE : T_FALSE);
    check(t_vec_shared_push(&shared, &value), T_VEC_OK);
    check(t_vec_shared_iter_begin(&shared, &it), T_VEC_OK);
    run_workers(&shared, T_TRUE);
    /* Worker 0 popped main's element: index 0 is gone. */
    check(t_vec_shared_iter_next(&shared, &it, &value), T_VEC_ITER_INVALIDATED);
    t_assert((t_vec_shared_len(&shared) == 0U) ? T_TRUE : T_FALSE);
    check(t_vec_shared_get(&shared, 0U, &value), T_VEC_RANGE);
    vec = t_vec_shared_enter(&shared);
    check(t_vec_pin_read(vec, 0U, &view), T_VEC_RANGE);
    check(t_vec_pin_write(vec, 0U, &slot), T_VEC_RANGE);
    check(t_vec_push(vec, &value), T_VEC_OK);
    check(t_vec_pin_read(vec, 0U, &view), T_VEC_OK);
    check_leave(t_vec_shared_leave(&shared), T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
    check(t_vec_unpin(vec, 0U), T_VEC_OK);
    check_leave(t_vec_shared_leave(&shared), T_PAGE_SHARED_OK);
    check_leave(t_vec_shared_leave(&shared), T_PAGE_SHARED_NOT_LOCKED);
    check(t_vec_shared_set(&shared, 0U, &value), T_VEC_OK);
    check(t_vec_shared_clear(&shared), T_VEC_OK);
    t_assert((t_vec_shared_len(&shared) == 0U) ? T_TRUE : T_FALSE);
    run_clearers(&shared);
    t_assert((t_vec_shared_len(&shared) == 0U) ? T_TRUE : T_FALSE);
}

static void test_secret_space(void)
{
    static t_u32 words[2];
    t_vec_shared_t shared;
    t_page_entry_t table[2];
    t_page_space_t secret;

    t_assert((t_page_secret_init(&secret, 2U, table, &spill_ops, words, 2U)
              == T_PAGE_SECRET_NO_SPILL)
             ? T_TRUE : T_FALSE);
    t_assert((t_page_secret_init(&secret, 2U, table, &T_PAGE_OPS_NONE, words, 2U) == T_PAGE_OK)
             ? T_TRUE : T_FALSE);
    check(t_vec_shared_init(&shared, &secret), T_VEC_OK);
    run_workers(&shared, T_FALSE);
    t_assert((t_page_pages(&secret) == 2U) ? T_TRUE : T_FALSE);
    t_assert((t_vec_shared_len(&shared) == 0U) ? T_TRUE : T_FALSE);
    (void)t_vec_shared_enter(&shared);
    t_assert((t_page_release(&secret) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    check_leave(t_vec_shared_leave(&shared), T_PAGE_SHARED_OK);
}

int main(void)
{
    test_plain_space();
    test_secret_space();
    return 0;
}
