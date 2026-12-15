/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_map.h"
#include "t_map_u32.h"

/* CP 7.18: the byte-key map calls take one t_bytes_t key view. */
static t_bytes_t map_view(const t_u8 *ptr, t_u32 len)
{
    t_bytes_t v;

    v.ptr = ptr;
    v.len = len;
    return v;
}

/*
 * Reference-model comparison harness for the generated maps of CP 7.8: t_map
 * (byte-string keys) and t_map_u32 (t_u32 keys), both with t_u32 values. The
 * caller owns the page tables, so the harness owns one table and one space per
 * map and sets them up as a user would: t_page_space_init(&sp, n, table, n,
 * &T_PAGE_OPS_NONE) with n the map's page count, then init.
 *
 * Keys come from two fixed pools of FZM_KEYS keys addressed by a pool index,
 * and every operation applies the same pool index to both maps. Byte keys are
 * prefixes of one alphabet run, so many are prefixes of each other, in two
 * families that differ in their last byte; their lengths reach 130 bytes so
 * sixteen keys overflow the key pages and FULL on key bytes is reachable.
 * The t_u32 pool holds eight keys whose probes all start at slot 5 and four
 * whose probes start at the last slot and wrap to slot 0.
 *
 * The model of each map is an array of records {pool index, value, seq} kept
 * sorted by pool index and searched linearly; seq numbers new keys in
 * insertion order, so the live records in ascending seq order are the order
 * iteration must follow (deletes leave tombstones and compaction keeps that
 * order). A put of a new key, a delete and a clear end the model's iterator
 * (ITER_INVALIDATED until the next iter_begin); an overwrite, a FULL put and
 * a missed delete do not. Every status, value, key and length is compared,
 * and after every operation both lengths and "no page is pinned" are checked.
 * EPOCH_LIMIT and PAGE_FAULT need a space shaped behind the map's back and
 * are covered by test_t_map.c.
 *
 * No libc, no recursion, no function-like macro, constant loop bounds, one
 * automatic fzm_t per entry point, wrapping arithmetic only through t_wrap_*,
 * one exit per function, and the LCG uses only its high bits.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_map_fuzz_model(t_u32 seed, t_u32 steps);

/* Pool size, longest pool key, model capacity, op selector slots. */
enum {
    FZM_KEYS = 24,
    FZM_KLONG = 130,
    FZM_CAP = T_MAP_CAPACITY,
    FZM_SEL = 32
};

/*
 * Op weights over op_byte % 32: 0 put, 1 get, 2 del, 3 iter_begin, 4 iter_next, 5 clear,
 * 6 query.
 */
static const t_u8 fzm_ops[FZM_SEL] = {
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U,
    1U, 1U, 1U, 1U, 1U, 1U,
    2U, 2U, 2U, 2U, 2U, 2U,
    3U, 3U, 4U, 4U, 4U, 4U,
    5U, 6U
};

/* Byte key lengths: two families of twelve, the second ending in 'Z'. */
static const t_u32 fzm_blen[FZM_KEYS] = {
    0U, 1U, 2U, 3U, 4U, 7U, 11U, 16U, 25U, 40U, 64U, 100U,
    1U, 2U, 3U, 4U, 7U, 11U, 16U, 25U, 40U, 64U, 100U, 130U
};

/* Key pools, filled by fzm_build. */
static t_u8 fzm_bkey[FZM_KEYS][FZM_KLONG];
static t_u32 fzm_wkey[FZM_KEYS];

/* One map's model: records sorted by pool index, and its iterator. */
typedef struct fzm_model_s {
    t_u32 ki[FZM_CAP];
    t_u32 val[FZM_CAP];
    t_u32 seq[FZM_CAP];
    t_u32 n;
    t_u32 next_seq;
    t_u32 bytes;
    t_u32 it_rank;
    t_bool it_valid;
} fzm_model_t;

/* Both maps, their spaces and tables, iterators and models. */
typedef struct fzm_s {
    t_map_t bmap;
    t_page_space_t bsp;
    t_page_entry_t btab[T_MAP_PAGES];
    t_map_iter_t bit;
    fzm_model_t bm;
    t_map_u32_t wmap;
    t_page_space_t wsp;
    t_page_entry_t wtab[T_MAP_U32_PAGES];
    t_map_u32_iter_t wit;
    fzm_model_t wm;
} fzm_t;

/* Fill both key pools (the same every time). */
static void fzm_build(void)
{
    t_u32 i;
    t_u32 j;
    t_u32 k = 0U;
    t_u32 a = 0U;
    t_u32 b = 12U;
    t_u32 c = 8U;
    t_u32 s;

    for (i = 0U; i < (t_u32)FZM_KEYS; ++i) {
        for (j = 0U; j < fzm_blen[i]; ++j) {
            fzm_bkey[i][j] = (t_u8)(0x61U + (j % 26U));
        }
        if ((i >= 12U) && (fzm_blen[i] > 0U)) {
            fzm_bkey[i][fzm_blen[i] - 1U] = (t_u8)0x5AU;
        }
    }
    while (((a < 8U) || (c < 12U) || (b < (t_u32)FZM_KEYS)) && (k < (t_u32)0x100000UL)) {
        s = t_map_u32_hash(k) % (t_u32)T_MAP_U32_SLOTS;
        if ((s == 5U) && (a < 8U)) {
            fzm_wkey[a] = k;
            a = a + 1U;
        } else if ((s == ((t_u32)T_MAP_U32_SLOTS - 1U)) && (c < 12U)) {
            fzm_wkey[c] = k;
            c = c + 1U;
        } else if ((s != 5U) && (s != ((t_u32)T_MAP_U32_SLOTS - 1U)) && (b < (t_u32)FZM_KEYS)) {
            fzm_wkey[b] = k;
            b = b + 1U;
        } else {
            /* not wanted: skip k */
        }
        k = k + 1U;
    }
    t_assert(((a == 8U) && (c == 12U) && (b == (t_u32)FZM_KEYS)) ? T_TRUE : T_FALSE);
}

/* An empty model with a live iterator at rank 0. */
static void fzm_model_reset(fzm_model_t *md)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)FZM_CAP; ++i) {
        md->ki[i] = 0U;
        md->val[i] = 0U;
        md->seq[i] = 0U;
    }
    md->n = 0U;
    md->next_seq = 0U;
    md->bytes = 0U;
    md->it_rank = 0U;
    md->it_valid = T_TRUE;
}

/* Fresh spaces, fresh empty maps, iterators taken at the start, empty models. */
static void fzm_init(fzm_t *m)
{
    t_page_status_t ps;
    t_u32 nb = (t_u32)T_MAP_PAGES;
    t_u32 nw = (t_u32)T_MAP_U32_PAGES;

    t_assert(((t_u32)T_MAP_U32_CAPACITY == (t_u32)FZM_CAP) ? T_TRUE : T_FALSE);
    fzm_build();
    ps = t_page_space_init(&m->bsp, nb, m->btab, nb, &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_init(&m->bmap, &m->bsp) == T_MAP_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_iter_begin(&m->bmap, &m->bit) == T_MAP_OK) ? T_TRUE : T_FALSE);
    ps = t_page_space_init(&m->wsp, nw, m->wtab, nw, &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_init(&m->wmap, &m->wsp) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_iter_begin(&m->wmap, &m->wit) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    fzm_model_reset(&m->bm);
    fzm_model_reset(&m->wm);
}

/* The record position of pool key ki, or where it belongs; *found tells which. */
static t_u32 fzm_find(const fzm_model_t *md, t_u32 ki, t_bool *found)
{
    t_u32 i = 0U;

    while ((i < md->n) && (md->ki[i] < ki)) {
        i = i + 1U;
    }
    *found = ((i < md->n) && (md->ki[i] == ki)) ? T_TRUE : T_FALSE;
    return i;
}

/*
 * Model put of pool key ki (klen key bytes, room key bytes in all): 0 for OK,
 * 1 for FULL. A new key takes the next seq and ends the iterator.
 */
static t_u32 fzm_model_put(fzm_model_t *md, t_u32 ki, t_u32 val, t_u32 klen, t_u32 room)
{
    t_bool found = T_FALSE;
    t_u32 pos = fzm_find(md, ki, &found);
    t_u32 r = 0U;
    t_u32 i;

    if (found == T_TRUE) {
        md->val[pos] = val;
    } else if ((md->n == (t_u32)FZM_CAP) || (klen > (room - md->bytes))) {
        r = 1U;
    } else {
        for (i = md->n; i > pos; --i) {
            md->ki[i] = md->ki[i - 1U];
            md->val[i] = md->val[i - 1U];
            md->seq[i] = md->seq[i - 1U];
        }
        md->ki[pos] = ki;
        md->val[pos] = val;
        md->seq[pos] = md->next_seq;
        md->next_seq = md->next_seq + 1U;
        md->n = md->n + 1U;
        md->bytes = md->bytes + klen;
        md->it_valid = T_FALSE;
    }
    t_assert((md->n <= (t_u32)FZM_CAP) ? T_TRUE : T_FALSE);
    return r;
}

/* Model delete of pool key ki: 0 for OK (the iterator ends), 2 for NOT_FOUND. */
static t_u32 fzm_model_del(fzm_model_t *md, t_u32 ki, t_u32 klen)
{
    t_bool found = T_FALSE;
    t_u32 pos = fzm_find(md, ki, &found);
    t_u32 r = 2U;
    t_u32 i;

    if (found == T_TRUE) {
        for (i = pos; (i + 1U) < md->n; ++i) {
            md->ki[i] = md->ki[i + 1U];
            md->val[i] = md->val[i + 1U];
            md->seq[i] = md->seq[i + 1U];
        }
        md->n = md->n - 1U;
        md->bytes = md->bytes - klen;
        md->it_valid = T_FALSE;
        r = 0U;
    }
    t_assert((md->bytes <= ((t_u32)T_MAP_PAGES * (t_u32)T_MAP_KEY_PAGE_BYTES)) ? T_TRUE
                                                                                   : T_FALSE);
    return r;
}

/* The record holding the live key of seq rank j (iteration order). */
static t_u32 fzm_rank(const fzm_model_t *md, t_u32 j)
{
    t_u32 i;
    t_u32 k;
    t_u32 r;
    t_u32 idx = 0U;

    t_assert((j < md->n) ? T_TRUE : T_FALSE);
    for (i = 0U; i < md->n; ++i) {
        r = 0U;
        for (k = 0U; k < md->n; ++k) {
            if (md->seq[k] < md->seq[i]) {
                r = r + 1U;
            }
        }
        if (r == j) {
            idx = i;
        }
    }
    return idx;
}

/* Count a mismatch when got differs from want. */
static t_u32 fzm_diff(t_u32 got, t_u32 want)
{
    return (got != want) ? 1U : 0U;
}

/* Both lengths agree with their models and no page of either table is pinned. */
static t_u32 fzm_check(const fzm_t *m)
{
    t_u32 bad = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)T_MAP_PAGES; ++i) {
        bad = t_wrap_add_u32(bad, fzm_diff(m->btab[i].pins, 0U));
    }
    for (i = 0U; i < (t_u32)T_MAP_U32_PAGES; ++i) {
        bad = t_wrap_add_u32(bad, fzm_diff(m->wtab[i].pins, 0U));
    }
    bad = t_wrap_add_u32(bad, fzm_diff(t_map_len(&m->bmap), m->bm.n));
    bad = t_wrap_add_u32(bad, fzm_diff(t_map_u32_len(&m->wmap), m->wm.n));
    return bad;
}

/* Put pool key ki with val into both maps. */
static t_u32 fzm_op_put(fzm_t *m, t_u32 ki, t_u32 val)
{
    t_u32 room = (t_u32)T_MAP_PAGES * (t_u32)T_MAP_KEY_PAGE_BYTES;
    t_u32 bad = 0U;
    t_u32 want;

    want = fzm_model_put(&m->bm, ki, val, fzm_blen[ki], room);
    bad = fzm_diff((t_u32)t_map_put(&m->bmap, map_view(fzm_bkey[ki], fzm_blen[ki]), &val),
                   (want == 0U) ? (t_u32)T_MAP_OK : (t_u32)T_MAP_FULL);
    want = fzm_model_put(&m->wm, ki, val, 0U, room);
    bad = t_wrap_add_u32(bad, fzm_diff((t_u32)t_map_u32_put(&m->wmap, fzm_wkey[ki], &val),
                                       (want == 0U) ? (t_u32)T_MAP_U32_OK : (t_u32)T_MAP_U32_FULL));
    return bad;
}

/* Get pool key ki from both maps and compare status and value. */
static t_u32 fzm_op_get(fzm_t *m, t_u32 ki)
{
    t_bool found = T_FALSE;
    t_u32 pos;
    t_u32 got = 0U;
    t_u32 bad = 0U;
    t_map_status_t bs;
    t_map_u32_status_t ws;

    pos = fzm_find(&m->bm, ki, &found);
    bs = t_map_get(&m->bmap, map_view(fzm_bkey[ki], fzm_blen[ki]), &got);
    if (found == T_TRUE) {
        bad = fzm_diff((t_u32)bs, (t_u32)T_MAP_OK);
        bad = t_wrap_add_u32(bad, fzm_diff(got, m->bm.val[pos]));
    } else {
        bad = fzm_diff((t_u32)bs, (t_u32)T_MAP_NOT_FOUND);
    }
    pos = fzm_find(&m->wm, ki, &found);
    ws = t_map_u32_get(&m->wmap, fzm_wkey[ki], &got);
    if (found == T_TRUE) {
        bad = t_wrap_add_u32(bad, fzm_diff((t_u32)ws, (t_u32)T_MAP_U32_OK));
        bad = t_wrap_add_u32(bad, fzm_diff(got, m->wm.val[pos]));
    } else {
        bad = t_wrap_add_u32(bad, fzm_diff((t_u32)ws, (t_u32)T_MAP_U32_NOT_FOUND));
    }
    t_assert((pos <= m->wm.n) ? T_TRUE : T_FALSE);
    return bad;
}

/* Delete pool key ki from both maps. */
static t_u32 fzm_op_del(fzm_t *m, t_u32 ki)
{
    t_u32 want;
    t_u32 bad;

    want = fzm_model_del(&m->bm, ki, fzm_blen[ki]);
    bad = fzm_diff((t_u32)t_map_del(&m->bmap, map_view(fzm_bkey[ki], fzm_blen[ki])),
                   (want == 0U) ? (t_u32)T_MAP_OK : (t_u32)T_MAP_NOT_FOUND);
    want = fzm_model_del(&m->wm, ki, 0U);
    bad = t_wrap_add_u32(bad, fzm_diff((t_u32)t_map_u32_del(&m->wmap, fzm_wkey[ki]),
                                       (want == 0U) ? (t_u32)T_MAP_U32_OK
                                                    : (t_u32)T_MAP_U32_NOT_FOUND));
    return bad;
}

/* Take new iterators on both maps. */
static t_u32 fzm_op_iter_begin(fzm_t *m)
{
    t_u32 bad;

    bad = fzm_diff((t_u32)t_map_iter_begin(&m->bmap, &m->bit), (t_u32)T_MAP_OK);
    bad = t_wrap_add_u32(bad, fzm_diff((t_u32)t_map_u32_iter_begin(&m->wmap, &m->wit),
                                       (t_u32)T_MAP_U32_OK));
    m->bm.it_rank = 0U;
    m->bm.it_valid = T_TRUE;
    m->wm.it_rank = 0U;
    m->wm.it_valid = T_TRUE;
    return bad;
}

/*
 * Step the byte map's iterator with a key buffer of cap bytes: the model
 * answers INVALIDATED, END, RANGE (the next key is longer than cap; the
 * iterator stays put) or OK with the key, its length and value.
 */
static t_u32 fzm_iter_next_b(fzm_t *m, t_u32 cap)
{
    t_u8 kout[FZM_KLONG];
    t_u32 klen = 0U;
    t_u32 val = 0U;
    t_u32 bad = 0U;
    t_u32 idx;
    t_u32 ki;
    t_u32 j;
    t_map_status_t st = t_map_iter_next(&m->bmap, &m->bit, kout, cap, &klen, &val);

    t_assert((cap <= (t_u32)FZM_KLONG) ? T_TRUE : T_FALSE);
    if (m->bm.it_valid == T_FALSE) {
        bad = fzm_diff((t_u32)st, (t_u32)T_MAP_ITER_INVALIDATED);
    } else if (m->bm.it_rank >= m->bm.n) {
        bad = fzm_diff((t_u32)st, (t_u32)T_MAP_END);
    } else {
        idx = fzm_rank(&m->bm, m->bm.it_rank);
        ki = m->bm.ki[idx];
        if (fzm_blen[ki] > cap) {
            bad = fzm_diff((t_u32)st, (t_u32)T_MAP_RANGE);
        } else {
            bad = fzm_diff((t_u32)st, (t_u32)T_MAP_OK);
            bad = t_wrap_add_u32(bad, fzm_diff(klen, fzm_blen[ki]));
            bad = t_wrap_add_u32(bad, fzm_diff(val, m->bm.val[idx]));
            for (j = 0U; (j < fzm_blen[ki]) && (j < klen); ++j) {
                bad = t_wrap_add_u32(bad, fzm_diff((t_u32)kout[j], (t_u32)fzm_bkey[ki][j]));
            }
            m->bm.it_rank = m->bm.it_rank + 1U;
        }
    }
    return bad;
}

/* Step the t_u32 map's iterator. */
static t_u32 fzm_iter_next_w(fzm_t *m)
{
    t_u32 key = 0U;
    t_u32 val = 0U;
    t_u32 bad = 0U;
    t_u32 idx;
    t_map_u32_status_t st = t_map_u32_iter_next(&m->wmap, &m->wit, &key, &val);

    if (m->wm.it_valid == T_FALSE) {
        bad = fzm_diff((t_u32)st, (t_u32)T_MAP_U32_ITER_INVALIDATED);
    } else if (m->wm.it_rank >= m->wm.n) {
        bad = fzm_diff((t_u32)st, (t_u32)T_MAP_U32_END);
    } else {
        idx = fzm_rank(&m->wm, m->wm.it_rank);
        bad = fzm_diff((t_u32)st, (t_u32)T_MAP_U32_OK);
        bad = t_wrap_add_u32(bad, fzm_diff(key, fzm_wkey[m->wm.ki[idx]]));
        bad = t_wrap_add_u32(bad, fzm_diff(val, m->wm.val[idx]));
        m->wm.it_rank = m->wm.it_rank + 1U;
    }
    t_assert(((m->wm.it_valid == T_FALSE) || (m->wm.it_rank <= m->wm.n)) ? T_TRUE : T_FALSE);
    return bad;
}

/* Clear both maps. */
static t_u32 fzm_op_clear(fzm_t *m)
{
    t_u32 bad;

    bad = fzm_diff((t_u32)t_map_clear(&m->bmap), (t_u32)T_MAP_OK);
    bad = t_wrap_add_u32(bad, fzm_diff((t_u32)t_map_u32_clear(&m->wmap), (t_u32)T_MAP_U32_OK));
    m->bm.n = 0U;
    m->bm.bytes = 0U;
    m->bm.it_valid = T_FALSE;
    m->wm.n = 0U;
    m->wm.bytes = 0U;
    m->wm.it_valid = T_FALSE;
    return bad;
}

/* len and cap of both maps. */
static t_u32 fzm_op_query(const fzm_t *m)
{
    t_u32 bad;

    bad = fzm_diff(t_map_cap(&m->bmap), (t_u32)T_MAP_CAPACITY);
    bad = t_wrap_add_u32(bad, fzm_diff(t_map_u32_cap(&m->wmap), (t_u32)T_MAP_U32_CAPACITY));
    bad = t_wrap_add_u32(bad, fzm_diff(t_map_len(&m->bmap), m->bm.n));
    bad = t_wrap_add_u32(bad, fzm_diff(t_map_u32_len(&m->wmap), m->wm.n));
    return bad;
}

/* Apply one operation (op_byte selects it, arg picks the key, value or buffer) to both sides. */
static t_u32 fzm_run_op(fzm_t *m, t_u32 op_byte, t_u32 arg)
{
    t_u32 op = (t_u32)fzm_ops[op_byte % (t_u32)FZM_SEL];
    t_u32 ki = arg % (t_u32)FZM_KEYS;
    t_u32 cap = (t_u32)FZM_KLONG;
    t_u32 bad = 0U;

    if ((arg & 7U) == 0U) {
        cap = (arg >> 3) % 20U;
    }
    if (op == 0U) {
        bad = fzm_op_put(m, ki, t_wrap_add_u32(arg, op_byte));
    } else if (op == 1U) {
        bad = fzm_op_get(m, ki);
    } else if (op == 2U) {
        bad = fzm_op_del(m, ki);
    } else if (op == 3U) {
        bad = fzm_op_iter_begin(m);
    } else if (op == 4U) {
        bad = fzm_iter_next_b(m, cap);
        bad = t_wrap_add_u32(bad, fzm_iter_next_w(m));
    } else if (op == 5U) {
        bad = fzm_op_clear(m);
    } else {
        bad = fzm_op_query(m);
    }
    return t_wrap_add_u32(bad, fzm_check(m));
}

/* Drive `steps` modelled operations from the LCG seeded with `seed`. */
t_u32 t_map_fuzz_model(t_u32 seed, t_u32 steps)
{
    fzm_t m;
    t_u32 x = seed;
    t_u32 i;
    t_u32 bad = 0U;

    fzm_init(&m);
    for (i = 0U; i < steps; ++i) {
        x = t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
        bad = t_wrap_add_u32(bad, fzm_run_op(&m, (x >> 24) & 0xFFU, (x >> 8) & 0xFFFFU));
    }
    return bad;
}

/* Consume two bytes per operation (op, arg); no mismatch may ever occur. */
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    fzm_t m;
    t_u32 i = 0U;
    t_u32 op;
    t_u32 arg;
    t_u32 bad = 0U;

    fzm_init(&m);
    while ((i < size) && (i < 8192U)) {
        op = (t_u32)data[i];
        arg = 0U;
        if ((i + 1U) < size) {
            arg = (t_u32)data[i + 1U];
        }
        bad = t_wrap_add_u32(bad, fzm_run_op(&m, op, arg));
        i = i + 2U;
    }
    t_assert((bad == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
