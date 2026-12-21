/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_ring.h"

/*
 * Circular distance from rd to w in the 2-cycle space [0, 2 * cap).
 * Both w and rd are below 2 * cap and cap <= T_RING_MAX_CAPACITY, so
 * 2 * cap <= 32768 and no addition or subtraction can overflow.
 */
static t_u32 ring_distance(t_u32 w, t_u32 rd, t_u32 cap)
{
    t_u32 d;

    if (w >= rd) {
        d = w - rd;
    } else {
        t_u32 cap2 = cap + cap;
        d = (cap2 - rd) + w;
    }
    return d;
}

/* Map a 2-cycle index in [0, 2 * cap) to a physical slot in [0, cap). */
static t_u32 ring_slot(t_u32 idx, t_u32 cap)
{
    return (idx < cap) ? idx : (idx - cap);
}

/* Advance a 2-cycle index by 1, wrapping 2 * cap back to 0. */
static t_u32 ring_advance(t_u32 idx, t_u32 cap)
{
    t_u32 cap2 = cap + cap;
    t_u32 next = idx + 1U;

    if (next >= cap2) {
        next = 0U;
    }
    return next;
}

/* Validate immutable backing/capacity/elem_size arguments. */
static t_bool ring_params_ok(const t_u8 *backing, t_u32 capacity, t_u32 elem_size)
{
    if ((backing == NULL) || (capacity == 0U) || (capacity > (t_u32)T_RING_MAX_CAPACITY)) {
        return T_FALSE;
    }
    if ((elem_size == 0U) || (elem_size > (t_u32)T_RING_MAX_ELEM_SIZE)) {
        return T_FALSE;
    }
    return T_TRUE;
}

/*
 * Single-snapshot structural check of *r: acquires write_idx and read_idx
 * once each so producer/consumer observe published slots without TOCTOU.
 */
static t_bool ring_snapshot(const t_ring_t *r, t_u32 *out_w, t_u32 *out_rd,
                            t_u32 *out_dist)
{
    t_u32 cap2;
    t_u32 w;
    t_u32 rd;
    t_u32 dist;

    t_assert(((out_w != NULL) && (out_rd != NULL) && (out_dist != NULL))
             ? T_TRUE : T_FALSE);
    if ((r == NULL) || (ring_params_ok(r->storage, r->capacity, r->elem_size) != T_TRUE)) {
        return T_FALSE;
    }
    cap2 = r->capacity + r->capacity;
    w = t_atomic_u32_load_acquire(&r->write_idx);
    rd = t_atomic_u32_load_acquire(&r->read_idx);
    if ((w >= cap2) || (rd >= cap2)) {
        return T_FALSE;
    }
    dist = ring_distance(w, rd, r->capacity);
    if (dist > r->capacity) {
        return T_FALSE;
    }
    *out_w = w;
    *out_rd = rd;
    *out_dist = dist;
    return T_TRUE;
}

t_ring_status_t t_ring_init(t_ring_t *r, t_u8 *backing, t_u32 capacity,
                            t_u32 elem_size)
{
    if ((r == NULL) || (ring_params_ok(backing, capacity, elem_size) != T_TRUE)) {
        return T_RING_BAD_ARG;
    }
    r->storage = backing;
    r->capacity = capacity;
    r->elem_size = elem_size;
    t_atomic_u32_init(&r->write_idx, 0U);
    t_atomic_u32_init(&r->read_idx, 0U);
    r->write_reserved = T_FALSE;
    t_assert((r->capacity <= (t_u32)T_RING_MAX_CAPACITY) ? T_TRUE : T_FALSE);
    return T_RING_OK;
}

t_ring_status_t t_ring_reserve(t_ring_t *r, t_u8 **out_slot)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;
    t_u32 slot;
    t_u32 off;

    if (out_slot == NULL) {
        return T_RING_BAD_ARG;
    }
    *out_slot = NULL;
    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return T_RING_BAD_ARG;
    }
    if (dist >= r->capacity) {
        return T_RING_FULL;
    }
    slot = ring_slot(w, r->capacity);
    t_assert((slot < r->capacity) ? T_TRUE : T_FALSE);
    off = slot * r->elem_size;
    *out_slot = &r->storage[off];
    r->write_reserved = T_TRUE;
    return T_RING_OK;
}

t_ring_status_t t_ring_commit(t_ring_t *r)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;
    t_u32 next;

    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return T_RING_BAD_ARG;
    }
    if (r->write_reserved != T_TRUE) {
        return T_RING_BAD_ARG;
    }
    r->write_reserved = T_FALSE;
    if (dist >= r->capacity) {
        return T_RING_FULL;
    }
    next = ring_advance(w, r->capacity);
    t_assert((next < (r->capacity + r->capacity)) ? T_TRUE : T_FALSE);
    t_atomic_u32_store_release(&r->write_idx, next);
    return T_RING_OK;
}

t_ring_status_t t_ring_peek(const t_ring_t *r, const t_u8 **out_slot)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;
    t_u32 slot;
    t_u32 off;

    if (out_slot == NULL) {
        return T_RING_BAD_ARG;
    }
    *out_slot = NULL;
    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return T_RING_BAD_ARG;
    }
    if (dist == 0U) {
        return T_RING_EMPTY;
    }
    slot = ring_slot(rd, r->capacity);
    t_assert((slot < r->capacity) ? T_TRUE : T_FALSE);
    off = slot * r->elem_size;
    *out_slot = &r->storage[off];
    return T_RING_OK;
}

t_ring_status_t t_ring_release(t_ring_t *r)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;
    t_u32 next;

    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return T_RING_BAD_ARG;
    }
    if (dist == 0U) {
        return T_RING_EMPTY;
    }
    next = ring_advance(rd, r->capacity);
    t_assert((next < (r->capacity + r->capacity)) ? T_TRUE : T_FALSE);
    t_atomic_u32_store_release(&r->read_idx, next);
    return T_RING_OK;
}

t_ring_status_t t_ring_push(t_ring_t *r, const t_u8 *elem)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;
    t_u8 *slot = NULL;
    t_ring_status_t st;
    t_u32 i;

    if ((ring_snapshot(r, &w, &rd, &dist) != T_TRUE) || (elem == NULL)
        || (r->write_reserved == T_TRUE)) {
        return T_RING_BAD_ARG;
    }
    st = t_ring_reserve(r, &slot);
    if ((st != T_RING_OK) || (slot == NULL)) {
        return (st != T_RING_OK) ? st : T_RING_BAD_ARG;
    }
    t_assert((r->write_reserved == T_TRUE) ? T_TRUE : T_FALSE);
    for (i = 0U; i < r->elem_size; ++i) {
        slot[i] = elem[i];
    }
    return t_ring_commit(r);
}

t_ring_status_t t_ring_pop(t_ring_t *r, t_u8 *out_elem)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;
    const t_u8 *slot = NULL;
    t_ring_status_t st;
    t_u32 i;

    if ((ring_snapshot(r, &w, &rd, &dist) != T_TRUE) || (out_elem == NULL)) {
        return T_RING_BAD_ARG;
    }
    st = t_ring_peek(r, &slot);
    if ((st != T_RING_OK) || (slot == NULL)) {
        return (st != T_RING_OK) ? st : T_RING_BAD_ARG;
    }
    t_assert((r->elem_size > 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < r->elem_size; ++i) {
        out_elem[i] = slot[i];
    }
    return t_ring_release(r);
}

t_u32 t_ring_count(const t_ring_t *r)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;

    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return 0U;
    }
    return dist;
}

t_u32 t_ring_capacity(const t_ring_t *r)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;

    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return 0U;
    }
    return r->capacity;
}

t_u32 t_ring_elem_size(const t_ring_t *r)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;

    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return 0U;
    }
    return r->elem_size;
}

t_bool t_ring_is_empty(const t_ring_t *r)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;

    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return T_TRUE;
    }
    return (dist == 0U) ? T_TRUE : T_FALSE;
}

t_bool t_ring_is_full(const t_ring_t *r)
{
    t_u32 w = 0U;
    t_u32 rd = 0U;
    t_u32 dist = 0U;

    if (ring_snapshot(r, &w, &rd, &dist) != T_TRUE) {
        return T_FALSE;
    }
    return (dist >= r->capacity) ? T_TRUE : T_FALSE;
}
