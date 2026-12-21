/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include <pthread.h>
#include "t_vec_min.h"
#include "t_vec_all.h"
#include "t_spill_fault.h"
#include "t_arch_mock.c"

/*
 * L4-spill workload for t_vec (CP 7.19). argv: [thr] all|min [kind nth
 * transient|permanent]. "all" runs a vector whose PAGES pages are all
 * resident; "min" runs the same operations on a vector with one resident
 * frame, so its pages spill to the store. The optional fault plan arms the
 * test-only backend (core/t_spill/t_spill_fault.c). Each operation that
 * reports a page fault is retried up to TRIES times, so a transient fault
 * leaves the T_DIFF trace equal to the all-resident one. A fault that
 * outlasts the retries is permanent: the trace says fault=BACKEND_FAULT,
 * the workload degrades the paging policy, disarms the plan and checks that
 * the vector still holds every value it acknowledged. Exit 0 means the
 * check passed, 1 that it failed, 2 a usage error.
 *
 * Thread mode (CP 9.9, "thr" first; L4-spill builds it with ThreadSanitizer):
 * WORKERS threads push their own tagged values, read the top element
 * through enter, pin_read, unpin and leave (the leave before the unpin must
 * refuse), read elements in a page-hopping order (an index another worker
 * popped meanwhile answers RANGE), pop some values and push more, all
 * through the shared owner. A
 * worker stops at its first fault that outlasts the retries and records
 * only the pushes and pops that succeeded. Any order of those operations
 * leaves the same multiset, so the final check requires the vector to hold
 * exactly the pushed values that were not popped. Only main writes the
 * T_DIFF trace: done or fault=BACKEND_FAULT, then check.
 */

enum {
    PAGES = 8, SLOT_COUNT = 128, TRIES = 4, VEC_FAULT = 6, VEC_EMPTY = 2, VEC_RANGE = 3,
    MISMATCH = 100
};

/* Operations of one vector instance, with statuses as t_u32 (both
 * instances share the status values). */
typedef struct vec_api_s {
    t_page_status_t (*const start)(void);
    t_page_status_t (*const stop)(void);
    t_u32 (*const push)(t_u32 value);
    t_u32 (*const pop)(t_u32 *out);
    t_u32 (*const get)(t_u32 i, t_u32 *out);
    t_u32 (*const set)(t_u32 i, t_u32 value);
    t_u32 (*const len)(void);
    t_u32 (*const peek)(t_u32 *out);
} vec_api_t;

static t_vec_min_shared_t min_vec;
static t_vec_all_shared_t all_vec;
static t_page_space_t space;
static t_page_entry_t table[PAGES];
static t_u32 shadow[SLOT_COUNT];
static t_u32 shadow_len;

static t_page_status_t min_stop(void)
{
    return t_vec_min_shared_stop(&min_vec);
}

static t_page_status_t min_start(void)
{
    return t_vec_min_shared_start(&min_vec, &space, table, (t_u32)PAGES);
}

static t_u32 min_push(t_u32 value)
{
    return (t_u32)t_vec_min_shared_push(&min_vec, &value);
}

static t_u32 min_pop(t_u32 *out)
{
    return (t_u32)t_vec_min_shared_pop(&min_vec, out);
}

static t_u32 min_get(t_u32 i, t_u32 *out)
{
    return (t_u32)t_vec_min_shared_get(&min_vec, i, out);
}

static t_u32 min_set(t_u32 i, t_u32 value)
{
    return (t_u32)t_vec_min_shared_set(&min_vec, i, &value);
}

static t_u32 min_len(void)
{
    return t_vec_min_shared_len(&min_vec);
}

/* Read the top element through a pin under the lock: leave refuses while
 * it is held. VEC_EMPTY when the vector is empty. */
static t_u32 min_peek(t_u32 *out)
{
    t_vec_min_t *v = t_vec_min_shared_enter(&min_vec);
    t_u32 n = t_vec_min_len(v);
    const t_u32 *at = NULL;
    t_u32 st = (t_u32)VEC_EMPTY;

    if (n > 0U) {
        st = (t_u32)t_vec_min_pin_read(v, n - 1U, &at);
    }
    if ((n > 0U) && (st == 0U)) {
        *out = *at;
        t_assert((t_vec_min_shared_leave(&min_vec) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK)
                 ? T_TRUE : T_FALSE);
        st = (t_u32)t_vec_min_unpin(v, n - 1U);
    }
    t_assert((t_vec_min_shared_leave(&min_vec) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    return st;
}

static t_page_status_t all_stop(void)
{
    return t_vec_all_shared_stop(&all_vec);
}

static t_page_status_t all_start(void)
{
    return t_vec_all_shared_start(&all_vec, &space, table, (t_u32)PAGES);
}

static t_u32 all_push(t_u32 value)
{
    return (t_u32)t_vec_all_shared_push(&all_vec, &value);
}

static t_u32 all_pop(t_u32 *out)
{
    return (t_u32)t_vec_all_shared_pop(&all_vec, out);
}

static t_u32 all_get(t_u32 i, t_u32 *out)
{
    return (t_u32)t_vec_all_shared_get(&all_vec, i, out);
}

static t_u32 all_set(t_u32 i, t_u32 value)
{
    return (t_u32)t_vec_all_shared_set(&all_vec, i, &value);
}

static t_u32 all_len(void)
{
    return t_vec_all_shared_len(&all_vec);
}

static t_u32 all_peek(t_u32 *out)
{
    t_vec_all_t *v = t_vec_all_shared_enter(&all_vec);
    t_u32 n = t_vec_all_len(v);
    const t_u32 *at = NULL;
    t_u32 st = (t_u32)VEC_EMPTY;

    if (n > 0U) {
        st = (t_u32)t_vec_all_pin_read(v, n - 1U, &at);
    }
    if ((n > 0U) && (st == 0U)) {
        *out = *at;
        t_assert((t_vec_all_shared_leave(&all_vec) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK)
                 ? T_TRUE : T_FALSE);
        st = (t_u32)t_vec_all_unpin(v, n - 1U);
    }
    t_assert((t_vec_all_shared_leave(&all_vec) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    return st;
}

static const vec_api_t min_api = {
    &min_start, &min_stop, &min_push, &min_pop, &min_get, &min_set, &min_len, &min_peek
};
static const vec_api_t all_api = {
    &all_start, &all_stop, &all_push, &all_pop, &all_get, &all_set, &all_len, &all_peek
};

static t_u32 mix(t_u32 i)
{
    return (i * (t_u32)2246822519UL) ^ (t_u32)0xA5A5A5A5UL;
}

static t_u32 do_push(const vec_api_t *api, t_u32 value)
{
    t_u32 st = (t_u32)VEC_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)VEC_FAULT); ++i) {
        st = api->push(value);
    }
    return st;
}

static t_u32 do_pop(const vec_api_t *api, t_u32 *out)
{
    t_u32 st = (t_u32)VEC_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)VEC_FAULT); ++i) {
        st = api->pop(out);
    }
    return st;
}

static t_u32 do_get(const vec_api_t *api, t_u32 at, t_u32 *out)
{
    t_u32 st = (t_u32)VEC_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)VEC_FAULT); ++i) {
        st = api->get(at, out);
    }
    return st;
}

static t_u32 do_set(const vec_api_t *api, t_u32 at, t_u32 value)
{
    t_u32 st = (t_u32)VEC_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)VEC_FAULT); ++i) {
        st = api->set(at, value);
    }
    return st;
}

static t_u32 do_peek(const vec_api_t *api, t_u32 *out)
{
    t_u32 st = (t_u32)VEC_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)VEC_FAULT); ++i) {
        st = api->peek(out);
    }
    return st;
}

/* Thread mode: tag t (0..SLOT_COUNT-1) belongs to worker t % WORKERS and
 * is pushed as the value t + 1. Each worker pushes FIRST_PUSH tags, pops
 * POPS values and pushes the rest of its tags, so the vector never holds
 * more than WORKERS * FIRST_PUSH values. */
enum { WORKERS = 4, FIRST_PUSH = 24, POPS = 8, READS = 16 };

typedef struct thread_job_s {
    const vec_api_t *api;
    t_u32 first;
    t_u32 status;
    t_u32 n_popped;
    t_u32 popped[POPS];
} thread_job_t;

static t_bool pushed[SLOT_COUNT];

/* T_TRUE when v is a value some worker pushes. */
static t_bool tagged(t_u32 v)
{
    return ((v >= 1U) && (v <= (t_u32)SLOT_COUNT)) ? T_TRUE : T_FALSE;
}

static t_u32 thread_push(const vec_api_t *api, t_u32 tag)
{
    t_u32 st = do_push(api, tag + 1U);
    t_u32 v = 0U;

    if (st == 0U) {
        pushed[tag] = T_TRUE;
        st = do_peek(api, &v);
        if ((st == 0U) && (tagged(v) == T_FALSE)) {
            st = (t_u32)MISMATCH;
        }
    }
    return st;
}

static void *thread_work(void *arg)
{
    /* SAFETY: main owns this job through join; the worker writes only its
     * job and the model entries of its own tags. */
    thread_job_t *job = (thread_job_t *)arg;
    const vec_api_t *api = job->api;
    t_u32 st = 0U;
    t_u32 k;

    for (k = 0U; (k < (t_u32)FIRST_PUSH) && (st == 0U); ++k) {
        st = thread_push(api, job->first + (k * (t_u32)WORKERS));
    }
    for (k = 0U; (k < (t_u32)READS) && (st == 0U); ++k) {
        t_u32 n = api->len();
        t_u32 v = 0U;

        if (n > 0U) {
            st = do_get(api, ((job->first * 7U) + (k * 37U)) % n, &v);
        }
        if (st == (t_u32)VEC_RANGE) {
            st = 0U;
        } else if ((st == 0U) && (n > 0U) && (tagged(v) == T_FALSE)) {
            st = (t_u32)MISMATCH;
        } else {
            /* Read, or a fault to report. */
        }
    }
    for (k = 0U; (k < (t_u32)POPS) && (st == 0U); ++k) {
        t_u32 v = 0U;

        st = do_pop(api, &v);
        if (st == 0U) {
            job->popped[job->n_popped] = v;
            ++job->n_popped;
            if (tagged(v) == T_FALSE) {
                st = (t_u32)MISMATCH;
            }
        }
    }
    for (k = (t_u32)FIRST_PUSH; (k < ((t_u32)SLOT_COUNT / (t_u32)WORKERS)) && (st == 0U); ++k) {
        st = thread_push(api, job->first + (k * (t_u32)WORKERS));
    }
    job->status = st;
    return NULL;
}

/* Run the workers, then compare the vector with the multiset model: every
 * successful push adds its value, every successful pop removes one, and
 * the vector must hold exactly what remains. The result is the first error,
 * else a fault, else 0; *model_ok reports the comparison, made with no
 * fault armed. */
static t_u32 run_threads(const vec_api_t *api, t_bool *model_ok)
{
    static t_u32 count[SLOT_COUNT];
    pthread_t threads[WORKERS];
    thread_job_t jobs[WORKERS];
    t_u32 st = 0U;
    t_u32 expected = 0U;
    t_u32 i;
    t_u32 k;
    t_bool ok = T_TRUE;

    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        jobs[i].api = api;
        jobs[i].first = i;
        jobs[i].status = 0U;
        jobs[i].n_popped = 0U;
        t_assert((pthread_create(&threads[i], NULL, &thread_work, &jobs[i]) == 0)
                 ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        void *result = NULL;

        t_assert((pthread_join(threads[i], &result) == 0) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)SLOT_COUNT; ++i) {
        count[i] = (pushed[i] == T_TRUE) ? 1U : 0U;
        expected += count[i];
    }
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        if ((jobs[i].status != 0U) && (jobs[i].status != (t_u32)VEC_FAULT)
            && ((st == 0U) || (st == (t_u32)VEC_FAULT))) {
            st = jobs[i].status;
        } else if ((jobs[i].status == (t_u32)VEC_FAULT) && (st == 0U)) {
            st = (t_u32)VEC_FAULT;
        } else {
            /* This worker finished, or an earlier status wins. */
        }
        for (k = 0U; k < jobs[i].n_popped; ++k) {
            t_u32 v = jobs[i].popped[k];

            if ((tagged(v) == T_FALSE) || (count[v - 1U] == 0U)) {
                ok = T_FALSE;
            } else {
                --count[v - 1U];
                --expected;
            }
        }
    }
    t_spill_fault_disarm();
    if ((ok == T_TRUE) && (api->len() != expected)) {
        ok = T_FALSE;
    }
    for (i = 0U; (i < expected) && (ok == T_TRUE); ++i) {
        t_u32 v = 0U;

        if ((do_get(api, i, &v) != 0U) || (tagged(v) == T_FALSE) || (count[v - 1U] == 0U)) {
            ok = T_FALSE;
        } else {
            --count[v - 1U];
        }
    }
    *model_ok = ok;
    return st;
}

static t_u32 push_n(const vec_api_t *api, t_u32 n, t_u32 salt)
{
    t_u32 st = 0U;
    t_u32 i;

    for (i = 0U; (i < n) && (st == 0U) && (shadow_len < (t_u32)SLOT_COUNT); ++i) {
        t_u32 v = mix(shadow_len + salt);

        st = do_push(api, v);
        if (st == 0U) {
            shadow[shadow_len] = v;
            ++shadow_len;
            t_emit_u32("push", v);
        }
    }
    return st;
}

/* Read every element in a page-hopping order. */
static t_u32 sweep(const vec_api_t *api)
{
    t_u32 st = 0U;
    t_u32 k;

    for (k = 0U; (k < shadow_len) && (st == 0U); ++k) {
        t_u32 v = 0U;

        st = do_get(api, (k * 37U) % shadow_len, &v);
        if (st == 0U) {
            t_emit_u32("get", v);
        }
    }
    return st;
}

/* The workload: push, read, overwrite a third, pop a quarter, push back,
 * read again. */
static t_u32 run(const vec_api_t *api)
{
    t_u32 st = push_n(api, (t_u32)SLOT_COUNT, 0U);
    t_u32 i;

    if (st == 0U) {
        st = sweep(api);
    }
    for (i = 0U; (i < shadow_len) && (st == 0U); i += 3U) {
        st = do_set(api, i, mix(i + 5000U));
        if (st == 0U) {
            shadow[i] = mix(i + 5000U);
            t_emit_u32("set", i);
        }
    }
    for (i = 0U; (i < ((t_u32)SLOT_COUNT / 4U)) && (st == 0U); ++i) {
        t_u32 v = 0U;

        st = do_pop(api, &v);
        if (st == 0U) {
            --shadow_len;
            t_emit_u32("pop", v);
        }
    }
    if (st == 0U) {
        st = push_n(api, (t_u32)SLOT_COUNT / 8U, 9000U);
    }
    if (st == 0U) {
        st = sweep(api);
    }
    if (st == 0U) {
        t_emit_u32("len", api->len());
    }
    return st;
}

/* The vector invariant: its length and every element match what the
 * workload acknowledged. Run with no fault armed. */
static t_bool t_vec_spill_check(const vec_api_t *api)
{
    t_bool ok = (api->len() == shadow_len) ? T_TRUE : T_FALSE;
    t_u32 i;

    for (i = 0U; (i < shadow_len) && (ok == T_TRUE); ++i) {
        t_u32 v = 0U;

        if ((do_get(api, i, &v) != 0U) || (v != shadow[i])) {
            ok = T_FALSE;
        }
    }
    return ok;
}

/* Start the vector with all PAGES pages; a space that fell back to
 * resident only (the store did not open) counts as a page fault and is
 * retried. */
static t_page_status_t start(const vec_api_t *api)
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

int main(int argc, char **argv)
{
    const vec_api_t *api = &all_api;
    t_spill_fault_t plan;
    t_bool permanent = T_FALSE;
    t_bool usage = T_TRUE;
    t_bool ok = T_FALSE;
    t_bool threads = T_FALSE;
    t_bool model_ok = T_FALSE;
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
            st = (t_u32)VEC_FAULT;
            threads = T_FALSE;
        } else if (threads == T_TRUE) {
            st = run_threads(api, &model_ok);
        } else {
            st = run(api);
        }
        if (st == (t_u32)VEC_FAULT) {
            t_emit_u32("fault", (t_u32)T_PAGE_BACKEND_FAULT);
            t_page_policy_degrade();
        } else if (st != 0U) {
            t_emit_u32("error", st);
        } else {
            t_emit_u32("done", 1U);
        }
        t_spill_fault_disarm();
        ok = (threads == T_TRUE) ? model_ok : t_vec_spill_check(api);
        t_emit_u32("check", (ok == T_TRUE) ? 1U : 0U);
        if ((st != 0U) && (st != (t_u32)VEC_FAULT)) {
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
