/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "threads_ok.h"
#include "tartarus_os_sys.h"

/*
 * CBMC proof of threads_ok_run as its caller sees it (CP 9.13m), once per
 * backend variant. The pool has one worker, which is another thread: no proof
 * here can run it. Each futex call of the pool ends in t_os_sys_k_futex, which
 * is assembly, and the body below stands for it and takes the worker one step
 * along the states of t_threads_state_t. Not shown: the task itself and two
 * threads that run at once; test_threads_ok.c runs a real worker.
 */

static t_threads_pool_t g_pool;
static t_u32 g_done = 0U;
static t_threads_status_t g_result = T_THREADS_OK;
/* The argument that the task has to get. */
static t_u32 g_subject = 0U;

static void the_task(t_threads_ctx_t *ctx)
{
    ctx->arg = NULL;
}

static void other_task(t_threads_ctx_t *ctx)
{
    ctx->id = 0U;
}

static const t_threads_task_t g_tasks[1] = { { { &the_task }, 4096U } };

t_isys t_os_sys_k_futex(t_usys nr, const volatile t_u32 *word, t_usys op, t_usys val,
                        const t_isys *timeout, const volatile t_u32 *word2, t_usys val3)
{
    t_threads_slot_t *slot = &g_pool.slots[0];
    const t_u32 state = t_atomic_u32_load_acquire(&slot->state);
    const t_u32 size = t_nondet_u32() & 0x7FFFFFFFU;

    (void)nr;
    (void)op;
    (void)val;
    (void)timeout;
    (void)word2;
    (void)val3;
    t_assert(((word == &slot->state.v) || (word == &slot->started.v)) ? T_TRUE : T_FALSE);
    if (t_atomic_u32_load_acquire(&slot->started) == 0U) {
        t_atomic_u32_store_release(&slot->started, 1U);
    } else if (state == (t_u32)T_THREADS_ASSIGNED) {
        /* What a real worker would run, and with what. */
        t_assert(((slot->task == &g_tasks[0]) && (slot->ctx.arg == &g_subject)) ? T_TRUE
                                                                               : T_FALSE);
        slot->result = g_result;
        g_done = g_done + 1U;
        t_atomic_u32_store_release(&slot->state, (t_u32)T_THREADS_DONE);
    } else {
        /* A parked worker waits. */
    }
    return (t_isys)size;
}

static void expect(t_threads_status_t actual, t_threads_status_t wanted)
{
    t_assert((actual == wanted) ? T_TRUE : T_FALSE);
}

int main(void)
{
    static const t_threads_entry_t other = { &other_task };
    t_threads_cfg_t cfg = { 0 };

    cfg.classes[0].ceiling = 1U;
    cfg.tasks = g_tasks;
    cfg.task_count = 1U;
    expect(threads_ok_run(NULL, &cfg, g_tasks[0].entry, &g_subject), T_THREADS_BAD_ARG);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        /* The worker gets the task and its argument once, and its result is the
         * answer. */
        t_model_threads(0U, 0U);
        g_result = (t_nondet_bool() == T_TRUE) ? T_THREADS_OK : T_THREADS_OS_ERROR;
        expect(threads_ok_run(&g_pool, &cfg, g_tasks[0].entry, &g_subject), g_result);
        t_assert(((g_done == 1U) && (g_pool.count == 0U)) ? T_TRUE : T_FALSE);
        /* A task that is not in the table is refused, and the pool still ends. */
        expect(threads_ok_run(&g_pool, &cfg, other, &g_subject), T_THREADS_BAD_ARG);
        t_assert(((g_done == 1U) && (g_pool.count == 0U)) ? T_TRUE : T_FALSE);
        /* The OS refuses the worker. */
        t_model_threads(1U, 0U);
        expect(threads_ok_run(&g_pool, &cfg, g_tasks[0].entry, &g_subject), T_THREADS_OS_ERROR);
        t_assert((g_done == 1U) ? T_TRUE : T_FALSE);
        /* The task is done, but the OS refuses to join the worker: the answer
         * is the shutdown's. A second shutdown ends the pool. */
        t_model_threads(0U, 1U);
        g_result = T_THREADS_OK;
        expect(threads_ok_run(&g_pool, &cfg, g_tasks[0].entry, &g_subject), T_THREADS_OS_ERROR);
        t_assert((g_done == 2U) ? T_TRUE : T_FALSE);
        expect(t_threads_shutdown(&g_pool), T_THREADS_OK);
        t_assert((g_pool.count == 0U) ? T_TRUE : T_FALSE);
    } else {
        expect(threads_ok_run(&g_pool, &cfg, g_tasks[0].entry, &g_subject), T_THREADS_UNSUPPORTED);
    }
    return 0;
}
