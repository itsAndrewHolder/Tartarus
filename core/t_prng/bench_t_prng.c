/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_prng.h"
#include "tartarus_bench.h"

static void bench_prng(void *ctx, t_u32 n)
{
    t_prng_t p;
    t_u32 i;

    t_assert((ctx == NULL) ? T_TRUE : T_FALSE);
    t_prng_seed(&p, t_u64_from_u32(42U), t_u64_from_u32(54U));
    for (i = 0U; i < n; ++i) {
        (void)t_prng_u32(&p);
    }
}

int main(void)
{
    t_u32 samples[21];
    t_bench_result result;
    const t_bench_config config = { &bench_prng, 512U, 4U, 2048U };

    if (!t_bench_run(&config, NULL, samples, 21U, &result)) {
        return 1;
    }
    return t_bench_emit("prng", &result) ? 0 : 1;
}
