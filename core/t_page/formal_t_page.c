/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"

/*
 * CBMC proofs for t_page (CP 7.4). L5 runs them with bounds, pointer and
 * signed/unsigned overflow checks. Every loop is bounded by a table size
 * (at most PROOF_PAGES) or a constant step count, never by a symbolic value,
 * so the unwind bound in tartarus.json covers them all. The counters
 * and the eviction order are proved in formal_t_page_count.c. The properties:
 *   - pin/unpin balance: over PROOF_STEPS symbolic operations (pin for
 *     reading or writing, unpin, any page index including out-of-range
 *     ones) every status and every pin count matches an independent model,
 *     and unpinning what was pinned brings every count back to 0, after
 *     which an unpin is NOT_PINNED;
 *   - no frame is shared: after every step the pages that are not ABSENT
 *     hold pairwise different frames, each below n_used <= n_pages <=
 *     n_frames, and a pin returns the page's own frame;
 *   - argument checks: bad init arguments and NEEDS_BACKEND change nothing
 *     (fields, counters and table); PIN_LIMIT at T_PAGE_PIN_MAX changes
 *     nothing; only a successful pin moves the access counter and stats.
 */

/* Pages in the pin/unpin proof (also its table size). */
enum { PROOF_PAGES = 3 };

/* Symbolic operations in the pin/unpin proof. */
enum { PROOF_STEPS = 4 };

/* T_TRUE when a and b are the same count. */
static t_bool spec_same(t_page_count_t a, t_page_count_t b)
{
    return ((a.hi == b.hi) && (a.lo == b.lo)) ? T_TRUE : T_FALSE;
}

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
    t_page_count_t epoch0;
    t_u32 model_tick = 0U;
    t_u32 k;
    t_u32 i;

    t_assume(((n >= 1U) && (n <= (t_u32)PROOF_PAGES)) ? T_TRUE : T_FALSE);
    t_assume(((nf >= n) && (nf <= ((t_u32)PROOF_PAGES + 1U))) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, nf, table, n, &T_PAGE_OPS_NONE)
              == T_PAGE_OK) ? T_TRUE : T_FALSE);
    epoch0 = t_page_epoch(&sp);
    for (i = 0U; i < (t_u32)PROOF_PAGES; ++i) {
        model[i] = 0U;
    }
    for (k = 0U; k < (t_u32)PROOF_STEPS; ++k) {
        t_u32 page = t_nondet_u32();
        t_u32 frame = (t_u32)0xFFFFFFFFUL;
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
        t_assert(spec_same(t_page_epoch(&sp), epoch0));
        /* Only a successful pin moves the counter and the statistics. */
        t_assert(((sp.tick.lo == model_tick) && (sp.tick.hi == 0U)
                  && ((sp.stats.hits + sp.stats.misses) == model_tick)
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

/* Init arguments: every refusal changes nothing; NEEDS_BACKEND exactly when pages exceed frames. */
static void prove_args(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_u32 nf = t_nondet_u32();
    t_u32 np = t_nondet_u32();
    t_page_status_t st;
    t_page_stats_t s;
    t_page_count_t none;
    t_u32 frame = (t_u32)0xFFFFFFFFUL;

    /* The table has two entries; any frame count, up to two pages. */
    t_assume((np <= 2U) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE)
              == T_PAGE_OK) ? T_TRUE : T_FALSE);
    /* PIN_LIMIT at T_PAGE_PIN_MAX pins changes nothing. */
    t_assert((t_page_pin(&sp, 1U, T_TRUE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    table[1].pins = (t_u32)T_PAGE_PIN_MAX;
    frame = (t_u32)0xFFFFFFFFUL;
    t_assert((t_page_pin(&sp, 1U, T_FALSE, &frame) == T_PAGE_PIN_LIMIT) ? T_TRUE : T_FALSE);
    t_assert(((frame == 0xFFFFFFFFUL) && (table[1].pins == (t_u32)T_PAGE_PIN_MAX)
              && (sp.tick.lo == 1U) && (sp.stats.hits == 0U)) ? T_TRUE : T_FALSE);
    table[1].pins = 1U;
    sp.epoch.hi = 5U;
    sp.epoch.lo = 6U;
    st = t_page_space_init(&sp, nf, table, np, &T_PAGE_OPS_NONE);
    if ((nf == 0U) || (np == 0U)) {
        t_assert((st == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    } else if (np > nf) {
        t_assert((st == T_PAGE_NEEDS_BACKEND) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_PAGE_OK) ? T_TRUE : T_FALSE);
    }
    if (st != T_PAGE_OK) {
        t_assert(((sp.epoch.hi == 5U) && (sp.epoch.lo == 6U) && (sp.n_pages == 2U)
                  && (sp.n_frames == 2U)) ? T_TRUE : T_FALSE);
        t_assert(((sp.n_used == 1U) && (sp.tick.hi == 0U) && (sp.tick.lo == 1U)
                  && (sp.stats.misses == 1U)) ? T_TRUE : T_FALSE);
        t_assert(((table[1].flags == 6U) && (table[1].pins == 1U) && (table[1].frame == 0U))
                 ? T_TRUE : T_FALSE);
    } else {
        t_assert(((sp.epoch.hi == 0U) && (sp.epoch.lo == 0U) && (sp.n_pages == np)
                  && (sp.n_frames == nf)) ? T_TRUE : T_FALSE);
        t_assert(((sp.tick.hi == 0U) && (sp.tick.lo == 0U)) ? T_TRUE : T_FALSE);
    }
    t_assert((t_page_space_init(NULL, 2U, table, 2U, &T_PAGE_OPS_NONE)
              == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, 2U, NULL, 2U, &T_PAGE_OPS_NONE)
              == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_space_init(&sp, 2U, table, 2U, NULL) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_stats(&sp, NULL) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_stats(NULL, &s) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_page_epoch_bump(NULL) == T_PAGE_ERR_ARG) ? T_TRUE : T_FALSE);
    none = t_page_epoch(NULL);
    t_assert(((none.hi == 0U) && (none.lo == 0U)) ? T_TRUE : T_FALSE);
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
        t_assert(((f == 99U) && (sp.tick.hi == 0U) && (sp.tick.lo == 1U)) ? T_TRUE : T_FALSE);
        t_assert(((table[0].flags == 6U) && (table[1].flags == 0U)) ? T_TRUE : T_FALSE);
        t_assert(((sp.stats.misses == 1U) && (sp.stats.evictions == 0U)) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_pin_unpin();
    prove_args();
    prove_fault();
    return 0;
}
