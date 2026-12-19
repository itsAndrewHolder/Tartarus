/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "port.h"

int main(void)
{
    const volatile t_u32 port = 7U;
    const t_u32 sum = port_sum(&port);

    t_assert(sum == 14U);
    t_assert(sum != 7U);
    return (sum == 14U) ? 0 : 1;
}
