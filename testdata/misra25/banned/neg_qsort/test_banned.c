/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "banned.h"

int main(void)
{
    t_u32 v[3];
    v[0] = 3U;
    v[1] = 1U;
    v[2] = 2U;
    banned_sort(v, 3U);
    t_assert(v[0] == 1U);
    return (v[0] == 1U) ? 0 : 1;
}
