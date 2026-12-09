/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "urepr.h"

/* Violation: member access. */
t_u32 urepr_member(t_u64 a)
{
    return a.lo;
}
