/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_arena.h"
#include "tartarus_bench.h"

/*
 * Arena throughput (CP 7.2): each iteration resets a 1024-byte arena and
 * carves 16 default-aligned 24-byte blocks and 4 blocks of 40 bytes at
 * alignment 64 (20 allocations, 616 bytes handed out with padding).
 */

/* Allocations per iteration. */
enum { BENCH_SMALL = 16, BENCH_WIDE = 4 };

static void bench_work(void *ctx, t_u32 count)
{
    static t_u8 store[1024];
    t_arena_t a;
    t_u8 *p = NULL;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;

    (void)ctx;
    t_assert((t_arena_init(&a, store, (t_u32)1024U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        (void)t_arena_reset(&a);
        for (k = 0U; k < (t_u32)BENCH_SMALL; ++k) {
            ok += (t_arena_alloc(&a, (t_u32)24U, &p) == T_ARENA_OK) ? 1U : 0U;
        }
        for (k = 0U; k < (t_u32)BENCH_WIDE; ++k) {
            ok += (t_arena_alloc_aligned(&a, (t_u32)40U, (t_u32)64U, &p) == T_ARENA_OK) ? 1U : 0U;
        }
        t_assert((ok == (t_u32)(BENCH_SMALL + BENCH_WIDE)) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        bench_work, (t_u32)20000UL, (t_u32)4U, (t_u32)(20000UL * 616UL)
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("arena", &result) ? 0 : 1;
}
