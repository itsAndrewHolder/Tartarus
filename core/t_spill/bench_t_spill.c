/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill.h"
#include "tartarus_bench.h"

static void bench_work(void *ctx, t_u32 count)
{
    t_spill_t s;
    static t_u8 buf[192];
    t_bytes_t src = { buf, 192U };
    t_bytes_mut_t dst = { buf, 192U };
    t_u32 i;

    (void)ctx;
    t_assert((t_spill_open(&s, 192U, 8U) == T_SPILL_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_u32 p = i & 7U;

        t_assert((t_spill_write_bytes(&s, p, src) == T_SPILL_OK) ? T_TRUE : T_FALSE);
        t_assert((t_spill_read_bytes(&s, p, dst) == T_SPILL_OK) ? T_TRUE : T_FALSE);
    }
    t_assert((t_spill_close(&s) == T_SPILL_OK) ? T_TRUE : T_FALSE);
}

int main(void)
{
    static t_u32 samples[21];
    const t_bench_config config = { &bench_work, 1000U, 4U, (t_u32)384000UL };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, 21U, &result)) {
        return 1;
    }
    return t_bench_emit("spill", &result) ? 0 : 1;
}
