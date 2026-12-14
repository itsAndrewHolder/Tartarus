/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

void r18_6_bad_out(const t_u32 **out)
{
    const t_u32 local_val = 42U;

    t_assert(out != NULL);
    *out = &local_val;
}
