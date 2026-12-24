/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool.h"
#include "t_arch_mock.c"

/*
 * Reference-model comparison harness for the t_u32 record pool over a resident
 * page space (CP 7.5; Q19, Q39). The caller owns the page table, so the harness
 * owns a two-entry table and the space, and sets both up exactly as a container
 * user would: t_page_space_init(&sp, T_POOL_PAGES, table, T_POOL_PAGES,
 * &T_PAGE_OPS_NONE), then t_pool_init(&p, &sp).
 *
 * The model (fzp_*) keeps, per slot, a live bit, the generation (1..4095, and 0
 * once the slot retired after 4095), the stored record and the free-list link,
 * plus the LIFO free stack head, the high mark and the live count, and a ring
 * of the last eight handles handed out. fzp_run_op applies one random operation
 * to both the real pool and the model and compares every status the pool can
 * return: OK, STALE (null, stale or already freed handle), FULL (no free slot,
 * since retired slots are not free, and high ==
 * T_POOL_PAGES * T_POOL_PER_PAGE), END, ITER_INVALIDATED (an alloc or free
 * between iter_begin and iter_next) and PAGE_FAULT (release of a page that
 * holds no pin). Every handle the pool returns must be non-zero and equal to
 * (gen << 20) | slot of the model, and t_pool_live_count must agree after every
 * operation. Releasing twice is checked to give PAGE_FAULT the second time, so
 * release is shown to test the pin and not the generation.
 *
 * A full pool is re-initialised on one operation in four, so both the full and
 * the freshly emptied state are visited. One operation in thirteen moves a
 * free slot to generation 4094 on both sides, so slots retire within a run.
 * No system call, no libc, no recursion, no function-like macro, constant loop
 * bounds, static storage only, wrapping arithmetic only through t_wrap_*, and
 * the LCG uses only the high bits because the low bits of an LCG modulo 2^32
 * have short periods.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_pool_fuzz_model(t_u32 seed, t_u32 steps);

/* The empty free list of the model. */
static const t_u32 fzp_nil = (t_u32)0xFFFFFFFFUL;

/* Geometry of the pool under test and the operation count of one step. */
enum {
    FZP_PAGES = T_POOL_PAGES,
    FZP_SLOTS = T_POOL_PAGES * T_POOL_PER_PAGE,
    FZP_RING = 8,
    FZP_OPS = 13
};

/*
 * The model: the real pool and its page space over the harness-owned table, the
 * per-slot live bit, generation, record and free-list link, the LIFO free stack
 * head, the high mark and the live count, and the ring of old handles (slot
 * old_pos holds the newest, overwritten after eight allocations).
 */
typedef struct fzp_s {
    t_pool_t pool;
    t_page_space_t space;
    t_page_entry_t table[FZP_PAGES];
    t_u32 gen[FZP_SLOTS];
    t_u32 live[FZP_SLOTS];
    t_u32 rec[FZP_SLOTS];
    t_u32 next[FZP_SLOTS];
    t_u32 free_head;
    t_u32 high;
    t_u32 live_count;
    t_u32 old[FZP_RING];
    t_u32 old_pos;
} fzp_t;

/* The handle the pool must return for slot with generation gen: (gen << 20) | slot. */
static t_u32 fzp_pack(t_u32 gen, t_u32 slot)
{
    return t_wrap_add_u32(t_wrap_mul_u32(gen, (t_u32)0x100000UL), slot);
}

/*
 * T_TRUE when h must be STALE for the pool: generation 0, a slot at or above
 * the high mark, a slot that is not live, or a generation that has moved on.
 */
static t_bool fzp_stale(const fzp_t *m, t_u32 h)
{
    t_bool stale = T_TRUE;
    t_u32 slot = t_pool_handle_slot(h);
    t_u32 gen = t_pool_handle_gen(h);

    if ((gen != 0U) && (slot < m->high) && (slot < (t_u32)FZP_SLOTS)) {
        if ((m->live[slot] == 1U) && (m->gen[slot] == gen)) {
            stale = T_FALSE;
        }
    }
    return stale;
}

/*
 * The status t_pool_release must give h when no pin is outstanding: STALE for a
 * null handle or a slot at or above the high mark, PAGE_FAULT otherwise (it
 * ignores the generation and only asks whether the page holds a pin).
 */
static t_pool_status_t fzp_release_want(const fzp_t *m, t_u32 h)
{
    t_pool_status_t st = T_POOL_PAGE_FAULT;

    if ((t_pool_handle_gen(h) == 0U) || (t_pool_handle_slot(h) >= m->high)) {
        st = T_POOL_STALE;
    }
    return st;
}

/* Start over: a fresh space and a fresh empty pool, and a cleared model. */
static void fzp_init(fzp_t *m)
{
    t_page_status_t ps;
    t_pool_status_t st;
    t_u32 i;

    ps = t_page_space_init(&m->space, (t_u32)FZP_PAGES, m->table, (t_u32)FZP_PAGES,
                           &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    st = t_pool_init(&m->pool, &m->space);
    t_assert((st == T_POOL_OK) ? T_TRUE : T_FALSE);
    m->free_head = fzp_nil;
    m->high = 0U;
    m->live_count = 0U;
    m->old_pos = 0U;
    for (i = 0U; i < (t_u32)FZP_SLOTS; ++i) {
        m->gen[i] = 1U;
        m->live[i] = 0U;
        m->rec[i] = 0U;
        m->next[i] = fzp_nil;
    }
    for (i = 0U; i < (t_u32)FZP_RING; ++i) {
        m->old[i] = 0U;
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
    if (t_pool_live_count(&m->pool) != m->live_count) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/*
 * One alloc on both sides: FULL when the free stack is empty and every slot has
 * been handed out, OK otherwise. On OK the handle must be non-zero and equal to
 * (gen << 20) | slot of the model, the slot must be the model's next slot (the
 * high mark when the stack is empty, else its top), and its record must start
 * zeroed. Returns the mismatch count.
 */
static t_u32 fzp_op_alloc(fzp_t *m)
{
    t_u32 bad = 0U;
    t_u32 h = 0U;
    t_u32 want_slot;
    t_u32 out;
    t_bool fresh = (m->free_head == fzp_nil) ? T_TRUE : T_FALSE;
    t_pool_status_t want = T_POOL_OK;
    t_pool_status_t got;

    if ((fresh == T_TRUE) && (m->high >= (t_u32)FZP_SLOTS)) {
        want = T_POOL_FULL;
    }
    got = t_pool_alloc(&m->pool, &h);
    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_POOL_OK) && (got == T_POOL_OK)) {
        want_slot = (fresh == T_TRUE) ? m->high : m->free_head;
        if (h == 0U) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (h != fzp_pack(m->gen[want_slot], want_slot)) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (t_pool_handle_slot(h) != want_slot) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (fresh == T_TRUE) {
            m->high = m->high + 1U;
        } else {
            m->free_head = m->next[want_slot];
        }
        m->live[want_slot] = 1U;
        m->rec[want_slot] = 0U;
        /* The new record starts zeroed: read it back (no structural change). */
        out = (t_u32)0xDEADBEEFUL;
        if ((t_pool_get_copy(&m->pool, h, &out) != T_POOL_OK) || (out != 0U)) {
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
 * advances and it is pushed on the LIFO free stack; after generation 4095 it
 * retires instead (generation 0, off the stack for good).
 * Returns the mismatch count.
 */
static t_u32 fzp_op_free(fzp_t *m, t_u32 h)
{
    t_u32 bad = 0U;
    t_u32 slot = t_pool_handle_slot(h);
    t_u32 gen;
    t_bool stale = fzp_stale(m, h);
    t_pool_status_t want = (stale == T_TRUE) ? T_POOL_STALE : T_POOL_OK;
    t_pool_status_t got = t_pool_free(&m->pool, h);

    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_POOL_OK) && (got == T_POOL_OK)) {
        gen = t_wrap_add_u32(m->gen[slot], 1U);
        if (gen > (t_u32)T_POOL_GEN_MAX) {
            gen = 0U;
        }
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
    t_u32 h = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)FZP_SLOTS; ++i) {
        if ((h == 0U) && (m->live[i] == 1U)) {
            h = fzp_pack(m->gen[i], i);
        }
    }
    if (h != 0U) {
        bad = fzp_op_free(m, h);
    }
    return bad;
}

/*
 * Age the slot on top of the free stack to generation 4094 on both sides
 * (test-only reach into the pool): two more allocations and it retires.
 */
static void fzp_op_age(fzp_t *m)
{
    t_u32 slot = m->free_head;

    if (slot < (t_u32)FZP_SLOTS) {
        t_u32 f = m->table[slot / (t_u32)T_POOL_PER_PAGE].frame;

        if ((f < (t_u32)FZP_PAGES) && (m->gen[slot] < 4094U)) {
            m->pool.frames[f][slot % (t_u32)T_POOL_PER_PAGE].meta = 4094U;
            m->gen[slot] = 4094U;
        }
    }
}

/*
 * A handle for an operation: an old ring handle (sel bit 0 set) or a handle to
 * a model-chosen slot at its current generation, which is live, freed or never
 * handed out.
 */
static t_u32 fzp_pick(const fzp_t *m, t_u32 sel)
{
    t_u32 h;
    t_u32 slot = (sel >> 1U) % (t_u32)FZP_SLOTS;

    if ((sel & 1U) != 0U) {
        h = m->old[(sel >> 1U) % (t_u32)FZP_RING];
    } else {
        h = fzp_pack(m->gen[slot], slot);
    }
    return h;
}

/*
 * Run one operation (op_byte % FZP_OPS: alloc, free of a slot handle, free of an
 * old handle, free(0), get_copy, put, get_write + write + release, get_read +
 * release, is_live, full iteration, an alloc or free between iter_begin and
 * iter_next, ageing a free slot, re-init) on both the real pool and the model,
 * then compare the live count, and drop a full pool to a fresh one one time in
 * four.
 * Returns the mismatch count.
 */
static t_u32 fzp_run_op(fzp_t *m, t_u32 op_byte, t_u32 arg)
{
    t_u32 op = op_byte % (t_u32)FZP_OPS;
    t_u32 bad = 0U;
    t_u32 h = 0U;
    t_u32 slot;
    t_u32 n;
    t_u32 want_h;
    t_u32 val;
    t_u32 out = 0U;
    t_u32 in = 0U;
    const t_u32 *rd = NULL;
    t_u32 *wr = NULL;
    t_pool_iter_t it;
    t_bool stale;
    t_bool full_before;
    t_pool_status_t want = T_POOL_OK;
    t_pool_status_t got = T_POOL_OK;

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
        got = t_pool_free(&m->pool, 0U);
        if (got != T_POOL_STALE) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    } else if (op == 4U) {
        h = fzp_pick(m, arg);
        stale = fzp_stale(m, h);
        want = (stale == T_TRUE) ? T_POOL_STALE : T_POOL_OK;
        out = (t_u32)0xDEADBEEFUL;
        got = t_pool_get_copy(&m->pool, h, &out);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_POOL_OK) && (got == T_POOL_OK)) {
            slot = t_pool_handle_slot(h);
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
        want = (stale == T_TRUE) ? T_POOL_STALE : T_POOL_OK;
        in = t_wrap_add_u32(arg, (t_u32)0xA5A5A5A5UL);
        got = t_pool_put(&m->pool, h, &in);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_POOL_OK) && (got == T_POOL_OK)) {
            m->rec[t_pool_handle_slot(h)] = in;
        }
    } else if (op == 6U) {
        h = fzp_pick(m, arg);
        stale = fzp_stale(m, h);
        want = (stale == T_TRUE) ? T_POOL_STALE : T_POOL_OK;
        got = t_pool_get_write(&m->pool, h, &wr);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_POOL_OK) && (got == T_POOL_OK)) {
            slot = t_pool_handle_slot(h);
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
            got = t_pool_release(&m->pool, h);
            if (got != T_POOL_OK) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            /* The pin is gone: a second release finds no pin on the page. */
            got = t_pool_release(&m->pool, h);
            if (got != T_POOL_PAGE_FAULT) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        } else {
            got = t_pool_release(&m->pool, h);
            if (got != fzp_release_want(m, h)) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
    } else if (op == 7U) {
        h = fzp_pick(m, arg);
        stale = fzp_stale(m, h);
        want = (stale == T_TRUE) ? T_POOL_STALE : T_POOL_OK;
        got = t_pool_get_read(&m->pool, h, &rd);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if ((want == T_POOL_OK) && (got == T_POOL_OK)) {
            slot = t_pool_handle_slot(h);
            if (rd == NULL) {
                bad = t_wrap_add_u32(bad, 1U);
            } else {
                if (*rd != m->rec[slot]) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
            }
            got = t_pool_release(&m->pool, h);
            if (got != T_POOL_OK) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            got = t_pool_release(&m->pool, h);
            if (got != T_POOL_PAGE_FAULT) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        } else {
            got = t_pool_release(&m->pool, h);
            if (got != fzp_release_want(m, h)) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
    } else if (op == 8U) {
        h = fzp_pick(m, arg);
        want_h = (fzp_stale(m, h) == T_TRUE) ? 0U : 1U;
        if (t_pool_is_live(&m->pool, h) != (want_h == 1U ? T_TRUE : T_FALSE)) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    } else if (op == 9U) {
        got = t_pool_iter_begin(&m->pool, &it);
        if (got != T_POOL_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        } else {
            n = 0U;
            while (n <= (t_u32)FZP_SLOTS) {
                while ((n < (t_u32)FZP_SLOTS) && (m->live[n] == 0U)) {
                    n = n + 1U;
                }
                want = (n < (t_u32)FZP_SLOTS) ? T_POOL_OK : T_POOL_END;
                want_h = (want == T_POOL_OK) ? fzp_pack(m->gen[n], n) : 0U;
                h = 0U;
                got = t_pool_iter_next(&m->pool, &it, &h);
                if (got != want) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
                if ((want == T_POOL_OK) && (got == T_POOL_OK)) {
                    if (h != want_h) {
                        bad = t_wrap_add_u32(bad, 1U);
                    }
                }
                n = n + 1U;
                if (want == T_POOL_END) {
                    n = (t_u32)FZP_SLOTS + 1U;
                }
            }
        }
    } else if (op == 10U) {
        got = t_pool_iter_begin(&m->pool, &it);
        if (got != T_POOL_OK) {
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
            h = 0U;
            got = t_pool_iter_next(&m->pool, &it, &h);
            if (got != T_POOL_ITER_INVALIDATED) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
    } else if (op == 11U) {
        fzp_op_age(m);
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
t_u32 t_pool_fuzz_model(t_u32 seed, t_u32 steps)
{
    fzp_t m;
    t_u32 x = seed;
    t_u32 i;
    t_u32 bad = 0U;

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
