/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "llen.h"

/* Intentional 108-column comment line exceeding the 100-column Tartarus v0.2.0 formatting rule limit..... */
t_u32 llen_inc(t_u32 x)
{
    T_ASSERT(x < (t_u32)1000U);
    return x + (t_u32)1U;
}
