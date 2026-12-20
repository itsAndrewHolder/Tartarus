/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

int main(void)
{
    t_u32 s = r18_6_local_sum(10U);
    t_assert(s == 21U);
    return (s == 21U) ? 0 : 1;
}
