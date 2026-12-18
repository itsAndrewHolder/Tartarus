/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_sha256.h"
#include "tartarus_bench.h"

static void bench_work(void *ctx, t_u32 count)
{
    static const t_u8 input[4096] = {0U};
    t_u8 digest[T_SHA256_DIGEST_SIZE];
    t_u32 i;

    (void)ctx;
    for (i = 0U; i < count; ++i) {
        t_sha256_status_t status = t_sha256_hash(input, (t_u32)sizeof(input), digest);
        t_assert(status == T_SHA256_OK);
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        &bench_work, (t_u32)4000UL, (t_u32)4U, (t_u32)(4000UL * 4096UL)
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("sha256", &result) ? 0 : 1;
}
