/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "ringbuf.h"

int main(void)
{
    t_u8 buf[4];
    t_ringbuf_t rb;
    t_u8 out;
    t_u32 i;

    if (ringbuf_init(NULL, buf, 4U) != RINGBUF_ERR_ARG) {
        return 1;
    }
    if (ringbuf_init(&rb, NULL, 4U) != RINGBUF_ERR_ARG) {
        return 2;
    }
    if (ringbuf_init(&rb, buf, 0U) != RINGBUF_ERR_ARG) {
        return 3;
    }
    if (ringbuf_init(&rb, buf, 4U) != RINGBUF_OK) {
        return 4;
    }
    if ((ringbuf_is_empty(&rb) != T_TRUE) || (ringbuf_is_full(&rb) != T_FALSE)) {
        return 5;
    }
    if (ringbuf_capacity(&rb) != 4U) {
        return 6;
    }
    if (ringbuf_pop(&rb, &out) != RINGBUF_ERR_EMPTY) {
        return 7;
    }

    for (i = 0U; i < 4U; ++i) {
        if (ringbuf_push(&rb, (t_u8)(10U + i)) != RINGBUF_OK) {
            return 8;
        }
    }
    if ((ringbuf_is_full(&rb) != T_TRUE) || (ringbuf_count(&rb) != 4U)) {
        return 9;
    }
    t_emit_u32("rb_pushed", ringbuf_count(&rb));
    if (ringbuf_push(&rb, 99U) != RINGBUF_ERR_FULL) {
        return 10;
    }
    if ((ringbuf_peek(&rb, &out) != RINGBUF_OK) || (out != 10U)) {
        return 11;
    }
    t_emit_u32("rb_peek", (t_u32)out);

    /* Pop 2, wrap around, push 2 more */
    if ((ringbuf_pop(&rb, &out) != RINGBUF_OK) || (out != 10U)) {
        return 12;
    }
    if ((ringbuf_pop(&rb, &out) != RINGBUF_OK) || (out != 11U)) {
        return 13;
    }
    if (ringbuf_push(&rb, 42U) != RINGBUF_OK) {
        return 14;
    }
    if (ringbuf_push(&rb, 43U) != RINGBUF_OK) {
        return 15;
    }

    if ((ringbuf_pop(&rb, &out) != RINGBUF_OK) || (out != 12U)) {
        return 16;
    }
    if ((ringbuf_pop(&rb, &out) != RINGBUF_OK) || (out != 13U)) {
        return 17;
    }
    if ((ringbuf_pop(&rb, &out) != RINGBUF_OK) || (out != 42U)) {
        return 18;
    }
    if ((ringbuf_pop(&rb, &out) != RINGBUF_OK) || (out != 43U)) {
        return 19;
    }
    t_emit_u32("rb_last_pop", (t_u32)out);
    if (ringbuf_is_empty(&rb) != T_TRUE) {
        return 20;
    }

    /* Defensive NULL and empty-peek error paths */
    if (ringbuf_peek(&rb, &out) != RINGBUF_ERR_EMPTY) {
        return 21;
    }
    if (ringbuf_push(NULL, 1U) != RINGBUF_ERR_ARG) {
        return 22;
    }
    if (ringbuf_pop(NULL, &out) != RINGBUF_ERR_ARG) {
        return 23;
    }
    if (ringbuf_peek(NULL, &out) != RINGBUF_ERR_ARG) {
        return 24;
    }
    if ((ringbuf_count(NULL) != 0U) || (ringbuf_capacity(NULL) != 0U)) {
        return 25;
    }
    if ((ringbuf_is_empty(NULL) != T_TRUE) || (ringbuf_is_full(NULL) != T_FALSE)) {
        return 26;
    }

    return 0;
}
