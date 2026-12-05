/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "ev.h"

static k = 1;

t_u32 ev_fn(t_u32 a)
{
    return a + (t_u32)k;
}
