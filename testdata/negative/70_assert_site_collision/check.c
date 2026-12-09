/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "check.h"

t_u32 assertcollision_check(t_u32 n)
{
    t_assert(n != 161457UL);
    t_assert(n != 56290UL);
    return n;
}
