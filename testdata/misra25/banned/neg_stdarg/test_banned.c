/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "banned.h"

int main(void)
{
    t_u32 s = banned_sum(2U, 1U, 2U);
    t_assert(s == 3U);
    return (s == 3U) ? 0 : 1;
}
