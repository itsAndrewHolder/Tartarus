/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "ringbuf.h"

static t_u32 rb_advance(t_u32 idx, t_u32 cap)
{
    t_u32 next;
    t_assert(cap > 0U);
    t_assert(idx < cap);
    next = idx + 1U;
    if (next >= cap) {
        next = 0U;
    }
    return next;
}

t_ringbuf_status_t ringbuf_init(t_ringbuf_t *rb, t_u8 *backing, t_u32 capacity)
{
    t_u32 i;

    if ((rb == NULL) || (backing == NULL) || (capacity == 0U)) {
        return RINGBUF_ERR_ARG;
    }
    t_assert(capacity <= 65536UL);

    rb->storage = backing;
    rb->capacity = capacity;
    rb->head = 0U;
    rb->tail = 0U;
    rb->count = 0U;

    for (i = 0U; i < capacity; ++i) {
        rb->storage[i] = 0U;
    }
    return RINGBUF_OK;
}

t_ringbuf_status_t ringbuf_push(t_ringbuf_t *rb, t_u8 byte)
{
    if ((rb == NULL) || (rb->storage == NULL) || (rb->capacity == 0U)) {
        return RINGBUF_ERR_ARG;
    }
    t_assert(rb->count <= rb->capacity);
    t_assert(rb->head < rb->capacity);

    if (rb->count >= rb->capacity) {
        return RINGBUF_ERR_FULL;
    }

    rb->storage[rb->head] = byte;
    rb->head = rb_advance(rb->head, rb->capacity);
    rb->count = rb->count + 1U;
    return RINGBUF_OK;
}

t_ringbuf_status_t ringbuf_pop(t_ringbuf_t *rb, t_u8 *out_byte)
{
    if ((rb == NULL) || (rb->storage == NULL) || (out_byte == NULL) || (rb->capacity == 0U)) {
        return RINGBUF_ERR_ARG;
    }
    t_assert(rb->count <= rb->capacity);
    t_assert(rb->tail < rb->capacity);

    if (rb->count == 0U) {
        return RINGBUF_ERR_EMPTY;
    }

    *out_byte = rb->storage[rb->tail];
    rb->storage[rb->tail] = 0U;
    rb->tail = rb_advance(rb->tail, rb->capacity);
    rb->count = rb->count - 1U;
    return RINGBUF_OK;
}

t_ringbuf_status_t ringbuf_peek(const t_ringbuf_t *rb, t_u8 *out_byte)
{
    if ((rb == NULL) || (rb->storage == NULL) || (out_byte == NULL) || (rb->capacity == 0U)) {
        return RINGBUF_ERR_ARG;
    }
    t_assert(rb->count <= rb->capacity);
    t_assert(rb->tail < rb->capacity);

    if (rb->count == 0U) {
        return RINGBUF_ERR_EMPTY;
    }
    *out_byte = rb->storage[rb->tail];
    return RINGBUF_OK;
}

t_u32 ringbuf_count(const t_ringbuf_t *rb)
{
    if (rb == NULL) {
        return 0U;
    }
    return rb->count;
}

t_u32 ringbuf_capacity(const t_ringbuf_t *rb)
{
    if (rb == NULL) {
        return 0U;
    }
    return rb->capacity;
}

t_bool ringbuf_is_empty(const t_ringbuf_t *rb)
{
    if (rb == NULL) {
        return T_TRUE;
    }
    return (rb->count == 0U) ? T_TRUE : T_FALSE;
}

t_bool ringbuf_is_full(const t_ringbuf_t *rb)
{
    if (rb == NULL) {
        return T_FALSE;
    }
    return (rb->count >= rb->capacity) ? T_TRUE : T_FALSE;
}
