/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"

/*
 * Reference-model comparison harness for the resident page space (CP 7.4) and
 * the pure eviction rule (the rule the CP 7.18 spill driver will lean on).
 *
 * Part A (fzp_*) models the documented contract with its own pin counts, state
 * bits, frames, hit/miss counters, access stamp and epoch over 8 pages and 8
 * frames on T_PAGE_OPS_NONE. fzp_run_op applies one random operation to both
 * the real space and the model and compares status, returned frame, pin count,
 * state bits (t_bits_get_u32(flags, T_PAGE_STATE_LSB, T_PAGE_STATE_WIDTH)),
 * reference bit (t_bits_get_u32(flags, T_PAGE_REF_BIT, 1U)), access stamp,
 * statistics and epoch, plus the invariants that no two non-ABSENT pages share
 * a frame and that every frame is below n_used. The access counter and the
 * epoch start at 0, just below 2^32 or just below their last value, so that
 * the carry and the end are met too.
 *
 * Part B (fzv_*) is an eviction simulation over a harness-owned table of 8
 * pages and only 4 frames, written here rather than through t_page_space_*.
 * Each miss with every frame taken calls t_page_pick_victim and compares the
 * page it returns with an independently written model of the documented order
 * (reference bit clear first, then the older access stamp, then the lower page
 * index, compared with explicit branches so nothing is ever overflowed).
 *
 * No system call, no recursion, no wrapping arithmetic except t_wrap_*, no
 * function-like macro, constant loop bounds, static storage only.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_page_fuzz_model(t_u32 seed, t_u32 steps);
t_u32 t_page_fuzz_evictions(t_u32 seed, t_u32 steps, t_u32 *out, t_u32 cap);

/* Largest t_u32: the modelled statistics stop there, a count when both its words are there. */
static const t_u32 fzp_u32_max = (t_u32)0xFFFFFFFFUL;

/* Fixed sizes: part A has 8 pages and 8 frames, part B 8 pages and 4 frames. */
enum {
    FZP_PAGES = 8,
    FZP_FRAMES = 8,
    FZV_PAGES = 8,
    FZV_FRAMES = 4
};

/* Operation count of one modelled space operation (op_byte % FZP_OPS). */
enum {
    FZP_OPS = 7
};

/* The table the real page space writes in part A. */
static t_page_entry_t fzp_table[FZP_PAGES];

/* The table the harness itself writes in part B. */
static t_page_entry_t fzv_table[FZV_PAGES];

/* v + 1, or v when v is already 0xFFFFFFFF. */
static t_u32 fzp_sat_inc(t_u32 v)
{
    t_u32 r = v;

    if (v < fzp_u32_max) {
        r = v + 1U;
    }
    return r;
}

/* The model's own 64-bit step: the low word wraps into the high one; the last count stays. */
static t_page_count_t fzp_next(t_page_count_t c)
{
    t_page_count_t n = c;

    if ((c.hi & c.lo) != fzp_u32_max) {
        n.lo = t_wrap_add_u32(c.lo, 1U);
        n.hi = (n.lo == 0U) ? t_wrap_add_u32(c.hi, 1U) : c.hi;
    }
    return n;
}

/* T_TRUE when two counts are the same. */
static t_bool fzp_same(t_page_count_t a, t_page_count_t b)
{
    return (((a.hi ^ b.hi) | (a.lo ^ b.lo)) == 0U) ? T_TRUE : T_FALSE;
}

/* Where the counters start: 0, up to 31 below 2^32, or up to 31 below the last count. */
static t_page_count_t fzp_start(t_u32 pick)
{
    t_page_count_t c = { 0U, 0U };
    t_u32 kind = pick % 3U;

    if (kind != 0U) {
        c.lo = fzp_u32_max - ((pick >> 2) & 31U);
        c.hi = (kind == 2U) ? fzp_u32_max : 0U;
    }
    return c;
}

/*
 * The part A model: the real space, an independent per-page state, frame, pin
 * count, reference bit and access stamp, and the next frame, counters, tick,
 * epoch and the stored epoch a check_epoch call compares against.
 */
typedef struct fzp_s {
    t_page_space_t space;
    t_u32 n_pages;
    t_u32 n_frames;
    t_u32 state[FZP_PAGES];
    t_u32 frame[FZP_PAGES];
    t_u32 pins[FZP_PAGES];
    t_u32 ref[FZP_PAGES];
    t_page_count_t access[FZP_PAGES];
    t_u32 next_frame;
    t_u32 hits;
    t_u32 misses;
    t_page_count_t tick;
    t_page_count_t epoch;
    t_page_count_t old_epoch;
} fzp_t;

/*
 * Start over: a fresh space over fzp_table with n_pages .. n_frames frames,
 * whose counters (test-only reach) start where fzp_start(pick) says.
 */
static void fzp_init(fzp_t *m, t_u32 n_pages, t_u32 n_frames, t_u32 pick)
{
    static const t_page_count_t none = { 0U, 0U };
    t_page_status_t st;
    t_u32 i;

    st = t_page_space_init(&m->space, n_frames, fzp_table, n_pages, &T_PAGE_OPS_NONE);
    t_assert((st == T_PAGE_OK) ? T_TRUE : T_FALSE);
    m->n_pages = n_pages;
    m->n_frames = n_frames;
    m->next_frame = 0U;
    m->hits = 0U;
    m->misses = 0U;
    m->tick = fzp_start(pick);
    m->epoch = m->tick;
    m->old_epoch = m->tick;
    m->space.tick = m->tick;
    m->space.epoch = m->tick;
    for (i = 0U; i < (t_u32)FZP_PAGES; ++i) {
        m->state[i] = (t_u32)T_PAGE_ABSENT;
        m->frame[i] = 0U;
        m->pins[i] = 0U;
        m->ref[i] = 0U;
        m->access[i] = none;
    }
}

/*
 * Compare the whole visible state of the real space with the model: per page
 * the state bits, reference bit, pin count, frame and access stamp, then
 * n_used, the frame bounds, the no-shared-frame rule, the statistics and the
 * epoch. Returns the mismatch count.
 */
static t_u32 fzp_check(const fzp_t *m)
{
    t_u32 bad = 0U;
    t_u32 used;
    t_u32 i;
    t_u32 j;
    t_u32 s;
    t_u32 r;
    t_page_stats_t st;

    st.hits = 0U;
    st.misses = 0U;
    st.evictions = 0U;
    used = m->space.n_used;
    if (used != m->next_frame) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (used > m->n_pages) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (fzp_same(m->space.tick, m->tick) == T_FALSE) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    for (i = 0U; i < (t_u32)FZP_PAGES; ++i) {
        s = t_bits_get_u32(fzp_table[i].flags, (t_u32)T_PAGE_STATE_LSB, (t_u32)T_PAGE_STATE_WIDTH);
        r = t_bits_get_u32(fzp_table[i].flags, (t_u32)T_PAGE_REF_BIT, 1U);
        if (i < m->n_pages) {
            if (s != m->state[i]) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (r != m->ref[i]) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (fzp_table[i].pins != m->pins[i]) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (fzp_same(fzp_table[i].access, m->access[i]) == T_FALSE) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (s != (t_u32)T_PAGE_ABSENT) {
                /* The frame index is meaningful only while the page is placed. */
                if (fzp_table[i].frame != m->frame[i]) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
                if (fzp_table[i].frame >= used) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
            }
        }
    }
    /* No two placed pages may ever name the same frame. */
    for (i = 0U; i < (t_u32)FZP_PAGES; ++i) {
        for (j = 0U; j < (t_u32)FZP_PAGES; ++j) {
            if ((j > i) && (i < m->n_pages) && (j < m->n_pages) &&
                (m->state[i] != (t_u32)T_PAGE_ABSENT) &&
                (m->state[j] != (t_u32)T_PAGE_ABSENT)) {
                if (fzp_table[i].frame == fzp_table[j].frame) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
            }
        }
    }
    if (t_page_stats(&m->space, &st) != T_PAGE_OK) {
        bad = t_wrap_add_u32(bad, 1U);
    } else {
        if (st.hits != m->hits) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (st.misses != m->misses) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (st.evictions != 0U) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    }
    if (fzp_same(t_page_epoch(&m->space), m->epoch) == T_FALSE) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/*
 * Run one operation (op_byte % FZP_OPS: pin read, pin write, unpin, epoch
 * bump, check_epoch with the stored epoch, stats, a bad page index >= 8) on
 * both the real space and the model, then compare the whole visible state.
 * Returns the mismatch count.
 */
static t_u32 fzp_run_op(fzp_t *m, t_u32 op_byte, t_u32 arg)
{
    t_u32 op = op_byte % (t_u32)FZP_OPS;
    t_u32 page = arg % (t_u32)FZP_PAGES;
    t_u32 bad = 0U;
    t_u32 want_frame = 0U;
    t_u32 got_frame = 0U;
    t_bool for_write = T_FALSE;
    t_page_status_t want = T_PAGE_OK;
    t_page_status_t got = T_PAGE_OK;
    t_page_stats_t st;

    st.hits = 0U;
    st.misses = 0U;
    st.evictions = 0U;
    if ((op == 0U) || (op == 1U)) {
        for_write = (op == 1U) ? T_TRUE : T_FALSE;
        if (page >= m->n_pages) {
            want = T_PAGE_BAD_PAGE;
        } else if (m->pins[page] >= (t_u32)T_PAGE_PIN_MAX) {
            want = T_PAGE_PIN_LIMIT;
        } else {
            /*
             * A miss always finds a frame with T_PAGE_OPS_NONE (a page is
             * ABSENT only while fewer than n_pages <= n_frames are used), so
             * the documented ERR_ARG case is unreachable here.
             */
            want = T_PAGE_OK;
            if (m->state[page] == (t_u32)T_PAGE_ABSENT) {
                want_frame = m->next_frame;
            } else {
                want_frame = m->frame[page];
            }
        }
        got = t_page_pin(&m->space, page, for_write, &got_frame);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_PAGE_OK) && (got == T_PAGE_OK)) {
            if (got_frame != want_frame) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (got_frame >= m->space.n_used) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (m->state[page] == (t_u32)T_PAGE_ABSENT) {
                m->frame[page] = m->next_frame;
                m->next_frame = m->next_frame + 1U;
                m->state[page] = (t_u32)T_PAGE_RESIDENT;
                m->misses = fzp_sat_inc(m->misses);
            } else {
                m->hits = fzp_sat_inc(m->hits);
            }
            if (for_write == T_TRUE) {
                m->state[page] = (t_u32)T_PAGE_DIRTY;
            }
            m->ref[page] = 1U;
            m->pins[page] = m->pins[page] + 1U;
            m->access[page] = m->tick;
            m->tick = fzp_next(m->tick);
        }
    } else if (op == 2U) {
        if (page >= m->n_pages) {
            want = T_PAGE_BAD_PAGE;
        } else if (m->pins[page] == 0U) {
            want = T_PAGE_NOT_PINNED;
        } else {
            want = T_PAGE_OK;
        }
        got = t_page_unpin(&m->space, page);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_PAGE_OK) && (got == T_PAGE_OK)) {
            m->pins[page] = m->pins[page] - 1U;
        }
    } else if (op == 3U) {
        /* Remember the epoch an iterator would hold, then bump. */
        m->old_epoch = m->epoch;
        want = ((m->epoch.hi & m->epoch.lo) == fzp_u32_max) ? T_PAGE_EPOCH_LIMIT : T_PAGE_OK;
        got = t_page_epoch_bump(&m->space);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_PAGE_OK) && (got == T_PAGE_OK)) {
            m->epoch = fzp_next(m->epoch);
        }
    } else if (op == 4U) {
        /* Half the time re-store the current epoch, so both results occur. */
        if ((arg & 0x10U) != 0U) {
            m->old_epoch = m->epoch;
        }
        want = (fzp_same(m->old_epoch, m->epoch) == T_TRUE) ? T_PAGE_OK : T_PAGE_ITER_INVALIDATED;
        got = t_page_check_epoch(&m->space, m->old_epoch);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    } else if (op == 5U) {
        want = T_PAGE_OK;
        got = t_page_stats(&m->space, &st);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        } else {
            if (st.hits != m->hits) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (st.misses != m->misses) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (st.evictions != 0U) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
    } else {
        /* A page index at or above FZP_PAGES is BAD_PAGE for pin and unpin. */
        page = (t_u32)FZP_PAGES + (arg % 4U);
        want = T_PAGE_BAD_PAGE;
        got = t_page_pin(&m->space, page, T_FALSE, &got_frame);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        got = t_page_unpin(&m->space, page);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    }
    bad = t_wrap_add_u32(bad, fzp_check(m));
    return bad;
}

/*
 * The part B model: a harness-owned table of 8 pages over only 4 frames, with
 * the state, frame, pin count, reference bit and access stamp of every page,
 * the number of frames in use, the logical access counter, the number of
 * pinned pages (never more than 2) and the eviction count. The counter starts
 * at start, so a run can cross 2^32.
 */
typedef struct fzv_s {
    t_u32 state[FZV_PAGES];
    t_u32 frame[FZV_PAGES];
    t_u32 pins[FZV_PAGES];
    t_u32 ref[FZV_PAGES];
    t_page_count_t access[FZV_PAGES];
    t_u32 n_used;
    t_page_count_t tick;
    t_u32 n_pinned;
    t_u32 evictions;
} fzv_t;

/* Start over: eight ABSENT pages, no frames handed out, counters at 0. */
static void fzv_init(fzv_t *m, t_page_count_t start)
{
    static const t_page_count_t none = { 0U, 0U };
    t_u32 i;

    m->n_used = 0U;
    m->tick = start;
    m->n_pinned = 0U;
    m->evictions = 0U;
    for (i = 0U; i < (t_u32)FZV_PAGES; ++i) {
        m->state[i] = (t_u32)T_PAGE_ABSENT;
        m->frame[i] = 0U;
        m->pins[i] = 0U;
        m->ref[i] = 0U;
        m->access[i] = none;
        fzv_table[i].flags = 0U;
        fzv_table[i].frame = 0U;
        fzv_table[i].pins = 0U;
        fzv_table[i].access = none;
    }
}

/* Write the harness model into the table t_page_pick_victim reads. */
static void fzv_sync(const fzv_t *m)
{
    t_u32 i;
    t_u32 f;

    for (i = 0U; i < (t_u32)FZV_PAGES; ++i) {
        f = t_bits_set_u32(0U, (t_u32)T_PAGE_STATE_LSB, (t_u32)T_PAGE_STATE_WIDTH, m->state[i]);
        f = t_bits_set_u32(f, (t_u32)T_PAGE_REF_BIT, 1U, m->ref[i]);
        fzv_table[i].flags = f;
        fzv_table[i].frame = m->frame[i];
        fzv_table[i].pins = m->pins[i];
        fzv_table[i].access = m->access[i];
    }
}

/*
 * T_TRUE when candidate a (reference ra, access aa, index ia) goes before
 * candidate b in eviction order: clear reference bit first, then the older
 * access stamp, then the lower page index. Written with explicit branches so
 * the comparison never forms a scaled key and never overflows.
 */
static t_bool fzv_before(t_u32 ra, t_page_count_t aa, t_u32 ia, t_u32 rb, t_page_count_t ab, t_u32 ib)
{
    t_bool before = T_FALSE;

    if (ra < rb) {
        before = T_TRUE;
    } else if (ra > rb) {
        before = T_FALSE;
    } else if (aa.hi != ab.hi) {
        before = (aa.hi < ab.hi) ? T_TRUE : T_FALSE;
    } else if (aa.lo != ab.lo) {
        before = (aa.lo < ab.lo) ? T_TRUE : T_FALSE;
    } else if (ia < ib) {
        before = T_TRUE;
    } else {
        before = T_FALSE;
    }
    return before;
}

/*
 * One step of the eviction simulation (r is an LCG word: only its high
 * bits are used, the low bits of an LCG modulo 2^32 have short periods). The harness itself writes the table,
 * touches one random page, hands out a free frame on a miss, and on a miss
 * with all four frames taken asks t_page_pick_victim and compares its answer
 * with the model victim. The victim page is written to out[0 .. cap-1] (and
 * then dropped) on every eviction. Returns the mismatch count.
 */
static t_u32 fzv_step(fzv_t *m, t_u32 r, t_u32 *out, t_u32 cap)
{
    t_u32 bad = 0U;
    t_u32 p;
    t_u32 q;
    t_u32 i;
    t_u32 mv = 0U;
    t_u32 got_victim = 0U;
    t_u32 old_frame = 0U;
    t_bool found = T_FALSE;
    t_page_status_t st;

    /* Release one random pin so pages do not stay pinned forever. */
    if ((((r >> 24) & 1U) != 0U) && (m->n_pinned > 0U)) {
        q = (r >> 26) % (t_u32)FZV_PAGES;
        if (m->pins[q] > 0U) {
            m->pins[q] = m->pins[q] - 1U;
            m->n_pinned = m->n_pinned - 1U;
        }
    }

    /* Touch one random page; the logical counter counts accesses. */
    p = (r >> 16) % (t_u32)FZV_PAGES;
    m->tick = fzp_next(m->tick);
    if (m->state[p] != (t_u32)T_PAGE_ABSENT) {
        m->ref[p] = 1U;
        m->access[p] = m->tick;
    } else if (m->n_used < (t_u32)FZV_FRAMES) {
        m->frame[p] = m->n_used;
        m->n_used = m->n_used + 1U;
        m->state[p] = (t_u32)T_PAGE_RESIDENT;
        m->ref[p] = 1U;
        m->access[p] = m->tick;
    } else {
        /* A miss with every frame taken: choose a victim, never a pinned page. */
        fzv_sync(m);
        got_victim = 0U;
        st = t_page_pick_victim(fzv_table, (t_u32)FZV_PAGES, &got_victim);
        found = T_FALSE;
        mv = 0U;
        for (i = 0U; i < (t_u32)FZV_PAGES; ++i) {
            if ((m->state[i] != (t_u32)T_PAGE_ABSENT) && (m->pins[i] == 0U)) {
                if ((found == T_FALSE) ||
                    (fzv_before(m->ref[i], m->access[i], i, m->ref[mv], m->access[mv], mv) == T_TRUE)) {
                    mv = i;
                    found = T_TRUE;
                }
            }
        }
        if (found == T_FALSE) {
            /* Every placed page is pinned: the access is skipped. */
            if (st != T_PAGE_PIN_LIMIT) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        } else if (st != T_PAGE_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        } else if (got_victim != mv) {
            bad = t_wrap_add_u32(bad, 1U);
        } else {
            /* Agreed: record the victim, then evict it and take its frame. */
            if ((out != NULL) && (m->evictions < cap)) {
                out[m->evictions] = got_victim;
            }
            m->evictions = m->evictions + 1U;
            old_frame = m->frame[got_victim];
            if (m->ref[got_victim] != 0U) {
                /* Every candidate was referenced: the clock sweep clears them all. */
                for (i = 0U; i < (t_u32)FZV_PAGES; ++i) {
                    m->ref[i] = 0U;
                }
            }
            m->state[got_victim] = (t_u32)T_PAGE_ABSENT;
            m->frame[got_victim] = 0U;
            m->pins[got_victim] = 0U;
            m->ref[got_victim] = 0U;
            m->access[got_victim].hi = 0U;
            m->access[got_victim].lo = 0U;
            m->state[p] = (t_u32)T_PAGE_RESIDENT;
            m->frame[p] = old_frame;
            m->ref[p] = 1U;
            m->access[p] = m->tick;
        }
    }

    /* Pin the touched page sometimes, so at most 2 pages stay pinned. */
    if ((m->state[p] != (t_u32)T_PAGE_ABSENT) && (m->pins[p] == 0U) &&
        (m->n_pinned < 2U) && (((r >> 25) & 1U) != 0U)) {
        m->pins[p] = 1U;
        m->n_pinned = m->n_pinned + 1U;
    }

    t_assert((m->n_used <= (t_u32)FZV_FRAMES) ? T_TRUE : T_FALSE);
    t_assert((m->n_pinned <= 2U) ? T_TRUE : T_FALSE);
    return bad;
}

/*
 * Part C: one random table of 8 entries with states 0..3 (3 is corrupt and
 * never a candidate), random reference bits, pin counts 0..1 and access
 * stamps with both words in 0..1, so equal keys are common and the lowest-index tie rule is
 * exercised. t_page_pick_victim is compared with fzv_before over the same
 * entries. Returns the mismatch count.
 */
static t_u32 fzr_check(t_u32 seed)
{
    static t_page_entry_t t[FZV_PAGES];
    t_u32 x = seed;
    t_u32 i;
    t_u32 s;
    t_u32 mv = 0U;
    t_u32 got = 0U;
    t_bool found = T_FALSE;
    t_page_status_t st;
    t_u32 bad = 0U;

    for (i = 0U; i < (t_u32)FZV_PAGES; ++i) {
        x = t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
        s = (x >> 30) & 3U;
        t[i].flags = t_bits_set_u32(s, (t_u32)T_PAGE_REF_BIT, 1U, (x >> 29) & 1U);
        t[i].pins = ((x >> 25) % 4U == 0U) ? 1U : 0U;
        t[i].access.hi = (x >> 21) & 1U;
        t[i].access.lo = (x >> 20) & 1U;
        t[i].frame = i;
        if (((s == 1U) || (s == 2U)) && (t[i].pins == 0U)) {
            if ((found == T_FALSE) ||
                (fzv_before((x >> 29) & 1U, t[i].access, i,
                            t_bits_get_u32(t[mv].flags, (t_u32)T_PAGE_REF_BIT, 1U), t[mv].access, mv)
                 == T_TRUE)) {
                mv = i;
                found = T_TRUE;
            }
        }
    }
    st = t_page_pick_victim(t, (t_u32)FZV_PAGES, &got);
    if (found == T_FALSE) {
        bad = (st == T_PAGE_PIN_LIMIT) ? 0U : 1U;
    } else {
        bad = ((st == T_PAGE_OK) && (got == mv)) ? 0U : 1U;
    }
    return bad;
}

/*
 * Drive part B for `steps` steps from the LCG seeded with `seed`. Every victim
 * page goes to out[0 .. cap-1] (writing stops at cap) and the eviction count is
 * returned; any disagreement with the model victim returns 0xFFFFFFFFUL.
 */
t_u32 t_page_fuzz_evictions(t_u32 seed, t_u32 steps, t_u32 *out, t_u32 cap)
{
    static const t_page_count_t none = { 0U, 0U };
    fzv_t m;
    t_u32 x = seed;
    t_u32 i;
    t_u32 bad = 0U;

    fzv_init(&m, none);
    for (i = 0U; i < steps; ++i) {
        x = t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
        bad = t_wrap_add_u32(bad, fzv_step(&m, x, out, cap));
    }
    return (bad != 0U) ? fzp_u32_max : m.evictions;
}

/*
 * Drive `steps` modelled operations from the LCG seeded with `seed`: part A
 * and part B interleaved with one part C random-table check per step, part
 * A re-initialised every 64 steps with a random page and frame count, part B
 * every 4096, each with its counters at a new start.
 * Returns the total mismatch count.
 */
t_u32 t_page_fuzz_model(t_u32 seed, t_u32 steps)
{
    fzp_t a;
    fzv_t b;
    t_u32 x = seed;
    t_u32 i;
    t_u32 bad = 0U;
    t_u32 n_pages;
    t_u32 n_frames;

    n_pages = (t_u32)FZP_PAGES;
    n_frames = (t_u32)FZP_FRAMES;
    fzp_init(&a, n_pages, n_frames, 0U);
    fzv_init(&b, fzp_start(seed));
    for (i = 0U; i < steps; ++i) {
        x = t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
        if ((i % 64U) == 0U) {
            n_pages = 1U + ((x >> 8) % (t_u32)FZP_PAGES);
            n_frames = n_pages + ((x >> 16) % (((t_u32)FZP_PAGES + 1U) - n_pages));
            fzp_init(&a, n_pages, n_frames, x >> 4);
            if ((i % 4096U) == 0U) {
                fzv_init(&b, fzp_start(x >> 9));
            }
        }
        bad = t_wrap_add_u32(bad, fzp_run_op(&a, (x >> 24) & 0xFFU, (x >> 8) & 0xFFFFU));
        bad = t_wrap_add_u32(bad, fzv_step(&b, x, NULL, 0U));
        bad = t_wrap_add_u32(bad, fzr_check(x));
    }
    return bad;
}

/*
 * The first byte picks where the counters start, then two bytes are one
 * operation (op, arg); no mismatch may ever occur.
 */
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    fzp_t a;
    t_u32 i = 1U;
    t_u32 op;
    t_u32 arg;
    t_u32 bad = 0U;

    fzp_init(&a, (t_u32)FZP_PAGES, (t_u32)FZP_FRAMES, (size > 0U) ? (t_u32)data[0] : 0U);
    while ((i < size) && (i < 8192U)) {
        op = (t_u32)data[i];
        arg = 0U;
        if ((i + 1U) < size) {
            arg = (t_u32)data[i + 1U];
        }
        bad = t_wrap_add_u32(bad, fzp_run_op(&a, op, arg));
        i = i + 2U;
    }
    t_assert((bad == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
