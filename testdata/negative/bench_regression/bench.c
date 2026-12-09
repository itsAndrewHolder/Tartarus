#include "u64add.h"
#include "tartarus_bench.h"

static void add_workload(void *context, t_u32 count)
{
    t_u64n *value = context;
    t_u32 i;
    for (i = 0U; i < count; ++i) {
        *value = u64add_sat(*value, (t_u64n)i);
    }
}

int main(void)
{
    static t_u32 samples[21];
    t_u64n value = 0UL;
    t_bench_result result;
    const t_bench_config config = {add_workload, 1000000UL, 4U, 1000000UL};
    if (!t_bench_run(&config, &value, samples, 21U, &result)) {
        return 1;
    }
    return t_bench_emit("saturating-add", &result) ? 0 : 1;
}
