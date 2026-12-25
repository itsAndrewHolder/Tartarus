/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "quota.h"

t_u32 quota_left(t_u32 used)
{
    return (used < 50U) ? (50U - used) : 0U;
}
