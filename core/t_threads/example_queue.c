/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_threads.h"
#include "t_arch_mock.c"
#include "t_ring.h"

/* Explicit SPSC queue pattern over t_ring (the only sanctioned queueing over t_threads). */
static void produce(t_threads_ctx_t *ctx)
{
    /* SAFETY: main passes &queue (t_ring_t *) which stays live through join. */
    t_ring_t *queue = (t_ring_t *)ctx->arg;
    t_u32 i;

    t_assert((queue != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 4096U; ++i) {
        t_u8 byte = (t_u8)(i & 255U);
        t_ring_status_t st = t_ring_push(queue, &byte);
        while (st == T_RING_FULL) {
            t_arch_cpu_relax();
            st = t_ring_push(queue, &byte);
        }
        t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
    }
}

static void drain(t_threads_ctx_t *ctx)
{
    /* SAFETY: main passes &queue (t_ring_t *) which stays live through join. */
    t_ring_t *queue = (t_ring_t *)ctx->arg;
    t_u32 i;

    t_assert((queue != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 4096U; ++i) {
        t_u8 byte = 0U;
        t_ring_status_t st = t_ring_pop(queue, &byte);
        while (st == T_RING_EMPTY) {
            t_arch_cpu_relax();
            st = t_ring_pop(queue, &byte);
        }
        t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
        t_assert((byte == (t_u8)(i & 255U)) ? T_TRUE : T_FALSE);
    }
}

static void check_status(t_threads_status_t st)
{
    t_assert((st == T_THREADS_OK) ? T_TRUE : T_FALSE);
}

int main(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t tasks[] = {
        { { &produce }, 4096U },
        { { &drain }, 4096U }
    };
    static const t_threads_entry_t prod_entry = { &produce };
    static const t_threads_entry_t drain_entry = { &drain };
    t_u8 backing[16];
    t_ring_t queue;
    t_u32 producer = 0U;
    t_u32 consumer = 0U;
    t_u32 i;
    t_u32 w;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return 0;
    }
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
    cfg.classes[0].ceiling = 2U;
    cfg.tasks = tasks;
    cfg.task_count = 2U;

    t_assert((t_ring_init(&queue, backing, 16U, 1U) == T_RING_OK) ? T_TRUE : T_FALSE);
    check_status(t_threads_init(&pool, &cfg));
    check_status(t_threads_start(&pool, prod_entry, &queue, &producer));
    check_status(t_threads_start(&pool, drain_entry, &queue, &consumer));
    check_status(t_threads_join(&pool, producer));
    check_status(t_threads_join(&pool, consumer));
    check_status(t_threads_shutdown(&pool));
    return 0;
}
