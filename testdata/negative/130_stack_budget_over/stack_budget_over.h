/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef STACK_BUDGET_OVER_H
#define STACK_BUDGET_OVER_H

#include "tartarus.h"

/* Return x + 1; manifest intentionally sets stack_budget above the freestanding ceiling. */
t_u32 stack_budget_over_inc(t_u32 x);

#endif /* STACK_BUDGET_OVER_H */
