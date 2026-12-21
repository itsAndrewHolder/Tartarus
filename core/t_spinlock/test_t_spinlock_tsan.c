/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <pthread.h>
#include "t_spinlock.h"
#include "tartarus_arch.h"

enum {
    SPIN_TSAN_THREADS = 4,
    SPIN_TSAN_ITERS = 25000
};

typedef struct spinlock_tsan_ctx_s {
    t_spinlock_t guard;
    t_u32 counter;
} spinlock_tsan_ctx_t;

static t_atomic_u32 tsan_relaxes = { 0U };

t_u32 t_arch_irq_disable_save(void)
{
    return 0U;
}

void t_arch_irq_restore(t_u32 state)
{
    (void)state;
}

void t_arch_cpu_relax(void)
{
    (void)t_atomic_u32_fetch_add_acqrel(&tsan_relaxes, 1U);
}

static void *increment_worker(void *arg)
{
    /* SAFETY: main passes the address of its live spinlock_tsan_ctx_t. */
    spinlock_tsan_ctx_t *ctx = (spinlock_tsan_ctx_t *)arg;
    t_u32 i;

    t_assert((ctx != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)SPIN_TSAN_ITERS; ++i) {
        t_spinlock_lock(&ctx->guard);
        ++ctx->counter;
        t_assert((t_spinlock_unlock(&ctx->guard) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    }
    return NULL;
}

int main(void)
{
    pthread_t workers[SPIN_TSAN_THREADS];
    spinlock_tsan_ctx_t ctx;
    t_u32 n = 0U;
    t_u32 i;
    t_u32 waits;

    t_atomic_u32_init(&tsan_relaxes, 0U);
    t_spinlock_init(&ctx.guard);
    ctx.counter = 0U;

    /* Hold the lock while spawning workers to guarantee contended spins. */
    t_spinlock_lock(&ctx.guard);
    for (n = 0U; n < (t_u32)SPIN_TSAN_THREADS; ++n) {
        if (pthread_create(&workers[n], NULL, &increment_worker, &ctx) != 0) {
            break;
        }
    }
    for (waits = 0U; waits < (t_u32)50000000UL; ++waits) {
        if (t_atomic_u32_load_acquire(&tsan_relaxes) != 0U) {
            break;
        }
    }
    t_assert((t_spinlock_unlock(&ctx.guard) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);

    for (i = 0U; i < n; ++i) {
        void *res = NULL;
        if (pthread_join(workers[i], &res) != 0) {
            return 1;
        }
    }

    t_assert((n == (t_u32)SPIN_TSAN_THREADS) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_acquire(&tsan_relaxes) != 0U) ? T_TRUE : T_FALSE);
    t_assert((ctx.counter == ((t_u32)SPIN_TSAN_THREADS * (t_u32)SPIN_TSAN_ITERS))
             ? T_TRUE : T_FALSE);
    t_emit_u32("spin_total", ctx.counter);
    return (n == (t_u32)SPIN_TSAN_THREADS) ? 0 : 2;
}
