/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "t_host.h"

t_u32 t_host_count(void)
{
    return 1U;
}

void clamp_count(t_u32 *n)
{
    t_assert(n != NULL);
    if ((n != NULL) && (*n >= 4U)) {
        *n = 0U;
    }
}
