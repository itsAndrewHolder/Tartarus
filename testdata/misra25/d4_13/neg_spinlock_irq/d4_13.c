/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_bool d4_13_take(t_u32 *left)
{
    const t_u32 state = t_spinlock_irq_save();

    if (*left == 0U) {
        return T_FALSE;
    }
    --*left;
    t_spinlock_irq_restore(state);
    return T_TRUE;
}
