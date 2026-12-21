/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_atomic.h"
#include "tartarus_bench.h"

/*
 * Measures uncontended fetch_add_acqrel and load_acquire/store_release pairs
 * on a caller-owned t_atomic_u32 word.
 */
static void atomic_bench_ops(void *ctx, t_u32 count)
{
    /* SAFETY: main passes the address of its initialized t_atomic_u32. */
    t_atomic_u32 *word = (t_atomic_u32 *)ctx;
    t_u32 i;

    t_assert((word != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_u32 cur;
        (void)t_atomic_u32_fetch_add_acqrel(word, 1U);
        cur = t_atomic_u32_load_acquire(word);
        t_atomic_u32_store_release(word, cur);
    }
}

int main(void)
{
    enum {
        ATOMIC_BENCH_SAMPLES = 21
    };
    static t_u32 samples[ATOMIC_BENCH_SAMPLES];
    t_atomic_u32 word;
    t_bench_result result;
    const t_bench_config config = {
        &atomic_bench_ops, (t_u32)100000UL, (t_u32)4U, (t_u32)300000UL
    };

    t_atomic_u32_init(&word, 0U);
    if (!t_bench_run(&config, &word, samples, (t_u32)ATOMIC_BENCH_SAMPLES, &result)) {
        return 1;
    }
    return t_bench_emit("atomic", &result) ? 0 : 1;
}
