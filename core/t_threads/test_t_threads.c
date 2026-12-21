/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_threads.h"
#include "t_arch_mock.c"

static t_atomic_u32 gate;
static t_atomic_u32 calls;

static void gated_task(t_threads_ctx_t *ctx)
{
    /* SAFETY: main passes &ids[i] (t_u32 *) which remains live until join completes. */
    t_u32 *id = (t_u32 *)ctx->arg;
    t_u32 g = t_atomic_u32_load_acquire(&gate);

    while (g == 0U) {
        t_arch_cpu_relax();
        g = t_atomic_u32_load_acquire(&gate);
    }
    *id = ctx->id;
    (void)t_atomic_u32_fetch_add_acqrel(&calls, 1U);
}

static void small_task(t_threads_ctx_t *ctx)
{
    /* SAFETY: main passes &small_ran (t_atomic_u32 *) which remains live until join. */
    t_atomic_u32 *ran = (t_atomic_u32 *)ctx->arg;

    t_assert((ctx->id != 0U) ? T_TRUE : T_FALSE);
    (void)t_atomic_u32_fetch_add_acqrel(ran, 1U);
}

static void oversized_task(t_threads_ctx_t *ctx)
{
    if (ctx != NULL) {
        (void)t_atomic_u32_fetch_add_acqrel(&calls, 100U);
    }
}

static void expect_st(t_threads_status_t actual, t_threads_status_t expected)
{
    t_assert((actual == expected) ? T_TRUE : T_FALSE);
}

static void test_pure_bookkeeping(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t tasks[] = {
        { { &gated_task }, 4096U },
        { { &oversized_task }, 16385U }
    };
    t_u32 i;
    t_u32 idx = 0U;
    t_u32 handle = 0U;

    t_assert((t_threads_class_for(0U) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_class_for(1U) == 4096U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_class_for(4096U) == 4096U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_class_for(4097U) == 8192U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_class_for(8192U) == 8192U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_class_for(8193U) == 16384U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_class_for(16384U) == 16384U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_class_for(16385U) == 0U) ? T_TRUE : T_FALSE);
    t_emit_u32("threads_class_4k", t_threads_class_for(4096U));
    t_emit_u32("threads_class_8k", t_threads_class_for(8192U));
    t_emit_u32("threads_class_16k", t_threads_class_for(16384U));
    t_emit_u32("threads_class_over", t_threads_class_for(16385U));

    for (i = 0U; i < (t_u32)T_THREADS_CLASSES; ++i) {
        cfg.classes[i].ceiling = 0U;
        cfg.classes[i].priority = 0U;
        cfg.classes[i].rt = T_FALSE;
        cfg.classes[i].words = 0U;
    }
    cfg.classes[1].ceiling = 1U;
    cfg.tasks = tasks;
    cfg.task_count = 2U;
    t_assert((t_threads_route(NULL, 4096U) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_route(&cfg, 4096U) == 8192U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_route(&cfg, 8192U) == 8192U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_route(&cfg, 8193U) == 0U) ? T_TRUE : T_FALSE);
    t_emit_u32("threads_route_up", t_threads_route(&cfg, 4096U));
    t_emit_u32("threads_route_none", t_threads_route(&cfg, 8193U));

    t_assert((t_threads_next(0U) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_next(4095U) == 0U) ? T_TRUE : T_FALSE);
    t_emit_u32("threads_next_wrap", t_threads_next(4095U));

    pool.cfg = &cfg;
    pool.count = 1U;
    pool.stopping = T_FALSE;
    pool.slots[0].bytes = 8192U;
    pool.slots[0].generation = 0U;
    pool.slots[0].joining = T_FALSE;
    t_atomic_u32_init(&pool.slots[0].state, (t_u32)T_THREADS_PARKED);

    t_assert((t_threads_pick(NULL, 8192U) == (t_u32)T_THREADS_MAX) ? T_TRUE : T_FALSE);
    t_assert((t_threads_pick(&pool, 8192U) == 0U) ? T_TRUE : T_FALSE);
    expect_st(t_threads_reserve(&pool, &tasks[0], NULL, &idx, &handle), T_THREADS_OK);
    t_assert((idx == 0U) ? T_TRUE : T_FALSE);
    t_assert((handle == (((t_u32)1U << 20U) | 1U)) ? T_TRUE : T_FALSE);
    expect_st(t_threads_reserve(&pool, &tasks[0], NULL, &idx, &handle), T_THREADS_FULL);
    expect_st(t_threads_reserve(&pool, &tasks[1], NULL, &idx, &handle), T_THREADS_STACK_TOO_BIG);
    expect_st(t_threads_consume(NULL, 1U), T_THREADS_BAD_ARG);
    expect_st(t_threads_consume(&pool.slots[0], 1U), T_THREADS_BAD_HANDLE);
    t_atomic_u32_store_release(&pool.slots[0].state, (t_u32)T_THREADS_DONE);
    expect_st(t_threads_consume(&pool.slots[0], 0U), T_THREADS_BAD_HANDLE);
    expect_st(t_threads_consume(&pool.slots[0], 1U), T_THREADS_OK);
    t_emit_u32("threads_reserve_handle", handle);
}

static void zero_cfg(t_threads_cfg_t *cfg)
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
    cfg->tasks = NULL;
    cfg->task_count = 0U;
}

static void test_arg_checks(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t dup_tasks[] = {
        { { &gated_task }, 4096U },
        { { &gated_task }, 8192U }
    };
    static const t_threads_task_t zero_task[] = {
        { { &gated_task }, 0U }
    };
    static const t_threads_entry_t gated_entry = { &gated_task };
    t_u32 h = 0U;

    pool.cfg = NULL;
    pool.count = 0U;
    pool.stopping = T_FALSE;
    t_spinlock_init(&pool.lock);
    zero_cfg(&cfg);

    expect_st(t_threads_init(NULL, &cfg), T_THREADS_BAD_ARG);
    expect_st(t_threads_init(&pool, NULL), T_THREADS_BAD_ARG);
    expect_st(t_threads_init(&pool, &cfg), T_THREADS_BAD_ARG);
    cfg.tasks = dup_tasks;
    cfg.task_count = 2U;
    cfg.classes[0].ceiling = 1U;
    expect_st(t_threads_init(&pool, &cfg), T_THREADS_BAD_ARG);
    cfg.tasks = zero_task;
    cfg.task_count = 1U;
    expect_st(t_threads_init(&pool, &cfg), T_THREADS_BAD_ARG);
    cfg.classes[0].ceiling = (t_u32)T_THREADS_MAX + 1U;
    expect_st(t_threads_init(&pool, &cfg), T_THREADS_BAD_ARG);
    expect_st(t_threads_start(NULL, gated_entry, NULL, &h), T_THREADS_BAD_ARG);
    expect_st(t_threads_start(&pool, gated_entry, NULL, &h), T_THREADS_BAD_ARG);
    expect_st(t_threads_join(NULL, 1U), T_THREADS_BAD_ARG);
    expect_st(t_threads_join(&pool, 1U), T_THREADS_BAD_ARG);
    expect_st(t_threads_shutdown(NULL), T_THREADS_BAD_ARG);
    expect_st(t_threads_shutdown(&pool), T_THREADS_OK);
    expect_st(t_threads_reinit_after_fork(NULL), T_THREADS_BAD_ARG);
    expect_st(t_threads_reinit_after_fork(&pool), T_THREADS_BAD_ARG);
}

static void test_posix_pool(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t tasks[] = {
        { { &gated_task }, 4096U },
        { { &oversized_task }, 16385U },
        { { &small_task }, 8192U }
    };
    static const t_threads_entry_t gated_entry = { &gated_task };
    static const t_threads_entry_t over_entry = { &oversized_task };
    static const t_threads_entry_t small_entry = { &small_task };
    t_threads_status_t st;
    t_u32 handles[4] = { 0U, 0U, 0U, 0U };
    t_u32 ids[4] = { 0U, 0U, 0U, 0U };
    t_u32 next = 0U;
    t_u32 i;
    t_atomic_u32 small_ran;

    pool.cfg = NULL;
    pool.count = 0U;
    pool.stopping = T_FALSE;
    t_spinlock_init(&pool.lock);
    zero_cfg(&cfg);
    cfg.classes[2].ceiling = 4U;
    cfg.tasks = tasks;
    cfg.task_count = 3U;

    t_atomic_u32_init(&gate, 0U);
    t_atomic_u32_init(&calls, 0U);
    t_atomic_u32_init(&small_ran, 0U);

    st = t_threads_init(&pool, &cfg);
    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        expect_st(st, T_THREADS_UNSUPPORTED);
        return;
    }
    expect_st(st, T_THREADS_OK);
    expect_st(t_threads_init(&pool, &cfg), T_THREADS_BAD_ARG);
    expect_st(t_threads_reinit_after_fork(&pool), T_THREADS_BAD_ARG);
    expect_st(t_threads_start(&pool, over_entry, NULL, &next), T_THREADS_STACK_TOO_BIG);
    expect_st(t_threads_join(&pool, 0U), T_THREADS_BAD_HANDLE);
    expect_st(t_threads_join(&pool, 9U), T_THREADS_BAD_HANDLE);

    for (i = 0U; i < 4U; ++i) {
        expect_st(t_threads_start(&pool, gated_entry, &ids[i], &handles[i]), T_THREADS_OK);
    }
    expect_st(t_threads_start(&pool, gated_entry, &ids[0], &next), T_THREADS_FULL);
    t_atomic_u32_store_release(&gate, 1U);
    for (i = 0U; i < 4U; ++i) {
        expect_st(t_threads_join(&pool, handles[i]), T_THREADS_OK);
        t_assert((ids[i] == handles[i]) ? T_TRUE : T_FALSE);
    }

    expect_st(t_threads_start(&pool, gated_entry, &ids[0], &next), T_THREADS_OK);
    expect_st(t_threads_join(&pool, handles[0]), T_THREADS_BAD_HANDLE);
    expect_st(t_threads_join(&pool, next), T_THREADS_OK);
    expect_st(t_threads_join(&pool, next), T_THREADS_BAD_HANDLE);
    expect_st(t_threads_shutdown(&pool), T_THREADS_OK);
    t_assert((t_atomic_u32_load_acquire(&calls) == 5U) ? T_TRUE : T_FALSE);

    /* Re-init from retained cfg (the single-threaded shutdown-then-fork path). */
    expect_st(t_threads_reinit_after_fork(&pool), T_THREADS_OK);
    expect_st(t_threads_start(&pool, small_entry, &small_ran, &next), T_THREADS_OK);
    expect_st(t_threads_join(&pool, next), T_THREADS_OK);
    t_assert((t_atomic_u32_load_acquire(&small_ran) == 1U) ? T_TRUE : T_FALSE);
    expect_st(t_threads_shutdown(&pool), T_THREADS_OK);
}

static void unknown_task(t_threads_ctx_t *ctx)
{
    (void)ctx;
}

static void test_posix_classes_and_affinity(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t tasks[] = {
        { { &small_task }, 2048U },
        { { &gated_task }, 8192U }
    };
    static const t_threads_entry_t small_entry = { &small_task };
    static const t_threads_entry_t gated_entry = { &gated_task };
    static const t_threads_entry_t unknown_entry = { &unknown_task };
    t_u32 mask[T_OS_MASK_WORDS];
    t_u32 h1 = 0U;
    t_u32 h2 = 0U;
    t_u32 id_val = 0U;
    t_atomic_u32 ran;
    t_u32 i;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return;
    }
    pool.cfg = NULL;
    pool.count = 0U;
    pool.stopping = T_FALSE;
    t_spinlock_init(&pool.lock);
    zero_cfg(&cfg);
    cfg.classes[0].ceiling = 1U;
    cfg.classes[1].ceiling = 1U;
    cfg.tasks = tasks;
    cfg.task_count = 2U;

    for (i = 0U; i < (t_u32)T_OS_MASK_WORDS; ++i) {
        mask[i] = 0U;
    }
    if (t_os_affinity_get(mask, (t_u32)T_OS_MASK_WORDS) == T_OS_OK) {
        cfg.classes[0].words = (t_u32)T_OS_MASK_WORDS;
        for (i = 0U; i < (t_u32)T_OS_MASK_WORDS; ++i) {
            cfg.classes[0].mask[i] = mask[i];
        }
    }

    t_atomic_u32_init(&ran, 0U);
    t_atomic_u32_init(&gate, 1U);
    expect_st(t_threads_init(&pool, &cfg), T_THREADS_OK);
    expect_st(t_threads_start(&pool, unknown_entry, NULL, &h1), T_THREADS_BAD_ARG);
    expect_st(t_threads_start(&pool, small_entry, &ran, &h1), T_THREADS_OK);
    expect_st(t_threads_start(&pool, gated_entry, &id_val, &h2), T_THREADS_OK);
    expect_st(t_threads_join(&pool, h1), T_THREADS_OK);
    expect_st(t_threads_join(&pool, h2), T_THREADS_OK);
    t_assert((t_atomic_u32_load_acquire(&ran) == 1U) ? T_TRUE : T_FALSE);
    t_assert((id_val == h2) ? T_TRUE : T_FALSE);
    expect_st(t_threads_shutdown(&pool), T_THREADS_OK);
}

int main(void)
{
    test_pure_bookkeeping();
    test_arg_checks();
    test_posix_pool();
    test_posix_classes_and_affinity();
    return 0;
}
