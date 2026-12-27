/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_SPINLOCK_H
#define T_SPINLOCK_H

#include "t_atomic.h"

/*
 * Non-recursive freestanding spinlock and local IRQ save/restore (CP 9.8, Q25, Q39b).
 *
 * All pointers must be valid and distinct. Initialize before concurrent sharing.
 * Only the holder may unlock; a zero word detects an unmatched unlock but cannot
 * identify the owning CPU/thread. Progress requires the holder to run.
 * A lock held with interrupts enabled must never be acquired from an ISR
 * (CP 9.22 / 9.23 enforce this for ISR code).
 */

/* Spinlock state holding the 32-bit atomic lock word (0 = unlocked, 1 = locked). */
typedef struct t_spinlock_s {
    t_atomic_u32 word;
} t_spinlock_t;

/* Result status for spinlock try/unlock operations (Q29; T_SPINLOCK_ prefix per CP 7.11). */
typedef enum t_spinlock_status_e {
    T_SPINLOCK_OK = 0,
    T_SPINLOCK_BUSY = 1,
    T_SPINLOCK_NOT_LOCKED = 2
} t_spinlock_status_t;

/* Initialize *lock to the unlocked state (0) before concurrent publication. */
void t_spinlock_init(t_spinlock_t *lock);

/* @tartarus-resource acquire=t_spinlock_lock,t_spinlock_trylock release=t_spinlock_unlock
 *     lock=lock ok=T_SPINLOCK_OK */

/* Acquire *lock, spinning with t_arch_cpu_relax() until ownership is obtained. */
void t_spinlock_lock(t_spinlock_t *lock);

/* Attempt one non-blocking acquisition; returns T_SPINLOCK_OK or T_SPINLOCK_BUSY. */
t_spinlock_status_t t_spinlock_trylock(t_spinlock_t *lock);

/* Release *lock with release ordering; returns T_SPINLOCK_NOT_LOCKED if unlocked.
 * Only the holder may unlock; concurrent unlocks from two CPUs can both see 1 and return OK. */
t_spinlock_status_t t_spinlock_unlock(t_spinlock_t *lock);

/* @tartarus-resource acquire=t_spinlock_irq_save release=t_spinlock_irq_restore */

/* Disable local interrupts via the HAL hook and return the previous IRQ state. */
t_u32 t_spinlock_irq_save(void);

/* Restore a previously saved local IRQ state in reverse (LIFO) nesting order. */
void t_spinlock_irq_restore(t_u32 state);

/* @tartarus-resource acquire=t_spinlock_lock_irq release=t_spinlock_unlock_irq
 *     lock=lock ok=T_SPINLOCK_OK */

/* Save and disable local interrupts into *state, then acquire *lock. */
void t_spinlock_lock_irq(t_spinlock_t *lock, t_u32 *state);

/* Release *lock and, on T_SPINLOCK_OK, restore local interrupts to state. */
t_spinlock_status_t t_spinlock_unlock_irq(t_spinlock_t *lock, t_u32 state);

#endif /* T_SPINLOCK_H */
