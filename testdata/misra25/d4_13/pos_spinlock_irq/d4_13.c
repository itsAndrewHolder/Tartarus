/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_bool d4_13_take(t_u32 *left)
{
    const t_u32 state = t_spinlock_irq_save();
    t_bool taken = T_FALSE;

    if (*left != 0U) {
        --*left;
        taken = T_TRUE;
    }
    t_spinlock_irq_restore(state);
    return taken;
}
