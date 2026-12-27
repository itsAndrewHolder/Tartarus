/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_threads.h"
#include "tartarus_os_sys.h"

/*
 * CBMC proof of the life of a pool as the calling thread sees it (CP 9.13m):
 * t_threads_init, _start, _join, _shutdown and _reinit_after_fork, once per
 * backend variant. uart and none start no thread, so there the pool can only
 * be refused. On posix the pool has two workers, one of 4096 and one of 8192
 * bytes, and the proof runs the orders in main and no others:
 *   - which pthread_create and which pthread_join the OS refuses is fixed by
 *     t_model_threads, which speaks to the model OS; it takes any stack size,
 *     which a C library may refuse;
 *   - the workers are other threads, which no proof here can run. Each futex
 *     call of the pool ends in t_os_sys_k_futex, which is assembly, and the
 *     body below stands for it. A wait has to name a word of a worker, the
 *     value that the word has and a time limit; it takes that worker one step
 *     along the states of t_threads_state_t, after a number of waits without
 *     progress, and answers anything. A wake is counted for its worker, with
 *     the state that the word has by then: one for each start, each join that
 *     is OK and each worker told to stop, after the state has changed.
 * Not shown: threads_worker and threads_execute themselves, two threads that
 * run at once, that a worker is told to stop before the OS is asked to join
 * it, and a lock that is taken (t_arch_cpu_relax has no body here, so a proof
 * that met one would fail). test_t_threads.c, example_queue.c and
 * TestThreadsHostLifecycle run real workers, and L4-tsan watches them.
 */

/* The workers of the pool, one in each of the two smallest classes. */
enum { WORKERS = 2 };

/* The two futex operations of a pool. */
enum { FUTEX_WAITS = 0, FUTEX_WAKES = 1 };

/* The pool, seen by the futex too; the waits still to pass before a worker
 * moves; for each worker the wakes on its state and the state at the last one;
 * the tasks that workers have finished; and what the next one ends with. */
static t_threads_pool_t g_pool;
static t_u32 g_idle = 0U;
static t_u32 g_wakes[WORKERS] = { 0U, 0U };
static t_u32 g_woken[WORKERS] = { 0U, 0U };
static t_u32 g_done = 0U;
static t_threads_status_t g_result = T_THREADS_OK;

/* One step of the worker of slot: once its thread is created it reports that
 * it runs; then it takes a task it was given, or finishes it. A parked, done
 * or stopped worker waits. */
static void worker_step(t_threads_slot_t *slot)
{
    const t_u32 state = t_atomic_u32_load_acquire(&slot->state);
    const t_u32 started = t_atomic_u32_load_acquire(&slot->started);

    if ((slot->thread.live == T_TRUE) && (started == 0U)) {
        t_atomic_u32_store_release(&slot->started, 1U);
    } else if (state == (t_u32)T_THREADS_ASSIGNED) {
        t_atomic_u32_store_release(&slot->state, (t_u32)T_THREADS_RUNNING);
    } else if (state == (t_u32)T_THREADS_RUNNING) {
        slot->result = g_result;
        g_done = g_done + 1U;
        t_atomic_u32_store_release(&slot->state, (t_u32)T_THREADS_DONE);
    } else {
        /* Nothing to do. */
    }
}

t_isys t_os_sys_k_futex(t_usys nr, const volatile t_u32 *word, t_usys op, t_usys val,
                        const t_isys *timeout, const volatile t_u32 *word2, t_usys val3)
{
    const t_u32 size = t_nondet_u32() & 0x7FFFFFFFU;
    const t_bool wakes = (op == (t_usys)FUTEX_WAKES) ? T_TRUE : T_FALSE;
    t_threads_slot_t *slot = NULL;
    t_isys r = (t_isys)size;
    t_u32 at = 0U;
    t_u32 i;

    (void)nr;
    (void)word2;
    (void)val3;
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        if ((word == &g_pool.slots[i].state.v) || (word == &g_pool.slots[i].started.v)) {
            slot = &g_pool.slots[i];
            at = i;
        }
    }
    t_assert((slot != NULL) ? T_TRUE : T_FALSE);
    if (wakes == T_TRUE) {
        t_assert((word == &slot->state.v) ? T_TRUE : T_FALSE);
        g_wakes[at] = g_wakes[at] + 1U;
        g_woken[at] = *word;
    } else {
        t_assert(((op == (t_usys)FUTEX_WAITS) && (timeout != NULL)) ? T_TRUE : T_FALSE);
        t_assert((val == (t_usys)*word) ? T_TRUE : T_FALSE);
        if (g_idle > 0U) {
            g_idle = g_idle - 1U;
        } else {
            worker_step(slot);
        }
    }
    if (t_nondet_bool() == T_TRUE) {
        r = -r;
    }
    return r;
}

/* The two tasks of the table and one that is not in it. No worker runs one
 * here: the pool only compares and stores their addresses. */
static void small_task(t_threads_ctx_t *ctx)
{
    ctx->arg = NULL;
}

static void medium_task(t_threads_ctx_t *ctx)
{
    ctx->id = 0U;
}

static void other_task(t_threads_ctx_t *ctx)
{
    ctx->id = 1U;
}

static const t_threads_entry_t small_entry = { &small_task };
static const t_threads_task_t task_table[WORKERS] = {
    { { &small_task }, 4096U },
    { { &medium_task }, 5000U }
};

static void expect(t_threads_status_t actual, t_threads_status_t wanted)
{
    t_assert((actual == wanted) ? T_TRUE : T_FALSE);
}

/* Worker at has been woken so often since the last question, the last time
 * in this state. The count starts again. */
static void expect_wakes(t_u32 at, t_u32 times, t_threads_state_t state)
{
    t_assert(((g_wakes[at] == times) && (g_woken[at] == (t_u32)state)) ? T_TRUE : T_FALSE);
    g_wakes[at] = 0U;
}

/* An empty pool, as its owner zeroes it before the first init. */
static void empty_pool(void)
{
    g_pool.cfg = NULL;
    g_pool.count = 0U;
    g_pool.stopping = T_FALSE;
    t_spinlock_init(&g_pool.lock);
    g_done = 0U;
    g_wakes[0] = 0U;
    g_wakes[1] = 0U;
}

/* An empty pool refuses every use, and a wrong table refuses the pool. */
static void refused_use(const t_threads_cfg_t *cfg)
{
    t_threads_cfg_t wrong = *cfg;
    t_u32 handle = 0U;

    empty_pool();
    expect(t_threads_init(NULL, cfg), T_THREADS_BAD_ARG);
    expect(t_threads_init(&g_pool, NULL), T_THREADS_BAD_ARG);
    wrong.classes[2].ceiling = (t_u32)T_THREADS_MAX;
    expect(t_threads_init(&g_pool, &wrong), T_THREADS_BAD_ARG);
    wrong = *cfg;
    wrong.task_count = 0U;
    expect(t_threads_init(&g_pool, &wrong), T_THREADS_BAD_ARG);
    expect(t_threads_start(NULL, small_entry, NULL, &handle), T_THREADS_BAD_ARG);
    expect(t_threads_start(&g_pool, small_entry, NULL, &handle), T_THREADS_BAD_ARG);
    expect(t_threads_join(NULL, 1U), T_THREADS_BAD_ARG);
    expect(t_threads_join(&g_pool, 1U), T_THREADS_BAD_ARG);
    expect(t_threads_reinit_after_fork(NULL), T_THREADS_BAD_ARG);
    expect(t_threads_reinit_after_fork(&g_pool), T_THREADS_BAD_ARG);
    expect(t_threads_shutdown(NULL), T_THREADS_BAD_ARG);
    expect(t_threads_shutdown(&g_pool), T_THREADS_OK);
}

/* After an init that is OK every configured worker runs and is parked. */
static void check_parked(void)
{
    t_u32 bytes = (t_u32)T_THREADS_CLASS_SMALL;
    t_u32 i;

    t_assert(((g_pool.count == (t_u32)WORKERS) && (g_pool.stopping == T_FALSE)) ? T_TRUE
                                                                                 : T_FALSE);
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        const t_threads_slot_t *slot = &g_pool.slots[i];

        t_assert(((slot->thread.live == T_TRUE) && (slot->alive == T_TRUE) &&
                  (slot->bytes == bytes)) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_acquire(&slot->started) == 1U) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_acquire(&slot->state) == (t_u32)T_THREADS_PARKED) ? T_TRUE
                                                                                     : T_FALSE);
        bytes = bytes * 2U;
    }
}

/* Without workers the pool counts none, and none of its slots has one. */
static void check_empty(void)
{
    t_u32 i;

    t_assert(((g_pool.count == 0U) && (g_pool.stopping == T_FALSE)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        t_assert((g_pool.slots[i].alive == T_FALSE) ? T_TRUE : T_FALSE);
    }
}

/* After a shutdown that is OK every worker was told to stop. */
static void check_stopped(void)
{
    t_u32 i;

    check_empty();
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        t_assert((t_atomic_u32_load_acquire(&g_pool.slots[i].state) == (t_u32)T_THREADS_STOP)
                     ? T_TRUE
                     : T_FALSE);
    }
}

/* A task from start to join. The slot has the task and its argument, its
 * worker is woken, and it takes no second task; join gives the worker's own
 * result and parks the slot; then the handle is spent and the next start gives
 * another. */
static void start_and_join(void)
{
    static const t_threads_entry_t other_entry = { &other_task };
    static const t_threads_entry_t no_entry = { NULL };
    t_threads_slot_t *slot = &g_pool.slots[0];
    t_u32 subject = 0U;
    t_u32 first = 0U;
    t_u32 second = 0U;

    g_result = (t_nondet_bool() == T_TRUE) ? T_THREADS_OK : T_THREADS_OS_ERROR;
    expect(t_threads_start(&g_pool, no_entry, NULL, &first), T_THREADS_BAD_ARG);
    expect(t_threads_start(&g_pool, small_entry, NULL, NULL), T_THREADS_BAD_ARG);
    expect(t_threads_start(&g_pool, other_entry, NULL, &first), T_THREADS_BAD_ARG);
    t_assert(((g_wakes[0] == 0U) && (g_wakes[1] == 0U)) ? T_TRUE : T_FALSE);
    expect(t_threads_start(&g_pool, small_entry, &subject, &first), T_THREADS_OK);
    expect_wakes(0U, 1U, T_THREADS_ASSIGNED);
    t_assert(((slot->task == &task_table[0]) && (slot->ctx.arg == &subject) &&
              (slot->ctx.id == first)) ? T_TRUE : T_FALSE);
    /* The other worker is of another class: a full class is not queued. */
    expect(t_threads_start(&g_pool, small_entry, NULL, &second), T_THREADS_FULL);

    expect(t_threads_join(&g_pool, 0U), T_THREADS_BAD_HANDLE);
    expect(t_threads_join(&g_pool, first + (t_u32)WORKERS), T_THREADS_BAD_HANDLE);
    expect(t_threads_join(&g_pool, first), g_result);
    t_assert((g_done == 1U) ? T_TRUE : T_FALSE);
    expect_wakes(0U, 1U, T_THREADS_PARKED);
    t_assert((t_atomic_u32_load_acquire(&slot->state) == (t_u32)T_THREADS_PARKED) ? T_TRUE
                                                                                 : T_FALSE);
    expect(t_threads_join(&g_pool, first), T_THREADS_BAD_HANDLE);
    expect(t_threads_start(&g_pool, small_entry, NULL, &second), T_THREADS_OK);
    t_assert((second != first) ? T_TRUE : T_FALSE);
    expect_wakes(0U, 1U, T_THREADS_ASSIGNED);
    /* The spent handle is no handle of the busy slot either. */
    expect(t_threads_join(&g_pool, first), T_THREADS_BAD_HANDLE);
}

/* The end of a pool with two tasks started and not joined. Both are finished
 * before the workers stop. When the OS refuses a join, the pool stays closed
 * to new work and a second shutdown ends it. */
static void drain_and_stop(t_u32 join_refused)
{
    static const t_threads_entry_t medium_entry = { &medium_task };
    t_u32 handle = 0U;
    t_u32 i;

    expect(t_threads_start(&g_pool, medium_entry, NULL, &handle), T_THREADS_OK);
    expect_wakes(1U, 1U, T_THREADS_ASSIGNED);
    if (join_refused != 0U) {
        expect(t_threads_shutdown(&g_pool), T_THREADS_OS_ERROR);
        expect(t_threads_start(&g_pool, small_entry, NULL, &handle), T_THREADS_BAD_ARG);
        expect(t_threads_join(&g_pool, handle), T_THREADS_BAD_ARG);
        expect(t_threads_init(&g_pool, g_pool.cfg), T_THREADS_BAD_ARG);
    }
    expect(t_threads_shutdown(&g_pool), T_THREADS_OK);
    t_assert((g_done == 3U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)WORKERS; ++i) {
        /* A worker that the OS did not join is told again. */
        expect_wakes(i, (join_refused == (i + 1U)) ? 2U : 1U, T_THREADS_STOP);
    }
    check_stopped();
}

/* The OS refuses to create the second worker of a pool that is started again,
 * and with join_fails also the join of the first. The pool keeps its table, so
 * that the call can be tried once more. */
static void restart_fails(const t_threads_cfg_t *cfg, t_bool join_fails)
{
    t_model_threads(2U, (join_fails == T_TRUE) ? 1U : 0U);
    expect(t_threads_reinit_after_fork(&g_pool), T_THREADS_OS_ERROR);
    if (join_fails == T_TRUE) {
        expect(t_threads_reinit_after_fork(&g_pool), T_THREADS_BAD_ARG);
        expect(t_threads_shutdown(&g_pool), T_THREADS_OK);
    }
    t_assert((g_pool.cfg == cfg) ? T_TRUE : T_FALSE);
    check_empty();
    t_model_threads(0U, 0U);
}

/* A whole life: init, work, shutdown, two starts that fail, and once more with
 * the table that the pool kept. join_refused is the join that the OS refuses (0: none), idle the
 * futex calls that pass before a worker moves. */
static void life(const t_threads_cfg_t *cfg, t_u32 join_refused, t_u32 idle)
{
    empty_pool();
    t_model_threads(0U, join_refused);
    g_idle = idle;
    expect(t_threads_init(&g_pool, cfg), T_THREADS_OK);
    check_parked();
    expect(t_threads_init(&g_pool, cfg), T_THREADS_BAD_ARG);
    expect(t_threads_reinit_after_fork(&g_pool), T_THREADS_BAD_ARG);
    g_idle = idle;
    start_and_join();
    g_idle = idle;
    drain_and_stop(join_refused);

    t_assert((g_pool.cfg == cfg) ? T_TRUE : T_FALSE);
    restart_fails(cfg, T_FALSE);
    restart_fails(cfg, T_TRUE);
    expect(t_threads_reinit_after_fork(&g_pool), T_THREADS_OK);
    check_parked();
    expect(t_threads_shutdown(&g_pool), T_THREADS_OK);
    check_stopped();
}

/* The OS refuses to create worker number refused. The workers before it are
 * joined and the pool is empty again, unless the OS refuses that join too:
 * then the pool keeps the worker and is closed until a shutdown is OK. */
static void create_fails(const t_threads_cfg_t *cfg, t_u32 refused, t_bool join_fails)
{
    empty_pool();
    t_model_threads(refused, (join_fails == T_TRUE) ? 1U : 0U);
    expect(t_threads_init(&g_pool, cfg), T_THREADS_OS_ERROR);
    if (join_fails == T_TRUE) {
        t_assert(((g_pool.count == 1U) && (g_pool.stopping == T_TRUE)) ? T_TRUE : T_FALSE);
        expect(t_threads_init(&g_pool, cfg), T_THREADS_BAD_ARG);
        expect(t_threads_shutdown(&g_pool), T_THREADS_OK);
    }
    t_assert(((g_pool.count == 0U) && (g_pool.stopping == T_FALSE)) ? T_TRUE : T_FALSE);
    t_model_threads(0U, 0U);
    expect(t_threads_init(&g_pool, cfg), T_THREADS_OK);
    expect(t_threads_shutdown(&g_pool), T_THREADS_OK);
}

int main(void)
{
    t_threads_cfg_t cfg = { 0 };

    cfg.classes[0].ceiling = 1U;
    cfg.classes[1].ceiling = 1U;
    cfg.tasks = task_table;
    cfg.task_count = 2U;
    refused_use(&cfg);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        life(&cfg, 0U, 0U);
        life(&cfg, 0U, 2U);
        life(&cfg, 1U, 1U);
        life(&cfg, 2U, 0U);
        create_fails(&cfg, 1U, T_FALSE);
        create_fails(&cfg, 2U, T_FALSE);
        create_fails(&cfg, 2U, T_TRUE);
    } else {
        empty_pool();
        expect(t_threads_init(&g_pool, &cfg), T_THREADS_UNSUPPORTED);
        t_assert(((g_pool.count == 0U) && (g_pool.stopping == T_FALSE)) ? T_TRUE : T_FALSE);
    }
    return 0;
}
