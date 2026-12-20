/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_rtonly.h"

t_bool t_rtonly_ready(t_u32 value)
{
    t_assert(value <= (t_u32)1000U);
    return (value != (t_u32)0U) ? T_TRUE : T_FALSE;
}
