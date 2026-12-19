/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "port.h"

t_u32 port_sum(const volatile t_u32 *port)
{
    const t_u32 sum = (*port & 255U) + (*port & 255U);

    t_assert(sum <= 510U);
    t_assert((sum & 1U) == 0U);
    return sum;
}
