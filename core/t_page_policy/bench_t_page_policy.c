/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_policy.h"
#include "tartarus_bench.h"

static void bench_work(void *ctx, t_u32 count)
{
    t_u32 i;

    (void)ctx;
    for (i = 0U; i < count; ++i) {
        t_assert((t_page_policy_state() == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    static t_u32 samples[21];
    const t_bench_config config = { &bench_work, 1000U, 4U, 1000U };
    t_bench_result result;
    t_bool ok;

    t_assert((t_page_policy_init() == T_PAGE_OK) ? T_TRUE : T_FALSE);
    ok = t_bench_run(&config, NULL, samples, 21U, &result);
    t_page_policy_destroy();
    return (ok && t_bench_emit("policy", &result)) ? 0 : 1;
}
