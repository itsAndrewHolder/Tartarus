/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_map_min.h"
#include "t_map_all.h"
#include "t_spill_fault.h"

/*
 * L4-spill workload for t_map (CP 7.19a). argv: all|min [kind nth
 * transient|permanent]. "all" runs a byte-key map whose PAGES stripes are
 * all resident; "min" runs the same operations on a map with one resident
 * frame, so every stripe switch goes through the store. The operations
 * cover new keys, replaced values, deletes, a compaction (the new keys
 * outgrow the tail while deleted entries are in the way), iteration in
 * insertion order, clear and keys added after it. The optional fault plan
 * arms the test-only backend (core/t_spill/t_spill_fault.c). Each
 * operation that reports a page fault is retried up to TRIES times, so a
 * transient fault leaves the T_DIFF trace equal to the all-resident one.
 * A fault that outlasts the retries is permanent: the trace says
 * fault=BACKEND_FAULT, the workload degrades the paging policy, disarms
 * the plan and checks that the map still holds every key and value it
 * acknowledged. Exit 0 means the check passed, 1 that it failed, 2 a usage
 * error.
 */

enum { PAGES = 8, INITIAL_KEY_COUNT = 24, ALL = 36, KMAX = 16,
       TRIES = 4, MAP_ABSENT = 2, MAP_END = 4,
       MAP_FAULT = 6 };

/* Operations of one map instance, with statuses as t_u32 (both instances
 * share the status values). */
typedef struct map_api_s {
    t_page_status_t (*const start)(void);
    t_page_status_t (*const stop)(void);
    t_u32 (*const put)(t_bytes_t k, t_u32 value);
    t_u32 (*const get)(t_bytes_t k, t_u32 *out);
    t_u32 (*const del)(t_bytes_t k);
    t_u32 (*const clear)(void);
    t_u32 (*const begin)(void);
    t_u32 (*const next)(t_u8 *k, t_u32 *klen, t_u32 *value);
    t_u32 (*const len)(void);
} map_api_t;

static t_map_min_t min_map;
static t_map_all_t all_map;
static t_map_min_iter_t min_it;
static t_map_all_iter_t all_it;
static t_page_space_t space;
static t_page_entry_t table[PAGES];
static t_u8 keys[ALL][KMAX];
static t_u32 klens[ALL];
static t_u32 shadow[ALL];
static t_bool held[ALL];

static t_page_status_t min_start(void)
{
    return t_map_min_start(&min_map, &space, table, (t_u32)PAGES);
}

static t_u32 min_put(t_bytes_t k, t_u32 value)
{
    return (t_u32)t_map_min_put(&min_map, k, &value);
}

static t_u32 min_get(t_bytes_t k, t_u32 *out)
{
    return (t_u32)t_map_min_get(&min_map, k, out);
}

static t_u32 min_del(t_bytes_t k)
{
    return (t_u32)t_map_min_del(&min_map, k);
}

static t_u32 min_clear(void)
{
    return (t_u32)t_map_min_clear(&min_map);
}

static t_u32 min_begin(void)
{
    return (t_u32)t_map_min_iter_begin(&min_map, &min_it);
}

static t_u32 min_next(t_u8 *k, t_u32 *klen, t_u32 *value)
{
    return (t_u32)t_map_min_iter_next(&min_map, &min_it, k, (t_u32)KMAX, klen, value);
}

static t_u32 min_len(void)
{
    return t_map_min_len(&min_map);
}

static t_page_status_t all_start(void)
{
    return t_map_all_start(&all_map, &space, table, (t_u32)PAGES);
}

static t_u32 all_put(t_bytes_t k, t_u32 value)
{
    return (t_u32)t_map_all_put(&all_map, k, &value);
}

static t_u32 all_get(t_bytes_t k, t_u32 *out)
{
    return (t_u32)t_map_all_get(&all_map, k, out);
}

static t_u32 all_del(t_bytes_t k)
{
    return (t_u32)t_map_all_del(&all_map, k);
}

static t_u32 all_clear(void)
{
    return (t_u32)t_map_all_clear(&all_map);
}

static t_u32 all_begin(void)
{
    return (t_u32)t_map_all_iter_begin(&all_map, &all_it);
}

static t_u32 all_next(t_u8 *k, t_u32 *klen, t_u32 *value)
{
    return (t_u32)t_map_all_iter_next(&all_map, &all_it, k, (t_u32)KMAX, klen, value);
}

static t_u32 all_len(void)
{
    return t_map_all_len(&all_map);
}

static const map_api_t min_api = {
    &min_start, &t_map_min_stop, &min_put, &min_get, &min_del, &min_clear, &min_begin, &min_next,
    &min_len
};
static const map_api_t all_api = {
    &all_start, &t_map_all_stop, &all_put, &all_get, &all_del, &all_clear, &all_begin, &all_next,
    &all_len
};

static t_u32 mix(t_u32 i)
{
    return (i * (t_u32)2654435761UL) ^ (t_u32)0x5A5A5A5AUL;
}

/* Key i: 3 to 15 bytes, distinct first bytes, so every key differs. */
static void make_keys(void)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)ALL; ++i) {
        t_u32 j;

        klens[i] = 3U + (i % 13U);
        for (j = 0U; j < klens[i]; ++j) {
            keys[i][j] = (t_u8)(((i * 7U) + (j * 13U) + 1U) & 0xFFU);
        }
        held[i] = T_FALSE;
        shadow[i] = 0U;
    }
}

static t_bytes_t key_of(t_u32 i)
{
    t_bytes_t k;

    k.ptr = keys[i];
    k.len = klens[i];
    return k;
}

static t_u32 do_put(const map_api_t *api, t_u32 i, t_u32 value)
{
    t_u32 st = (t_u32)MAP_FAULT;
    t_u32 n;

    for (n = 0U; (n < (t_u32)TRIES) && (st == (t_u32)MAP_FAULT); ++n) {
        st = api->put(key_of(i), value);
    }
    return st;
}

static t_u32 do_get(const map_api_t *api, t_u32 i, t_u32 *out)
{
    t_u32 st = (t_u32)MAP_FAULT;
    t_u32 n;

    for (n = 0U; (n < (t_u32)TRIES) && (st == (t_u32)MAP_FAULT); ++n) {
        st = api->get(key_of(i), out);
    }
    return st;
}

static t_u32 do_del(const map_api_t *api, t_u32 i)
{
    t_u32 st = (t_u32)MAP_FAULT;
    t_u32 n;

    for (n = 0U; (n < (t_u32)TRIES) && (st == (t_u32)MAP_FAULT); ++n) {
        st = api->del(key_of(i));
    }
    return st;
}

static t_u32 do_next(const map_api_t *api, t_u8 *k, t_u32 *klen, t_u32 *value)
{
    t_u32 st = (t_u32)MAP_FAULT;
    t_u32 n;

    for (n = 0U; (n < (t_u32)TRIES) && (st == (t_u32)MAP_FAULT); ++n) {
        st = api->next(k, klen, value);
    }
    return st;
}

/* Map key i to its value for this salt and record it. */
static t_u32 fill(const map_api_t *api, t_u32 i, t_u32 salt)
{
    t_u32 st = do_put(api, i, mix(i + salt));

    if (st == 0U) {
        t_emit_u32("put", i);
        shadow[i] = mix(i + salt);
        held[i] = T_TRUE;
    }
    return st;
}

/* Read every held key in a stripe-hopping order. */
static t_u32 sweep(const map_api_t *api)
{
    t_u32 st = 0U;
    t_u32 k;

    for (k = 0U; (k < (t_u32)ALL) && (st == 0U); ++k) {
        t_u32 i = (k * 11U) % (t_u32)ALL;
        t_u32 v = 0U;

        if (held[i] == T_TRUE) {
            st = do_get(api, i, &v);
            if (st == 0U) {
                t_emit_u32("get", v);
            }
        }
    }
    return st;
}

/* Walk the map in insertion order: each key's length and value, then the count. */
static t_u32 walk(const map_api_t *api)
{
    t_u8 k[KMAX];
    t_u32 st = api->begin();
    t_u32 seen = 0U;
    t_u32 n;

    for (n = 0U; (n <= (t_u32)ALL) && (st == 0U); ++n) {
        t_u32 klen = 0U;
        t_u32 v = 0U;

        st = do_next(api, k, &klen, &v);
        if (st == 0U) {
            t_emit_u32("ilen", klen);
            t_emit_u32("ival", v);
            seen = seen + 1U;
        }
    }
    if (st == (t_u32)MAP_END) {
        t_emit_u32("iter", seen);
        st = 0U;
    }
    return st;
}

/*
 * The workload: INITIAL_KEY_COUNT keys, a sweep, every third deleted, some replaced,
 * FRESH new keys (the ninth one compacts), a sweep and a walk, then clear
 * and four keys again.
 */
static t_u32 run(const map_api_t *api)
{
    t_u32 st = 0U;
    t_u32 i;

    for (i = 0U; (i < (t_u32)INITIAL_KEY_COUNT) && (st == 0U); ++i) {
        st = fill(api, i, 0U);
    }
    if (st == 0U) {
        st = sweep(api);
    }
    for (i = 0U; (i < (t_u32)INITIAL_KEY_COUNT) && (st == 0U); i += 3U) {
        st = do_del(api, i);
        if (st == 0U) {
            held[i] = T_FALSE;
            t_emit_u32("del", i);
        }
    }
    for (i = 1U; (i < (t_u32)INITIAL_KEY_COUNT) && (st == 0U); i += 5U) {
        st = fill(api, i, 500U);
    }
    for (i = (t_u32)INITIAL_KEY_COUNT; (i < (t_u32)ALL) && (st == 0U); ++i) {
        st = fill(api, i, 1000U);
    }
    if (st == 0U) {
        st = sweep(api);
    }
    if (st == 0U) {
        st = walk(api);
    }
    if (st == 0U) {
        t_emit_u32("len", api->len());
        st = api->clear();
    }
    if (st == 0U) {
        for (i = 0U; i < (t_u32)ALL; ++i) {
            held[i] = T_FALSE;
        }
        t_emit_u32("clear", api->len());
    }
    for (i = 30U; (i < (t_u32)34U) && (st == 0U); ++i) {
        st = fill(api, i, 2000U);
    }
    if (st == 0U) {
        st = sweep(api);
    }
    if (st == 0U) {
        t_emit_u32("len", api->len());
    }
    return st;
}

/* The map invariant: every held key reads back its value, no other key is
 * present, and the length and a full walk agree. Run with no fault armed. */
static t_bool t_map_spill_check(const map_api_t *api)
{
    t_u8 k[KMAX];
    t_bool ok = T_TRUE;
    t_u32 n = 0U;
    t_u32 walked = 0U;
    t_u32 st;
    t_u32 i;

    for (i = 0U; i < (t_u32)ALL; ++i) {
        t_u32 v = 0U;

        st = do_get(api, i, &v);
        if (held[i] == T_TRUE) {
            ++n;
            if ((st != 0U) || (v != shadow[i])) {
                ok = T_FALSE;
            }
        }
        if ((held[i] == T_FALSE) && (st != (t_u32)MAP_ABSENT)) {
            ok = T_FALSE;
        }
    }
    st = api->begin();
    for (i = 0U; (i <= (t_u32)ALL) && (st == 0U); ++i) {
        t_u32 klen = 0U;
        t_u32 v = 0U;

        st = do_next(api, k, &klen, &v);
        if (st == 0U) {
            walked = walked + 1U;
        }
    }
    if ((st != (t_u32)MAP_END) || (walked != n) || (api->len() != n)) {
        ok = T_FALSE;
    }
    return ok;
}

/* Start the map with all PAGES pages; a space that fell back to resident
 * only (the store did not open) counts as a page fault and is retried.
 * The map's init wipes its index through the store, so a permanent fault
 * can stop every start: main then starts it once more after the plan is
 * disarmed, for the check. */
static t_page_status_t start(const map_api_t *api)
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
    const map_api_t *api = &all_api;
    t_spill_fault_t plan;
    t_bool permanent = T_FALSE;
    t_bool usage = T_TRUE;
    t_bool ok = T_FALSE;
    t_bool started = T_FALSE;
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
        make_keys();
        if (start(api) == T_PAGE_OK) {
            started = T_TRUE;
            st = run(api);
        } else {
            st = (t_u32)MAP_FAULT;
        }
        if (st == (t_u32)MAP_FAULT) {
            t_emit_u32("fault", (t_u32)T_PAGE_BACKEND_FAULT);
            t_page_policy_degrade();
        } else if (st != 0U) {
            t_emit_u32("error", st);
        } else {
            t_emit_u32("done", 1U);
        }
        t_spill_fault_disarm();
        if (started == T_FALSE) {
            (void)api->start();
        }
        ok = t_map_spill_check(api);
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
