#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>
#include "t_threads.h"
#include "t_arch_mock.c"

static void count_task(t_threads_ctx_t *ctx)
{
    /* SAFETY: caller passes &counter (t_atomic_u32 *), live through join. */
    t_atomic_u32 *counter = (t_atomic_u32 *)ctx->arg;
    t_assert((ctx->id != 0U) ? T_TRUE : T_FALSE);
    (void)t_atomic_u32_fetch_add_acqrel(counter, 1U);
}

static void init_cfg(t_threads_cfg_t *cfg, const t_threads_task_t *tasks, t_u32 n)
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
    cfg->classes[0].ceiling = 2U;
    cfg->tasks = tasks;
    cfg->task_count = n;
}

static int run_shutdown_then_fork(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t tasks[] = { { { &count_task }, 4096U } };
    static const t_threads_entry_t count_entry = { &count_task };
    t_atomic_u32 counter;
    t_u32 h1 = 0U;
    t_u32 h2 = 0U;
    pid_t pid;
    int status = 0;

    pool.cfg = NULL;
    pool.count = 0U;
    pool.stopping = T_FALSE;
    t_spinlock_init(&pool.lock);
    init_cfg(&cfg, tasks, 1U);
    t_atomic_u32_init(&counter, 0U);

    if (t_threads_init(&pool, &cfg) != T_THREADS_OK) {
        return 1;
    }
    if (t_threads_start(&pool, count_entry, &counter, &h1) != T_THREADS_OK) {
        return 2;
    }
    if (t_threads_join(&pool, h1) != T_THREADS_OK) {
        return 3;
    }
    if (t_atomic_u32_load_acquire(&counter) != 1U) {
        return 4;
    }
    /* Shutdown before fork (single-threaded lifecycle, Ruling 2). */
    if (t_threads_shutdown(&pool) != T_THREADS_OK) {
        return 5;
    }

    pid = fork();
    if (pid < 0) {
        return 6;
    }
    if (pid == 0) {
        t_atomic_u32 child_cnt;
        t_atomic_u32_init(&child_cnt, 0U);
        if (t_threads_reinit_after_fork(&pool) != T_THREADS_OK) {
            _exit(11);
        }
        if (t_threads_start(&pool, count_entry, &child_cnt, &h1) != T_THREADS_OK) {
            _exit(12);
        }
        if (t_threads_start(&pool, count_entry, &child_cnt, &h2) != T_THREADS_OK) {
            _exit(13);
        }
        if (t_threads_join(&pool, h1) != T_THREADS_OK) {
            _exit(14);
        }
        if (t_threads_join(&pool, h2) != T_THREADS_OK) {
            _exit(15);
        }
        if (t_atomic_u32_load_acquire(&child_cnt) != 2U) {
            _exit(16);
        }
        if (t_threads_shutdown(&pool) != T_THREADS_OK) {
            _exit(17);
        }
        _exit(0);
    }

    if (waitpid(pid, &status, 0) != pid) {
        return 7;
    }
    if (!WIFEXITED(status) || (WEXITSTATUS(status) != 0)) {
        return 8;
    }

    /* Parent can also re-initialize from retained cfg and keep working. */
    if (t_threads_reinit_after_fork(&pool) != T_THREADS_OK) {
        return 9;
    }
    if (t_threads_start(&pool, count_entry, &counter, &h1) != T_THREADS_OK) {
        return 10;
    }
    if (t_threads_join(&pool, h1) != T_THREADS_OK) {
        return 11;
    }
    if (t_atomic_u32_load_acquire(&counter) != 2U) {
        return 12;
    }
    if (t_threads_shutdown(&pool) != T_THREADS_OK) {
        return 13;
    }
    return 0;
}

static int run_fork_before_init(void)
{
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    static const t_threads_task_t tasks[] = { { { &count_task }, 4096U } };
    static const t_threads_entry_t count_entry = { &count_task };
    pid_t pid;
    int status = 0;

    pool.cfg = NULL;
    pool.count = 0U;
    pool.stopping = T_FALSE;
    t_spinlock_init(&pool.lock);
    init_cfg(&cfg, tasks, 1U);

    pid = fork();
    if (pid < 0) {
        return 20;
    }
    if (pid == 0) {
        t_atomic_u32 cnt;
        t_u32 h = 0U;
        t_atomic_u32_init(&cnt, 0U);
        if (t_threads_init(&pool, &cfg) != T_THREADS_OK) {
            _exit(21);
        }
        if (t_threads_start(&pool, count_entry, &cnt, &h) != T_THREADS_OK) {
            _exit(22);
        }
        if (t_threads_join(&pool, h) != T_THREADS_OK) {
            _exit(23);
        }
        if (t_atomic_u32_load_acquire(&cnt) != 1U) {
            _exit(24);
        }
        if (t_threads_shutdown(&pool) != T_THREADS_OK) {
            _exit(25);
        }
        _exit(0);
    }

    if (waitpid(pid, &status, 0) != pid) {
        return 26;
    }
    if (!WIFEXITED(status) || (WEXITSTATUS(status) != 0)) {
        return 27;
    }
    return 0;
}

int main(void)
{
    int rc = run_shutdown_then_fork();
    if (rc != 0) {
        return rc;
    }
    return run_fork_before_init();
}
