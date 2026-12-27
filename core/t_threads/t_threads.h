/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_THREADS_H
#define T_THREADS_H

#include "t_os.h"
#include "t_spinlock.h"
#include "tartarus_sync.h"

/* Pool capacity, logical Q27 stack-class count, and logical stack limits in bytes. */
enum {
    T_THREADS_MAX = 8,
    T_THREADS_CLASSES = 3,
    T_THREADS_CLASS_SMALL = 4096,
    T_THREADS_CLASS_MEDIUM = 8192,
    T_THREADS_CLASS_LARGE = 16384
};

/* Status codes returned by t_threads operations (Q29). */
typedef enum t_threads_status_e {
    T_THREADS_OK,
    T_THREADS_FULL,
    T_THREADS_BAD_HANDLE,
    T_THREADS_BAD_ARG,
    T_THREADS_UNSUPPORTED,
    T_THREADS_STACK_TOO_BIG,
    T_THREADS_OS_ERROR
} t_threads_status_t;

/* Per-slot atomic lifecycle states governing worker parking and wake transitions. */
typedef enum t_threads_state_e {
    T_THREADS_PARKED,
    T_THREADS_ASSIGNED,
    T_THREADS_RUNNING,
    T_THREADS_DONE,
    T_THREADS_STOP
} t_threads_state_t;

/* Per-invocation context passed to a task function (no thread-local storage). */
typedef struct t_threads_ctx_s {
    t_u32 id;
    void *arg;
} t_threads_ctx_t;

/* Task entry wrapper (const function pointer, matching t_os_entry_t). */
typedef struct t_threads_entry_s {
    void (*const run)(t_threads_ctx_t *ctx);
} t_threads_entry_t;

/* Start-time table entry binding a task entry to its proven stack.by_entry[] budget. */
typedef struct t_threads_task_s {
    t_threads_entry_t entry;
    t_u32 stack_bytes;
} t_threads_task_t;

/* Per-class pool ceiling and scheduling/affinity policy (ceiling 0 disables the class). */
typedef struct t_threads_class_s {
    t_u32 ceiling;
    t_u32 priority;
    t_bool rt;
    t_u32 words;
    t_u32 mask[T_OS_MASK_WORDS];
} t_threads_class_t;

/* Pool configuration: three Q27 classes (4096, 8192, 16384 B) and immutable task table. */
typedef struct t_threads_cfg_s {
    t_threads_class_t classes[T_THREADS_CLASSES];
    const t_threads_task_t *tasks;
    t_u32 task_count;
} t_threads_cfg_t;

/* Caller-owned backing state for one parked worker slot. */
typedef struct t_threads_slot_s {
    t_atomic_u32 state;
    t_atomic_u32 started;
    t_os_thread_t thread;
    t_bool alive;
    t_u32 bytes;
    t_u32 generation;
    t_bool joining;
    const t_threads_class_t *policy;
    const t_threads_task_t *task;
    t_threads_ctx_t ctx;
    t_threads_status_t result;
} t_threads_slot_t;

/* Caller-owned static pool storage; zero-initialize before t_threads_init. */
typedef struct t_threads_pool_s {
    t_spinlock_t lock;
    const t_threads_cfg_t *cfg;
    t_u32 count;
    t_bool stopping;
    t_threads_slot_t slots[T_THREADS_MAX];
} t_threads_pool_t;

/* @tartarus-resource acquire=t_threads_init,t_threads_reinit_after_fork
 *     release=t_threads_shutdown object=pool ok=T_THREADS_OK */

/* Create and park every configured worker thread at start-up. On an error the threads made so
 * far are stopped and joined; only when such a join fails too does pool keep them (its count is
 * then not 0), and t_threads_shutdown can be tried again. */
t_threads_status_t t_threads_init(t_threads_pool_t *pool, const t_threads_cfg_t *cfg);

/* Drain accepted work, stop and join all live workers; retryable if a join fails. */
t_threads_status_t t_threads_shutdown(t_threads_pool_t *pool);

/* Re-initialize a shut-down pool in a child process from retained cfg (live fork is exec-only).
 * On an error pool keeps cfg, so the call can be tried again; while a failed join still holds
 * workers (count is not 0), t_threads_shutdown has to succeed first. */
t_threads_status_t t_threads_reinit_after_fork(t_threads_pool_t *pool);

/* Return the smallest standard Q27 stack class (4096, 8192, 16384 B), or 0 if out of range. */
t_u32 t_threads_class_for(t_u32 stack_bytes);

/* Return the smallest enabled class size in cfg fitting stack_bytes, or 0 if none fits. */
t_u32 t_threads_route(const t_threads_cfg_t *cfg, t_u32 stack_bytes);

/* @tartarus-resource acquire=t_threads_start release=t_threads_join
 *     release_all=t_threads_shutdown ok=T_THREADS_OK */

/* Wake a parked worker in the routed class for fn; returns T_THREADS_FULL rather than queueing. */
t_threads_status_t t_threads_start(t_threads_pool_t *pool, t_threads_entry_t fn,
                                   void *arg, t_u32 *handle);

/* Wait for handle's task to finish, retire the handle, and return the slot to PARKED. */
t_threads_status_t t_threads_join(t_threads_pool_t *pool, t_u32 handle);

/* Find the first PARKED slot matching bytes, or T_THREADS_MAX when none is free (lock held). */
t_u32 t_threads_pick(const t_threads_pool_t *pool, t_u32 bytes);

/* Advance a 12-bit slot generation counter modulo 4096 (no repeat over 4095 reuses). */
t_u32 t_threads_next(t_u32 generation);

/* Reserve a parked slot for task and publish its ASSIGNED state (lock held). */
t_threads_status_t t_threads_reserve(t_threads_pool_t *pool, const t_threads_task_t *task,
                                     void *arg, t_u32 *out_index, t_u32 *out_handle);

/* Retire a DONE slot matching generation back to PARKED and clear joining (lock held). */
t_threads_status_t t_threads_consume(t_threads_slot_t *slot, t_u32 generation);

#endif /* T_THREADS_H */
