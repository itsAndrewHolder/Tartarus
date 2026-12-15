/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_6.h"

int main(void)
{
    t_u32 v = d4_6_read(0U);
    t_assert(v == 5U);
    return (v == 5U) ? 0 : 1;
}
