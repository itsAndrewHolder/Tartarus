/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include <pthread.h>
#include "t_page_shared.h"
#include "t_arch_mock.c"

/*
 * Four workers share one space of 2 frames over 4 pages through the guard
 * (CP 9.9, under L4-tsan). Every step pins a page for write, which evicts
 * and reloads through the backend under the lock, increments the frame's
 * counter, checks that leave refuses and keeps the lock while the pin is
 * held, bumps the epoch, unpins and leaves. The final counters equal the
 * sequential model: each page took THREADS * STEPS / PAGES increments, and
 * the epoch, started STEPS below 2^32, passed that border once.
 */

enum { THREADS = 4, STEPS = 256, PAGES = 4, FRAMES = 2 };

typedef struct job_s {
    t_page_shared_t *shared;
    t_u32 first;
} job_t;

static t_u32 frame_data[FRAMES];
static t_u32 backing[PAGES];
static t_u32 transfers;

static t_page_status_t load_page(t_u32 page, t_u32 frame)
{
    t_assert(((page < (t_u32)PAGES) && (frame < (t_u32)FRAMES)) ? T_TRUE : T_FALSE);
    frame_data[frame] = backing[page];
    ++transfers;
    return T_PAGE_OK;
}

static t_page_status_t store_page(t_u32 page, t_u32 frame)
{
    t_assert(((page < (t_u32)PAGES) && (frame < (t_u32)FRAMES)) ? T_TRUE : T_FALSE);
    backing[page] = frame_data[frame];
    ++transfers;
    return T_PAGE_OK;
}

static const t_page_ops_t ops = { &load_page, &store_page };

static void *worker(void *arg)
{
    /* SAFETY: main keeps the job and its guard live until every join. */
    const job_t *job = (const job_t *)arg;
    t_page_shared_t *shared = job->shared;
    t_u32 i;

    for (i = 0U; i < (t_u32)STEPS; ++i) {
        t_u32 page = (job->first + i) % (t_u32)PAGES;
        t_u32 frame = 0U;
        t_page_count_t before;
        t_page_count_t now;

        t_page_shared_enter(shared);
        before = t_page_epoch(shared->space);
        t_assert((t_page_pin(shared->space, page, T_TRUE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert((frame < (t_u32)FRAMES) ? T_TRUE : T_FALSE);
        ++frame_data[frame];
        t_assert((t_page_shared_leave(shared) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK)
                 ? T_TRUE : T_FALSE);
        t_assert((t_spinlock_trylock(&shared->lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
        t_assert((t_page_epoch_bump(shared->space) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert((t_page_unpin(shared->space, page) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        now = t_page_epoch(shared->space);
        t_assert((now.lo == t_wrap_add_u32(before.lo, 1U)) ? T_TRUE : T_FALSE);
        t_assert((now.hi == ((now.lo == 0U) ? 1U : before.hi)) ? T_TRUE : T_FALSE);
        t_assert((t_page_shared_leave(shared) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    }
    return NULL;
}

int main(void)
{
    t_page_shared_t shared;
    t_page_entry_t table[PAGES];
    t_page_space_t space;
    pthread_t threads[THREADS];
    job_t jobs[THREADS];
    t_page_count_t epoch;
    t_u32 i;

    t_assert((t_page_space_init(&space, (t_u32)FRAMES, table, (t_u32)PAGES, &ops) == T_PAGE_OK)
             ? T_TRUE : T_FALSE);
    t_assert((t_page_shared_init(&shared, &space) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    space.epoch.lo = t_wrap_sub_u32(0U, (t_u32)STEPS);
    for (i = 0U; i < (t_u32)THREADS; ++i) {
        jobs[i].shared = &shared;
        jobs[i].first = i;
        t_assert((pthread_create(&threads[i], NULL, &worker, &jobs[i]) == 0) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)THREADS; ++i) {
        void *result = NULL;

        t_assert((pthread_join(threads[i], &result) == 0) ? T_TRUE : T_FALSE);
    }
    epoch = t_page_epoch(&space);
    t_assert(((epoch.hi == 1U) && (epoch.lo == (((t_u32)THREADS - 1U) * (t_u32)STEPS)))
             ? T_TRUE : T_FALSE);
    t_assert((transfers > 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)PAGES; ++i) {
        t_u32 frame = 0U;

        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
        t_page_shared_enter(&shared);
        t_assert((t_page_pin(&space, i, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert((frame_data[frame] == (((t_u32)THREADS * (t_u32)STEPS) / (t_u32)PAGES))
                 ? T_TRUE : T_FALSE);
        t_assert((t_page_unpin(&space, i) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert((t_page_shared_leave(&shared) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    }
    return 0;
}
