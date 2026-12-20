/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "banned.h"

int main(void)
{
    t_u32 n = banned_next(1U);
    t_assert(n == 2U);
    return (n == 2U) ? 0 : 1;
}
