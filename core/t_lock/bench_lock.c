/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_lock.h"
#include "tartarus_bench.h"

static void bench_work(void *ctx, t_u32 count)
{
    static const char digest[] =
        "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";
    char result[T_SHA256_HEX_SIZE];
    t_lock_hasher_t hasher;
    t_u32 i;

    (void)ctx;
    for (i = 0U; i < count; ++i) {
        t_i32 status = t_lock_hash_begin(&hasher, digest, (t_u32)T_LOCK_HEX_LEN,
                                        digest, (t_u32)T_LOCK_HEX_LEN);
        t_assert(status == T_LOCK_OK);
        status = t_lock_hash_final(&hasher, result);
        t_assert(status == T_LOCK_OK);
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        &bench_work, (t_u32)40000UL, (t_u32)4U, (t_u32)(40000UL * 128UL)
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("lock", &result) ? 0 : 1;
}
