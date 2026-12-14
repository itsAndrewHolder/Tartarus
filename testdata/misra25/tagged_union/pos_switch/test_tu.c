/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tu.h"

int main(void)
{
    t_u32 a = tu_run(0U, 5U);
    t_u32 b = tu_run(1U, 7U);
    t_assert(a == 15U);
    t_assert(b == 14U);
    return ((a == 15U) && (b == 14U)) ? 0 : 1;
}
