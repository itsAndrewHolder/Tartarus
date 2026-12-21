/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "stack_budget_over.h"

t_u32 stack_budget_over_inc(t_u32 x)
{
    t_assert(x < 1000000U);
    return x + 1U;
}
