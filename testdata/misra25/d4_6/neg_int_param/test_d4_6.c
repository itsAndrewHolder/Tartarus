/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_6.h"

int main(void)
{
    const t_i32 x = 7;
    t_i32 v = d4_6_read(x);
    t_assert(v == 7);
    return (v == 7) ? 0 : 1;
}
