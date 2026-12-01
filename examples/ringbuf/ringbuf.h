/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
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

struct t_ringbuf_s {
    t_u8 *storage;
    t_u32 capacity;
    t_u32 head;
    t_u32 tail;
    t_u32 count;
};

typedef struct t_ringbuf_s t_ringbuf_t;

int rb_init(t_ringbuf_t *rb, t_u8 *backing, t_u32 capacity);
int rb_push(t_ringbuf_t *rb, t_u8 byte);
int rb_pop(t_ringbuf_t *rb, t_u8 *out_byte);
int rb_peek(const t_ringbuf_t *rb, t_u8 *out_byte);
t_u32 rb_count(const t_ringbuf_t *rb);
t_u32 rb_capacity(const t_ringbuf_t *rb);
t_bool rb_is_empty(const t_ringbuf_t *rb);
t_bool rb_is_full(const t_ringbuf_t *rb);

#ifdef __cplusplus
}
#endif

#endif /* RINGBUF_H */
