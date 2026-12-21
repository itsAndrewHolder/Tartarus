/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_spinlock.h"
#include "t_arch_mock.c"
#include "tartarus_bench.h"

static void spin_pairs(void *ctx, t_u32 count)
{
    /* SAFETY: main supplies its live initialized lock. */
    t_spinlock_t *lock = (t_spinlock_t *)ctx;
    t_u32 i;
    t_assert((lock != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_spinlock_lock(lock);
        t_assert((t_spinlock_unlock(lock) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    static t_u32 samples[21];
    t_spinlock_t lock;
    t_bench_result result;
    const t_bench_config config = {
        &spin_pairs, (t_u32)100000UL, 4U, (t_u32)100000UL
    };

    t_spinlock_init(&lock);
    if (!t_bench_run(&config, &lock, samples, 21U, &result)) {
        return 1;
    }
    return t_bench_emit("spinlock", &result) ? 0 : 1;
}
