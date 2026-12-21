/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_spinlock.h"
#include "t_arch_mock.c"

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_spinlock_fuzz_model(t_u32 seed, t_u32 steps);

static t_i32 run_trial(const t_u8 *data, size_t size)
{
    t_spinlock_t lock;
    t_bool held = T_FALSE;
    t_bool irq_held = T_FALSE;
    t_u32 saved = 0U;
    t_u32 initial = 1U;
    size_t i;

    mock_mask = initial;
    mock_saves = 0U;
    mock_restores = 0U;
    t_spinlock_init(&lock);
    for (i = 0U; i < size; ++i) {
        t_u8 op = (t_u8)(data[i] & 3U);
        if (op == 0U) {
            t_spinlock_status_t expected = (held == T_TRUE) ? T_SPINLOCK_BUSY : T_SPINLOCK_OK;
            if (t_spinlock_trylock(&lock) != expected) {
                return 1;
            }
            held = T_TRUE;
        } else if (op == 1U) {
            t_spinlock_status_t expected = (held == T_TRUE)
                ? T_SPINLOCK_OK : T_SPINLOCK_NOT_LOCKED;
            if (irq_held == T_TRUE) {
                if (t_spinlock_unlock_irq(&lock, saved) != expected) {
                    return 2;
                }
                irq_held = T_FALSE;
            } else {
                if (t_spinlock_unlock(&lock) != expected) {
                    return 3;
                }
            }
            held = T_FALSE;
        } else if (op == 2U) {
            if (held == T_FALSE) {
                t_spinlock_lock_irq(&lock, &saved);
                held = T_TRUE;
                irq_held = T_TRUE;
            }
        } else {
            t_u32 s = t_spinlock_irq_save();
            t_spinlock_irq_restore(s);
        }
        if (t_atomic_u32_load_relaxed(&lock.word) != ((held == T_TRUE) ? 1U : 0U)) {
            return 4;
        }
    }
    if (irq_held == T_TRUE) {
        if (t_spinlock_unlock_irq(&lock, saved) != T_SPINLOCK_OK) {
            return 5;
        }
    } else if (held == T_TRUE) {
        if (t_spinlock_unlock(&lock) != T_SPINLOCK_OK) {
            return 6;
        }
    }
    if ((mock_mask != initial) || (mock_saves != mock_restores)) {
        return 7;
    }
    return 0;
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_assert((run_trial(data, size) == 0) ? T_TRUE : T_FALSE);
    return 0;
}

t_u32 t_spinlock_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_u32 state = seed;
    t_u32 i;
    t_u8 buf[130];

    for (i = 0U; i < steps; ++i) {
        t_u32 nb;
        t_u32 j;
        state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                               (t_u32)1013904223UL);
        nb = ((state >> 24U) & 0x7FU) + 2U;
        for (j = 0U; j < nb; ++j) {
            state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                                   (t_u32)1013904223UL);
            buf[j] = (t_u8)((state >> 16U) & 0xFFU);
        }
        if (run_trial(buf, (size_t)nb) != 0) {
            return i + 1U;
        }
    }
    return 0U;
}
