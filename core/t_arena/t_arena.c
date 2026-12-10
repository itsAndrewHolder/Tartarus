/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_arena.h"

/*
 * Bump allocator over caller-supplied storage (CP 7.2); the contract is in
 * t_arena.h. State is three fields: buf, size and used, with
 * used <= size at every exit. All positions are t_u32 offsets from buf; the
 * only pointer formed is &buf[off] with off < size. No operation can wrap:
 * the padding is checked against size - used before it is added, and the
 * block length against what is left after the padding.
 */

/* T_TRUE when a is a usable arena: not NULL, buf set and used within size. */
static t_bool arena_valid(const t_arena_t *a)
{
    t_bool ok = T_FALSE;

    if (a != NULL) {
        if ((a->buf != NULL) && (a->used <= a->size)) {
            ok = T_TRUE;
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
 * a valid arena. pad = (align - used mod align) mod align is below align, so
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

/* Shared front end: argument checks, then arena_take; *out is NULL unless OK. */
static t_arena_status_t arena_alloc_at(t_arena_t *a, t_u32 n, t_u32 align, t_u8 **out)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if (out != NULL) {
        *out = NULL;
        if ((arena_valid(a) == T_TRUE) && (n != 0U) && (arena_align_ok(align) == T_TRUE)) {
            st = arena_take(a, n, align, out);
        }
    }
    return st;
}

t_arena_status_t t_arena_init(t_arena_t *a, t_u8 *buf, t_u32 size)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if ((a != NULL) && (buf != NULL)) {
        a->buf = buf;
        a->size = size;
        a->used = 0U;
        st = T_ARENA_OK;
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
        t_u32 i;

        t_assert((p != NULL) ? T_TRUE : T_FALSE);
        for (i = 0U; i < n; ++i) {
            p[i] = (t_u8)0U;
        }
    }
    return st;
}

t_arena_status_t t_arena_mark(const t_arena_t *a, t_arena_mark_t *m)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if ((m != NULL) && (arena_valid(a) == T_TRUE)) {
        m->used = a->used;
        st = T_ARENA_OK;
    }
    return st;
}

t_arena_status_t t_arena_rewind(t_arena_t *a, t_arena_mark_t m)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if (arena_valid(a) == T_TRUE) {
        if (m.used <= a->used) {
            a->used = m.used;
            st = T_ARENA_OK;
        }
    }
    return st;
}

t_arena_status_t t_arena_reset(t_arena_t *a)
{
    t_arena_status_t st = T_ARENA_ERR_ARG;

    if (arena_valid(a) == T_TRUE) {
        a->used = 0U;
        st = T_ARENA_OK;
    }
    return st;
}

t_u32 t_arena_used(const t_arena_t *a)
{
    t_u32 r = 0U;

    if (arena_valid(a) == T_TRUE) {
        r = a->used;
    }
    return r;
}

t_u32 t_arena_remaining(const t_arena_t *a)
{
    t_u32 r = 0U;

    if (arena_valid(a) == T_TRUE) {
        r = a->size - a->used;
    }
    return r;
}
