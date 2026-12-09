#include "dos16.h"

t_u32 dos16_scale(t_u16 x)
{
    unsigned int v;

    if (x > 200U) {
        return (t_u32)0U;
    }
    t_assert(x <= 200U);
    v = (unsigned int)x * 1000U;
    return (t_u32)v;
}
