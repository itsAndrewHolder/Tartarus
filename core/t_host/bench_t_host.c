/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_host.h"
#include "tartarus_bench.h"

static void bench_work(void *ctx, t_u32 count)
{
    static char arg[] = "host";
    static char *args[] = { arg, NULL };
    t_host_t h;
    t_u32 i;

    (void)ctx;
    t_assert((t_host_init(&h, 1, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_bytes_t v;
        t_assert((t_host_arg(&h, 0U, &v) == T_HOST_OK) ? T_TRUE : T_FALSE);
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
    return t_bench_emit("host", &result) ? 0 : 1;
}
