/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <signal.h>
#include "banned.h"

t_u32 banned_next(t_u32 x)
{
    return x + 1U;
}
