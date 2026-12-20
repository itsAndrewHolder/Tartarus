/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_vec_min.h"
#include "t_vec_all.h"
#include "t_spill_fault.h"

/*
 * L4-spill workload for t_vec (CP 7.19). argv: all|min [kind nth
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
 */

enum { PAGES = 8, SLOT_COUNT = 128, TRIES = 4, VEC_FAULT = 6 };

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
} vec_api_t;

static t_vec_min_t min_vec;
static t_vec_all_t all_vec;
static t_page_space_t space;
static t_page_entry_t table[PAGES];
static t_u32 shadow[SLOT_COUNT];
static t_u32 shadow_len;

static t_page_status_t min_start(void)
{
    return t_vec_min_start(&min_vec, &space, table, (t_u32)PAGES);
}

static t_u32 min_push(t_u32 value)
{
    return (t_u32)t_vec_min_push(&min_vec, &value);
}

static t_u32 min_pop(t_u32 *out)
{
    return (t_u32)t_vec_min_pop(&min_vec, out);
}

static t_u32 min_get(t_u32 i, t_u32 *out)
{
    return (t_u32)t_vec_min_get(&min_vec, i, out);
}

static t_u32 min_set(t_u32 i, t_u32 value)
{
    return (t_u32)t_vec_min_set(&min_vec, i, &value);
}

static t_u32 min_len(void)
{
    return t_vec_min_len(&min_vec);
}

static t_page_status_t all_start(void)
{
    return t_vec_all_start(&all_vec, &space, table, (t_u32)PAGES);
}

static t_u32 all_push(t_u32 value)
{
    return (t_u32)t_vec_all_push(&all_vec, &value);
}

static t_u32 all_pop(t_u32 *out)
{
    return (t_u32)t_vec_all_pop(&all_vec, out);
}

static t_u32 all_get(t_u32 i, t_u32 *out)
{
    return (t_u32)t_vec_all_get(&all_vec, i, out);
}

static t_u32 all_set(t_u32 i, t_u32 value)
{
    return (t_u32)t_vec_all_set(&all_vec, i, &value);
}

static t_u32 all_len(void)
{
    return t_vec_all_len(&all_vec);
}

static const vec_api_t min_api = {
    &min_start, &t_vec_min_stop, &min_push, &min_pop, &min_get, &min_set, &min_len
};
static const vec_api_t all_api = {
    &all_start, &t_vec_all_stop, &all_push, &all_pop, &all_get, &all_set, &all_len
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
            st = (t_u32)VEC_FAULT;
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
        ok = t_vec_spill_check(api);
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
