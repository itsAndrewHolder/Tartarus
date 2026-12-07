/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef RINGBUF_H
#define RINGBUF_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

#define RB_OK       0
#define RB_ERR_ARG  (-1)
#define RB_ERR_FULL (-2)
#define RB_ERR_EMPTY (-3)

/* Bounded byte ring-buffer state backed by caller-owned storage. */
typedef struct t_ringbuf_s {
    t_u8 *storage;
    t_u32 capacity;
    t_u32 head;
    t_u32 tail;
    t_u32 count;
} t_ringbuf_t;

/* Initialize ringbuf over backing[0..capacity-1]. Returns RB_OK or RB_ERR_ARG. */
int ringbuf_init(t_ringbuf_t *rb, t_u8 *backing, t_u32 capacity);

/* Push one byte into rb. Returns RB_OK, RB_ERR_ARG, or RB_ERR_FULL. */
int ringbuf_push(t_ringbuf_t *rb, t_u8 byte);

/* Pop oldest byte from rb into *out_byte. Returns RB_OK, RB_ERR_ARG, or RB_ERR_EMPTY. */
int ringbuf_pop(t_ringbuf_t *rb, t_u8 *out_byte);

/* Copy oldest byte into *out_byte without removing it. Returns RB_OK or RB_ERR_*. */
int ringbuf_peek(const t_ringbuf_t *rb, t_u8 *out_byte);

/* Return current stored byte count (0 if rb is NULL). */
t_u32 ringbuf_count(const t_ringbuf_t *rb);

/* Return configured capacity in bytes (0 if rb is NULL). */
t_u32 ringbuf_capacity(const t_ringbuf_t *rb);

/* Return T_TRUE if rb is empty or NULL, T_FALSE otherwise. */
t_bool ringbuf_is_empty(const t_ringbuf_t *rb);

/* Return T_TRUE if rb is at capacity, T_FALSE otherwise. */
t_bool ringbuf_is_full(const t_ringbuf_t *rb);

#ifdef __cplusplus
}
#endif

#endif /* RINGBUF_H */
