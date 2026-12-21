/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_threads.h"
#include "t_arch_mock.c"
#include "tartarus_bench.h"

enum {
    BENCH_SAMPLES = 21,
    BENCH_INIT_THREADS = 4
};

static void empty_task(t_threads_ctx_t *ctx)
{
    t_assert((ctx->id != 0U) ? T_TRUE : T_FALSE);
}

static void bench_start_join(void *arg, t_u32 count)
{
    /* SAFETY: main passes &pool (t_threads_pool_t *) initialized for the run. */
    t_threads_pool_t *pool = (t_threads_pool_t *)arg;
    static const t_threads_entry_t empty_entry = { &empty_task };
    t_u32 i;

    t_assert((pool != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_u32 handle = 0U;
        t_threads_status_t st = t_threads_start(pool, empty_entry, NULL, &handle);
        t_assert((st == T_THREADS_OK) ? T_TRUE : T_FALSE);
        st = t_threads_join(pool, handle);
        t_assert((st == T_THREADS_OK) ? T_TRUE : T_FALSE);
    }
}

static void bench_init_pool(void *arg, t_u32 count)
{
    /* SAFETY: main passes &init_cfg (const t_threads_cfg_t *) live for the run. */
    const t_threads_cfg_t *cfg = (const t_threads_cfg_t *)arg;
    t_threads_pool_t pool;
    t_u32 i;

    t_assert((cfg != NULL) ? T_TRUE : T_FALSE);
    pool.cfg = NULL;
    pool.count = 0U;
    pool.stopping = T_FALSE;
    t_spinlock_init(&pool.lock);
    for (i = 0U; i < count; ++i) {
        t_threads_status_t st = t_threads_init(&pool, cfg);
        t_assert((st == T_THREADS_OK) ? T_TRUE : T_FALSE);
        st = t_threads_shutdown(&pool);
        t_assert((st == T_THREADS_OK) ? T_TRUE : T_FALSE);
    }
}

static void init_bench_cfg(t_threads_cfg_t *cfg, const t_threads_task_t *task, t_u32 ceiling)
{
    t_u32 i;
    t_u32 w;

    for (i = 0U; i < (t_u32)T_THREADS_CLASSES; ++i) {
        cfg->classes[i].ceiling = 0U;
        cfg->classes[i].priority = 0U;
        cfg->classes[i].rt = T_FALSE;
        cfg->classes[i].words = 0U;
        for (w = 0U; w < (t_u32)T_OS_MASK_WORDS; ++w) {
            cfg->classes[i].mask[w] = 0U;
        }
    }
    cfg->classes[0].ceiling = ceiling;
    cfg->tasks = task;
    cfg->task_count = 1U;
}

int main(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t run_cfg;
    t_threads_cfg_t init_cfg;
    static const t_threads_task_t task = { { &empty_task }, 4096U };
    static t_u32 samples[BENCH_SAMPLES];
    static const t_bench_config run_bench = { &bench_start_join, 128U, 4U, 128U };
    static const t_bench_config init_bench = {
        &bench_init_pool, 8U, 2U, (t_u32)BENCH_INIT_THREADS * 8U
    };
    t_bench_result run_res;
    t_bench_result init_res;
    t_bool ok;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return 0;
    }
    pool.cfg = NULL;
    pool.count = 0U;
    pool.stopping = T_FALSE;
    t_spinlock_init(&pool.lock);
    init_bench_cfg(&run_cfg, &task, 1U);
    init_bench_cfg(&init_cfg, &task, (t_u32)BENCH_INIT_THREADS);

    if (t_threads_init(&pool, &run_cfg) != T_THREADS_OK) {
        return 1;
    }
    ok = t_bench_run(&run_bench, &pool, samples, (t_u32)BENCH_SAMPLES, &run_res);
    if ((t_threads_shutdown(&pool) != T_THREADS_OK) || (ok != T_TRUE)) {
        return 1;
    }
    if (!t_bench_emit("threads_start_join", &run_res)) {
        return 1;
    }
    ok = t_bench_run(&init_bench, &init_cfg, samples, (t_u32)BENCH_SAMPLES, &init_res);
    if (ok != T_TRUE) {
        return 1;
    }
    return t_bench_emit("threads_init", &init_res) ? 0 : 1;
}
