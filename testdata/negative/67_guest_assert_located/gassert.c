#include "gassert.h"

t_u32 gassert_check(t_u32 v)
{
    t_assert(v < 8U);
    return v + 1U;
}
