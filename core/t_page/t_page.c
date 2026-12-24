/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"

/*
 * Resident paged-storage core (CP 7.4); the contract is in t_page.h. With
 * T_PAGE_OPS_NONE every page that is not ABSENT owns one of the frames
 * 0 .. n_used-1, n_used <= n_pages <= n_frames, and frames are handed out
 * in order, so no two pages ever share a frame and a free frame always
 * exists for a miss. No counter wraps: the statistics stop at 0xFFFFFFFF,
 * tick stops and the epoch refuses to advance when both words are
 * 0xFFFFFFFF, and a pin count stops at T_PAGE_PIN_MAX. No pointer is
 * formed except &table[page] with page < n_pages.
 */

/* The resident-only backend: no load, no store. */
const t_page_ops_t T_PAGE_OPS_NONE = { NULL, NULL };

/* Largest t_u32, where the statistics and each word of a count stop. */
static const t_u32 page_u32_max = (t_u32)0xFFFFFFFFUL;

/* The state bits of an entry (ABSENT, RESIDENT, DIRTY, or 3 when corrupt). */
static t_u32 page_state(const t_page_entry_t *e)
{
    return t_bits_get_u32(e->flags, (t_u32)T_PAGE_STATE_LSB, (t_u32)T_PAGE_STATE_WIDTH);
}

/* The reference bit of an entry (0 or 1). */
static t_u32 page_ref(const t_page_entry_t *e)
{
    return t_bits_get_u32(e->flags, (t_u32)T_PAGE_REF_BIT, 1U);
}

/* T_TRUE when the entry is RESIDENT or DIRTY. */
static t_bool page_in_frame(const t_page_entry_t *e)
{
    t_u32 s = page_state(e);
    t_bool in = T_FALSE;

    if ((s == (t_u32)T_PAGE_RESIDENT) || (s == (t_u32)T_PAGE_DIRTY)) {
        in = T_TRUE;
    }
    return in;
}

/* v + 1, or v when v is already 0xFFFFFFFF. */
static t_u32 page_sat_inc(t_u32 v)
{
    t_u32 r = v;

    if (v < page_u32_max) {
        r = v + 1U;
    }
    return r;
}

/* T_TRUE when c is the last count: both words are 0xFFFFFFFF. */
static t_bool count_last(t_page_count_t c)
{
    return ((c.hi == page_u32_max) && (c.lo == page_u32_max)) ? T_TRUE : T_FALSE;
}

/* c + 1, carrying from lo into hi; c when it is already the last count. */
static t_page_count_t count_inc(t_page_count_t c)
{
    t_page_count_t r = c;

    if (c.lo < page_u32_max) {
        r.lo = c.lo + 1U;
    } else if (c.hi < page_u32_max) {
        r.hi = c.hi + 1U;
        r.lo = 0U;
    } else {
        t_assert(count_last(c));
    }
    return r;
}

/* T_TRUE when a and b are the same count. */
static t_bool count_equal(t_page_count_t a, t_page_count_t b)
{
    return ((a.hi == b.hi) && (a.lo == b.lo)) ? T_TRUE : T_FALSE;
}

/* T_TRUE when a is the smaller count: the high words decide first. */
static t_bool count_less(t_page_count_t a, t_page_count_t b)
{
    return ((a.hi < b.hi) || ((a.hi == b.hi) && (a.lo < b.lo))) ? T_TRUE : T_FALSE;
}

/*
 * T_TRUE when ops names no operation: the resident-only backend of a space.
 * Its content decides, not its address: a program with two exported slices
 * holds two copies of T_PAGE_OPS_NONE, and the slice that uses a space need
 * not be the one that set it up. Init takes only its own copy.
 */
static t_bool ops_none(const t_page_ops_t *ops)
{
    t_assert((ops != NULL) ? T_TRUE : T_FALSE);
    return ((ops->load == NULL) && (ops->store == NULL)) ? T_TRUE : T_FALSE;
}

/* T_TRUE when sp is an initialised space whose counts are consistent. */
static t_bool space_valid(const t_page_space_t *sp)
{
    t_bool ok = T_FALSE;

    if ((sp != NULL) && (sp->table != NULL) && (sp->ops != NULL)) {
        if ((sp->n_frames > 0U) && (sp->n_pages >= 1U)
            && (sp->n_used <= sp->n_pages) && (sp->n_used <= sp->n_frames)
            && ((sp->n_pages <= sp->n_frames) || (ops_none(sp->ops) == T_FALSE))
            && ((sp->flags == 0U) || (ops_none(sp->ops) == T_TRUE))) {
            t_assert((sp->n_frames > 0U) ? T_TRUE : T_FALSE);
            ok = T_TRUE;
        }
    }
    return ok;
}

t_page_status_t t_page_space_init(t_page_space_t *sp, t_u32 n_frames, t_page_entry_t *table,
                                  t_u32 n_pages, const t_page_ops_t *ops)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if ((sp != NULL) && (table != NULL) && (ops != NULL) && (n_pages >= 1U)
        && (n_frames >= 1U)) {
        if ((ops != &T_PAGE_OPS_NONE) && ((ops->load == NULL) || (ops->store == NULL))) {
            st = ((ops->load == NULL) && (ops->store == NULL)) ? T_PAGE_NO_CODEC : T_PAGE_ERR_ARG;
        } else if ((n_pages > n_frames) && (ops == &T_PAGE_OPS_NONE)) {
            st = T_PAGE_NEEDS_BACKEND;
        } else {
            t_u32 i;

            for (i = 0U; i < n_pages; ++i) {
                table[i].flags = 0U;
                table[i].frame = 0U;
                table[i].pins = 0U;
                table[i].access.hi = 0U;
                table[i].access.lo = 0U;
            }
            sp->flags = 0U;
            sp->secret = NULL;
            sp->words = 0U;
            sp->table = table;
            sp->ops = ops;
            sp->n_pages = n_pages;
            sp->n_frames = n_frames;
            sp->n_used = 0U;
            sp->tick.hi = 0U;
            sp->tick.lo = 0U;
            sp->epoch.hi = 0U;
            sp->epoch.lo = 0U;
            sp->stats.hits = 0U;
            sp->stats.misses = 0U;
            sp->stats.evictions = 0U;
            t_assert(space_valid(sp));
            st = T_PAGE_OK;
        }
    }
    return st;
}

t_u32 t_page_pages(const t_page_space_t *sp)
{
    return (space_valid(sp) == T_TRUE) ? sp->n_pages : 0U;
}

t_page_status_t t_page_secret_init(t_page_space_t *sp, t_u32 frames, t_page_entry_t *table,
                                   const t_page_ops_t *ops, t_u32 *data,
                                   t_u32 words)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if ((ops != NULL) && (ops != &T_PAGE_OPS_NONE)) {
        st = T_PAGE_SECRET_NO_SPILL;
    } else if ((data != NULL) && (words >= frames)) {
        st = t_page_space_init(sp, frames, table, frames, ops);
        if (st == T_PAGE_OK) {
            t_assert((sp->n_pages == frames) ? T_TRUE : T_FALSE);
            sp->flags = (t_u32)T_PAGE_SECRET;
            sp->secret = data;
            sp->words = words;
        }
    } else {
        st = T_PAGE_ERR_ARG;
    }
    return st;
}

/* Commit the second chance sweep only after both transfers succeeded. */
static void page_evict(t_page_space_t *sp, t_u32 v)
{
    t_assert((sp->table[v].pins == 0U) ? T_TRUE : T_FALSE);
    if (page_ref(&sp->table[v]) != 0U) {
        t_u32 i;

        for (i = 0U; i < sp->n_pages; ++i) {
            sp->table[i].flags = page_state(&sp->table[i]);
        }
    }
    sp->table[v].flags = 0U;
    sp->stats.evictions = page_sat_inc(sp->stats.evictions);
}

static t_page_status_t page_fetch(t_page_space_t *sp, t_u32 page)
{
    t_page_status_t st = T_PAGE_OK;
    t_u32 v = 0U;
    t_u32 f = sp->n_used;

    if (f >= sp->n_frames) {
        if (t_page_pick_victim(sp->table, sp->n_pages, &v) != T_PAGE_OK) {
            st = T_PAGE_NO_VICTIM;
        } else {
            f = sp->table[v].frame;
            if (page_state(&sp->table[v]) == (t_u32)T_PAGE_DIRTY) {
                st = sp->ops->store(v, f);
                if (st != T_PAGE_OK) {
                    st = T_PAGE_BACKEND_FAULT;
                }
            }
        }
    }
    if ((st == T_PAGE_OK) && (ops_none(sp->ops) == T_FALSE)) {
        if (sp->ops->load(page, f) != T_PAGE_OK) {
            st = T_PAGE_BACKEND_FAULT;
        }
    }
    if (st == T_PAGE_OK) {
        t_assert((f < sp->n_frames) ? T_TRUE : T_FALSE);
        if (sp->n_used == sp->n_frames) {
            page_evict(sp, v);
        } else {
            sp->n_used += 1U;
        }
        sp->table[page].frame = f;
        sp->stats.misses = page_sat_inc(sp->stats.misses);
    }
    return st;
}

t_page_status_t t_page_pin(t_page_space_t *sp, t_u32 page, t_bool for_write, t_u32 *frame)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if ((space_valid(sp) == T_TRUE) && (frame != NULL)) {
        if (page >= sp->n_pages) {
            st = T_PAGE_BAD_PAGE;
        } else if (sp->table[page].pins >= (t_u32)T_PAGE_PIN_MAX) {
            st = T_PAGE_PIN_LIMIT;
        } else if ((page_in_frame(&sp->table[page]) == T_FALSE) && (sp->n_used >= sp->n_pages)) {
            /* A miss while every page holds a frame: only possible after the
             * table was written behind the space's back. */
            st = T_PAGE_ERR_ARG;
        } else {
            t_page_entry_t *e = &sp->table[page];
            t_u32 s;

            if (page_in_frame(e) == T_TRUE) {
                sp->stats.hits = page_sat_inc(sp->stats.hits);
                st = T_PAGE_OK;
                s = page_state(e);
            } else {
                st = page_fetch(sp, page);
                s = (t_u32)T_PAGE_RESIDENT;
            }
            if (st == T_PAGE_OK) {
                if (for_write == T_TRUE) {
                    s = (t_u32)T_PAGE_DIRTY;
                }
                e->flags = t_bits_set_u32(0U, (t_u32)T_PAGE_STATE_LSB,
                                           (t_u32)T_PAGE_STATE_WIDTH, s);
                e->flags = t_bits_set_u32(e->flags, (t_u32)T_PAGE_REF_BIT, 1U, 1U);
                t_assert((e->pins < (t_u32)T_PAGE_PIN_MAX) ? T_TRUE : T_FALSE);
                e->pins = e->pins + 1U;
                e->access = sp->tick;
                sp->tick = count_inc(sp->tick);
                *frame = e->frame;
            }
        }
    }
    return st;
}

t_page_status_t t_page_unpin(t_page_space_t *sp, t_u32 page)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if (space_valid(sp) == T_TRUE) {
        if (page >= sp->n_pages) {
            st = T_PAGE_BAD_PAGE;
        } else if (sp->table[page].pins == 0U) {
            st = T_PAGE_NOT_PINNED;
        } else {
            t_assert((sp->table[page].pins >= 1U) ? T_TRUE : T_FALSE);
            sp->table[page].pins = sp->table[page].pins - 1U;
            st = T_PAGE_OK;
        }
    }
    return st;
}

t_page_count_t t_page_epoch(const t_page_space_t *sp)
{
    t_page_count_t e = { 0U, 0U };

    if (space_valid(sp) == T_TRUE) {
        e = sp->epoch;
    }
    return e;
}

t_page_status_t t_page_epoch_bump(t_page_space_t *sp)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if (space_valid(sp) == T_TRUE) {
        if (count_last(sp->epoch) == T_TRUE) {
            st = T_PAGE_EPOCH_LIMIT;
        } else {
            t_page_count_t next = count_inc(sp->epoch);

            t_assert(count_less(sp->epoch, next));
            sp->epoch = next;
            st = T_PAGE_OK;
        }
    }
    return st;
}

t_page_status_t t_page_check_epoch(const t_page_space_t *sp, t_page_count_t epoch)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if (space_valid(sp) == T_TRUE) {
        st = (count_equal(sp->epoch, epoch) == T_TRUE) ? T_PAGE_OK : T_PAGE_ITER_INVALIDATED;
    }
    return st;
}

t_page_status_t t_page_stats(const t_page_space_t *sp, t_page_stats_t *st)
{
    t_page_status_t r = T_PAGE_ERR_ARG;

    if ((space_valid(sp) == T_TRUE) && (st != NULL)) {
        st->hits = sp->stats.hits;
        st->misses = sp->stats.misses;
        st->evictions = sp->stats.evictions;
        r = T_PAGE_OK;
    }
    return r;
}

/*
 * T_TRUE when candidate a goes before candidate b in eviction order:
 * reference bit clear first, then the older access stamp. Equal keys are
 * not "before", so the scan keeps the lower index (it runs upwards).
 */
static t_bool page_before(const t_page_entry_t *a, const t_page_entry_t *b)
{
    t_u32 ra = page_ref(a);
    t_u32 rb = page_ref(b);
    t_bool before = T_FALSE;

    t_assert(((ra <= 1U) && (rb <= 1U)) ? T_TRUE : T_FALSE);
    if (ra < rb) {
        before = T_TRUE;
    } else if ((ra == rb) && (count_less(a->access, b->access) == T_TRUE)) {
        before = T_TRUE;
    } else {
        before = T_FALSE;
    }
    return before;
}

t_page_status_t t_page_pick_victim(const t_page_entry_t *table, t_u32 n_pages, t_u32 *victim)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if ((table != NULL) && (victim != NULL) && (n_pages >= 1U)) {
        t_u32 best = 0U;
        t_bool found = T_FALSE;
        t_u32 i;

        for (i = 0U; i < n_pages; ++i) {
            const t_page_entry_t *e = &table[i];

            if ((page_in_frame(e) == T_TRUE) && (e->pins == 0U)) {
                if ((found == T_FALSE) || (page_before(e, &table[best]) == T_TRUE)) {
                    best = i;
                    found = T_TRUE;
                }
            }
        }
        if (found == T_TRUE) {
            t_assert((best < n_pages) ? T_TRUE : T_FALSE);
            *victim = best;
            st = T_PAGE_OK;
        } else {
            st = T_PAGE_PIN_LIMIT;
        }
    }
    return st;
}
