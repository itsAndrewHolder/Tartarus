/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "urepr.h"

/* Violation: operator on the handle (C rejects it; the lint names the API). */
t_u64 urepr_op(t_u64 a, t_u64 b)
{
    return a + b;
}
