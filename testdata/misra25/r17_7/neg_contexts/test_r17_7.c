/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_7.h"

int main(void)
{
    t_u32 v = r17_7_run(5U);
    t_assert(v == 8U);
    return (v == 8U) ? 0 : 1;
}
