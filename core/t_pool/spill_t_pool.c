/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool_min.h"
#include "t_pool_all.h"
#include "t_spill_fault.h"

/*
 * L4-spill workload for t_pool (CP 7.19). argv: all|min [kind nth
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
 */

enum { PAGES = 8, SLOT_COUNT = 128, TRIES = 4, POOL_FAULT = 5 };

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
} pool_api_t;

static t_pool_min_t min_pool;
static t_pool_all_t all_pool;
static t_page_space_t space;
static t_page_entry_t table[PAGES];
static t_u32 handles[SLOT_COUNT];
static t_u32 shadow[SLOT_COUNT];
static t_bool held[SLOT_COUNT];

static t_page_status_t min_start(void)
{
    return t_pool_min_start(&min_pool, &space, table, (t_u32)PAGES);
}

static t_u32 min_alloc(t_u32 *h)
{
    return (t_u32)t_pool_min_alloc(&min_pool, h);
}

static t_u32 min_free(t_u32 h)
{
    return (t_u32)t_pool_min_free(&min_pool, h);
}

static t_u32 min_get(t_u32 h, t_u32 *out)
{
    return (t_u32)t_pool_min_get_copy(&min_pool, h, out);
}

static t_u32 min_put(t_u32 h, t_u32 value)
{
    return (t_u32)t_pool_min_put(&min_pool, h, &value);
}

static t_u32 min_live(void)
{
    return t_pool_min_live_count(&min_pool);
}

static t_page_status_t all_start(void)
{
    return t_pool_all_start(&all_pool, &space, table, (t_u32)PAGES);
}

static t_u32 all_alloc(t_u32 *h)
{
    return (t_u32)t_pool_all_alloc(&all_pool, h);
}

static t_u32 all_free(t_u32 h)
{
    return (t_u32)t_pool_all_free(&all_pool, h);
}

static t_u32 all_get(t_u32 h, t_u32 *out)
{
    return (t_u32)t_pool_all_get_copy(&all_pool, h, out);
}

static t_u32 all_put(t_u32 h, t_u32 value)
{
    return (t_u32)t_pool_all_put(&all_pool, h, &value);
}

static t_u32 all_live(void)
{
    return t_pool_all_live_count(&all_pool);
}

static const pool_api_t min_api = {
    &min_start, &t_pool_min_stop, &min_alloc, &min_free, &min_get, &min_put, &min_live
};
static const pool_api_t all_api = {
    &all_start, &t_pool_all_stop, &all_alloc, &all_free, &all_get, &all_put, &all_live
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

int main(int argc, char **argv)
{
    const pool_api_t *api = &all_api;
    t_spill_fault_t plan;
    t_bool permanent = T_FALSE;
    t_bool usage = T_TRUE;
    t_bool ok = T_FALSE;
    t_u32 st = 0U;
    t_i32 rc = 2;

    if ((argc == 2) || (argc == 5)) {
        usage = T_FALSE;
        if (is_word(argv[1], 'm', 'i', 'n') == T_TRUE) {
            api = &min_api;
        } else if (is_word(argv[1], 'a', 'l', 'l') == T_TRUE) {
            api = &all_api;
        } else {
            usage = T_TRUE;
        }
    }
    if ((usage == T_FALSE) && (argc == 5)) {
        if (t_spill_fault_parse(argv[2], argv[3], argv[4], &plan, &permanent) == T_TRUE) {
            usage = (t_spill_fault_arm(&plan, permanent) == T_TRUE) ? T_FALSE : T_TRUE;
        } else {
            usage = T_TRUE;
        }
    }
    if ((usage == T_FALSE) && (t_page_policy_init() == T_PAGE_OK)) {
        if (start(api) == T_PAGE_OK) {
            st = run(api);
        } else {
            st = (t_u32)POOL_FAULT;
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
