/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef RINGBUF_H
#define RINGBUF_H

#include "tartarus.h"

/* The result of a ringbuf call. */
typedef enum {
    RINGBUF_OK = 0,
    RINGBUF_ERR_ARG = -1,
    RINGBUF_ERR_FULL = -2,
    RINGBUF_ERR_EMPTY = -3
} t_ringbuf_status_t;

/* Bounded byte ring-buffer state backed by caller-owned storage. */
typedef struct t_ringbuf_s {
    t_u8 *storage;
    t_u32 capacity;
    t_u32 head;
    t_u32 tail;
    t_u32 count;
} t_ringbuf_t;

/* Initialize ringbuf over backing[0..capacity-1]. Returns RINGBUF_OK or RINGBUF_ERR_ARG. */
t_ringbuf_status_t ringbuf_init(t_ringbuf_t *rb, t_u8 *backing, t_u32 capacity);

/* Push one byte into rb. Returns RINGBUF_OK, RINGBUF_ERR_ARG, or RINGBUF_ERR_FULL. */
t_ringbuf_status_t ringbuf_push(t_ringbuf_t *rb, t_u8 byte);

/* Pop oldest byte from rb into *out_byte.
 * Returns RINGBUF_OK, RINGBUF_ERR_ARG, or RINGBUF_ERR_EMPTY. */
t_ringbuf_status_t ringbuf_pop(t_ringbuf_t *rb, t_u8 *out_byte);

/* Copy oldest byte into *out_byte without removing it. Returns RINGBUF_OK or RB_ERR_*. */
t_ringbuf_status_t ringbuf_peek(const t_ringbuf_t *rb, t_u8 *out_byte);

/* Return current stored byte count (0 if rb is NULL). */
t_u32 ringbuf_count(const t_ringbuf_t *rb);

/* Return configured capacity in bytes (0 if rb is NULL). */
t_u32 ringbuf_capacity(const t_ringbuf_t *rb);

/* Return T_TRUE if rb is empty or NULL, T_FALSE otherwise. */
t_bool ringbuf_is_empty(const t_ringbuf_t *rb);

/* Return T_TRUE if rb is at capacity, T_FALSE otherwise. */
t_bool ringbuf_is_full(const t_ringbuf_t *rb);

#endif /* RINGBUF_H */
