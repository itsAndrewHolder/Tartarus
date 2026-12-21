/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include <stddef.h>
#include "t_threads.h"
#include "t_arch_mock.c"

enum {
    FUZZ_WORKERS = 4
};

typedef struct fuzz_slot_arg_s {
    t_atomic_u32 release;
    t_atomic_u32 ran;
} fuzz_slot_arg_t;

static void fuzz_worker_task(t_threads_ctx_t *ctx)
{
    /* SAFETY: LLVMFuzzerTestOneInput passes &args[k] (fuzz_slot_arg_t *), live through join. */
    fuzz_slot_arg_t *fa = (fuzz_slot_arg_t *)ctx->arg;
    t_u32 r = t_atomic_u32_load_acquire(&fa->release);

    while (r == 0U) {
        t_arch_cpu_relax();
        r = t_atomic_u32_load_acquire(&fa->release);
    }
    t_atomic_u32_store_release(&fa->ran, ctx->id);
}

static void fuzz_oversized_task(t_threads_ctx_t *ctx)
{
    (void)ctx;
}

/* Fuzz public start/join sequences against an independent occupancy model. */
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t tasks[] = {
        { { &fuzz_worker_task }, 4096U },
        { { &fuzz_oversized_task }, 16385U }
    };
    static const t_threads_entry_t worker_entry = { &fuzz_worker_task };
    static const t_threads_entry_t over_entry = { &fuzz_oversized_task };
    fuzz_slot_arg_t args[FUZZ_WORKERS];
    t_u32 active_handle[FUZZ_WORKERS];
    t_bool active_used[FUZZ_WORKERS];
    t_u32 active_count = 0U;
    t_u32 stale = 0U;
    t_u32 i;
    t_u32 w;
    size_t pos;
    size_t limit;

    if ((data == NULL) || (size == 0U)) {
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
    cfg.classes[0].ceiling = (t_u32)FUZZ_WORKERS;
    cfg.tasks = tasks;
    cfg.task_count = 2U;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        t_assert((t_threads_init(&pool, &cfg) == T_THREADS_UNSUPPORTED) ? T_TRUE : T_FALSE);
        return 0;
    }
    t_assert((t_threads_init(&pool, &cfg) == T_THREADS_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)FUZZ_WORKERS; ++i) {
        t_atomic_u32_init(&args[i].release, 0U);
        t_atomic_u32_init(&args[i].ran, 0U);
        active_handle[i] = 0U;
        active_used[i] = T_FALSE;
    }

    limit = (size > 256U) ? 256U : size;
    for (pos = 0U; pos < limit; ++pos) {
        t_u32 op = (t_u32)data[pos] % 4U;
        t_u32 pick = ((t_u32)data[pos] / 4U) % (t_u32)FUZZ_WORKERS;
        if (op == 0U) {
            t_u32 h = 0U;
            t_u32 free_slot = (t_u32)FUZZ_WORKERS;
            for (i = 0U; i < (t_u32)FUZZ_WORKERS; ++i) {
                if ((free_slot == (t_u32)FUZZ_WORKERS) && (active_used[i] == T_FALSE)) {
                    free_slot = i;
                }
            }
            if (free_slot < (t_u32)FUZZ_WORKERS) {
                t_atomic_u32_store_release(&args[free_slot].release, 0U);
                t_atomic_u32_store_release(&args[free_slot].ran, 0U);
                t_assert((t_threads_start(&pool, worker_entry, &args[free_slot], &h)
                          == T_THREADS_OK) ? T_TRUE : T_FALSE);
                active_handle[free_slot] = h;
                active_used[free_slot] = T_TRUE;
                ++active_count;
            } else {
                t_assert((t_threads_start(&pool, worker_entry, &args[0], &h)
                          == T_THREADS_FULL) ? T_TRUE : T_FALSE);
            }
        } else if (op == 1U) {
            if (active_used[pick] == T_TRUE) {
                t_u32 h = active_handle[pick];
                t_atomic_u32_store_release(&args[pick].release, 1U);
                t_assert((t_threads_join(&pool, h) == T_THREADS_OK) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_acquire(&args[pick].ran) == h) ? T_TRUE : T_FALSE);
                stale = h;
                active_used[pick] = T_FALSE;
                active_handle[pick] = 0U;
                --active_count;
            }
        } else if (op == 2U) {
            t_assert((t_threads_join(&pool, stale) == T_THREADS_BAD_HANDLE) ? T_TRUE : T_FALSE);
        } else {
            t_u32 h = 0U;
            t_assert((t_threads_start(&pool, over_entry, NULL, &h)
                      == T_THREADS_STACK_TOO_BIG) ? T_TRUE : T_FALSE);
        }
    }

    for (i = 0U; i < (t_u32)FUZZ_WORKERS; ++i) {
        if (active_used[i] == T_TRUE) {
            t_u32 h = active_handle[i];
            t_atomic_u32_store_release(&args[i].release, 1U);
            t_assert((t_threads_join(&pool, h) == T_THREADS_OK) ? T_TRUE : T_FALSE);
            t_assert((t_atomic_u32_load_acquire(&args[i].ran) == h) ? T_TRUE : T_FALSE);
            --active_count;
        }
    }
    t_assert((active_count == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_shutdown(&pool) == T_THREADS_OK) ? T_TRUE : T_FALSE);
    return 0;
}
