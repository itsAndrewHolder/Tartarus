/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "ev.h"

t_u32 ev_fn(t_u32 a)
{
    if (a > 1U) {
        return a;
    }
}
