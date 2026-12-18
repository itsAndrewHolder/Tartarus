/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "ringbuf.h"
#include "tartarus_bench.h"

/* Each iteration transfers one payload byte through two public operations. */
static void ringbuf_bench_transfer(void *ctx, t_u32 count)
{
    /* SAFETY: the caller passes the address of its initialized ring buffer. */
    t_ringbuf_t *rb = (t_ringbuf_t *)ctx;
    t_u32 i;
    t_u8 value;
    t_assert(rb != NULL);
    for (i = 0U; i < count; ++i) {
        t_ringbuf_status_t pushed = ringbuf_push(rb, (t_u8)(i % 256U));
        t_ringbuf_status_t popped = ringbuf_pop(rb, &value);
        t_assert(pushed == RINGBUF_OK && popped == RINGBUF_OK && value == (t_u8)(i % 256U));
    }
}

int main(void)
{
    enum { RINGBUF_BENCH_SAMPLES = 21, RINGBUF_BENCH_CAPACITY = 256 };
    static t_u32 samples[RINGBUF_BENCH_SAMPLES];
    static t_u8 backing[RINGBUF_BENCH_CAPACITY];
    t_ringbuf_t rb;
    t_bench_result result;
    const t_bench_config config = {
        &ringbuf_bench_transfer, (t_u32)2000000UL, (t_u32)4U, (t_u32)2000000UL
    };
    if (ringbuf_init(&rb, backing, (t_u32)RINGBUF_BENCH_CAPACITY) != RINGBUF_OK) {
        return 1;
    }
    if (!t_bench_run(&config, &rb, samples,
                     (t_u32)RINGBUF_BENCH_SAMPLES, &result)) {
        return 1;
    }
    return t_bench_emit("ringbuf", &result) ? 0 : 1;
}
