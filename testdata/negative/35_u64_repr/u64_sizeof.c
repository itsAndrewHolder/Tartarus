/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "urepr.h"

/* Violation: sizeof of the handle. */
t_u32 urepr_size(void)
{
    return (t_u32)sizeof(t_u64);
}
