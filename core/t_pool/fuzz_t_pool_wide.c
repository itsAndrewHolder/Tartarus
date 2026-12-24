/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool_wide.h"
#include "t_arch_mock.c"

/*
 * Reference-model comparison harness for t_pool_wide_wide, the pool with handles
 * of two words (CP 9.13k). The model and its operations are those of
 * fuzz_t_pool.c (per slot a live bit, the generation, the record and the
 * free-list link, and a ring of the last eight handles), with these
 * differences:
 *   - a handle is a slot and a 32-bit generation, and one pick in four is
 *     near a real one: the same slot with a generation a power of two away,
 *     or the same generation with a slot a power of two away;
 *   - release compares the generation: STALE for every handle that names no
 *     live record, PAGE_FAULT for one that does while its page holds no pin.
 *     One operation holds a pin through one record while another handle is
 *     released: a stale one leaves the pin alone;
 *   - no handle is given out twice: the model keeps the last generation of
 *     each slot, and alloc must give a higher one. One operation in fourteen
 *     moves a free slot to generation 4,294,967,294 or just below a power of
 *     two on both sides, so within a run slots retire and generations carry;
 *   - every second start begins with the epoch and the access counter of the
 *     space just below 2^32, so runs cross it.
 * No system call, no libc, no recursion, no function-like macro, constant
 * loop bounds, static storage only, wrapping arithmetic only through
 * t_wrap_*; the LCG gives only its high bits, whose periods are long.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_pool_wide_fuzz_model(t_u32 seed, t_u32 steps);

/* The empty free list of the model. */
static const t_u32 fzp_nil = (t_u32)0xFFFFFFFFUL;

/* The last generation of a slot. */
static const t_u32 fzp_gen_max = (t_u32)0xFFFFFFFFUL;

/* Geometry of the pool under test and the operation count of one step. */
enum {
    FZP_PAGES = T_POOL_WIDE_PAGES,
    FZP_SLOTS = T_POOL_WIDE_PAGES * T_POOL_WIDE_PER_PAGE,
    FZP_RING = 8,
    FZP_OPS = 14
};

/*
 * The model: the real pool and its page space over the harness-owned table, the
 * per-slot live bit, generation, last generation given out, record and link, the LIFO free stack
 * head, the high mark and the live count, and the ring of old handles (slot
 * old_pos holds the newest, overwritten after eight allocations).
 */
typedef struct fzp_s {
    t_pool_wide_t pool;
    t_page_space_t space;
    t_page_entry_t table[FZP_PAGES];
    t_u32 gen[FZP_SLOTS];
    t_u32 last[FZP_SLOTS];
    t_u32 live[FZP_SLOTS];
    t_u32 rec[FZP_SLOTS];
    t_u32 next[FZP_SLOTS];
    t_u32 free_head;
    t_u32 high;
    t_u32 live_count;
    t_pool_wide_handle_t old[FZP_RING];
    t_u32 old_pos;
    t_u32 starts;
} fzp_t;

/* The handle the pool must return for slot with generation gen. */
static t_pool_wide_handle_t fzp_pack(t_u32 gen, t_u32 slot)
{
    t_pool_wide_handle_t h;

    h.slot = slot;
    h.gen = gen;
    return h;
}

/* T_TRUE when a and b are the same handle, both words. */
static t_bool fzp_same(t_pool_wide_handle_t a, t_pool_wide_handle_t b)
{
    return ((a.slot == b.slot) && (a.gen == b.gen)) ? T_TRUE : T_FALSE;
}

/*
 * T_TRUE when h must be STALE for the pool: generation 0, a slot at or above
 * the high mark, a slot that is not live, or a generation that has moved on.
 */
static t_bool fzp_stale(const fzp_t *m, t_pool_wide_handle_t h)
{
    t_bool stale = T_TRUE;
    t_u32 slot = t_pool_wide_handle_slot(h);
    t_u32 gen = t_pool_wide_handle_gen(h);

    if ((gen != 0U) && (slot < m->high) && (slot < (t_u32)FZP_SLOTS)) {
        if ((m->live[slot] == 1U) && (m->gen[slot] == gen)) {
            stale = T_FALSE;
        }
    }
    return stale;
}

/*
 * The status t_pool_wide_release must give h when no pin is outstanding:
 * STALE when it names no live record, PAGE_FAULT when it does.
 */
static t_pool_wide_status_t fzp_release_want(const fzp_t *m, t_pool_wide_handle_t h)
{
    return (fzp_stale(m, h) == T_TRUE) ? T_POOL_WIDE_STALE : T_POOL_WIDE_PAGE_FAULT;
}

/* Start over: a fresh space and a fresh empty pool, and a cleared model. */
static void fzp_init(fzp_t *m)
{
    t_page_status_t ps;
    t_pool_wide_status_t st;
    t_u32 i;

    ps = t_page_space_init(&m->space, (t_u32)FZP_PAGES, m->table, (t_u32)FZP_PAGES,
                           &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    m->starts = m->starts + 1U;
    if ((m->starts & 1U) == 0U) {
        /* Test-only reach: a space close to 2^32 changes and accesses. */
        m->space.epoch.lo = (t_u32)0xFFFFFFF0UL;
        m->space.tick.lo = (t_u32)0xFFFFFFC0UL;
    }
    st = t_pool_wide_init(&m->pool, &m->space);
    t_assert((st == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
    m->free_head = fzp_nil;
    m->high = 0U;
    m->live_count = 0U;
    m->old_pos = 0U;
    for (i = 0U; i < (t_u32)FZP_SLOTS; ++i) {
        m->gen[i] = 1U;
        m->last[i] = 0U;
        m->live[i] = 0U;
        m->rec[i] = 0U;
        m->next[i] = fzp_nil;
    }
    for (i = 0U; i < (t_u32)FZP_RING; ++i) {
        m->old[i] = fzp_pack(0U, 0U);
    }
}

/* Compare the pool's live count with the model's and the model with itself. */
static t_u32 fzp_check(const fzp_t *m)
{
    t_u32 bad = 0U;
    t_u32 n = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)FZP_SLOTS; ++i) {
        if (m->live[i] == 1U) {
            n = n + 1U;
        }
    }
    if (n != m->live_count) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (t_pool_wide_live_count(&m->pool) != m->live_count) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/*
 * One alloc on both sides: FULL when the free stack is empty and every slot has
 * been handed out, OK otherwise. On OK the handle must not be null, its
 * generation must be the model's and above every one the slot was given out
 * with, the slot must be the model's next slot (the high mark when the stack is
 * empty, else its top), and its record must start zeroed. Returns the mismatch count.
 */
static t_u32 fzp_op_alloc(fzp_t *m)
{
    t_u32 bad = 0U;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 want_slot;
    t_u32 out;
    t_bool fresh = (m->free_head == fzp_nil) ? T_TRUE : T_FALSE;
    t_pool_wide_status_t want = T_POOL_WIDE_OK;
    t_pool_wide_status_t got;

    if ((fresh == T_TRUE) && (m->high >= (t_u32)FZP_SLOTS)) {
        want = T_POOL_WIDE_FULL;
    }
    got = t_pool_wide_alloc(&m->pool, &h);
    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_POOL_WIDE_OK) && (got == T_POOL_WIDE_OK)) {
        want_slot = (fresh == T_TRUE) ? m->high : m->free_head;
        if ((h.gen == 0U) || (h.gen <= m->last[want_slot])) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (fzp_same(h, fzp_pack(m->gen[want_slot], want_slot)) == T_FALSE) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (fresh == T_TRUE) {
            m->high = m->high + 1U;
        } else {
            m->free_head = m->next[want_slot];
        }
        m->live[want_slot] = 1U;
        m->last[want_slot] = m->gen[want_slot];
        m->rec[want_slot] = 0U;
        /* The new record starts zeroed: read it back (no structural change). */
        out = (t_u32)0xDEADBEEFUL;
        if ((t_pool_wide_get_copy(&m->pool, h, &out) != T_POOL_WIDE_OK) || (out != 0U)) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        m->live_count = m->live_count + 1U;
        m->old[m->old_pos] = h;
        m->old_pos = (m->old_pos + 1U) % (t_u32)FZP_RING;
    }
    return bad;
}

/*
 * One free of h on both sides: STALE when the model calls h stale (nothing
 * changes), OK otherwise, and then the slot leaves the live set, its generation
 * advances and it is pushed on the LIFO free stack; after the last generation it
 * retires instead (generation 0, off the stack for good).
 * Returns the mismatch count.
 */
static t_u32 fzp_op_free(fzp_t *m, t_pool_wide_handle_t h)
{
    t_u32 bad = 0U;
    t_u32 slot = t_pool_wide_handle_slot(h);
    t_u32 gen;
    t_bool stale = fzp_stale(m, h);
    t_pool_wide_status_t want = (stale == T_TRUE) ? T_POOL_WIDE_STALE : T_POOL_WIDE_OK;
    t_pool_wide_status_t got = t_pool_wide_free(&m->pool, h);

    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_POOL_WIDE_OK) && (got == T_POOL_WIDE_OK)) {
        gen = (m->gen[slot] == fzp_gen_max) ? 0U : (m->gen[slot] + 1U);
        m->live[slot] = 0U;
        m->live_count = m->live_count - 1U;
        m->gen[slot] = gen;
        if (gen != 0U) {
            m->next[slot] = m->free_head;
            m->free_head = slot;
        }
    }
    return bad;
}

/* Free the lowest live slot of the model through the pool (a structural change). */
static t_u32 fzp_op_free_slot(fzp_t *m)
{
    t_u32 bad = 0U;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 i;

    for (i = 0U; i < (t_u32)FZP_SLOTS; ++i) {
        if ((h.gen == 0U) && (m->live[i] == 1U)) {
            h = fzp_pack(m->gen[i], i);
        }
    }
    if (h.gen != 0U) {
        bad = fzp_op_free(m, h);
    }
    return bad;
}

/*
 * Age the slot on top of the free stack on both sides (test-only reach into
 * the pool): to the last generation but one, so that two more allocations
 * retire it, or to just below a power of two, so that its next steps carry.
 */
static void fzp_op_age(fzp_t *m, t_u32 arg)
{
    t_u32 slot = m->free_head;
    t_u32 gen = fzp_gen_max - 1U;

    if ((arg & 1U) != 0U) {
        gen = ((t_u32)1U << ((arg >> 1U) & 31U)) - 1U;
    }
    if (slot < (t_u32)FZP_SLOTS) {
        t_u32 f = m->table[slot / (t_u32)T_POOL_WIDE_PER_PAGE].frame;

        if ((f < (t_u32)FZP_PAGES) && (m->gen[slot] < gen)) {
            m->pool.frames[f][slot % (t_u32)T_POOL_WIDE_PER_PAGE].gen = gen;
            m->gen[slot] = gen;
        }
    }
}

/*
 * A handle for an operation: an old ring handle (sel bit 0 set) or a handle to
 * a model-chosen slot at its current generation, which is live, freed or never
 * handed out. With sel bits 1 and 2 set, one bit of either word is flipped.
 */
static t_pool_wide_handle_t fzp_pick(const fzp_t *m, t_u32 sel)
{
    t_pool_wide_handle_t h;
    t_u32 slot = (sel >> 3U) % (t_u32)FZP_SLOTS;
    t_u32 bit = (t_u32)1U << ((sel >> 9U) & 31U);

    if ((sel & 1U) != 0U) {
        h = m->old[(sel >> 3U) % (t_u32)FZP_RING];
    } else {
        h = fzp_pack(m->gen[slot], slot);
    }
    if ((sel & 6U) == 6U) {
        if ((sel & 256U) != 0U) {
            h.gen = h.gen ^ bit;
        } else {
            h.slot = h.slot ^ bit;
        }
    }
    return h;
}

/*
 * Pin a live record's page through get_write, release old while it is held,
 * then release the record: old takes the pin only when it names a live record
 * of the same page (then a second pin is taken first, so both releases are
 * balanced), and is STALE and leaves the pin otherwise.
 */
static t_u32 fzp_op_held(fzp_t *m, t_pool_wide_handle_t h, t_pool_wide_handle_t old)
{
    t_u32 bad = 0U;
    t_u32 *wr = NULL;
    const t_u32 *rd = NULL;

    if (fzp_stale(m, h) == T_FALSE) {
        t_u32 page = h.slot / (t_u32)T_POOL_WIDE_PER_PAGE;

        bad += (t_pool_wide_get_write(&m->pool, h, &wr) == T_POOL_WIDE_OK) ? 0U : 1U;
        if (fzp_stale(m, old) == T_TRUE) {
            bad += (t_pool_wide_release(&m->pool, old) == T_POOL_WIDE_STALE) ? 0U : 1U;
        } else {
            bad += (t_pool_wide_get_read(&m->pool, old, &rd) == T_POOL_WIDE_OK) ? 0U : 1U;
            bad += (t_pool_wide_release(&m->pool, old) == T_POOL_WIDE_OK) ? 0U : 1U;
        }
        bad += (m->table[page].pins == 1U) ? 0U : 1U;
        bad += (t_pool_wide_release(&m->pool, h) == T_POOL_WIDE_OK) ? 0U : 1U;
        bad += (m->table[page].pins == 0U) ? 0U : 1U;
    }
    return bad;
}

/*
 * Run one operation (op_byte % FZP_OPS: alloc, free of a slot handle, free of an
 * old handle, free(0), get_copy, put, get_write + write + release, get_read +
 * release, is_live, full iteration, an alloc or free between iter_begin and
 * iter_next, ageing a free slot, a release while another record holds the pin,
 * re-init) on both the real pool and the model,
 * then compare the live count, and drop a full pool to a fresh one one time in
 * four.
 * Returns the mismatch count.
 */
static t_u32 fzp_run_op(fzp_t *m, t_u32 op_byte, t_u32 arg)
{
    t_u32 op = op_byte % (t_u32)FZP_OPS;
    t_u32 bad = 0U;
    t_pool_wide_handle_t h = { 0U, 0U };
    t_u32 slot;
    t_u32 n;
    t_pool_wide_handle_t want_h;
    t_u32 val;
    t_u32 out = 0U;
    t_u32 in = 0U;
    const t_u32 *rd = NULL;
    t_u32 *wr = NULL;
    t_pool_wide_iter_t it;
    t_bool stale;
    t_bool full_before;
    t_pool_wide_status_t want = T_POOL_WIDE_OK;
    t_pool_wide_status_t got = T_POOL_WIDE_OK;

    it.slot = 0U;
    it.epoch.hi = 0U;
    it.epoch.lo = 0U;
    if (op == 0U) {
        bad = fzp_op_alloc(m);
    } else if (op == 1U) {
        slot = (arg % (t_u32)FZP_SLOTS);
        bad = fzp_op_free(m, fzp_pack(m->gen[slot], slot));
    } else if (op == 2U) {
        bad = fzp_op_free(m, m->old[arg % (t_u32)FZP_RING]);
    } else if (op == 3U) {
        got = t_pool_wide_free(&m->pool, h);
        if (got != T_POOL_WIDE_STALE) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    } else if (op == 4U) {
        h = fzp_pick(m, arg);
        stale = fzp_stale(m, h);
        want = (stale == T_TRUE) ? T_POOL_WIDE_STALE : T_POOL_WIDE_OK;
        out = (t_u32)0xDEADBEEFUL;
        got = t_pool_wide_get_copy(&m->pool, h, &out);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_POOL_WIDE_OK) && (got == T_POOL_WIDE_OK)) {
            slot = t_pool_wide_handle_slot(h);
            if (out != m->rec[slot]) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        } else if (out != (t_u32)0xDEADBEEFUL) {
            /* A failed call writes no output. */
            bad = t_wrap_add_u32(bad, 1U);
        }
    } else if (op == 5U) {
        h = fzp_pick(m, arg);
        stale = fzp_stale(m, h);
        want = (stale == T_TRUE) ? T_POOL_WIDE_STALE : T_POOL_WIDE_OK;
        in = t_wrap_add_u32(arg, (t_u32)0xA5A5A5A5UL);
        got = t_pool_wide_put(&m->pool, h, &in);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_POOL_WIDE_OK) && (got == T_POOL_WIDE_OK)) {
            m->rec[t_pool_wide_handle_slot(h)] = in;
        }
    } else if (op == 6U) {
        h = fzp_pick(m, arg);
        stale = fzp_stale(m, h);
        want = (stale == T_TRUE) ? T_POOL_WIDE_STALE : T_POOL_WIDE_OK;
        got = t_pool_wide_get_write(&m->pool, h, &wr);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_POOL_WIDE_OK) && (got == T_POOL_WIDE_OK)) {
            slot = t_pool_wide_handle_slot(h);
            if (wr == NULL) {
                bad = t_wrap_add_u32(bad, 1U);
            } else {
                if (*wr != m->rec[slot]) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
                val = t_wrap_add_u32(arg, (t_u32)0x5A5A5A5AUL);
                *wr = val;
                m->rec[slot] = val;
            }
            got = t_pool_wide_release(&m->pool, h);
            if (got != T_POOL_WIDE_OK) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            /* The pin is gone: a second release finds no pin on the page. */
            got = t_pool_wide_release(&m->pool, h);
            if (got != T_POOL_WIDE_PAGE_FAULT) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        } else {
            got = t_pool_wide_release(&m->pool, h);
            if (got != fzp_release_want(m, h)) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
    } else if (op == 7U) {
        h = fzp_pick(m, arg);
        stale = fzp_stale(m, h);
        want = (stale == T_TRUE) ? T_POOL_WIDE_STALE : T_POOL_WIDE_OK;
        got = t_pool_wide_get_read(&m->pool, h, &rd);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_POOL_WIDE_OK) && (got == T_POOL_WIDE_OK)) {
            slot = t_pool_wide_handle_slot(h);
            if (rd == NULL) {
                bad = t_wrap_add_u32(bad, 1U);
            } else {
                if (*rd != m->rec[slot]) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
            }
            got = t_pool_wide_release(&m->pool, h);
            if (got != T_POOL_WIDE_OK) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            got = t_pool_wide_release(&m->pool, h);
            if (got != T_POOL_WIDE_PAGE_FAULT) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        } else {
            got = t_pool_wide_release(&m->pool, h);
            if (got != fzp_release_want(m, h)) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
    } else if (op == 8U) {
        h = fzp_pick(m, arg);
        if (t_pool_wide_is_live(&m->pool, h) == fzp_stale(m, h)) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    } else if (op == 9U) {
        got = t_pool_wide_iter_begin(&m->pool, &it);
        if (got != T_POOL_WIDE_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        } else {
            n = 0U;
            while (n <= (t_u32)FZP_SLOTS) {
                while ((n < (t_u32)FZP_SLOTS) && (m->live[n] == 0U)) {
                    n = n + 1U;
                }
                want = (n < (t_u32)FZP_SLOTS) ? T_POOL_WIDE_OK : T_POOL_WIDE_END;
                want_h = (want == T_POOL_WIDE_OK) ? fzp_pack(m->gen[n], n) : fzp_pack(0U, 0U);
                h = fzp_pack(0U, 0U);
                got = t_pool_wide_iter_next(&m->pool, &it, &h);
                if (got != want) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
                if ((want == T_POOL_WIDE_OK) && (got == T_POOL_WIDE_OK)) {
                    if (fzp_same(h, want_h) == T_FALSE) {
                        bad = t_wrap_add_u32(bad, 1U);
                    }
                }
                n = n + 1U;
                if (want == T_POOL_WIDE_END) {
                    n = (t_u32)FZP_SLOTS + 1U;
                }
            }
        }
    } else if (op == 10U) {
        got = t_pool_wide_iter_begin(&m->pool, &it);
        if (got != T_POOL_WIDE_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        } else {
            /* Every branch makes a structural change, so the iterator dies. */
            if ((arg & 1U) != 0U) {
                full_before = ((m->free_head == fzp_nil) &&
                               (m->high >= (t_u32)FZP_SLOTS)) ? T_TRUE : T_FALSE;
                bad = t_wrap_add_u32(bad, fzp_op_alloc(m));
                if (full_before == T_TRUE) {
                    bad = t_wrap_add_u32(bad, fzp_op_free_slot(m));
                }
            } else if (m->live_count > 0U) {
                bad = t_wrap_add_u32(bad, fzp_op_free_slot(m));
            } else {
                bad = t_wrap_add_u32(bad, fzp_op_alloc(m));
            }
            h = fzp_pack(0U, 0U);
            got = t_pool_wide_iter_next(&m->pool, &it, &h);
            if (got != T_POOL_WIDE_ITER_INVALIDATED) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
    } else if (op == 11U) {
        fzp_op_age(m, arg);
    } else if (op == 12U) {
        slot = arg % (t_u32)FZP_SLOTS;
        bad = fzp_op_held(m, fzp_pack(m->gen[slot], slot), fzp_pick(m, arg >> 3U));
    } else {
        fzp_init(m);
    }
    bad = t_wrap_add_u32(bad, fzp_check(m));
    if ((m->free_head == fzp_nil) && (m->high >= (t_u32)FZP_SLOTS)) {
        if ((arg & 3U) == 0U) {
            fzp_init(m);
        }
    }
    return bad;
}

/* Drive `steps` modelled operations from the LCG seeded with `seed`. */
t_u32 t_pool_wide_fuzz_model(t_u32 seed, t_u32 steps)
{
    fzp_t m;
    t_u32 x = seed;
    t_u32 i;
    t_u32 bad = 0U;

    m.starts = 0U;
    fzp_init(&m);
    for (i = 0U; i < steps; ++i) {
        x = t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
        bad = t_wrap_add_u32(bad, fzp_run_op(&m, (x >> 24) & 0xFFU, (x >> 8) & 0xFFFFU));
    }
    return bad;
}

/* Consume two bytes per operation (op, arg); no mismatch may ever occur. */
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    fzp_t m;
    t_u32 i = 0U;
    t_u32 op;
    t_u32 arg;
    t_u32 bad = 0U;

    m.starts = 0U;
    fzp_init(&m);
    while ((i < size) && (i < 8192U)) {
        op = (t_u32)data[i];
        arg = 0U;
        if ((i + 1U) < size) {
            arg = (t_u32)data[i + 1U];
        }
        bad = t_wrap_add_u32(bad, fzp_run_op(&m, op, arg));
        i = i + 2U;
    }
    t_assert((bad == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
