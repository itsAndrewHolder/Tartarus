/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_arena.h"

/*
 * Reference-model comparison harness for the bump arena (CP 7.2; chain model CP 7.3). A tiny model
 * of the documented contract (fz_t) predicts every status and offset; run_op
 * applies one operation to both the real arena and the model, compares status,
 * used, remaining, the returned pointer, alloc_zero contents and the
 * non-overlap rule, then checks that every live byte still holds the tag of the
 * allocation that owns it. Each failed comparison adds one to the mismatch
 * count run_op returns. No system call, no recursion, no wrapping arithmetic.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_arena_fuzz_model(t_u32 seed, t_u32 steps);

typedef struct fz_s {
    t_arena_t arena;
    t_u8 *buf;
    t_u32 size;
    t_u32 used;
    t_u32 marks[8];
    t_bool mark_set[8];
    t_u8 tag[256];
    t_u32 next_tag;
} fz_t;

/* The single 256-byte store every run carves blocks out of. */
static t_u8 *fz_buffer(void)
{
    static t_u8 buf[256];

    return buf;
}

/* Start over: an empty arena over buf[0 .. size-1], no marks, no live bytes. */
static void fz_init(fz_t *f, t_u8 *buf, t_u32 size)
{
    t_arena_status_t st;
    t_u32 i;

    st = t_arena_init(&f->arena, buf, size);
    t_assert((st == T_ARENA_OK) ? T_TRUE : T_FALSE);
    f->buf = buf;
    f->size = size;
    f->used = 0U;
    f->next_tag = 1U;
    for (i = 0U; i < 8U; ++i) {
        f->marks[i] = 0U;
        f->mark_set[i] = T_FALSE;
    }
    /* Padding bytes are never written, so buf and the shadow start equal. */
    for (i = 0U; i < 256U; ++i) {
        f->tag[i] = (t_u8)0U;
        buf[i] = (t_u8)0U;
    }
}

/*
 * Predict one allocation without touching the model: ERR_ARG for n == 0 or an
 * invalid align, NOMEM when padding plus n does not fit, else the offset.
 */
static t_arena_status_t fz_alloc_model(const fz_t *f, t_u32 n, t_u32 align, t_u32 *off)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;
    t_u32 mask;
    t_u32 pad;
    t_u32 rem;

    if ((n != 0U) && (align >= 1U) && (align <= (t_u32)T_ARENA_ALIGN_MAX) &&
        ((align & (align - 1U)) == 0U)) {
        mask = align - 1U;
        pad = (align - (f->used & mask)) & mask;
        rem = f->size - f->used;
        st = T_ARENA_NOMEM;
        if ((pad <= rem) && (n <= (rem - pad))) {
            *off = f->used + pad;
            st = T_ARENA_OK;
        }
    }
    return st;
}

/* 1 when any live byte differs from its owner tag, else 0. */
static t_u32 fz_live_bad(const fz_t *f)
{
    t_u32 k;
    t_u32 bad = 0U;

    for (k = 0U; k < f->used; ++k) {
        if (f->buf[k] != f->tag[k]) {
            bad = 1U;
        }
    }
    return bad;
}

/*
 * Run one operation (op_byte % 6) with argument arg on both the arena and the
 * model, then compare the whole visible state. Returns the mismatch count.
 */
static t_u32 run_op(fz_t *f, t_u32 op_byte, t_u32 arg)
{
    t_u32 op = op_byte % 6U;
    t_u32 n = arg % 80U;
    t_u32 align = (t_u32)T_ARENA_ALIGN_DEFAULT;
    t_u32 prev = f->used;
    t_u32 off = 0U;
    t_u32 slot = arg % 8U;
    t_u32 m = 0U;
    t_u32 bad = 0U;
    t_u32 i;
    t_arena_status_t want = T_ARENA_OK;
    t_arena_status_t got = T_ARENA_OK;
    t_arena_mark_t mk;
    t_arena_mark_t rm;
    t_u8 *p = NULL;
    t_u8 t = (t_u8)f->next_tag;

    mk.used = 0U;
    rm.used = 0U;
    if ((arg & 0x100U) != 0U) {
        n = (t_u32)0xFFFFFFFFU - (arg % 3U);
    }
    if (op == 1U) {
        align = 1U << (arg % 14U);
    }
    if (op <= 2U) {
        want = fz_alloc_model(f, n, align, &off);
        if (op == 0U) {
            got = t_arena_alloc(&f->arena, n, &p);
        } else if (op == 1U) {
            got = t_arena_alloc_aligned(&f->arena, n, align, &p);
        } else {
            got = t_arena_alloc_zero(&f->arena, n, &p);
        }
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (want == T_ARENA_OK) {
            if (off < prev) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (p != &f->buf[off]) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            if (op == 2U) {
                for (i = 0U; i < n; ++i) {
                    if (p[i] != (t_u8)0U) {
                        bad = t_wrap_add_u32(bad, 1U);
                    }
                }
            }
            for (i = 0U; i < n; ++i) {
                f->buf[off + i] = t;
                f->tag[off + i] = t;
            }
            f->used = off + n;
        } else {
            if (p != NULL) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
        f->next_tag = t_wrap_add_u32(f->next_tag, 1U);
        if (f->next_tag > 255U) {
            f->next_tag = 1U;
        }
    } else if (op == 3U) {
        got = t_arena_mark(&f->arena, &mk);
        if (got != T_ARENA_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        } else {
            if (mk.used != f->used) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            f->marks[slot] = mk.used;
            f->mark_set[slot] = T_TRUE;
        }
    } else if (op == 4U) {
        if (f->mark_set[slot] == T_TRUE) {
            m = f->marks[slot];
        }
        rm.used = m;
        want = (m > f->used) ? T_ARENA_ERR_ARG : T_ARENA_OK;
        got = t_arena_rewind(&f->arena, rm);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (want == T_ARENA_OK) {
            f->used = m;
        }
    } else {
        got = t_arena_reset(&f->arena);
        if (got != T_ARENA_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        f->used = 0U;
    }
    if (t_arena_used(&f->arena) != f->used) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (t_arena_remaining(&f->arena) != (f->size - f->used)) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (fz_live_bad(f) != 0U) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    t_assert((f->used <= f->size) ? T_TRUE : T_FALSE);
    return bad;
}

/*
 * Chain model (CP 7.3): four static stores of 24, 8, 64 and 40 bytes, appended to a
 * chain arena with t_arena_add_chunk. fzc_t mirrors the documented contract
 * (current chunk first with alignment padding, then the first later chunk
 * where the block fits at offset 0, else NOMEM) and shadows the bytes of
 * every live block with the tag of its owning allocation, so a misplaced
 * write, a revived byte or a lost tag shows up as a mismatch.
 */

/* Four chunk buffers of 64 bytes each (the largest chunk size). */
static t_u8 fzc_store[4][64];

/* The descriptor table the chain arena writes on add_chunk. */
static t_arena_chunk_t fzc_desc[4];

/* Chunk sizes in add order. */
static const t_u32 fzc_size[4] = { 24U, 8U, 64U, 40U };

/*
 * The chain model: the real arena, the chain length, the current chunk and
 * its used count, a ring of eight marks (chunk + offset), the shadow tags of
 * every chunk and the next tag value (1..255, 0 means "free").
 */
typedef struct fzc_t {
    t_arena_t arena;
    t_u32 n;
    t_u32 cur;
    t_u32 used;
    t_u32 marks_chunk[8];
    t_u32 marks_used[8];
    t_u32 n_marks;
    t_u8 tag[4][64];
    t_u8 next_tag;
} fzc_t;

/* Start over: an empty chain over fzc_desc, no chunks, no live bytes. */
static void fzc_init(fzc_t *m)
{
    t_arena_status_t st;
    t_u32 i;
    t_u32 j;

    st = t_arena_init_chain(&m->arena, fzc_desc, 4U);
    t_assert((st == T_ARENA_OK) ? T_TRUE : T_FALSE);
    m->n = 0U;
    m->cur = 0U;
    m->used = 0U;
    m->n_marks = 0U;
    m->next_tag = (t_u8)1U;
    for (i = 0U; i < 8U; ++i) {
        m->marks_chunk[i] = 0U;
        m->marks_used[i] = 0U;
    }
    for (i = 0U; i < 4U; ++i) {
        fzc_desc[i].buf = NULL;
        fzc_desc[i].size = 0U;
        for (j = 0U; j < 64U; ++j) {
            fzc_store[i][j] = (t_u8)0U;
            m->tag[i][j] = (t_u8)0U;
        }
    }
}

/* Bytes consumed by the model: the chunks before cur plus used, padding included. */
static t_u32 fzc_used_total(const fzc_t *m)
{
    t_u32 k;
    t_u32 s = 0U;

    for (k = 0U; (k < m->cur) && (k < 4U) && (k < m->n); ++k) {
        s = t_wrap_add_u32(s, fzc_size[k]);
    }
    return t_wrap_add_u32(s, m->used);
}

/* Bytes not consumed by the model: total chain size minus the used total. */
static t_u32 fzc_remain(const fzc_t *m)
{
    t_u32 k;
    t_u32 s = 0U;
    t_u32 total = 0U;

    for (k = 0U; (k < m->n) && (k < 4U); ++k) {
        total = t_wrap_add_u32(total, fzc_size[k]);
    }
    s = fzc_used_total(m);
    return total - s;
}

/*
 * 1 when a live byte no longer holds its owner tag. Chunks below cur are
 * live up to their size, cur up to used; bytes whose tag is 0 are padding or
 * free space and are not checked (they are never written by the arena).
 */
static t_u32 fzc_live_bad(const fzc_t *m)
{
    t_u32 k;
    t_u32 j;
    t_u32 lim;
    t_u32 bad = 0U;

    for (k = 0U; k < 4U; ++k) {
        lim = 0U;
        if (k < m->cur) {
            lim = fzc_size[k];
        } else if (k == m->cur) {
            lim = m->used;
        } else {
            lim = 0U;
        }
        for (j = 0U; (j < lim) && (j < 64U); ++j) {
            if (m->tag[k][j] != (t_u8)0U) {
                if (fzc_store[k][j] != m->tag[k][j]) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
            }
        }
    }
    return bad;
}

/* Drop the tags at and above (ck, from) plus every tag of the later chunks. */
static void fzc_clear_above(fzc_t *m, t_u32 ck, t_u32 from)
{
    t_u32 k;
    t_u32 j;

    for (k = 0U; k < 4U; ++k) {
        for (j = 0U; j < 64U; ++j) {
            if (k > ck) {
                m->tag[k][j] = (t_u8)0U;
            } else if ((k == ck) && (j >= from)) {
                m->tag[k][j] = (t_u8)0U;
            }
        }
    }
}

/*
 * Predict one allocation. ERR_ARG for n == 0 or an invalid align, NOMEM for
 * an empty chain or when neither cur (with padding) nor any later chunk at
 * offset 0 can hold the block, else the chunk and offset chosen.
 */
static t_arena_status_t fzc_alloc_model(const fzc_t *m, t_u32 n, t_u32 align,
                                       t_u32 *ck, t_u32 *off)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;
    t_u32 mask;
    t_u32 pad;
    t_u32 rem;
    t_u32 k;

    if ((n != 0U) && (align >= 1U) && (align <= (t_u32)T_ARENA_ALIGN_MAX) &&
        ((align & (align - 1U)) == 0U)) {
        st = T_ARENA_NOMEM;
        if ((m->n != 0U) && (m->cur < m->n) && (m->used <= fzc_size[m->cur])) {
            mask = align - 1U;
            pad = (align - (m->used & mask)) & mask;
            rem = fzc_size[m->cur] - m->used;
            if ((pad <= rem) && (n <= (rem - pad))) {
                *ck = m->cur;
                *off = m->used + pad;
                st = T_ARENA_OK;
            } else {
                for (k = m->cur + 1U; k < m->n; ++k) {
                    if ((st == T_ARENA_NOMEM) && (n <= fzc_size[k])) {
                        *ck = k;
                        *off = 0U;
                        st = T_ARENA_OK;
                    }
                }
            }
        }
    }
    return st;
}

/*
 * Run one operation (r % 7: add_chunk, alloc, alloc_aligned, alloc_zero,
 * mark, rewind, reset) on both the real chain arena and the model, then
 * compare status, mark, pointer, zero fill, used, remaining and every live
 * byte. Returns the mismatch count.
 */
static t_u32 fzc_step(fzc_t *m, t_u32 r)
{
    t_u32 op = r % 7U;
    t_u32 n = 1U + ((r >> 4) % 70U);
    t_u32 align = (t_u32)T_ARENA_ALIGN_DEFAULT;
    t_u32 ck = 0U;
    t_u32 off = 0U;
    t_u32 slot = 0U;
    t_u32 k = 0U;
    t_u32 j = 0U;
    t_u32 mc = 0U;
    t_u32 mu = 0U;
    t_u32 bad = 0U;
    t_u8 t = (t_u8)0U;
    t_arena_status_t want = T_ARENA_OK;
    t_arena_status_t got = T_ARENA_OK;
    t_arena_mark_t mk;
    t_arena_mark_t rm;
    t_u8 *p = NULL;

    mk.chunk = 0U;
    mk.used = 0U;
    rm.chunk = 0U;
    rm.used = 0U;

    /* The state left by the previous op must still be intact. */
    if (fzc_live_bad(m) != 0U) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (op == 2U) {
        align = 1U << ((r >> 8) % 7U);
    }
    if (op == 0U) {
        k = m->n;
        if (k < 4U) {
            got = t_arena_add_chunk(&m->arena, fzc_store[k], fzc_size[k]);
            want = T_ARENA_OK;
        } else {
            got = t_arena_add_chunk(&m->arena, fzc_store[0], fzc_size[0]);
            want = T_ARENA_NOCHUNKS;
        }
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (got == T_ARENA_OK) {
            if (k == 0U) {
                m->cur = 0U;
                m->used = 0U;
            }
            m->n = k + 1U;
        }
    } else if (op <= 3U) {
        want = fzc_alloc_model(m, n, align, &ck, &off);
        if (op == 1U) {
            got = t_arena_alloc(&m->arena, n, &p);
        } else if (op == 2U) {
            got = t_arena_alloc_aligned(&m->arena, n, align, &p);
        } else {
            got = t_arena_alloc_zero(&m->arena, n, &p);
        }
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (want == T_ARENA_OK) {
            if ((ck >= 4U) || ((off + n) > 64U)) {
                bad = t_wrap_add_u32(bad, 1U);
            } else {
                /* The block may only land on bytes the model calls free. */
                for (j = 0U; j < n; ++j) {
                    if (m->tag[ck][off + j] != (t_u8)0U) {
                        bad = t_wrap_add_u32(bad, 1U);
                    }
                }
                if (p != &fzc_store[ck][off]) {
                    bad = t_wrap_add_u32(bad, 1U);
                }
                if (op == 3U) {
                    for (j = 0U; j < n; ++j) {
                        if (p[j] != (t_u8)0U) {
                            bad = t_wrap_add_u32(bad, 1U);
                        }
                    }
                }
                t = m->next_tag;
                for (j = 0U; j < n; ++j) {
                    m->tag[ck][off + j] = t;
                    fzc_store[ck][off + j] = t;
                }
                m->cur = ck;
                m->used = off + n;
            }
            m->next_tag = (t_u8)((t_u32)m->next_tag + 1U);
            if (m->next_tag == (t_u8)0U) {
                m->next_tag = (t_u8)1U;
            }
        } else {
            if (p != NULL) {
                bad = t_wrap_add_u32(bad, 1U);
            }
        }
    } else if (op == 4U) {
        got = t_arena_mark(&m->arena, &mk);
        if (got != T_ARENA_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        } else {
            if ((mk.chunk != m->cur) || (mk.used != m->used)) {
                bad = t_wrap_add_u32(bad, 1U);
            }
            slot = m->n_marks % 8U;
            m->marks_chunk[slot] = m->cur;
            m->marks_used[slot] = m->used;
            m->n_marks = t_wrap_add_u32(m->n_marks, 1U);
        }
    } else if (op == 5U) {
        if (m->n_marks == 0U) {
            mc = 0U;
            mu = 0U;
        } else {
            slot = (r >> 11) % ((m->n_marks < 8U) ? m->n_marks : 8U);
            mc = m->marks_chunk[slot];
            mu = m->marks_used[slot];
        }
        /* A mark at or below the current position rewinds; one ahead does not. */
        want = T_ARENA_ERR_ARG;
        if ((mc == m->cur) && (mu <= m->used)) {
            want = T_ARENA_OK;
        } else if ((mc < m->cur) && (mc < 4U) && (mu <= fzc_size[mc])) {
            want = T_ARENA_OK;
        } else {
            want = T_ARENA_ERR_ARG;
        }
        rm.chunk = mc;
        rm.used = mu;
        got = t_arena_rewind(&m->arena, rm);
        if (got != want) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        if (got == T_ARENA_OK) {
            m->cur = mc;
            m->used = mu;
            fzc_clear_above(m, mc, mu);
        }
    } else {
        got = t_arena_reset(&m->arena);
        if (got != T_ARENA_OK) {
            bad = t_wrap_add_u32(bad, 1U);
        }
        m->cur = 0U;
        m->used = 0U;
        fzc_clear_above(m, 0U, 0U);
    }
    if (t_arena_used(&m->arena) != fzc_used_total(m)) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (t_arena_remaining(&m->arena) != fzc_remain(m)) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    if (fzc_live_bad(m) != 0U) {
        bad = t_wrap_add_u32(bad, 1U);
    }
    t_assert((m->cur < 4U) ? T_TRUE : T_FALSE);
    t_assert(((m->n == 0U) || (m->used <= fzc_size[m->cur])) ? T_TRUE : T_FALSE);
    return bad;
}

/* Drive `steps` modelled chain operations from the LCG seeded with `seed`. */
static t_u32 fzc_run(t_u32 seed, t_u32 steps)
{
    fzc_t m;
    t_u32 x = seed;
    t_u32 i;
    t_u32 bad = 0U;

    fzc_init(&m);
    for (i = 0U; i < steps; ++i) {
        x = t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
        if ((i % 96U) == 0U) {
            fzc_init(&m);
        }
        bad = t_wrap_add_u32(bad, fzc_step(&m, x));
    }
    return bad;
}

/*
 * Feed the free-form input to the chain model: each two bytes form one r
 * (low byte first), never more than 8192 bytes.
 */
static t_u32 fzc_run_bytes(const t_u8 *data, size_t size)
{
    fzc_t m;
    t_u32 i = 0U;
    t_u32 r;
    t_u32 bad = 0U;

    fzc_init(&m);
    while ((i < size) && (i < 8192U)) {
        r = (t_u32)data[i];
        if ((i + 1U) < size) {
            r = t_wrap_add_u32(r, t_wrap_mul_u32((t_u32)data[i + 1U], 256U));
        }
        bad = t_wrap_add_u32(bad, fzc_step(&m, r));
        i = i + 2U;
    }
    return bad;
}

/* Drive `steps` modelled operations from the LCG seeded with `seed`. */
t_u32 t_arena_fuzz_model(t_u32 seed, t_u32 steps)
{
    fz_t f;
    t_u32 x = seed;
    t_u32 i;
    t_u32 bad = 0U;

    fz_init(&f, fz_buffer(), 256U);
    for (i = 0U; i < steps; ++i) {
        x = t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
        if ((i % 64U) == 0U) {
            fz_init(&f, fz_buffer(), (x >> 8) % 257U);
        }
        bad = t_wrap_add_u32(bad, run_op(&f, (x >> 24) & 0xFFU, x & 0xFFFFU));
    }
    /* The same seed and step count drive the chain model. */
    bad = t_wrap_add_u32(bad, fzc_run(seed, steps));
    return bad;
}

/* Consume two bytes per operation (op, arg); no mismatch may ever occur. */
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    fz_t f;
    t_u32 i = 0U;
    t_u32 op;
    t_u32 arg;
    t_u32 bad = 0U;

    fz_init(&f, fz_buffer(), 256U);
    while ((i < size) && (i < 8192U)) {
        op = (t_u32)data[i];
        arg = 0U;
        if ((i + 1U) < size) {
            arg = (t_u32)data[i + 1U];
        }
        bad = t_wrap_add_u32(bad, run_op(&f, op, arg));
        i = i + 2U;
    }
    bad = t_wrap_add_u32(bad, fzc_run_bytes(data, size));
    t_assert((bad == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
