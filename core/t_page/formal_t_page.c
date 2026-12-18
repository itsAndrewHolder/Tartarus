/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"

/*
 * CBMC proofs for t_page (CP 7.4). L5 runs them with bounds, pointer and
 * signed/unsigned overflow checks. Every loop is bounded by a table size
 * (at most PROOF_PAGES or VICTIM_PAGES) or a constant step count, never by
 * a symbolic value, so the unwind bound in tartarus.json covers them all.
 * The properties:
 *   - pin/unpin balance: over PROOF_STEPS symbolic operations (pin for
 *     reading or writing, unpin, any page index including out-of-range
 *     ones) every status and every pin count matches an independent model,
 *     and unpinning what was pinned brings every count back to 0, after
 *     which an unpin is NOT_PINNED;
 *   - no frame is shared: after every step the pages that are not ABSENT
 *     hold pairwise different frames, each below n_used <= n_pages <=
 *     n_frames, and a pin returns the page's own frame;
 *   - the victim is never pinned or ABSENT, and it is first in eviction
 *     order (reference bit, then access stamp, then index) over a fully
 *     symbolic table; PIN_LIMIT exactly when no page qualifies; the table
 *     is not written and a second call gives the same victim
 *     (determinism);
 *   - the epoch is monotonic: a bump from any value adds exactly one or,
 *     at 0xFFFFFFFF, is EPOCH_LIMIT and changes nothing; pins and unpins
 *     never move it; check_epoch is OK only for the current value;
 *   - argument checks: bad init arguments and NEEDS_BACKEND change nothing
 *     (fields, counters and table); PIN_LIMIT at T_PAGE_PIN_MAX changes
 *     nothing; only a successful pin moves the access counter and stats.
 */

/* Pages in the pin/unpin proof (also its table size). */
enum { PROOF_PAGES = 3 };

/* Symbolic operations in the pin/unpin proof. */
enum { PROOF_STEPS = 4 };

/* Pages in the victim proof. */
enum { VICTIM_PAGES = 4 };

/* The specification of an entry's state bits. */
static t_u32 spec_state(t_u32 flags)
{
    return flags & 3U;
}

/* The specification of an entry's reference bit. */
static t_u32 spec_ref(t_u32 flags)
{
    return (flags / 4U) & 1U;
}

/* The specification of "the entry may be evicted". */
static t_bool spec_candidate(const t_page_entry_t *e)
{
    t_bool c = T_FALSE;
    t_u32 s = spec_state(e->flags);

    if (((s == 1U) || (s == 2U)) && (e->pins == 0U)) {
        c = T_TRUE;
    }
    return c;
}

/* The specification of eviction order: T_TRUE when page i goes strictly before page j. */
static t_bool spec_strictly_first(const t_page_entry_t *t, t_u32 i, t_u32 j)
{
    t_bool first = T_FALSE;
    t_u32 ri = spec_ref(t[i].flags);
    t_u32 rj = spec_ref(t[j].flags);

    if (ri != rj) {
        first = (ri < rj) ? T_TRUE : T_FALSE;
    } else if (t[i].access != t[j].access) {
        first = (t[i].access < t[j].access) ? T_TRUE : T_FALSE;
    } else {
        first = (i < j) ? T_TRUE : T_FALSE;
    }
    return first;
}

/* Pages not ABSENT hold distinct frames below n_used, and n_used <= n_pages <= n_frames. */
static void check_frames(const t_page_space_t *sp, const t_page_entry_t *t, t_u32 n)
{
    t_u32 i;
    t_u32 j;

    t_assert(((sp->n_used <= n) && (n <= sp->n_frames)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)PROOF_PAGES; ++i) {
        if ((i < n) && (spec_state(t[i].flags) != 0U)) {
            t_assert((t[i].frame < sp->n_used) ? T_TRUE : T_FALSE);
            for (j = 0U; j < (t_u32)PROOF_PAGES; ++j) {
                if ((j < n) && (j != i) && (spec_state(t[j].flags) != 0U)) {
                    t_assert((t[i].frame != t[j].frame) ? T_TRUE : T_FALSE);
                }
            }
        }
    }
}

/*
 * PROOF_STEPS symbolic pins and unpins against a model of the pin counts,
 * then unpin everything that is still pinned.
 */
static void prove_pin_unpin(void)
{
    static t_page_entry_t table[PROOF_PAGES];
    t_page_space_t sp;
    t_u32 model[PROOF_PAGES];
    t_u32 n = t_nondet_u32();
    t_u32 nf = t_nondet_u32();
    t_u32 epoch0;
    t_u32 model_tick = 0U;
    t_u32 k;
    t_u32 i;

    t_assume(((n >= 1U) && (n <= (t_u32)PROOF_PAGES)) ? T_TRUE : T_FALSE);
    t_assume(((nf >= n) && (nf <= ((t_u32)PROOF_PAGES + 1U))) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, nf, table, n, &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    epoch0 = t_page_epoch(&sp);
    for (i = 0U; i < (t_u32)PROOF_PAGES; ++i) {
        model[i] = 0U;
    }
    for (k = 0U; k < (t_u32)PROOF_STEPS; ++k) {
        t_u32 page = t_nondet_u32();
        t_u32 frame = 0xFFFFFFFFUL;
        t_bool do_pin = (t_nondet_u8() != 0U) ? T_TRUE : T_FALSE;
        t_bool w = (t_nondet_u8() != 0U) ? T_TRUE : T_FALSE;
        t_page_status_t st;

        if (do_pin == T_TRUE) {
            st = t_page_pin(&sp, page, w, &frame);
            if (page >= n) {
                t_assert(((st == T_PAGE_BAD_PAGE) && (frame == 0xFFFFFFFFUL)) ? T_TRUE : T_FALSE);
            } else {
                t_assert((st == T_PAGE_OK) ? T_TRUE : T_FALSE);
                t_assert((frame == table[page].frame) ? T_TRUE : T_FALSE);
                t_assert((spec_ref(table[page].flags) == 1U) ? T_TRUE : T_FALSE);
                if (w == T_TRUE) {
                    t_assert((spec_state(table[page].flags) == 2U) ? T_TRUE : T_FALSE);
                }
                model[page] = model[page] + 1U;
                model_tick = model_tick + 1U;
            }
        } else {
            st = t_page_unpin(&sp, page);
            if (page >= n) {
                t_assert((st == T_PAGE_BAD_PAGE) ? T_TRUE : T_FALSE);
            } else if (model[page] == 0U) {
                t_assert((st == T_PAGE_NOT_PINNED) ? T_TRUE : T_FALSE);
            } else {
                t_assert((st == T_PAGE_OK) ? T_TRUE : T_FALSE);
                model[page] = model[page] - 1U;
            }
        }
        for (i = 0U; i < (t_u32)PROOF_PAGES; ++i) {
            if (i < n) {
                t_assert((table[i].pins == model[i]) ? T_TRUE : T_FALSE);
            }
        }
        check_frames(&sp, table, n);
        t_assert((t_page_epoch(&sp) == epoch0) ? T_TRUE : T_FALSE);
        /* Only a successful pin moves the counter and the statistics. */
        t_assert(((sp.tick == model_tick) && ((sp.stats.hits + sp.stats.misses) == model_tick)
                  && (sp.stats.misses == sp.n_used) && (sp.stats.evictions == 0U))
                 ? T_TRUE : T_FALSE);
    }
    /* Balance: unpin every remaining pin (at most PROOF_STEPS per page). */
    for (i = 0U; i < (t_u32)PROOF_PAGES; ++i) {
        for (k = 0U; k < (t_u32)PROOF_STEPS; ++k) {
            if ((i < n) && (k < model[i])) {
                t_assert((t_page_unpin(&sp, i) == T_PAGE_OK) ? T_TRUE : T_FALSE);
            }
        }
        if (i < n) {
            t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
            t_assert((t_page_unpin(&sp, i) == T_PAGE_NOT_PINNED) ? T_TRUE : T_FALSE);
        }
    }
    check_frames(&sp, table, n);
}

/* The victim over a fully symbolic table: never pinned, first in order, pure. */
static void prove_victim(void)
{
    t_page_entry_t t[VICTIM_PAGES];
    t_page_entry_t copy[VICTIM_PAGES];
    t_u32 n = t_nondet_u32();
    t_u32 v = 0xFFFFFFFFUL;
    t_u32 v2 = 0xFFFFFFFFUL;
    t_bool any = T_FALSE;
    t_page_status_t st;
    t_page_status_t st2;
    t_u32 i;

    t_assume(((n >= 1U) && (n <= (t_u32)VICTIM_PAGES)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)VICTIM_PAGES; ++i) {
        t[i].flags = t_nondet_u32();
        t[i].frame = t_nondet_u32();
        t[i].pins = t_nondet_u32();
        t[i].access = t_nondet_u32();
        copy[i] = t[i];
        if ((i < n) && (spec_candidate(&t[i]) == T_TRUE)) {
            any = T_TRUE;
        }
    }
    st = t_page_pick_victim(t, n, &v);
    if (any == T_TRUE) {
        t_assert(((st == T_PAGE_OK) && (v < n)) ? T_TRUE : T_FALSE);
        t_assert(spec_candidate(&t[v]));
        t_assert((t[v].pins == 0U) ? T_TRUE : T_FALSE);
        for (i = 0U; i < (t_u32)VICTIM_PAGES; ++i) {
            if ((i < n) && (i != v) && (spec_candidate(&t[i]) == T_TRUE)) {
                t_assert(spec_strictly_first(t, v, i));
            }
        }
    } else {
        t_assert(((st == T_PAGE_PIN_LIMIT) && (v == 0xFFFFFFFFUL)) ? T_TRUE : T_FALSE);
    }
    /* Pure: the table is untouched and a second call agrees. */
    st2 = t_page_pick_victim(t, n, &v2);
    t_assert(((st2 == st) && (v2 == v)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)VICTIM_PAGES; ++i) {
        t_assert(((t[i].flags == copy[i].flags) && (t[i].frame == copy[i].frame)
                  && (t[i].pins == copy[i].pins) && (t[i].access == copy[i].access))
                 ? T_TRUE : T_FALSE);
    }
}

/* A bump from any epoch adds one or is EPOCH_LIMIT; check_epoch matches only the current value. */
static void prove_epoch(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_u32 e0 = t_nondet_u32();
    t_u32 other = t_nondet_u32();
    t_u32 frame = 0U;
    t_page_status_t st;

    t_assert((t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_epoch(&sp) == 0U) ? T_TRUE : T_FALSE);
    sp.epoch = e0;
    t_assert((t_page_check_epoch(&sp, e0) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    if (other != e0) {
        t_assert((t_page_check_epoch(&sp, other) == T_PAGE_ITER_INVALIDATED) ? T_TRUE : T_FALSE);
    }
    t_assert((t_page_pin(&sp, 1U, T_TRUE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_unpin(&sp, 1U) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_epoch(&sp) == e0) ? T_TRUE : T_FALSE);
    st = t_page_epoch_bump(&sp);
    if (e0 == 0xFFFFFFFFUL) {
        t_assert(((st == T_PAGE_EPOCH_LIMIT) && (t_page_epoch(&sp) == e0)) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_PAGE_OK) && (t_page_epoch(&sp) == (e0 + 1U))) ? T_TRUE : T_FALSE);
        t_assert((t_page_check_epoch(&sp, e0) == T_PAGE_ITER_INVALIDATED) ? T_TRUE : T_FALSE);
        t_assert((t_page_check_epoch(&sp, e0 + 1U) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    }
    t_assert((t_page_epoch(&sp) >= e0) ? T_TRUE : T_FALSE);
}

/* Init arguments: every refusal changes nothing; NEEDS_BACKEND exactly when pages exceed frames. */
static void prove_args(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_u32 nf = t_nondet_u32();
    t_u32 np = t_nondet_u32();
    t_page_status_t st;
    t_page_stats_t s;
    t_u32 frame = 0xFFFFFFFFUL;

    /* The table has two entries; any frame count, up to two pages. */
    t_assume((np <= 2U) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    /* PIN_LIMIT at T_PAGE_PIN_MAX pins changes nothing. */
    t_assert((t_page_pin(&sp, 1U, T_TRUE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    table[1].pins = (t_u32)T_PAGE_PIN_MAX;
    frame = 0xFFFFFFFFUL;
    t_assert((t_page_pin(&sp, 1U, T_FALSE, &frame) == T_PAGE_PIN_LIMIT) ? T_TRUE : T_FALSE);
    t_assert(((frame == 0xFFFFFFFFUL) && (table[1].pins == (t_u32)T_PAGE_PIN_MAX) && (sp.tick == 1U)
              && (sp.stats.hits == 0U)) ? T_TRUE : T_FALSE);
    table[1].pins = 1U;
    sp.epoch = 5U;
    st = t_page_space_init(&sp, nf, table, np, &T_PAGE_OPS_NONE);
    if ((nf == 0U) || (np == 0U)) {
        t_assert((st == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    } else if (np > nf) {
        t_assert((st == T_PAGE_NEEDS_BACKEND) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_PAGE_OK) ? T_TRUE : T_FALSE);
    }
    if (st != T_PAGE_OK) {
        t_assert(((sp.epoch == 5U) && (sp.n_pages == 2U) && (sp.n_frames == 2U)) ? T_TRUE : T_FALSE);
        t_assert(((sp.n_used == 1U) && (sp.tick == 1U) && (sp.stats.misses == 1U)
                  && (table[1].flags == 6U) && (table[1].pins == 1U) && (table[1].frame == 0U))
                 ? T_TRUE : T_FALSE);
    } else {
        t_assert(((sp.epoch == 0U) && (sp.n_pages == np) && (sp.n_frames == nf)) ? T_TRUE : T_FALSE);
    }
    t_assert((t_page_space_init(NULL, 2U, table, 2U, &T_PAGE_OPS_NONE) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, 2U, NULL, 2U, &T_PAGE_OPS_NONE) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, 2U, table, 2U, NULL) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_stats(&sp, NULL) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_stats(NULL, &s) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_epoch_bump(NULL) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_epoch(NULL) == 0U) ? T_TRUE : T_FALSE);
}

/* The backend can refuse either transfer. A refused replacement changes
 * neither the old mapping nor the new entry, statistics or pin output. */
static t_page_status_t proof_load(t_u32 page, t_u32 frame)
{
    t_page_status_t st = T_PAGE_OK;

    t_assert((frame == 0U) ? T_TRUE : T_FALSE);
    if (page != 0U) {
        st = (t_nondet_u8() == 0U) ? T_PAGE_OK : T_PAGE_BACKEND_FAULT;
    }
    return st;
}

static t_page_status_t proof_store(t_u32 page, t_u32 frame)
{
    t_assert(((page == 0U) && (frame == 0U)) ? T_TRUE : T_FALSE);
    return (t_nondet_u8() == 0U) ? T_PAGE_OK : T_PAGE_BACKEND_FAULT;
}

static void prove_fault(void)
{
    static const t_page_ops_t ops = { &proof_load, &proof_store };
    static t_page_space_t sp;
    static t_page_entry_t table[2];
    t_u32 f = 0U;
    t_page_status_t st;

    t_assert((t_page_space_init(&sp, 1U, table, 2U, &ops) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_pin(&sp, 0U, T_TRUE, &f) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_unpin(&sp, 0U) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    f = 99U;
    st = t_page_pin(&sp, 1U, T_FALSE, &f);
    if (st == T_PAGE_OK) {
        t_assert(((f == 0U) && (table[0].flags == 0U)) ? T_TRUE : T_FALSE);
        t_assert(((table[1].pins == 1U) && (sp.stats.evictions == 1U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_PAGE_BACKEND_FAULT) ? T_TRUE : T_FALSE);
        t_assert(((f == 99U) && (sp.tick == 1U)) ? T_TRUE : T_FALSE);
        t_assert(((table[0].flags == 6U) && (table[1].flags == 0U)) ? T_TRUE : T_FALSE);
        t_assert(((sp.stats.misses == 1U) && (sp.stats.evictions == 0U)) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_pin_unpin();
    prove_victim();
    prove_epoch();
    prove_args();
    prove_fault();
    return 0;
}
