/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r19_3.h"

int main(void)
{
    t_u32 a = r19_3_run(0U, 5U);
    t_u32 b = r19_3_run(1U, 7U);
    t_assert(a == 10U);
    t_assert(b == 14U);
    return ((a == 10U) && (b == 14U)) ? 0 : 1;
}
