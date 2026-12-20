/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r0_0.h"

int main(void)
{
    t_u32 v = r0_0_eval(41U);
    t_assert(v == 42U);
    return (v == 42U) ? 0 : 1;
}
