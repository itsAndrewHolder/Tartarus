/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_vec.h"
#include "t_arch_mock.c"

/*
 * Reference-model comparison harness for the fixed-capacity t_u32 vector over a
 * resident page space (CP 7.6; Q21, Q22, Q39b). The caller owns the page table,
 * so the harness owns a T_VEC_PAGES-entry table and the space, and sets both up
 * exactly as a container user would: t_page_space_init(&sp, T_VEC_PAGES, table,
 * T_VEC_PAGES, &T_PAGE_OPS_NONE), then t_vec_init(&v, &sp), so the capacity is
 * T_VEC_PAGES * T_VEC_PER_PAGE and never moves.
 *
 * The model (fzv_*) keeps the element values in fzv_val[0 .. len-1], the length,
 * an iterator together with the next index it must return and a flag that says
 * whether the iterator still belongs to the current epoch (a successful push,
 * pop or clear kills it; set, get, pin and reserve do not). fzv_run_op applies
 * one random operation to both the real vector and the model and compares every
 * status it can reach in this setup: OK, FULL (a push whose length is the capacity),
 * EMPTY (a pop of an empty vector), RANGE (an index at or past the length),
 * END, ITER_INVALIDATED (a push, pop or clear between iter_begin and iter_next)
 * and PAGE_FAULT (an unpin of a page that holds no pin). The foreign-frame
 * PAGE_FAULT, an unpin at or past the capacity (RANGE) and EPOCH_LIMIT need a
 * space shaped behind the vector's back and are covered by test_t_vec.c. Every
 * value the vector
 * returns is compared with the model, and len, cap and "no page is left pinned"
 * are checked after every operation.
 *
 * Pins are taken and released inside a single operation, so the vector is never
 * observably pinned between operations and a second unpin of the same index must
 * answer PAGE_FAULT. Push is weighted above pop so the vector fills up and FULL
 * is reached, and a full vector is re-initialised on one operation in sixteen,
 * so the full and the freshly emptied state are both visited. A re-initialised
 * space starts its epoch over, so the model re-takes its iterator with
 * t_vec_iter_begin: the model flag and the real iterator's epoch agree again.
 *
 * No system call, no libc, no recursion, no function-like macro, constant loop
 * bounds, one automatic fzv_t per entry point (clang's TypeSanitizer misreads
 * writes into array members of static structs, as test_t_vec.c notes),
 * wrapping arithmetic only through t_wrap_*, one
 * exit per function, and the LCG uses only the high bits because the low bits of
 * an LCG modulo 2^32 have short periods. EPOCH_LIMIT is unreachable here: a
 * re-init resets the space's epoch long before its last value.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_vec_fuzz_model(t_u32 seed, t_u32 steps);

/* Geometry of the vector under test and the number of weighted op slots. */
enum {
    FZV_PAGES = T_VEC_PAGES,
    FZV_SLOTS = T_VEC_PAGES * T_VEC_PER_PAGE,
    FZV_OPS = 11,
    FZV_SEL = 32
};

/*
 * Op weights, one entry per selector slot (op_byte % FZV_SEL): op 0 push (12
 * slots, so the vector fills), 1 pop (3), 2 get (3), 3 set (3), 4 pin_read (2),
 * 5 pin_write (2), 6 clear (1), 7 reserve (2), 8 iter_begin (2), 9 iter_next
 * (1), 10 the len/cap query (1).
 */
static const t_u8 fzv_ops[FZV_SEL] = {
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U,
    1U, 1U, 1U, 2U, 2U, 2U, 3U, 3U, 3U, 4U, 4U,
    5U, 5U, 6U, 7U, 7U, 8U, 8U, 9U, 10U
};

/*
 * The model: the real vector and its page space over the harness-owned table,
 * the element values and the length, and the iterator with its next index and
 * the flag that says whether it is still at the space's current epoch.
 */
typedef struct fzv_s {
    t_vec_t vec;
    t_page_space_t space;
    t_page_entry_t table[FZV_PAGES];
    t_u32 val[FZV_SLOTS];
    t_u32 len;
    t_vec_iter_t it;
    t_u32 it_index;
    t_bool it_valid;
} fzv_t;

/*
 * Start over: a fresh space and a fresh empty vector, a cleared model and an
 * iterator taken at the new epoch (so the flag and the real iterator agree).
 */
static void fzv_init(fzv_t *m)
{
    t_page_status_t ps;
    t_vec_status_t st;
    t_u32 i;

    ps = t_page_space_init(&m->space, (t_u32)FZV_PAGES, m->table, (t_u32)FZV_PAGES,
                           &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    st = t_vec_init(&m->vec, &m->space);
    t_assert((st == T_VEC_OK) ? T_TRUE : T_FALSE);
    m->len = 0U;
    m->it.index = 0U;
    m->it.epoch.hi = 0U;
    m->it.epoch.lo = 0U;
    m->it_index = 0U;
    m->it_valid = T_TRUE;
    for (i = 0U; i < (t_u32)FZV_SLOTS; ++i) {
        m->val[i] = 0U;
    }
    st = t_vec_iter_begin(&m->vec, &m->it);
    t_assert((st == T_VEC_OK) ? T_TRUE : T_FALSE);
}

/* Compare len, cap and "no page is pinned" with the model and with itself. */
static t_u32 fzv_check(const fzv_t *m)
{
    t_u32 bad = 0U;
    t_u32 i;

    if (m->len > (t_u32)FZV_SLOTS) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (t_vec_len(&m->vec) != m->len) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (t_vec_cap(&m->vec) != (t_u32)FZV_SLOTS) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    for (i = 0U; i < (t_u32)FZV_PAGES; ++i) {
        if (m->table[i].pins != 0U) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    }
    return bad;
}

/*
 * An index for get and set: when the vector is not empty, about three
 * quarters are below the model length (in range); the rest are at or past
 * it, up to the capacity (a full vector then gets the capacity itself).
 * Returns the index.
 */
static t_u32 fzv_pick_index(const fzv_t *m, t_u32 sel)
{
    const t_u32 cap = (t_u32)FZV_SLOTS;
    t_u32 i = cap;

    if (((sel & 3U) != 0U) && (m->len > 0U)) {
        i = (sel >> 4) % m->len;
    } else if (m->len < cap) {
        i = m->len + ((sel >> 4) % ((cap - m->len) + 1U));
    }
    return i;
}

/*
 * One push on both sides: FULL exactly when the model length is the capacity,
 * OK otherwise, and then the element lands at the model length and the vector
 * becomes structurally new. Returns the mismatch count.
 */
static t_u32 fzv_op_push(fzv_t *m, t_u32 arg)
{
    t_u32 bad = 0U;
    t_u32 val = t_wrap_add_u32(arg, (t_u32)0xA5A5A5A5UL);
    t_vec_status_t want = (m->len == (t_u32)FZV_SLOTS) ? T_VEC_FULL : T_VEC_OK;
    t_vec_status_t got = t_vec_push(&m->vec, &val);

    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_VEC_OK) && (got == T_VEC_OK)) {
        m->val[m->len] = val;
        m->len = m->len + 1U;
        m->it_valid = T_FALSE;
    }
    return bad;
}

/*
 * One pop on both sides: EMPTY when the model is empty (nothing changes), else
 * OK and the value must be the model's last, which leaves the vector. Returns
 * the mismatch count.
 */
static t_u32 fzv_op_pop(fzv_t *m)
{
    t_u32 bad = 0U;
    t_u32 out = (t_u32)0xDEADBEEFUL;
    t_vec_status_t want = (m->len == 0U) ? T_VEC_EMPTY : T_VEC_OK;
    t_vec_status_t got = t_vec_pop(&m->vec, &out);

    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_VEC_OK) && (got == T_VEC_OK)) {
        m->len = m->len - 1U;
        if (out != m->val[m->len]) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        m->it_valid = T_FALSE;
    } else if (out != (t_u32)0xDEADBEEFUL) {
        /* A failed call writes no output. */
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/* One get on both sides: RANGE when the index is at or past the length. */
static t_u32 fzv_op_get(fzv_t *m, t_u32 sel)
{
    t_u32 bad = 0U;
    t_u32 i = fzv_pick_index(m, sel);
    t_u32 out = (t_u32)0xDEADBEEFUL;
    t_vec_status_t want = (i < m->len) ? T_VEC_OK : T_VEC_RANGE;
    t_vec_status_t got = t_vec_get(&m->vec, i, &out);

    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_VEC_OK) && (got == T_VEC_OK)) {
        if (out != m->val[i]) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    } else if (out != (t_u32)0xDEADBEEFUL) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/*
 * One set on both sides: RANGE as for get, else the stored value is the new
 * one. A set is not a structural change, so it leaves the iterator valid.
 */
static t_u32 fzv_op_set(fzv_t *m, t_u32 sel)
{
    t_u32 bad = 0U;
    t_u32 i = fzv_pick_index(m, sel);
    t_u32 in = t_wrap_add_u32(sel, (t_u32)0x5A5A5A5AUL);
    t_vec_status_t want = (i < m->len) ? T_VEC_OK : T_VEC_RANGE;
    t_vec_status_t got = t_vec_set(&m->vec, i, &in);

    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_VEC_OK) && (got == T_VEC_OK)) {
        m->val[i] = in;
        if (t_vec_get(&m->vec, i, &in) != T_VEC_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        } else if (in != m->val[i]) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    }
    return bad;
}

/*
 * One pin/unpin pair on both sides. With an element present the pin is OK, the
 * model value is read through the pointer (and written for a write pin), the
 * unpin is OK and a second unpin of the same index is PAGE_FAULT because the
 * harness holds no other pin on that page. On an empty vector index 0 is RANGE
 * and no pointer is written. Returns the mismatch count.
 */
static t_u32 fzv_op_pin(fzv_t *m, t_u32 sel, t_bool for_write)
{
    t_u32 bad = 0U;
    t_u32 i = 0U;
    t_u32 in = t_wrap_add_u32(sel, (t_u32)0x3C3C3C3CUL);
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_vec_status_t want = T_VEC_RANGE;
    t_vec_status_t got;

    if (m->len > 0U) {
        i = sel % m->len;
        want = T_VEC_OK;
    }
    if (for_write == T_TRUE) {
        got = t_vec_pin_write(&m->vec, i, &wp);
    } else {
        got = t_vec_pin_read(&m->vec, i, &rp);
    }
    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_VEC_OK) && (got == T_VEC_OK)) {
        if (for_write == T_TRUE) {
            if (wp == NULL) {
                bad = t_wrap_add_u32(bad, 1U);
            } else {
                if (*wp != m->val[i]) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
                *wp = in;
                m->val[i] = in;
            }
        } else if (rp == NULL) {
            bad = t_wrap_add_u32(bad, 1U);
        } else if (*rp != m->val[i]) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (t_vec_unpin(&m->vec, i) != T_VEC_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        /* The pin is gone and no other pin is held: a second unpin is refused. */
        if (t_vec_unpin(&m->vec, i) != T_VEC_PAGE_FAULT) {
            bad = t_wrap_add_u32(bad, 1U);
        }
    } else if ((rp != NULL) || (wp != NULL)) {
        /* A failed pin writes no output. */
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/* One clear on both sides: always OK here, and it empties and invalidates. */
static t_u32 fzv_op_clear(fzv_t *m)
{
    t_u32 bad = 0U;
    t_vec_status_t got = t_vec_clear(&m->vec);

    if (got != T_VEC_OK) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (got == T_VEC_OK) {
        m->len = 0U;
        m->it_valid = T_FALSE;
    }
    return bad;
}

/* One reserve on both sides: n in 0..capacity+2, OK exactly when it all fits. */
static t_u32 fzv_op_reserve(fzv_t *m, t_u32 sel)
{
    t_u32 bad = 0U;
    t_u32 n = sel % ((t_u32)FZV_SLOTS + 3U);
    t_u32 room = (t_u32)FZV_SLOTS - m->len;
    t_vec_status_t want = (n <= room) ? T_VEC_OK : T_VEC_FULL;
    t_vec_status_t got = t_vec_reserve(&m->vec, n);

    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/* One iter_begin on both sides: OK, and the model iterator starts at index 0. */
static t_u32 fzv_op_iter_begin(fzv_t *m)
{
    t_u32 bad = 0U;
    t_vec_status_t got = t_vec_iter_begin(&m->vec, &m->it);

    if (got != T_VEC_OK) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (got == T_VEC_OK) {
        m->it_index = 0U;
        m->it_valid = T_TRUE;
    }
    return bad;
}

/*
 * One iter_next on both sides: ITER_INVALIDATED after a push, a pop or a clear
 * since iter_begin, else END when the model index is past the last element,
 * else OK and the value at that index, which the model then steps over.
 */
static t_u32 fzv_op_iter_next(fzv_t *m)
{
    t_u32 bad = 0U;
    t_u32 out = (t_u32)0xDEADBEEFUL;
    t_vec_status_t want = T_VEC_OK;
    t_vec_status_t got;

    if (m->it_valid == T_FALSE) {
        want = T_VEC_ITER_INVALIDATED;
    } else if (m->it_index >= m->len) {
        want = T_VEC_END;
    }
    got = t_vec_iter_next(&m->vec, &m->it, &out);
    if (got != want) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if ((want == T_VEC_OK) && (got == T_VEC_OK)) {
        if (out != m->val[m->it_index]) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        m->it_index = m->it_index + 1U;
    } else if (out != (t_u32)0xDEADBEEFUL) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/* The len/cap op: the accessors agree with the model and reserve(0) fits. */
static t_u32 fzv_op_query(fzv_t *m)
{
    t_u32 bad = 0U;

    if (t_vec_len(&m->vec) != m->len) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (t_vec_cap(&m->vec) != (t_u32)FZV_SLOTS) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (t_vec_reserve(&m->vec, 0U) != T_VEC_OK) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    return bad;
}

/*
 * Run one operation (fzv_ops[op_byte % FZV_SEL]: push, pop, get, set, pin_read,
 * pin_write, clear, reserve, iter_begin, iter_next, len/cap) on both the real
 * vector and the model, then compare len, cap and the pin counts, and drop a
 * full vector to a fresh one one operation in sixteen. Returns the mismatch
 * count.
 */
static t_u32 fzv_run_op(fzv_t *m, t_u32 op_byte, t_u32 arg)
{
    t_u32 op = (t_u32)fzv_ops[op_byte % (t_u32)FZV_SEL];
    t_u32 bad = 0U;

    if (op == 0U) {
        bad = fzv_op_push(m, arg);
    } else if (op == 1U) {
        bad = fzv_op_pop(m);
    } else if (op == 2U) {
        bad = fzv_op_get(m, arg);
    } else if (op == 3U) {
        bad = fzv_op_set(m, arg);
    } else if (op == 4U) {
        bad = fzv_op_pin(m, arg, T_FALSE);
    } else if (op == 5U) {
        bad = fzv_op_pin(m, arg, T_TRUE);
    } else if (op == 6U) {
        bad = fzv_op_clear(m);
    } else if (op == 7U) {
        bad = fzv_op_reserve(m, arg);
    } else if (op == 8U) {
        bad = fzv_op_iter_begin(m);
    } else if (op == 9U) {
        bad = fzv_op_iter_next(m);
    } else {
        bad = fzv_op_query(m);
    }
    bad = t_wrap_add_u32(bad, fzv_check(m));
    if ((m->len == (t_u32)FZV_SLOTS) && ((arg & 15U) == 0U)) {
        fzv_init(m);
    }
    return bad;
}

/* Drive `steps` modelled operations from the LCG seeded with `seed`. */
t_u32 t_vec_fuzz_model(t_u32 seed, t_u32 steps)
{
    fzv_t m;
    t_u32 x = seed;
    t_u32 i;
    t_u32 bad = 0U;

    fzv_init(&m);
    for (i = 0U; i < steps; ++i) {
        x = t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
        bad = t_wrap_add_u32(bad, fzv_run_op(&m, (x >> 24) & 0xFFU, (x >> 8) & 0xFFFFU));
    }
    return bad;
}

/* Consume two bytes per operation (op, arg); no mismatch may ever occur. */
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    fzv_t m;
    t_u32 i = 0U;
    t_u32 op;
    t_u32 arg;
    t_u32 bad = 0U;

    fzv_init(&m);
    while ((i < size) && (i < 8192U)) {
        op = (t_u32)data[i];
        arg = 0U;
        if ((i + 1U) < size) {
            arg = (t_u32)data[i + 1U];
        }
        bad = t_wrap_add_u32(bad, fzv_run_op(&m, op, arg));
        i = i + 2U;
    }
    t_assert((bad == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
