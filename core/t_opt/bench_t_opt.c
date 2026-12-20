/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_opt.h"
#include "tartarus_bench.h"

static void bench_work(void *ctx, t_u32 count)
{
    static char arg[] = "-vs";
    static char *args[] = { arg, arg };
    t_host_t h;
    t_u32 i;

    (void)ctx;
    t_assert((t_host_init(&h, 2, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        static const t_u8 keys[] = "vs";
        t_bytes_t spec = { keys, 2U };
        t_opt_state_t st;
        t_opt_t v;
        t_assert((t_opt_init(&st, &h, spec) == T_OPT_OK) ? T_TRUE : T_FALSE);
        t_assert((t_opt_next(&st, &v) == T_OPT_OK) ? T_TRUE : T_FALSE);
        t_assert((t_opt_next(&st, &v) == T_OPT_OK) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    static t_u32 samples[21];
    const t_bench_config cfg = { &bench_work, 1000U, 4U, 4000U };
    t_bench_result result;

    if (!t_bench_run(&cfg, NULL, samples, 21U, &result)) {
        return 1;
    }
    return t_bench_emit("opt", &result) ? 0 : 1;
}
