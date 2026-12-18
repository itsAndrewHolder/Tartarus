/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <string.h>
#include "r21_15.h"

void r21_15_move(void *to, const void *from, t_u32 n)
{
    t_assert(n < 1000U);
    (void)memcpy(to, from, n);
}
