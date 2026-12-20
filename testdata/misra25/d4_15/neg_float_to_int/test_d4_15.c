/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_15.h"

int main(void)
{
    t_i32 v = d4_15_bad_trunc(2.5);

    t_assert(v == 2);
    return (v == 2) ? 0 : 1;
}
