/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "step.h"

t_u32 step_both(t_u32 a)
{
    return step_down(step_up(a));
}
