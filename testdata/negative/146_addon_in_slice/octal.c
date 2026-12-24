#include "octal.h"

t_u32 octal_mask(t_u32 v)
{
    t_assert(v < 1000U);
    return v & (t_u32)017;
}
