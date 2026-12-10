/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "urepr.h"

/* Violation: cast of a pointer to the handle. */
t_u32 urepr_cast(t_u64 a)
{
    return *(const t_u32 *)&a;
}
