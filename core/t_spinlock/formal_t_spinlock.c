/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_spinlock.h"
#include "t_arch_mock.c"

int main(void)
{
    t_spinlock_t a;
    t_spinlock_t b;
    t_u32 outer = 0U;
    t_u32 inner = 0U;
    t_u32 s0 = 0U;
    t_u32 s1 = 0U;
    t_u32 initial = t_nondet_u32();
    t_u32 bogey = t_nondet_u32();
    t_u32 step;
    t_bool held = T_FALSE;

    mock_mask = initial;
    mock_saves = 0U;
    mock_restores = 0U;

    t_spinlock_init(&a);
    t_spinlock_init(&b);

    /* Property 1: lock then unlock returns to 0; unlock on unlocked returns NOT_LOCKED. */
    t_assert((t_spinlock_unlock(&a) == T_SPINLOCK_NOT_LOCKED) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_relaxed(&a.word) == 0U) ? T_TRUE : T_FALSE);
    t_spinlock_lock(&a);
    t_assert((t_atomic_u32_load_relaxed(&a.word) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock(&a) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_relaxed(&a.word) == 0U) ? T_TRUE : T_FALSE);

    /* Property 2: trylock never succeeds twice while held. */
    t_assert((t_spinlock_trylock(&a) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&a) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock(&a) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);

    /* Property 3: 8-step symbolic sequence of trylock/unlock preserves state invariant. */
    for (step = 0U; step < 8U; ++step) {
        t_u8 op = t_nondet_u8();
        if ((op & 1U) == 0U) {
            t_spinlock_status_t st = t_spinlock_trylock(&a);
            if (held == T_TRUE) {
                t_assert((st == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
            } else {
                t_assert((st == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
                held = T_TRUE;
            }
        } else {
            t_spinlock_status_t st = t_spinlock_unlock(&a);
            if (held == T_TRUE) {
                t_assert((st == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
                held = T_FALSE;
            } else {
                t_assert((st == T_SPINLOCK_NOT_LOCKED) ? T_TRUE : T_FALSE);
            }
        }
        t_assert((t_atomic_u32_load_relaxed(&a.word) == ((held == T_TRUE) ? 1U : 0U))
                 ? T_TRUE : T_FALSE);
    }
    if (held == T_TRUE) {
        t_assert((t_spinlock_unlock(&a) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    }

    /* Property 4: direct and lock_irq save/restore restore IRQ state in reverse order. */
    s0 = t_spinlock_irq_save();
    t_assert(((s0 == initial) && (mock_mask == 0U)) ? T_TRUE : T_FALSE);
    s1 = t_spinlock_irq_save();
    t_assert(((s1 == 0U) && (mock_mask == 0U)) ? T_TRUE : T_FALSE);
    t_spinlock_irq_restore(s1);
    t_assert(((mock_mask == 0U) && (mock_restores == 1U)) ? T_TRUE : T_FALSE);
    t_spinlock_irq_restore(s0);
    t_assert(((mock_mask == initial) && (mock_saves == 2U) && (mock_restores == 2U))
             ? T_TRUE : T_FALSE);

    t_spinlock_lock_irq(&a, &outer);
    t_assert(((outer == initial) && (mock_mask == 0U)) ? T_TRUE : T_FALSE);
    t_spinlock_lock_irq(&b, &inner);
    t_assert(((inner == 0U) && (mock_mask == 0U)) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock_irq(&b, inner) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert(((mock_mask == 0U) && (mock_restores == 3U)) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock_irq(&a, outer) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert((mock_mask == initial) ? T_TRUE : T_FALSE);
    t_assert(((mock_saves == 4U) && (mock_restores == 4U)) ? T_TRUE : T_FALSE);

    /* Property 5: failed unlock_irq leaves mask and restore count unchanged. */
    t_assert((t_spinlock_unlock_irq(&a, bogey) == T_SPINLOCK_NOT_LOCKED) ? T_TRUE : T_FALSE);
    t_assert(((mock_mask == initial) && (mock_restores == 4U)) ? T_TRUE : T_FALSE);
    return 0;
}
