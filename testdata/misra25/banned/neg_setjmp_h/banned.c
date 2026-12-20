/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <setjmp.h>
#include "banned.h"

t_u32 banned_next(t_u32 x)
{
    return x + 1U;
}
