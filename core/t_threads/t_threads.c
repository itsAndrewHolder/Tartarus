/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_threads.h"
#include "tartarus_thread.h"

t_u32 t_threads_class_for(t_u32 stack_bytes)
{
    t_u32 cls = 0U;

    if ((stack_bytes > 0U) && (stack_bytes <= (t_u32)T_THREADS_CLASS_LARGE)) {
        if (stack_bytes <= (t_u32)T_THREADS_CLASS_SMALL) {
            cls = (t_u32)T_THREADS_CLASS_SMALL;
        } else if (stack_bytes <= (t_u32)T_THREADS_CLASS_MEDIUM) {
            cls = (t_u32)T_THREADS_CLASS_MEDIUM;
        } else {
            cls = (t_u32)T_THREADS_CLASS_LARGE;
        }
    }
    t_assert((cls <= (t_u32)T_THREADS_CLASS_LARGE) ? T_TRUE : T_FALSE);
    return cls;
}

t_u32 t_threads_route(const t_threads_cfg_t *cfg, t_u32 stack_bytes)
{
    t_u32 base = t_threads_class_for(stack_bytes);
    t_u32 bytes = (t_u32)T_THREADS_CLASS_SMALL;
    t_u32 i;

    if ((cfg == NULL) || (base == 0U)) {
        return 0U;
    }
    t_assert((base <= (t_u32)T_THREADS_CLASS_LARGE) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_THREADS_CLASSES; ++i) {
        if ((cfg->classes[i].ceiling != 0U) && (bytes >= base)) {
            return bytes;
        }
        bytes *= 2U;
    }
    return 0U;
}

t_u32 t_threads_pick(const t_threads_pool_t *pool, t_u32 bytes)
{
    t_u32 i;

    if ((pool == NULL) || (pool->count > (t_u32)T_THREADS_MAX)) {
        return (t_u32)T_THREADS_MAX;
    }
    t_assert((pool->count <= (t_u32)T_THREADS_MAX) ? T_TRUE : T_FALSE);
    for (i = 0U; i < pool->count; ++i) {
        const t_threads_slot_t *slot = &pool->slots[i];
        if ((slot->bytes == bytes) &&
            (t_atomic_u32_load_acquire(&slot->state) == (t_u32)T_THREADS_PARKED)) {
            return i;
        }
    }
    return (t_u32)T_THREADS_MAX;
}

t_u32 t_threads_next(t_u32 generation)
{
    t_assert((generation < 4096U) ? T_TRUE : T_FALSE);
    return (generation + 1U) & 4095U;
}

t_threads_status_t t_threads_reserve(t_threads_pool_t *pool, const t_threads_task_t *task,
                                     void *arg, t_u32 *out_index, t_u32 *out_handle)
{
    t_u32 bytes;
    t_u32 idx;
    t_threads_slot_t *slot;
    t_u32 handle;

    if ((pool == NULL) || (pool->cfg == NULL) || (task == NULL) ||
        (out_index == NULL) || (out_handle == NULL) ||
        (pool->count == 0U) || (pool->count > (t_u32)T_THREADS_MAX) ||
        (pool->stopping == T_TRUE)) {
        return T_THREADS_BAD_ARG;
    }
    bytes = t_threads_route(pool->cfg, task->stack_bytes);
    if (bytes == 0U) {
        return T_THREADS_STACK_TOO_BIG;
    }
    idx = t_threads_pick(pool, bytes);
    if (idx == (t_u32)T_THREADS_MAX) {
        return T_THREADS_FULL;
    }
    t_assert((idx < pool->count) ? T_TRUE : T_FALSE);
    slot = &pool->slots[idx];
    slot->generation = t_threads_next(slot->generation);
    handle = (slot->generation << 20U) | (idx + 1U);
    slot->task = task;
    slot->ctx.id = handle;
    slot->ctx.arg = arg;
    *out_index = idx;
    *out_handle = handle;
    t_atomic_u32_store_release(&slot->state, (t_u32)T_THREADS_ASSIGNED);
    return T_THREADS_OK;
}

t_threads_status_t t_threads_consume(t_threads_slot_t *slot, t_u32 generation)
{
    if (slot == NULL) {
        return T_THREADS_BAD_ARG;
    }
    if ((slot->generation != generation) ||
        (t_atomic_u32_load_acquire(&slot->state) != (t_u32)T_THREADS_DONE)) {
        return T_THREADS_BAD_HANDLE;
    }
    t_assert((slot->generation == generation) ? T_TRUE : T_FALSE);
    slot->joining = T_FALSE;
    t_atomic_u32_store_release(&slot->state, (t_u32)T_THREADS_PARKED);
    return T_THREADS_OK;
}

static void threads_wait(const t_atomic_u32 *word, t_u32 expected)
{
    t_u32 timeout_ns = (t_u32)1000U * (t_u32)1000U * (t_u32)100U;
    t_bool woken = T_FALSE;

    (void)t_os_wait(&word->v, expected, t_u64_from_u32(timeout_ns), &woken);
}

static void threads_publish(t_atomic_u32 *word, t_threads_state_t state)
{
    t_u32 woken = 0U;

    t_atomic_u32_store_release(word, (t_u32)state);
    (void)t_os_notify(&word->v, 2U, &woken);
}

static void threads_unlock(t_threads_pool_t *pool)
{
    t_spinlock_status_t st = t_spinlock_unlock(&pool->lock);

    t_assert((st == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
}

/* Process-wide init handoff: lifecycle calls (t_threads_init/shutdown/reinit)
 * are serialized across the process at start-up (Dir 5.3). */
static t_mutex_t handoff_lock;
static t_threads_slot_t *handoff_slot = NULL;

static void threads_execute(t_threads_slot_t *slot)
{
    const t_threads_class_t *policy;
    t_os_status_t st;

    if (slot == NULL) {
        return;
    }
    if ((slot->policy == NULL) || (slot->task == NULL)) {
        slot->result = T_THREADS_OS_ERROR;
        threads_publish(&slot->state, T_THREADS_DONE);
        return;
    }
    policy = slot->policy;
    t_assert((policy != NULL) ? T_TRUE : T_FALSE);
    t_atomic_u32_store_release(&slot->state, (t_u32)T_THREADS_RUNNING);
    st = t_os_thread_set_class(&slot->thread, policy->priority, policy->rt);
    if ((st == T_OS_OK) && (policy->words != 0U)) {
        st = t_os_affinity_set(policy->mask, policy->words);
    }
    slot->result = T_THREADS_OS_ERROR;
    if (st == T_OS_OK) {
        slot->task->entry.run(&slot->ctx);
        slot->result = T_THREADS_OK;
    }
    threads_publish(&slot->state, T_THREADS_DONE);
}

static void *threads_worker(void *arg)
{
    t_threads_slot_t *slot = NULL;
    t_u32 state;
    t_u32 woken = 0U;

    (void)arg;
    t_mutex_lock(&handoff_lock);
    slot = handoff_slot;
    handoff_slot = NULL;
    t_mutex_unlock(&handoff_lock);
    if (slot == NULL) {
        return NULL;
    }
    t_assert((slot != NULL) ? T_TRUE : T_FALSE);
    t_atomic_u32_store_release(&slot->started, 1U);
    (void)t_os_notify(&slot->started.v, 1U, &woken);
    state = t_atomic_u32_load_acquire(&slot->state);
    while (state != (t_u32)T_THREADS_STOP) {
        if (state == (t_u32)T_THREADS_ASSIGNED) {
            threads_execute(slot);
        } else {
            threads_wait(&slot->state, state);
        }
        state = t_atomic_u32_load_acquire(&slot->state);
    }
    return NULL;
}

static const t_threads_task_t *threads_find_task(const t_threads_cfg_t *cfg,
                                                 t_threads_entry_t fn)
{
    t_u32 i;

    for (i = 0U; i < cfg->task_count; ++i) {
        if (cfg->tasks[i].entry.run == fn.run) {
            return &cfg->tasks[i];
        }
    }
    return NULL;
}

t_threads_status_t t_threads_start(t_threads_pool_t *pool, t_threads_entry_t fn,
                                   void *arg, t_u32 *handle)
{
    t_threads_status_t st = T_THREADS_BAD_ARG;
    t_u32 idx = (t_u32)T_THREADS_MAX;

    if ((pool == NULL) || (fn.run == NULL) || (handle == NULL)) {
        return T_THREADS_BAD_ARG;
    }
    t_spinlock_lock(&pool->lock);
    if ((pool->count != 0U) && (pool->cfg != NULL) && (pool->stopping == T_FALSE)) {
        const t_threads_task_t *task = threads_find_task(pool->cfg, fn);
        if (task != NULL) {
            st = t_threads_reserve(pool, task, arg, &idx, handle);
        }
    }
    threads_unlock(pool);
    t_assert(((st != T_THREADS_OK) || (idx < (t_u32)T_THREADS_MAX)) ? T_TRUE : T_FALSE);
    if (st == T_THREADS_OK) {
        t_u32 woken = 0U;
        (void)t_os_notify(&pool->slots[idx].state.v, 2U, &woken);
    }
    return st;
}

static void threads_finish(const t_threads_slot_t *slot)
{
    t_u32 state = t_atomic_u32_load_acquire(&slot->state);

    while ((state == (t_u32)T_THREADS_ASSIGNED) || (state == (t_u32)T_THREADS_RUNNING)) {
        threads_wait(&slot->state, state);
        state = t_atomic_u32_load_acquire(&slot->state);
    }
}

t_threads_status_t t_threads_join(t_threads_pool_t *pool, t_u32 handle)
{
    t_u32 mask = ((t_u32)1U << 20U) - (t_u32)1U;
    t_u32 index = handle & mask;
    t_u32 generation = handle >> 20U;
    t_threads_slot_t *slot = NULL;
    t_threads_status_t st;
    t_threads_status_t res;

    if (pool == NULL) {
        return T_THREADS_BAD_ARG;
    }
    t_spinlock_lock(&pool->lock);
    if ((pool->count == 0U) || (pool->stopping == T_TRUE)) {
        threads_unlock(pool);
        return T_THREADS_BAD_ARG;
    }
    if ((index == 0U) || (index > pool->count)) {
        threads_unlock(pool);
        return T_THREADS_BAD_HANDLE;
    }
    slot = &pool->slots[index - 1U];
    {
        t_u32 state = t_atomic_u32_load_acquire(&slot->state);
        if ((slot->generation != generation) || (slot->joining == T_TRUE) ||
            (state == (t_u32)T_THREADS_PARKED) || (state == (t_u32)T_THREADS_STOP)) {
            threads_unlock(pool);
            return T_THREADS_BAD_HANDLE;
        }
    }
    slot->joining = T_TRUE;
    threads_unlock(pool);
    threads_finish(slot);
    t_spinlock_lock(&pool->lock);
    if (pool->stopping == T_TRUE) {
        slot->joining = T_FALSE;
        threads_unlock(pool);
        return T_THREADS_BAD_ARG;
    }
    st = t_threads_consume(slot, generation);
    res = (st == T_THREADS_OK) ? slot->result : st;
    t_assert(((st != T_THREADS_OK) || (slot->joining == T_FALSE)) ? T_TRUE : T_FALSE);
    threads_unlock(pool);
    if (st == T_THREADS_OK) {
        t_u32 woken = 0U;
        (void)t_os_notify(&slot->state.v, 1U, &woken);
    }
    return res;
}

t_threads_status_t t_threads_shutdown(t_threads_pool_t *pool)
{
    t_u32 i;
    t_u32 count;
    t_threads_status_t result = T_THREADS_OK;

    if (pool == NULL) {
        return T_THREADS_BAD_ARG;
    }
    t_spinlock_lock(&pool->lock);
    count = pool->count;
    if (count > 0U) {
        pool->stopping = T_TRUE;
    }
    threads_unlock(pool);
    t_assert((count <= (t_u32)T_THREADS_MAX) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_threads_slot_t *slot = &pool->slots[i];
        if (slot->alive == T_TRUE) {
            threads_finish(slot);
            threads_publish(&slot->state, T_THREADS_STOP);
            if (t_os_thread_join(&slot->thread) == T_OS_OK) {
                slot->alive = T_FALSE;
            } else {
                result = T_THREADS_OS_ERROR;
            }
        }
    }
    t_spinlock_lock(&pool->lock);
    if (result == T_THREADS_OK) {
        pool->count = 0U;
        pool->stopping = T_FALSE;
    }
    threads_unlock(pool);
    return result;
}

static t_bool threads_valid(const t_threads_cfg_t *cfg)
{
    t_u32 i;
    t_u32 total = 0U;

    if ((cfg == NULL) || (cfg->tasks == NULL) || (cfg->task_count == 0U)) {
        return T_FALSE;
    }
    for (i = 0U; i < (t_u32)T_THREADS_CLASSES; ++i) {
        const t_threads_class_t *c = &cfg->classes[i];
        if ((c->ceiling > ((t_u32)T_THREADS_MAX - total)) ||
            (c->words > (t_u32)T_OS_MASK_WORDS) || (c->priority > 99U) ||
            ((c->rt != T_TRUE) && (c->rt != T_FALSE)) ||
            ((c->rt == T_TRUE) != (c->priority != 0U))) {
            return T_FALSE;
        }
        total += c->ceiling;
    }
    for (i = 0U; i < cfg->task_count; ++i) {
        t_u32 j;
        if ((cfg->tasks[i].entry.run == NULL) || (cfg->tasks[i].stack_bytes == 0U)) {
            return T_FALSE;
        }
        for (j = 0U; j < i; ++j) {
            if (cfg->tasks[i].entry.run == cfg->tasks[j].entry.run) {
                return T_FALSE;
            }
        }
    }
    t_assert((total <= (t_u32)T_THREADS_MAX) ? T_TRUE : T_FALSE);
    return (total != 0U) ? T_TRUE : T_FALSE;
}

static void threads_clear_slots(t_threads_pool_t *pool)
{
    static const t_os_thread_t zero_thread = { 0 };
    t_u32 i;

    t_assert((pool != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_THREADS_MAX; ++i) {
        t_threads_slot_t *slot = &pool->slots[i];
        t_atomic_u32_init(&slot->state, (t_u32)T_THREADS_PARKED);
        t_atomic_u32_init(&slot->started, 0U);
        slot->thread = zero_thread;
        slot->alive = T_FALSE;
        slot->bytes = 0U;
        slot->generation = 0U;
        slot->joining = T_FALSE;
        slot->policy = NULL;
        slot->task = NULL;
        slot->ctx.id = 0U;
        slot->ctx.arg = NULL;
        slot->result = T_THREADS_OK;
    }
}

static void threads_wait_started(const t_threads_slot_t *slot)
{
    t_u32 ready = t_atomic_u32_load_acquire(&slot->started);

    while (ready == 0U) {
        threads_wait(&slot->started, 0U);
        ready = t_atomic_u32_load_acquire(&slot->started);
    }
}

t_threads_status_t t_threads_init(t_threads_pool_t *pool, const t_threads_cfg_t *cfg)
{
    static const t_os_entry_t entry = { &threads_worker };
    t_u32 i;
    t_u32 bytes = (t_u32)T_THREADS_CLASS_SMALL;

    if ((pool == NULL) || (pool->count != 0U) || (pool->stopping == T_TRUE) ||
        (threads_valid(cfg) != T_TRUE)) {
        return T_THREADS_BAD_ARG;
    }
    if (t_mutex_init(&handoff_lock) != 0) {
        return T_THREADS_OS_ERROR;
    }
    pool->cfg = cfg;
    pool->stopping = T_FALSE;
    t_spinlock_init(&pool->lock);
    threads_clear_slots(pool);
    for (i = 0U; i < (t_u32)T_THREADS_CLASSES; ++i) {
        t_u32 j;
        for (j = 0U; j < cfg->classes[i].ceiling; ++j) {
            t_threads_slot_t *slot = &pool->slots[pool->count];
            t_os_status_t st;
            slot->policy = &cfg->classes[i];
            slot->bytes = bytes;
            t_mutex_lock(&handoff_lock);
            handoff_slot = slot;
            t_mutex_unlock(&handoff_lock);
            st = t_os_thread_create((t_u32)T_LANE_THREAD_MIN_STACK, entry, NULL, &slot->thread);
            if (st != T_OS_OK) {
                t_threads_status_t sd;
                t_mutex_lock(&handoff_lock);
                handoff_slot = NULL;
                t_mutex_unlock(&handoff_lock);
                t_mutex_destroy(&handoff_lock);
                sd = t_threads_shutdown(pool);
                if (sd == T_THREADS_OK) {
                    pool->cfg = NULL;
                    return (st == T_OS_UNSUPPORTED) ? T_THREADS_UNSUPPORTED : T_THREADS_OS_ERROR;
                }
                return T_THREADS_OS_ERROR;
            }
            threads_wait_started(slot);
            slot->alive = T_TRUE;
            ++pool->count;
        }
        bytes *= 2U;
    }
    t_mutex_destroy(&handoff_lock);
    t_assert((pool->count > 0U) ? T_TRUE : T_FALSE);
    return T_THREADS_OK;
}

t_threads_status_t t_threads_reinit_after_fork(t_threads_pool_t *pool)
{
    const t_threads_cfg_t *saved_cfg;
    t_threads_status_t result;

    if ((pool == NULL) || (pool->cfg == NULL) || (pool->count != 0U) ||
        (pool->stopping == T_TRUE)) {
        return T_THREADS_BAD_ARG;
    }
    saved_cfg = pool->cfg;
    pool->cfg = NULL;
    result = t_threads_init(pool, saved_cfg);
    if (result != T_THREADS_OK) {
        pool->cfg = saved_cfg;
    }
    t_assert((pool->cfg == saved_cfg) ? T_TRUE : T_FALSE);
    return result;
}
