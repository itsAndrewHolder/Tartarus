/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r19_3.h"

int main(void)
{
    t_i32 v = r19_3_run(5U);
    t_assert(v >= 0);
    return (v >= 0) ? 0 : 1;
}
