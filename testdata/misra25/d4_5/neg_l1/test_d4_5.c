/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_5.h"

int main(void)
{
    const t_u32 x = 7U;
    t_u32 v = d4_5_read(x);
    t_assert(v == 7U);
    return (v == 7U) ? 0 : 1;
}
