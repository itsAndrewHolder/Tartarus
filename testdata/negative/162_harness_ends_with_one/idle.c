/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "idle.h"

t_u32 idle_next(t_u32 v)
{
    return (v < 7U) ? (v + 1U) : 0U;
}
