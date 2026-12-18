/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <string.h>
#include "r21_15.h"

t_i16 r21_15_first(const t_i32 *values)
{
    t_i16 half[4];

    t_assert(values[0] == 0);
    (void)memmove(half, values, sizeof(half));
    return half[0];
}
