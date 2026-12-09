/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "check.h"

t_u32 asserthot_check(t_u32 n)
{
    t_hot_assert((n++) != 0);
    return n;
}
