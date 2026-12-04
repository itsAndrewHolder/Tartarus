#include "gassert.h"

t_u32 gassert_check(t_u32 v)
{
    T_ASSERT(v < 8U);
    return v + 1U;
}
