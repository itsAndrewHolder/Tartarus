/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include <pthread.h>
#include "t_pool_min.h"
#include "t_pool_all.h"
#include "t_spill_fault.h"
#include "t_arch_mock.c"

/*
 * L4-spill workload for t_pool (CP 7.19). argv: [thr] all|min [kind nth
 * transient|permanent]. "all" runs a pool whose PAGES pages are all
 * resident; "min" runs the same operations on a pool with one resident
 * frame, so its pages spill to the store. The optional fault plan arms the
 * test-only backend (core/t_spill/t_spill_fault.c). Each operation that
 * reports a page fault is retried up to TRIES times, so a transient fault
 * leaves the T_DIFF trace equal to the all-resident one. A fault that
 * outlasts the retries is permanent: the trace says fault=BACKEND_FAULT,
 * the workload degrades the paging policy, disarms the plan and checks that
 * the pool still holds every value it acknowledged. Exit 0 means the check
 * passed, 1 that it failed, 2 a usage error.
 *
 * Thread mode (CP 9.9, "thr" first; L4-spill builds it with ThreadSanitizer):
 * WORKERS threads run the same fill, read, free and refill steps through the
 * shared owner, each on its own slots, and read through enter, get_read,
 * release and leave (the leave between get_read and release must refuse).
 * A worker stops at its first fault that outlasts the retries. Each worker
 * records only the operations that succeeded (an alloc whose put failed
 * leaves a zeroed live record), and the final check compares the pool with
 * that sequential model. Only main writes the T_DIFF trace: done or
 * fault=BACKEND_FAULT, then check. "thr all" first runs the 4096-record
 * workload over 256 pages and 8 frames, which spills.
 */

enum { PAGES = 8, SLOT_COUNT = 128, TRIES = 4, POOL_FAULT = 5, MISMATCH = 100 };

/* Operations of one pool instance, with statuses as t_u32 (both instances
 * share the status values). */
typedef struct pool_api_s {
    t_page_status_t (*const start)(void);
    t_page_status_t (*const stop)(void);
    t_u32 (*const alloc)(t_u32 *h);
    t_u32 (*const release)(t_u32 h);
    t_u32 (*const get)(t_u32 h, t_u32 *out);
    t_u32 (*const put)(t_u32 h, t_u32 value);
    t_u32 (*const live)(void);
    t_u32 (*const peek)(t_u32 h, t_u32 *out);
} pool_api_t;

static t_pool_min_shared_t min_pool;
static t_pool_all_shared_t all_pool;
static t_page_space_t space;
static t_page_entry_t table[PAGES];
static t_u32 handles[SLOT_COUNT];
static t_u32 shadow[SLOT_COUNT];
static t_bool held[SLOT_COUNT];

static t_page_status_t min_stop(void)
{
    return t_pool_min_shared_stop(&min_pool);
}

static t_page_status_t min_start(void)
{
    return t_pool_min_shared_start(&min_pool, &space, table, (t_u32)PAGES);
}

static t_u32 min_alloc(t_u32 *h)
{
    return (t_u32)t_pool_min_shared_alloc(&min_pool, h);
}

static t_u32 min_free(t_u32 h)
{
    return (t_u32)t_pool_min_shared_free(&min_pool, h);
}

static t_u32 min_get(t_u32 h, t_u32 *out)
{
    return (t_u32)t_pool_min_shared_get_copy(&min_pool, h, out);
}

static t_u32 min_put(t_u32 h, t_u32 value)
{
    return (t_u32)t_pool_min_shared_put(&min_pool, h, &value);
}

static t_u32 min_live(void)
{
    return t_pool_min_shared_live_count(&min_pool);
}

/* Read through a pin under the lock: leave refuses while it is held. */
static t_u32 min_peek(t_u32 h, t_u32 *out)
{
    t_pool_min_t *p = t_pool_min_shared_enter(&min_pool);
    const t_u32 *rec = NULL;
    t_u32 st = (t_u32)t_pool_min_get_read(p, h, &rec);

    if (st == 0U) {
        *out = *rec;
        t_assert((t_pool_min_shared_leave(&min_pool) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK)
                 ? T_TRUE : T_FALSE);
        st = (t_u32)t_pool_min_release(p, h);
    }
    t_assert((t_pool_min_shared_leave(&min_pool) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    return st;
}

static t_page_status_t all_stop(void)
{
    return t_pool_all_shared_stop(&all_pool);
}

static t_page_status_t all_start(void)
{
    return t_pool_all_shared_start(&all_pool, &space, table, (t_u32)PAGES);
}

static t_u32 all_alloc(t_u32 *h)
{
    return (t_u32)t_pool_all_shared_alloc(&all_pool, h);
}

static t_u32 all_free(t_u32 h)
{
    return (t_u32)t_pool_all_shared_free(&all_pool, h);
}

static t_u32 all_get(t_u32 h, t_u32 *out)
{
    return (t_u32)t_pool_all_shared_get_copy(&all_pool, h, out);
}

static t_u32 all_put(t_u32 h, t_u32 value)
{
    return (t_u32)t_pool_all_shared_put(&all_pool, h, &value);
}

static t_u32 all_live(void)
{
    return t_pool_all_shared_live_count(&all_pool);
}

static t_u32 all_peek(t_u32 h, t_u32 *out)
{
    t_pool_all_t *p = t_pool_all_shared_enter(&all_pool);
    const t_u32 *rec = NULL;
    t_u32 st = (t_u32)t_pool_all_get_read(p, h, &rec);

    if (st == 0U) {
        *out = *rec;
        t_assert((t_pool_all_shared_leave(&all_pool) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK)
                 ? T_TRUE : T_FALSE);
        st = (t_u32)t_pool_all_release(p, h);
    }
    t_assert((t_pool_all_shared_leave(&all_pool) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    return st;
}

static const pool_api_t min_api = {
    &min_start, &min_stop, &min_alloc, &min_free, &min_get, &min_put, &min_live, &min_peek
};
static const pool_api_t all_api = {
    &all_start, &all_stop, &all_alloc, &all_free, &all_get, &all_put, &all_live, &all_peek
};

static t_u32 mix(t_u32 i)
{
    return (i * (t_u32)2654435761UL) ^ (t_u32)0x5A5A5A5AUL;
}

static t_u32 do_alloc(const pool_api_t *api, t_u32 *h)
{
    t_u32 st = (t_u32)POOL_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)POOL_FAULT); ++i) {
        st = api->alloc(h);
    }
    return st;
}

static t_u32 do_free(const pool_api_t *api, t_u32 h)
{
    t_u32 st = (t_u32)POOL_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)POOL_FAULT); ++i) {
        st = api->release(h);
    }
    return st;
}

static t_u32 do_get(const pool_api_t *api, t_u32 h, t_u32 *out)
{
    t_u32 st = (t_u32)POOL_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)POOL_FAULT); ++i) {
        st = api->get(h, out);
    }
    return st;
}

static t_u32 do_put(const pool_api_t *api, t_u32 h, t_u32 value)
{
    t_u32 st = (t_u32)POOL_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)POOL_FAULT); ++i) {
        st = api->put(h, value);
    }
    return st;
}

static t_u32 do_peek(const pool_api_t *api, t_u32 h, t_u32 *out)
{
    t_u32 st = (t_u32)POOL_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)POOL_FAULT); ++i) {
        st = api->peek(h, out);
    }
    return st;
}

/* Allocate slot i's record and store its value. */
static t_u32 fill(const pool_api_t *api, t_u32 i, t_u32 salt)
{
    t_u32 h = 0U;
    t_u32 st = do_alloc(api, &h);

    if (st == 0U) {
        t_emit_u32("alloc", h);
        st = do_put(api, h, mix(i + salt));
        if (st == 0U) {
            handles[i] = h;
            shadow[i] = mix(i + salt);
            held[i] = T_TRUE;
        }
    }
    return st;
}

/* Read every held record in a page-hopping order. */
static t_u32 sweep(const pool_api_t *api)
{
    t_u32 st = 0U;
    t_u32 k;

    for (k = 0U; (k < (t_u32)SLOT_COUNT) && (st == 0U); ++k) {
        t_u32 i = (k * 37U) % (t_u32)SLOT_COUNT;
        t_u32 v = 0U;

        if (held[i] == T_TRUE) {
            st = do_get(api, handles[i], &v);
            if (st == 0U) {
                t_emit_u32("get", v);
            }
        }
    }
    return st;
}

/* The workload: fill, read, free a third, refill, read again. */
static t_u32 run(const pool_api_t *api)
{
    t_u32 st = 0U;
    t_u32 i;

    for (i = 0U; (i < (t_u32)SLOT_COUNT) && (st == 0U); ++i) {
        st = fill(api, i, 0U);
    }
    if (st == 0U) {
        st = sweep(api);
    }
    for (i = 0U; (i < (t_u32)SLOT_COUNT) && (st == 0U); i += 3U) {
        st = do_free(api, handles[i]);
        if (st == 0U) {
            held[i] = T_FALSE;
            t_emit_u32("free", handles[i]);
        }
    }
    for (i = 0U; (i < (t_u32)SLOT_COUNT) && (st == 0U); i += 3U) {
        st = fill(api, i, 1000U);
    }
    if (st == 0U) {
        st = sweep(api);
    }
    if (st == 0U) {
        t_emit_u32("live", api->live());
    }
    return st;
}

/* The pool invariant: every held record reads back its value and the live
 * count matches. Run with no fault armed. */
static t_bool t_pool_spill_check(const pool_api_t *api)
{
    t_bool ok = T_TRUE;
    t_u32 n = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)SLOT_COUNT; ++i) {
        t_u32 v = 0U;

        if (held[i] == T_TRUE) {
            ++n;
            if ((do_get(api, handles[i], &v) != 0U) || (v != shadow[i])) {
                ok = T_FALSE;
            }
        }
    }
    if (api->live() != n) {
        ok = T_FALSE;
    }
    return ok;
}

/* Start the pool with all PAGES pages; a space that fell back to resident
 * only (the store did not open) counts as a page fault and is retried. */
static t_page_status_t start(const pool_api_t *api)
{
    t_page_status_t st = T_PAGE_BACKEND_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st != T_PAGE_OK); ++i) {
        st = api->start();
        if ((st == T_PAGE_OK) && (t_page_pages(&space) != (t_u32)PAGES)) {
            (void)api->stop();
            st = T_PAGE_BACKEND_FAULT;
        }
    }
    if (st != T_PAGE_OK) {
        (void)api->start();
    }
    return st;
}

/* T_TRUE when s is the three-letter word abc. */
static t_bool is_word(const char *s, char a, char b, char c)
{
    t_bool eq = T_FALSE;

    if ((s[0] == a) && (s[1] == b)) {
        if ((s[2] == c) && (s[3] == '\0')) {
            eq = T_TRUE;
        }
    }
    return eq;
}

enum { WORKERS = 4, RECORDS = 4096, LOGICAL_PAGES = 256 };

typedef struct thread_job_s {
    const pool_api_t *api;
    t_u32 first;
    t_u32 status;
} thread_job_t;

/* Allocate slot i's record, then store its value; the model follows each
 * step that succeeded. */
static t_u32 thread_fill(const pool_api_t *api, t_u32 i, t_u32 salt)
{
    t_u32 h = 0U;
    t_u32 st = do_alloc(api, &h);

    if (st == 0U) {
        handles[i] = h;
        shadow[i] = 0U;
        held[i] = T_TRUE;
        st = do_put(api, h, mix(i + salt));
        if (st == 0U) {
            shadow[i] = mix(i + salt);
        }
    }
    return st;
}

/* Read every held slot of the worker through a pin. */
static t_u32 thread_read(const pool_api_t *api, t_u32 first)
{
    t_u32 st = 0U;
    t_u32 i;

    for (i = first; (i < (t_u32)SLOT_COUNT) && (st == 0U); i += (t_u32)WORKERS) {
        t_u32 v = 0U;

        if (held[i] == T_TRUE) {
            st = do_peek(api, handles[i], &v);
            if ((st == 0U) && (v != shadow[i])) {
                st = (t_u32)MISMATCH;
            }
        }
    }
    return st;
}

static void *thread_work(void *arg)
{
    /* SAFETY: main owns this job through join; the worker writes only the
     * model entries of its own slots. */
    thread_job_t *job = (thread_job_t *)arg;
    const pool_api_t *api = job->api;
    t_u32 st = 0U;
    t_u32 i;

    for (i = job->first; (i < (t_u32)SLOT_COUNT) && (st == 0U); i += (t_u32)WORKERS) {
        st = thread_fill(api, i, 0U);
    }
    if (st == 0U) {
        st = thread_read(api, job->first);
    }
    for (i = job->first; (i < (t_u32)SLOT_COUNT) && (st == 0U); i += 3U * (t_u32)WORKERS) {
        st = do_free(api, handles[i]);
        if (st == 0U) {
            held[i] = T_FALSE;
        }
    }
    for (i = job->first; (i < (t_u32)SLOT_COUNT) && (st == 0U); i += 3U * (t_u32)WORKERS) {
        st = thread_fill(api, i, 1000U);
    }
    if (st == 0U) {
        st = thread_read(api, job->first);
    }
    job->status = st;
    return NULL;
}

/* Run the workers; the result is the first error, else a fault, else 0. */
static t_u32 run_threads(const pool_api_t *api)
{
    pthread_t threads[WORKERS];
    thread_job_t jobs[WORKERS];
    t_u32 st = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        jobs[i].api = api;
        jobs[i].first = i;
        jobs[i].status = 0U;
        t_assert((pthread_create(&threads[i], NULL, &thread_work, &jobs[i]) == 0)
                 ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        void *result = NULL;

        t_assert((pthread_join(threads[i], &result) == 0) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        if ((jobs[i].status != 0U) && (jobs[i].status != (t_u32)POOL_FAULT)
            && ((st == 0U) || (st == (t_u32)POOL_FAULT))) {
            st = jobs[i].status;
        } else if ((jobs[i].status == (t_u32)POOL_FAULT) && (st == 0U)) {
            st = (t_u32)POOL_FAULT;
        } else {
            /* This worker finished, or an earlier status wins. */
        }
    }
    return st;
}

/* The eight-frame variant spills here. Four disjoint input ranges make
 * the expected set independent of the order of successful allocations.
 * In the second phase each worker consumes another worker's handles. */
typedef struct pool_job_s {
    t_u32 first;
    t_bool remove;
} pool_job_t;

static t_u32 keys[RECORDS];

static void *exercise(void *arg)
{
    /* SAFETY: the launching thread owns this job through join. */
    const pool_job_t *job = (const pool_job_t *)arg;
    t_u32 i;

    for (i = job->first; i < (t_u32)RECORDS; i += (t_u32)WORKERS) {
        t_pool_all_status_t st;
        t_u32 value = i + 1U;

        if (job->remove == T_TRUE) {
            t_u32 copy = 0U;

            st = t_pool_all_shared_get_copy(&all_pool, keys[i], &copy);
            t_assert(((st == T_POOL_ALL_OK) && (copy == value)) ? T_TRUE : T_FALSE);
            st = t_pool_all_shared_free(&all_pool, keys[i]);
        } else {
            st = t_pool_all_shared_alloc(&all_pool, &keys[i]);
            t_assert((st == T_POOL_ALL_OK) ? T_TRUE : T_FALSE);
            st = t_pool_all_shared_put(&all_pool, keys[i], &value);
        }
        t_assert((st == T_POOL_ALL_OK) ? T_TRUE : T_FALSE);
    }
    return NULL;
}

static void phase(t_bool remove)
{
    pthread_t threads[WORKERS];
    pool_job_t jobs[WORKERS];
    t_u32 i;

    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        jobs[i].first = (remove == T_TRUE) ? ((i + 1U) % (t_u32)WORKERS) : i;
        jobs[i].remove = remove;
        t_assert((pthread_create(&threads[i], NULL, &exercise, &jobs[i]) == 0)
                 ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        void *result = NULL;

        t_assert((pthread_join(threads[i], &result) == 0) ? T_TRUE : T_FALSE);
    }
}

static t_i32 stress(void)
{
    static t_page_entry_t entries[LOGICAL_PAGES];
    static t_bool seen[RECORDS];
    t_pool_all_iter_t cursor;
    t_u32 i;
    t_u32 key = 0U;
    t_page_status_t status;

    t_assert((t_page_policy_init() == T_PAGE_OK) ? T_TRUE : T_FALSE);
    status = t_pool_all_shared_start(&all_pool, &space, entries, (t_u32)LOGICAL_PAGES);
    t_assert((status == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert(((space.n_frames == 8U) && (space.n_pages == (t_u32)LOGICAL_PAGES))
             ? T_TRUE : T_FALSE);
    t_assert((t_pool_all_shared_iter_begin(&all_pool, &cursor) == T_POOL_ALL_OK)
             ? T_TRUE : T_FALSE);
    phase(T_FALSE);
    t_assert((t_pool_all_shared_iter_next(&all_pool, &cursor, &key) == T_POOL_ALL_ITER_INVALIDATED)
             ? T_TRUE : T_FALSE);
    t_assert((t_pool_all_shared_live_count(&all_pool) == (t_u32)RECORDS) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)RECORDS; ++i) {
        t_u32 slot = t_pool_all_handle_slot(keys[i]);

        t_assert((slot < (t_u32)RECORDS) ? T_TRUE : T_FALSE);
        t_assert((seen[slot] == T_FALSE) ? T_TRUE : T_FALSE);
        seen[slot] = T_TRUE;
    }
    phase(T_TRUE);
    t_assert((t_pool_all_shared_live_count(&all_pool) == 0U) ? T_TRUE : T_FALSE);
    t_assert((space.stats.evictions > 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)LOGICAL_PAGES; ++i) {
        t_assert((entries[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)RECORDS; ++i) {
        t_assert((t_pool_all_shared_is_live(&all_pool, keys[i]) == T_FALSE) ? T_TRUE : T_FALSE);
    }
    t_assert((t_pool_all_shared_stop(&all_pool) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_page_policy_destroy();
    t_emit_u32("shared_records", (t_u32)RECORDS);
    return 0;
}

int main(int argc, char **argv)
{
    const pool_api_t *api = &all_api;
    t_spill_fault_t plan;
    t_bool permanent = T_FALSE;
    t_bool usage = T_TRUE;
    t_bool ok = T_FALSE;
    t_bool threads = T_FALSE;
    t_u32 st = 0U;
    t_i32 rc = 2;
    t_i32 at = 1;
    t_i32 left = argc - 1;

    if ((argc > 1) && (is_word(argv[1], 't', 'h', 'r') == T_TRUE)) {
        threads = T_TRUE;
        at = 2;
        left = argc - 2;
    }
    if ((left == 1) || (left == 4)) {
        usage = T_FALSE;
        if (is_word(argv[at], 'm', 'i', 'n') == T_TRUE) {
            api = &min_api;
        } else if (is_word(argv[at], 'a', 'l', 'l') == T_TRUE) {
            api = &all_api;
        } else {
            usage = T_TRUE;
        }
    }
    if ((usage == T_FALSE) && (threads == T_TRUE) && (api == &all_api) && (left == 1)) {
        if (stress() != 0) {
            usage = T_TRUE;
        }
    }
    if ((usage == T_FALSE) && (left == 4)) {
        if (t_spill_fault_parse(argv[at + 1], argv[at + 2], argv[at + 3], &plan, &permanent)
            == T_TRUE) {
            usage = (t_spill_fault_arm(&plan, permanent) == T_TRUE) ? T_FALSE : T_TRUE;
        } else {
            usage = T_TRUE;
        }
    }
    if ((usage == T_FALSE) && (t_page_policy_init() == T_PAGE_OK)) {
        if (start(api) != T_PAGE_OK) {
            st = (t_u32)POOL_FAULT;
        } else if (threads == T_TRUE) {
            st = run_threads(api);
        } else {
            st = run(api);
        }
        if (st == (t_u32)POOL_FAULT) {
            t_emit_u32("fault", (t_u32)T_PAGE_BACKEND_FAULT);
            t_page_policy_degrade();
        } else if (st != 0U) {
            t_emit_u32("error", st);
        } else {
            t_emit_u32("done", 1U);
        }
        t_spill_fault_disarm();
        ok = t_pool_spill_check(api);
        t_emit_u32("check", (ok == T_TRUE) ? 1U : 0U);
        if ((st != 0U) && (st != (t_u32)POOL_FAULT)) {
            ok = T_FALSE;
        }
        t_spill_fault_note("hits", t_spill_fault_hits());
        t_spill_fault_note("evictions", space.stats.evictions);
        if (api->stop() != T_PAGE_OK) {
            ok = T_FALSE;
        }
        t_page_policy_destroy();
        rc = (ok == T_TRUE) ? 0 : 1;
    }
    return rc;
}
