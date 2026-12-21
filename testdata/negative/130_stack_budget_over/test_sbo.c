/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "stack_budget_over.h"

int main(void)
{
    t_u32 v;

    v = stack_budget_over_inc(1U);
    t_assert(v == 2U);
    return 0;
}
