/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_ring.h"
#include "tartarus_bench.h"

/*
 * Each outer iteration pushes a 16-byte burst then drains it across a 256-slot
 * byte ring, exercising multi-element occupancy and wraparound.
 */
static void ring_bench_transfer(void *ctx, t_u32 count)
{
    /* SAFETY: the caller passes the address of its initialized t_ring_t. */
    t_ring_t *r = (t_ring_t *)ctx;
    t_u32 i;

    t_assert((r != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_u32 k;
        for (k = 0U; k < 16U; ++k) {
            t_u8 in_b = (t_u8)((i + k) & 0xFFU);
            t_assert((t_ring_push(r, &in_b) == T_RING_OK) ? T_TRUE : T_FALSE);
        }
        for (k = 0U; k < 16U; ++k) {
            t_u8 expect = (t_u8)((i + k) & 0xFFU);
            t_u8 out_b = 0U;
            t_assert(((t_ring_pop(r, &out_b) == T_RING_OK) && (out_b == expect))
                     ? T_TRUE : T_FALSE);
        }
    }
}

int main(void)
{
    enum {
        RING_BENCH_SAMPLES = 21,
        RING_BENCH_CAP = 256
    };
    static t_u32 samples[RING_BENCH_SAMPLES];
    static t_u8 backing[RING_BENCH_CAP];
    t_ring_t r;
    t_bench_result result;
    const t_bench_config config = {
        &ring_bench_transfer, (t_u32)31250UL, (t_u32)4U, (t_u32)500000UL
    };

    if (t_ring_init(&r, backing, (t_u32)RING_BENCH_CAP, 1U) != T_RING_OK) {
        return 1;
    }
    if (!t_bench_run(&config, &r, samples, (t_u32)RING_BENCH_SAMPLES, &result)) {
        return 1;
    }
    return t_bench_emit("ring", &result) ? 0 : 1;
}
