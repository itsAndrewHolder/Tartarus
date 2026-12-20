/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tu.h"

int main(void)
{
    t_u32 v = tu_run(5U);
    t_assert(v == 5U);
    return (v == 5U) ? 0 : 1;
}
