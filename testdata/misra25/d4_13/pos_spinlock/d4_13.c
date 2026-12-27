/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_bool d4_13_add(t_spinlock_t *lock, t_u32 *sum, t_u32 n, t_u32 limit)
{
    t_bool added = T_FALSE;

    t_spinlock_lock(lock);
    if ((limit >= n) && (*sum <= (limit - n))) {
        *sum += n;
        added = T_TRUE;
    }
    t_assert((t_spinlock_unlock(lock) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    return added;
}
