/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r19_3.h"

int main(void)
{
    t_u32 v = r19_3_run(5U);
    t_assert(v > 0U);
    return (v > 0U) ? 0 : 1;
}
