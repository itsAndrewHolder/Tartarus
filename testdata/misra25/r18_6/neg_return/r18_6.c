/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

const t_u32 *r18_6_bad_return(void)
{
    const t_u32 buf[4] = {1U, 2U, 3U, 4U};
    const t_u32 *p = &buf[0];

    t_assert(p != NULL);
    return p;
}
