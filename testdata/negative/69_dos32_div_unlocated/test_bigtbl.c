/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "bigtbl.h"

int main(void)
{
    volatile t_u32 den = 0U;
    t_u32 first = (t_u32)bigtbl_get(64000UL);
    t_u32 r = bigtbl_ratio(den);
    return ((r + first) != 0U) ? 0 : 1;
}
