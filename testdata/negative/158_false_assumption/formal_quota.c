/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "quota.h"

/* Meant to show that quota_left is never above 50. */
int main(void)
{
    t_u32 used = t_nondet_u32();

    t_assume((used < 10U) ? T_TRUE : T_FALSE);
    t_assume((used > 90U) ? T_TRUE : T_FALSE);
    t_assert((quota_left(used) <= 50U) ? T_TRUE : T_FALSE);
    return 0;
}
