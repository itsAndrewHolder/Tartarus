/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_spinlock.h"
#include "tartarus_arch.h"

void t_spinlock_init(t_spinlock_t *lock)
{
    t_assert((lock != NULL) ? T_TRUE : T_FALSE);
    t_atomic_u32_init(&lock->word, 0U);
}

t_spinlock_status_t t_spinlock_trylock(t_spinlock_t *lock)
{
    t_u32 expected = 0U;
    t_bool acquired = t_atomic_u32_cas_acqrel(&lock->word, &expected, 1U);
    return (acquired == T_TRUE) ? T_SPINLOCK_OK : T_SPINLOCK_BUSY;
}

void t_spinlock_lock(t_spinlock_t *lock)
{
    t_spinlock_status_t st = T_SPINLOCK_BUSY;

    while (st == T_SPINLOCK_BUSY) {
        st = t_spinlock_trylock(lock);
        if (st == T_SPINLOCK_BUSY) {
            t_arch_cpu_relax();
        }
    }
}

t_spinlock_status_t t_spinlock_unlock(t_spinlock_t *lock)
{
    if (t_atomic_u32_load_relaxed(&lock->word) == 0U) {
        return T_SPINLOCK_NOT_LOCKED;
    }
    t_atomic_u32_store_release(&lock->word, 0U);
    return T_SPINLOCK_OK;
}

t_u32 t_spinlock_irq_save(void)
{
    return t_arch_irq_disable_save();
}

void t_spinlock_irq_restore(t_u32 state)
{
    t_arch_irq_restore(state);
}

void t_spinlock_lock_irq(t_spinlock_t *lock, t_u32 *state)
{
    *state = t_spinlock_irq_save();
    t_spinlock_lock(lock);
}

t_spinlock_status_t t_spinlock_unlock_irq(t_spinlock_t *lock, t_u32 state)
{
    t_spinlock_status_t st = t_spinlock_unlock(lock);

    if (st == T_SPINLOCK_OK) {
        t_spinlock_irq_restore(state);
    }
    return st;
}
