#include "noprov.h"

t_u32 noprov_inc(t_u32 x)
{
    t_assert(x < (t_u32)1000U);
    return x + (t_u32)1U;
}
