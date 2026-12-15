/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r9_1.h"

int main(void)
{
    t_i32 got = r9_1_pick(1U);
    t_assert(got == 0);
    return (got == 0) ? 0 : 1;
}
