/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_7.h"

int main(void)
{
    t_u32 out = 0U;
    t_u32 v = r17_7_run(&out, 5U);
    t_assert(v == 6U);
    return (v == 6U) ? 0 : 1;
}
