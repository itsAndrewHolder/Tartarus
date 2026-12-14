/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_2_3.h"

t_bool r18_2_3_lt(const t_u32 *a, const t_u32 *b)
{
    t_assert((a != NULL) && (b != NULL));
    return (a < b) ? T_TRUE : T_FALSE;
}
