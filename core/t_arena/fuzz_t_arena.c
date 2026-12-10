/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_arena.h"

/*
 * Reference-model comparison harness for the bump arena (CP 7.2). A tiny model
 * of the documented contract (fz_t) predicts every status and offset; run_op
 * applies one operation to both the real arena and the model, compares status,
 * used, remaining, the returned pointer, alloc_zero contents and the
 * non-overlap rule, then checks that every live byte still holds the tag of the
 * allocation that owns it. Each failed comparison adds one to the mismatch
 * count run_op returns. No system call, no recursion, no wrapping arithmetic.
 */

int LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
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
    return bad;
}

/* Consume two bytes per operation (op, arg); no mismatch may ever occur. */
int LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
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
    t_assert((bad == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
