/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_spinlock.h"
#include "tartarus_arch.h"

static t_u32 mock_mask = 1U;
static t_u32 mock_saves = 0U;
static t_u32 mock_restores = 0U;
static t_u32 mock_relaxes = 0U;

t_u32 t_arch_irq_disable_save(void)
{
    t_u32 prior = mock_mask;
    mock_mask = 0U;
    ++mock_saves;
    return prior;
}

void t_arch_irq_restore(t_u32 state)
{
    mock_mask = state;
    ++mock_restores;
}

void t_arch_cpu_relax(void)
{
    ++mock_relaxes;
}

int main(void)
{
    t_spinlock_t a;
    t_spinlock_t b;
    t_u32 outer = 0U;
    t_u32 inner = 0U;
    t_u32 s0 = 0U;
    t_u32 s1 = 0U;
    t_u32 initial = 1U;

    mock_mask = initial;
    mock_saves = 0U;
    mock_restores = 0U;
    mock_relaxes = 0U;

    t_spinlock_init(&a);
    t_spinlock_init(&b);

    /* Basic lock / unlock and unlocked-error check. */
    t_assert((t_spinlock_unlock(&a) == T_SPINLOCK_NOT_LOCKED) ? T_TRUE : T_FALSE);
    t_spinlock_lock(&a);
    t_assert((t_atomic_u32_load_relaxed(&a.word) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&a) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock(&a) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_relaxed(&a.word) == 0U) ? T_TRUE : T_FALSE);

    /* Non-blocking trylock succeeds once and rejects second attempt while held. */
    t_assert((t_spinlock_trylock(&a) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&a) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock(&a) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);

    /* Direct nested IRQ save / restore preserves LIFO order and call balance. */
    s0 = t_spinlock_irq_save();
    t_assert(((s0 == initial) && (mock_mask == 0U)) ? T_TRUE : T_FALSE);
    s1 = t_spinlock_irq_save();
    t_assert(((s1 == 0U) && (mock_mask == 0U)) ? T_TRUE : T_FALSE);
    t_spinlock_irq_restore(s1);
    t_assert(((mock_mask == 0U) && (mock_restores == 1U)) ? T_TRUE : T_FALSE);
    t_spinlock_irq_restore(s0);
    t_assert(((mock_mask == initial) && (mock_saves == 2U) && (mock_restores == 2U))
             ? T_TRUE : T_FALSE);

    /* Nested lock_irq / unlock_irq across two locks restores in reverse order. */
    t_spinlock_lock_irq(&a, &outer);
    t_assert(((outer == initial) && (mock_mask == 0U)) ? T_TRUE : T_FALSE);
    t_spinlock_lock_irq(&b, &inner);
    t_assert(((inner == 0U) && (mock_mask == 0U)) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock_irq(&b, inner) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert(((mock_mask == 0U) && (mock_restores == 3U)) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock_irq(&a, outer) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert((mock_mask == initial) ? T_TRUE : T_FALSE);
    t_assert(((mock_saves == 4U) && (mock_restores == 4U)) ? T_TRUE : T_FALSE);

    /* Failed unlock_irq on unlocked lock does not touch IRQ mask or restore count. */
    t_assert((t_spinlock_unlock(&a) == T_SPINLOCK_NOT_LOCKED) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock_irq(&a, 0U) == T_SPINLOCK_NOT_LOCKED) ? T_TRUE : T_FALSE);
    t_assert(((mock_mask == initial) && (mock_restores == 4U)) ? T_TRUE : T_FALSE);

    t_emit_u32("spin_saves", mock_saves);
    t_emit_u32("spin_restores", mock_restores);
    t_emit_u32("spin_relaxes", mock_relaxes);
    return 0;
}
