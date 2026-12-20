/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_sort.h"
#include "tartarus_bench.h"

static void bench_sort(void *ctx, t_u32 n)
{
    t_sort_key_t key = { 0U, T_SORT_U32, 0U, T_SORT_ASC };
    t_u8 data[256];
    t_u8 scratch[128];
    t_u32 i;
    t_u32 j;

    t_assert((ctx == NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < n; ++i) {
        for (j = 0U; j < 64U; ++j) {
            t_le32_write(&data[j * 4U], (j * 37U) & 63U);
        }
        t_assert(t_sort_records(data, 64U, 4U, key, scratch, 128U));
    }
}

int main(void)
{
    t_u32 samples[21];
    t_bench_result result;
    const t_bench_config config = { &bench_sort, 512U, 4U, (t_u32)131072UL };

    if (!t_bench_run(&config, NULL, samples, 21U, &result)) {
        return 1;
    }
    return t_bench_emit("sort", &result) ? 0 : 1;
}
