/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "t_host.h"

int main(void)
{
    t_u32 n = t_host_count();
    clamp_count(&n);
    t_assert(n == 1U);
    return 0;
}
