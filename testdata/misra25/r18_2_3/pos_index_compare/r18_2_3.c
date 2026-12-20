/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_2_3.h"

t_bool r18_2_3_before(t_u32 idx_a, t_u32 idx_b)
{
    t_assert((idx_a < 16U) && (idx_b < 16U));
    return (idx_a < idx_b) ? T_TRUE : T_FALSE;
}
