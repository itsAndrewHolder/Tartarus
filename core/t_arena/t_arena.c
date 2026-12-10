/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_arena.h"

/*
 * Bump allocator over caller-supplied storage (CP 7.2, 7.3); the contract is
 * in t_arena.h. buf, size and used mirror the current chunk, with
 * used <= size and base + size <= total at every exit. All positions are
 * t_u32 offsets from a chunk's buffer; the only pointers formed are
 * &buf[off] with off < size and &chunks[k] with k < n_chunks. No operation
 * can wrap: the padding is checked against size - used before it is added,
 * the block length against what is left after the padding, and a chunk is
 * admitted only while the sizes of all chunks add up to at most 0xFFFFFFFF.
 */

/* T_TRUE when the chunk-table fields of a describe one of the two shapes. */
static t_bool arena_shape_ok(const t_arena_t *a)
{
    t_bool ok = T_FALSE;

    t_assert((a != NULL) ? T_TRUE : T_FALSE);
    if (a->chunks == NULL) {
        if ((a->buf != NULL) && (a->max_chunks == 1U) && (a->n_chunks == 1U) && (a->cur == 0U)) {
            ok = T_TRUE;
        }
    } else if (a->n_chunks == 0U) {
        if ((a->buf == NULL) && (a->cur == 0U) && (a->total == 0U)) {
            ok = T_TRUE;
        }
    } else {
        if ((a->buf != NULL) && (a->cur < a->n_chunks)) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/*
 * T_TRUE when a is a usable arena: not NULL, used within the current
 * chunk, base + size within total, the table not overfull and the shape
 * fields consistent.
 */
static t_bool arena_valid(const t_arena_t *a)
{
    t_bool ok = T_FALSE;

    if (a != NULL) {
        if ((a->used <= a->size) && (a->base <= a->total) && (a->size <= (a->total - a->base))
            && (a->max_chunks >= 1U) && (a->n_chunks <= a->max_chunks)) {
            ok = arena_shape_ok(a);
        }
    }
    return ok;
}

/* T_TRUE when align is a power of two from 1 to T_ARENA_ALIGN_MAX. */
static t_bool arena_align_ok(t_u32 align)
{
    t_bool ok = T_FALSE;

    if ((align >= 1U) && (align <= (t_u32)T_ARENA_ALIGN_MAX)) {
        if ((align & (align - 1U)) == 0U) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/*
 * Carve n bytes (n >= 1) at the next offset that is a multiple of align from
 * the current chunk of a valid arena. pad = (align - used mod align) mod align is below align, so
 * it never wraps; the fit test compares before anything is added. On NOMEM
 * nothing changes.
 */
static t_arena_status_t arena_take(t_arena_t *a, t_u32 n, t_u32 align, t_u8 **out)
{
    t_u32 mask = align - 1U;
    t_u32 rem = a->size - a->used;
    t_u32 pad = (align - (a->used & mask)) & mask;
    t_arena_status_t st = T_ARENA_NOMEM;

    t_assert((pad < align) ? T_TRUE : T_FALSE);
    if ((pad <= rem) && (n <= (rem - pad))) {
        t_u32 off = a->used + pad;

        t_assert(((off & mask) == 0U) ? T_TRUE : T_FALSE);
        t_assert((n <= (a->size - off)) ? T_TRUE : T_FALSE);
        *out = &a->buf[off];
        a->used = off + n;
        st = T_ARENA_OK;
    }
    return st;
}

/*
 * Switch to the first chunk after the current one that holds n bytes
 * (n >= 1) and hand out its first n bytes (offset 0 is aligned for every
 * alignment). skipped adds up the sizes of the chunks from cur to the one
 * before the switch; it stays within total - base, so base never wraps. On
 * NOMEM (a single-chunk arena, or no later chunk is large enough) nothing
 * changes. The loop runs over the whole table (bound n_chunks, not cur) so
 * a bounded model checker sees a constant trip count.
 */
static t_arena_status_t arena_next(t_arena_t *a, t_u32 n, t_u8 **out)
{
    t_arena_status_t st = T_ARENA_NOMEM;
    t_u32 skipped = a->size;
    t_u32 cur = a->cur;

    if (a->chunks != NULL) {
        t_u32 k;

        for (k = 0U; k < a->n_chunks; ++k) {
            const t_arena_chunk_t *c = &a->chunks[k];

            if ((k > cur) && (st == T_ARENA_NOMEM)) {
                if ((n <= c->size) && (c->buf != NULL)) {
                    t_assert((skipped <= (a->total - a->base)) ? T_TRUE : T_FALSE);
                    a->base = a->base + skipped;
                    a->cur = k;
                    a->buf = c->buf;
                    a->size = c->size;
                    a->used = n;
                    *out = &c->buf[0];
                    st = T_ARENA_OK;
                } else {
                    skipped = skipped + c->size;
                }
            }
        }
    }
    return st;
}

/*
 * Shared front end: argument checks, then the current chunk, then the later
 * ones; *out is NULL unless OK.
 */
static t_arena_status_t arena_alloc_at(t_arena_t *a, t_u32 n, t_u32 align, t_u8 **out)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if (out != NULL) {
        *out = NULL;
        if ((arena_valid(a) == T_TRUE) && (n != 0U) && (arena_align_ok(align) == T_TRUE)) {
            st = arena_take(a, n, align, out);
            if (st == T_ARENA_NOMEM) {
                st = arena_next(a, n, out);
            }
        }
        t_assert(((st == T_ARENA_OK) == (*out != NULL)) ? T_TRUE : T_FALSE);
    }
    return st;
}

/*
 * Make chunk k the current one at offset 0, with base the sizes of the
 * chunks before it added up. k < n_chunks in a chain that has chunks; k is
 * 0 otherwise (a single-chunk arena keeps its buffer, an empty chain stays
 * empty).
 */
static void arena_enter(t_arena_t *a, t_u32 k)
{
    t_u32 b = 0U;

    if ((a->chunks != NULL) && (a->n_chunks != 0U)) {
        t_u32 i;

        t_assert((k < a->n_chunks) ? T_TRUE : T_FALSE);
        /* Bound n_chunks, not k: a constant trip count for the model checker. */
        for (i = 0U; i < a->n_chunks; ++i) {
            if (i < k) {
                t_assert((a->chunks[i].size <= (a->total - b)) ? T_TRUE : T_FALSE);
                b = b + a->chunks[i].size;
            }
        }
        a->buf = a->chunks[k].buf;
        a->size = a->chunks[k].size;
    }
    a->cur = k;
    a->base = b;
    a->used = 0U;
}

t_arena_status_t t_arena_init(t_arena_t *a, t_u8 *buf, t_u32 size)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if ((a != NULL) && (buf != NULL)) {
        a->buf = buf;
        a->size = size;
        a->used = 0U;
        a->chunks = NULL;
        a->max_chunks = 1U;
        a->n_chunks = 1U;
        a->cur = 0U;
        a->base = 0U;
        a->total = size;
        t_assert(arena_valid(a));
        st = T_ARENA_OK;
    }
    return st;
}

t_arena_status_t t_arena_init_chain(t_arena_t *a, t_arena_chunk_t *chunks, t_u32 max_chunks)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if ((a != NULL) && (chunks != NULL) && (max_chunks != 0U)) {
        a->buf = NULL;
        a->size = 0U;
        a->used = 0U;
        a->chunks = chunks;
        a->max_chunks = max_chunks;
        a->n_chunks = 0U;
        a->cur = 0U;
        a->base = 0U;
        a->total = 0U;
        t_assert(arena_valid(a));
        st = T_ARENA_OK;
    }
    return st;
}

t_arena_status_t t_arena_add_chunk(t_arena_t *a, t_u8 *buf, t_u32 size)
{
    /* Largest t_u32: the bound on the sizes of all chunks of one arena added up. */
    const t_u32 u32_max = (t_u32)0xFFFFFFFFUL;
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if ((buf != NULL) && (arena_valid(a) == T_TRUE)) {
        if (a->n_chunks >= a->max_chunks) {
            st = T_ARENA_NOCHUNKS;
        } else if (size <= (u32_max - a->total)) {
            t_assert((a->chunks != NULL) ? T_TRUE : T_FALSE);
            a->chunks[a->n_chunks].buf = buf;
            a->chunks[a->n_chunks].size = size;
            a->n_chunks = a->n_chunks + 1U;
            a->total = a->total + size;
            if (a->n_chunks == 1U) {
                arena_enter(a, 0U);
            }
            st = T_ARENA_OK;
        } else {
            st = T_ARENA_ERR_ARG;
        }
    }
    return st;
}

t_arena_status_t t_arena_alloc(t_arena_t *a, t_u32 n, t_u8 **out)
{
    return arena_alloc_at(a, n, (t_u32)T_ARENA_ALIGN_DEFAULT, out);
}

t_arena_status_t t_arena_alloc_aligned(t_arena_t *a, t_u32 n, t_u32 align, t_u8 **out)
{
    return arena_alloc_at(a, n, align, out);
}

t_arena_status_t t_arena_alloc_zero(t_arena_t *a, t_u32 n, t_u8 **out)
{
    t_arena_status_t st = arena_alloc_at(a, n, (t_u32)T_ARENA_ALIGN_DEFAULT, out);

    if (st == T_ARENA_OK) {
        t_u8 *p = *out;

        t_assert((p != NULL) ? T_TRUE : T_FALSE);
        if (p != NULL) {
            t_u32 i;

            for (i = 0U; i < n; ++i) {
                p[i] = (t_u8)0U;
            }
        }
    }
    return st;
}

t_arena_status_t t_arena_mark(const t_arena_t *a, t_arena_mark_t *m)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if ((m != NULL) && (arena_valid(a) == T_TRUE)) {
        m->chunk = a->cur;
        m->used = a->used;
        st = T_ARENA_OK;
    }
    return st;
}

t_arena_status_t t_arena_rewind(t_arena_t *a, t_arena_mark_t m)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if (arena_valid(a) == T_TRUE) {
        if (m.chunk == a->cur) {
            if (m.used <= a->used) {
                a->used = m.used;
                st = T_ARENA_OK;
            }
        } else if (m.chunk < a->cur) {
            /* Only a chain moves past chunk 0, so chunks is set and m.chunk < n_chunks. */
            if (m.used <= a->chunks[m.chunk].size) {
                arena_enter(a, m.chunk);
                a->used = m.used;
                st = T_ARENA_OK;
            }
        } else {
            st = T_ARENA_ERR_ARG;
        }
        t_assert(arena_valid(a));
    }
    return st;
}

t_arena_status_t t_arena_reset(t_arena_t *a)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if (arena_valid(a) == T_TRUE) {
        arena_enter(a, 0U);
        st = T_ARENA_OK;
    }
    return st;
}

t_u32 t_arena_used(const t_arena_t *a)
{
    t_u32 r = 0U;

    if (arena_valid(a) == T_TRUE) {
        r = a->base + a->used;
    }
    return r;
}

t_u32 t_arena_remaining(const t_arena_t *a)
{
    t_u32 r = 0U;

    if (arena_valid(a) == T_TRUE) {
        r = a->total - (a->base + a->used);
    }
    return r;
}
