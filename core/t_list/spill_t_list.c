/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list_min.h"
#include "t_list_all.h"
#include "t_spill_fault.h"

/*
 * L4-spill workload for t_list (CP 7.24). argv: all|min [kind nth
 * transient|permanent]. "all" runs a list whose PAGES pages are all
 * resident; "min" runs the same cross-page operations on a list with one
 * resident frame, so every page switch goes through the spill store.
 * Retries transient page faults up to TRIES times; on a permanent fault
 * emits fault=BACKEND_FAULT, degrades the policy, disarms the backend, and
 * verifies that the doubly linked list (forward + backward links, handles,
 * payloads and length) matches every acknowledged operation.
 */

enum { PAGES = 8, SLOTS = 64, TRIES = 4, LIST_FAULT = 6 };

typedef struct list_api_s {
    t_page_status_t (*const start)(void);
    t_page_status_t (*const stop)(void);
    t_u32 (*const push_back)(t_u32 val, t_u32 *h);
    t_u32 (*const push_front)(t_u32 val, t_u32 *h);
    t_u32 (*const insert_after)(t_u32 anchor, t_u32 val, t_u32 *h);
    t_u32 (*const remove_h)(t_u32 h);
    t_u32 (*const move_front)(t_u32 h);
    t_u32 (*const pop_back)(t_u32 *out);
    t_u32 (*const get_copy)(t_u32 h, t_u32 *out);
    t_u32 (*const next_h)(t_u32 h, t_u32 *out);
    t_u32 (*const prev_h)(t_u32 h, t_u32 *out);
    t_u32 (*const first)(void);
    t_u32 (*const last)(void);
    t_u32 (*const len)(void);
} list_api_t;

static t_list_min_t min_list;
static t_list_all_t all_list;
static t_page_space_t space;
static t_page_entry_t table[PAGES];
static t_u32 m_ord[SLOTS];
static t_u32 m_val[SLOTS];
static t_u32 m_len;

static t_page_status_t min_start(void)
{
    return t_list_min_start(&min_list, &space, table, (t_u32)PAGES);
}

static t_u32 min_pb(t_u32 v, t_u32 *h) { return (t_u32)t_list_min_push_back(&min_list, &v, h); }
static t_u32 min_pf(t_u32 v, t_u32 *h) { return (t_u32)t_list_min_push_front(&min_list, &v, h); }
static t_u32 min_ins(t_u32 a, t_u32 v, t_u32 *h)
{
    return (t_u32)t_list_min_insert_after(&min_list, a, &v, h);
}
static t_u32 min_rem(t_u32 h) { return (t_u32)t_list_min_remove(&min_list, h); }
static t_u32 min_mtf(t_u32 h) { return (t_u32)t_list_min_move_to_front(&min_list, h); }
static t_u32 min_pob(t_u32 *o) { return (t_u32)t_list_min_pop_back(&min_list, o); }
static t_u32 min_gc(t_u32 h, t_u32 *o) { return (t_u32)t_list_min_get_copy(&min_list, h, o); }
static t_u32 min_nxt(t_u32 h, t_u32 *o) { return (t_u32)t_list_min_next(&min_list, h, o); }
static t_u32 min_prv(t_u32 h, t_u32 *o) { return (t_u32)t_list_min_prev(&min_list, h, o); }
static t_u32 min_first(void) { return t_list_min_first(&min_list); }
static t_u32 min_last(void) { return t_list_min_last(&min_list); }
static t_u32 min_len(void) { return t_list_min_len(&min_list); }

static t_page_status_t all_start(void)
{
    return t_list_all_start(&all_list, &space, table, (t_u32)PAGES);
}

static t_u32 all_pb(t_u32 v, t_u32 *h) { return (t_u32)t_list_all_push_back(&all_list, &v, h); }
static t_u32 all_pf(t_u32 v, t_u32 *h) { return (t_u32)t_list_all_push_front(&all_list, &v, h); }
static t_u32 all_ins(t_u32 a, t_u32 v, t_u32 *h)
{
    return (t_u32)t_list_all_insert_after(&all_list, a, &v, h);
}
static t_u32 all_rem(t_u32 h) { return (t_u32)t_list_all_remove(&all_list, h); }
static t_u32 all_mtf(t_u32 h) { return (t_u32)t_list_all_move_to_front(&all_list, h); }
static t_u32 all_pob(t_u32 *o) { return (t_u32)t_list_all_pop_back(&all_list, o); }
static t_u32 all_gc(t_u32 h, t_u32 *o) { return (t_u32)t_list_all_get_copy(&all_list, h, o); }
static t_u32 all_nxt(t_u32 h, t_u32 *o) { return (t_u32)t_list_all_next(&all_list, h, o); }
static t_u32 all_prv(t_u32 h, t_u32 *o) { return (t_u32)t_list_all_prev(&all_list, h, o); }
static t_u32 all_first(void) { return t_list_all_first(&all_list); }
static t_u32 all_last(void) { return t_list_all_last(&all_list); }
static t_u32 all_len(void) { return t_list_all_len(&all_list); }

static const list_api_t min_api = {
    &min_start, &t_list_min_stop, &min_pb, &min_pf, &min_ins, &min_rem, &min_mtf,
    &min_pob, &min_gc, &min_nxt, &min_prv, &min_first, &min_last, &min_len
};
static const list_api_t all_api = {
    &all_start, &t_list_all_stop, &all_pb, &all_pf, &all_ins, &all_rem, &all_mtf,
    &all_pob, &all_gc, &all_nxt, &all_prv, &all_first, &all_last, &all_len
};

static t_u32 mix(t_u32 i)
{
    return t_wrap_mul_u32(i, (t_u32)2654435761UL) ^ (t_u32)0x5A5A5A5AUL;
}

static t_u32 do_pb(const list_api_t *api, t_u32 v, t_u32 *h)
{
    t_u32 st = (t_u32)LIST_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)LIST_FAULT); ++i) {
        st = api->push_back(v, h);
    }
    return st;
}

static t_u32 do_pf(const list_api_t *api, t_u32 v, t_u32 *h)
{
    t_u32 st = (t_u32)LIST_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)LIST_FAULT); ++i) {
        st = api->push_front(v, h);
    }
    return st;
}

static t_u32 do_ins(const list_api_t *api, t_u32 a, t_u32 v, t_u32 *h)
{
    t_u32 st = (t_u32)LIST_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)LIST_FAULT); ++i) {
        st = api->insert_after(a, v, h);
    }
    return st;
}

static t_u32 do_rem(const list_api_t *api, t_u32 h)
{
    t_u32 st = (t_u32)LIST_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)LIST_FAULT); ++i) {
        st = api->remove_h(h);
    }
    return st;
}

static t_u32 do_mtf(const list_api_t *api, t_u32 h)
{
    t_u32 st = (t_u32)LIST_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)LIST_FAULT); ++i) {
        st = api->move_front(h);
    }
    return st;
}

static t_u32 do_pob(const list_api_t *api, t_u32 *out)
{
    t_u32 st = (t_u32)LIST_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)LIST_FAULT); ++i) {
        st = api->pop_back(out);
    }
    return st;
}

static t_u32 do_gc(const list_api_t *api, t_u32 h, t_u32 *out)
{
    t_u32 st = (t_u32)LIST_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)LIST_FAULT); ++i) {
        st = api->get_copy(h, out);
    }
    return st;
}

static t_u32 sweep(const list_api_t *api)
{
    t_u32 st = 0U;
    t_u32 cur = api->first();
    t_u32 step;

    for (step = 0U; (step < (t_u32)SLOTS) && (cur != 0U) && (st == 0U); ++step) {
        t_u32 v = 0U;
        t_u32 nxt = 0U;

        st = do_gc(api, cur, &v);
        if (st == 0U) {
            t_emit_u32("walk", v);
            st = api->next_h(cur, &nxt);
            if (st == (t_u32)LIST_FAULT) {
                t_u32 r;

                for (r = 0U; (r < (t_u32)TRIES) && (st == (t_u32)LIST_FAULT); ++r) {
                    st = api->next_h(cur, &nxt);
                }
            }
            cur = nxt;
        }
    }
    return st;
}

static t_u32 run(const list_api_t *api)
{
    t_u32 st = 0U;
    t_u32 i;

    /* 1. Fill across all 8 pages (60 nodes -> touches pages 0..7). */
    for (i = 0U; (i < 60U) && (st == 0U); ++i) {
        t_u32 h = 0U;
        t_u32 v = mix(i);

        st = do_pb(api, v, &h);
        if (st == 0U) {
            m_ord[m_len] = h;
            m_val[m_len] = v;
            m_len = m_len + 1U;
            t_emit_u32("pb", h);
        }
    }
    /* 2. Cross-page LRU promotions (tail and middle nodes to front). */
    for (i = 0U; (i < 24U) && (st == 0U); ++i) {
        t_u32 idx = ((i * 19U) + 7U) % m_len;
        t_u32 mh = m_ord[idx];
        t_u32 mv = m_val[idx];
        t_u32 j;

        st = do_mtf(api, mh);
        if (st == 0U) {
            for (j = idx; j > 0U; --j) {
                m_ord[j] = m_ord[j - 1U];
                m_val[j] = m_val[j - 1U];
            }
            m_ord[0] = mh;
            m_val[0] = mv;
            t_emit_u32("mtf", mh);
        }
    }
    /* 3. Remove 16 nodes across pages, then refill across all 8 pages. */
    for (i = 0U; (i < 16U) && (st == 0U); ++i) {
        t_u32 idx = (i * 3U) % m_len;
        t_u32 rh = m_ord[idx];
        t_u32 j;

        st = do_rem(api, rh);
        if (st == 0U) {
            for (j = idx; (j + 1U) < m_len; ++j) {
                m_ord[j] = m_ord[j + 1U];
                m_val[j] = m_val[j + 1U];
            }
            m_len = m_len - 1U;
            t_emit_u32("rem", rh);
        }
    }
    /* 4. Refill via push_front and insert_after, then pop_back. */
    for (i = 0U; (i < 12U) && (st == 0U); ++i) {
        t_u32 h = 0U;
        t_u32 v = mix(i + 500U);
        t_u32 j;

        if ((i & 1U) == 0U) {
            st = do_pf(api, v, &h);
            if (st == 0U) {
                for (j = m_len; j > 0U; --j) {
                    m_ord[j] = m_ord[j - 1U];
                    m_val[j] = m_val[j - 1U];
                }
                m_ord[0] = h;
                m_val[0] = v;
                m_len = m_len + 1U;
                t_emit_u32("pf", h);
            }
        } else {
            t_u32 idx = (i * 5U) % m_len;

            st = do_ins(api, m_ord[idx], v, &h);
            if (st == 0U) {
                for (j = m_len; j > (idx + 1U); --j) {
                    m_ord[j] = m_ord[j - 1U];
                    m_val[j] = m_val[j - 1U];
                }
                m_ord[idx + 1U] = h;
                m_val[idx + 1U] = v;
                m_len = m_len + 1U;
                t_emit_u32("ins", h);
            }
        }
    }
    for (i = 0U; (i < 8U) && (st == 0U); ++i) {
        t_u32 out = 0U;

        st = do_pob(api, &out);
        if (st == 0U) {
            m_len = m_len - 1U;
            t_emit_u32("pob", out);
        }
    }
    if (st == 0U) {
        st = sweep(api);
    }
    if (st == 0U) {
        t_emit_u32("len", api->len());
    }
    return st;
}

/* Full forward and backward invariant check against the acknowledged model. */
static t_bool t_list_spill_check(const list_api_t *api)
{
    t_bool ok = T_TRUE;
    t_u32 i;
    t_u32 cur;

    if (api->len() != m_len) {
        ok = T_FALSE;
    }
    cur = api->first();
    for (i = 0U; (i < m_len) && (ok == T_TRUE); ++i) {
        t_u32 v = 0U;
        t_u32 nxt = 0U;

        if ((cur != m_ord[i]) || (api->get_copy(cur, &v) != 0U) || (v != m_val[i])
            || (api->next_h(cur, &nxt) != 0U)) {
            ok = T_FALSE;
        } else {
            cur = nxt;
        }
    }
    if ((ok == T_TRUE) && (cur != 0U)) {
        ok = T_FALSE;
    }
    cur = api->last();
    for (i = 0U; (i < m_len) && (ok == T_TRUE); ++i) {
        t_u32 idx = (m_len - 1U) - i;
        t_u32 prv = 0U;

        if ((cur != m_ord[idx]) || (api->prev_h(cur, &prv) != 0U)) {
            ok = T_FALSE;
        } else {
            cur = prv;
        }
    }
    if ((ok == T_TRUE) && (cur != 0U)) {
        ok = T_FALSE;
    }
    return ok;
}

static t_page_status_t start(const list_api_t *api)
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
    const list_api_t *api = &all_api;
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
            st = (t_u32)LIST_FAULT;
        }
        if (st == (t_u32)LIST_FAULT) {
            t_emit_u32("fault", (t_u32)T_PAGE_BACKEND_FAULT);
            t_page_policy_degrade();
        } else if (st != 0U) {
            t_emit_u32("error", st);
        } else {
            t_emit_u32("done", 1U);
        }
        t_spill_fault_disarm();
        ok = t_list_spill_check(api);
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
