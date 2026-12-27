/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

int main(void)
{
    t_spinlock_t lock;
    t_u32 sum = 1U;

    t_spinlock_init(&lock);
    t_assert(d4_13_add(&lock, &sum, 2U, 9U));
    t_assert((sum == 3U) ? T_TRUE : T_FALSE);
    return 0;
}
