#include "t_threads.h"
#include "t_arch_mock.c"

static void dummy_task(t_threads_ctx_t *ctx)
{
    (void)ctx;
}

int main(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t tasks[] = { { { &dummy_task }, 4096U } };
    t_threads_status_t st;
    t_u32 i;
    t_u32 w;

    pool.cfg = NULL;
    pool.count = 0U;
    pool.stopping = T_FALSE;
    t_spinlock_init(&pool.lock);
    for (i = 0U; i < (t_u32)T_THREADS_CLASSES; ++i) {
        cfg.classes[i].ceiling = 0U;
        cfg.classes[i].priority = 0U;
        cfg.classes[i].rt = T_FALSE;
        cfg.classes[i].words = 0U;
        for (w = 0U; w < (t_u32)T_OS_MASK_WORDS; ++w) {
            cfg.classes[i].mask[w] = 0U;
        }
    }
    cfg.classes[0].ceiling = 4U;
    cfg.tasks = tasks;
    cfg.task_count = 1U;

    /* Linked against core/t_os/t_os_none.c: t_os_thread_create returns T_OS_UNSUPPORTED. */
    if (t_os_backend() != T_OS_BACKEND_NONE) {
        return 1;
    }
    st = t_threads_init(&pool, &cfg);
    if (st != T_THREADS_UNSUPPORTED) {
        return 2;
    }
    if ((pool.count != 0U) || (pool.cfg != NULL) || (pool.stopping != T_FALSE)) {
        return 3;
    }
    return 0;
}
